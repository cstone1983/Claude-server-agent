package hub

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cstone1983/Claude-server-agent/internal/agent"
	"github.com/cstone1983/Claude-server-agent/internal/totp"
)

// TestHomebrainImageOverMCP runs a hub and an agent whose `homebrain` CLI is a
// stand-in, then calls homebrain_image over MCP with a read-only API token.
// Set HOMEBRAIN_FIXTURE to a file of real `homebrain get` output to replay it
// instead of a made-up picture, and HOMEBRAIN_IMAGE_OUT to save the image the
// MCP client received.
func TestHomebrainImageOverMCP(t *testing.T) {
	const id = "f1ea4891-b4be-4e0c-92ad-5f652bb1591f"
	dir := t.TempDir()

	cliOut, want := homebrainFixture(t, id)
	stubDir := filepath.Join(dir, "stub")
	os.MkdirAll(stubDir, 0o755)
	os.WriteFile(filepath.Join(stubDir, "out.json"), cliOut, 0o644)
	stub := filepath.Join(stubDir, "homebrain")
	os.WriteFile(stub, []byte("#!/bin/sh\ncat > /dev/null\ncat "+filepath.Join(stubDir, "out.json")+"\n"), 0o755)
	t.Cleanup(agent.SetHomebrainCLIForTest(stub))

	cfg := &Config{StateDir: filepath.Join(dir, "hub"), AuditLog: filepath.Join(dir, "hub-audit.jsonl"),
		TOTPSecret: totp.NewSecret(), ApprovalWaitSec: 1, PublicURL: "http://placeholder"}
	cfg.applyDefaults()
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	defer srv.Close()
	cfg.PublicURL = srv.URL
	handler = h.Handler()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	enroll := func(name string) *agent.Config {
		tok := randomToken("csa_join_", 24)
		h.store.Update(func(d *stateData) error {
			d.JoinTokens[hashSecret(tok)] = &JoinToken{ExpiresAt: time.Now().Add(time.Hour), UsesLeft: 1}
			return nil
		})
		ad := filepath.Join(dir, name)
		os.MkdirAll(ad, 0o700)
		p := filepath.Join(ad, "agent.yaml")
		os.WriteFile(p, []byte("key_file: "+filepath.Join(ad, "agent.key")+"\npolicy_file: "+filepath.Join(ad, "policy.yaml")+"\nhub_rules_file: "+filepath.Join(ad, "hub-rules.yaml")+"\naudit_log: "+filepath.Join(ad, "audit.jsonl")+"\nhub_url: x\nagent_id: x\n"), 0o600)
		ac, err := agent.Enroll(p, srv.URL, tok, name, []string{"web"}, false)
		if err != nil {
			t.Fatal(err)
		}
		ag, err := agent.New(ac)
		if err != nil {
			t.Fatal(err)
		}
		go ag.Run(ctx)
		waitFor(t, func() bool { return h.reg.online(ac.AgentID) })
		return ac
	}
	a1 := enroll("homebrain")
	a2 := enroll("web01")
	defer func() {
		cancel()
		waitFor(t, func() bool { return !h.reg.online(a1.AgentID) && !h.reg.online(a2.AgentID) })
		time.Sleep(200 * time.Millisecond)
	}()

	apiTok := randomToken("csa_api_", 32)
	h.store.Update(func(d *stateData) error {
		d.Tokens[hashSecret(apiTok)] = &Token{Kind: TokenAPI, Name: "reader", Scope: ScopeRead}
		return nil
	})
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	sess, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearerRT{apiTok}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	tl, err := sess.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tl.Tools {
		if tool.Name == "homebrain_image" {
			found = tool.Annotations != nil && tool.Annotations.ReadOnlyHint
		}
	}
	if !found {
		t.Fatal("homebrain_image not listed as a read-only tool")
	}

	r, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "homebrain_image", Arguments: map[string]any{"server": "homebrain", "attachment_id": id}})
	if err != nil {
		t.Fatal(err)
	}
	if r.IsError || len(r.Content) != 2 {
		t.Fatalf("result: error=%v content=%d %s", r.IsError, len(r.Content), contentText(r))
	}
	txt, ok1 := r.Content[0].(*mcp.TextContent)
	img, ok2 := r.Content[1].(*mcp.ImageContent)
	if !ok1 || !ok2 {
		t.Fatalf("want text then image, got %T, %T", r.Content[0], r.Content[1])
	}
	if img.MIMEType != "image/jpeg" || !bytes.Equal(img.Data, want) {
		t.Fatalf("image block: %s, %d bytes (want %d)", img.MIMEType, len(img.Data), len(want))
	}
	if _, err := jpeg.Decode(bytes.NewReader(img.Data)); err != nil {
		t.Fatalf("image block is not a decodable JPEG: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(want)
	if len(txt.Text) > 300 || strings.Contains(txt.Text, b64[:32]) || !strings.Contains(txt.Text, id) || !strings.Contains(txt.Text, "taken_at") {
		t.Fatalf("text block: %q", txt.Text)
	}
	t.Logf("text block: %s", txt.Text)
	t.Logf("image block: %s, %d bytes (base64 %d bytes, over the 64 KiB text cap: %v)", img.MIMEType, len(img.Data), len(b64), len(b64) > 64<<10)
	if p := os.Getenv("HOMEBRAIN_IMAGE_OUT"); p != "" {
		os.WriteFile(p, img.Data, 0o644)
	}
	// On the wire the image travels base64-encoded once, as MCP requires.
	wire, _ := json.Marshal(r)
	if !strings.Contains(string(wire), `"type":"image"`) || !strings.Contains(string(wire), b64[:64]) {
		t.Fatalf("wire form: %s", wire[:200])
	}

	// One server at a time.
	for _, target := range []string{"all", "tag:web"} {
		r, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "homebrain_image", Arguments: map[string]any{"server": target, "attachment_id": id}})
		if err != nil {
			t.Fatal(err)
		}
		if !r.IsError || !strings.Contains(contentText(r), "one server at a time") {
			t.Fatalf("%s: %s", target, contentText(r))
		}
	}
	// A bad id never reaches the CLI.
	r, _ = sess.CallTool(ctx, &mcp.CallToolParams{Name: "homebrain_image", Arguments: map[string]any{"server": "homebrain", "attachment_id": "x; reboot"}})
	if !r.IsError || len(r.Content) != 1 || !strings.Contains(contentText(r), "UUID") {
		t.Fatalf("bad id: %s", contentText(r))
	}
}

func contentText(r *mcp.CallToolResult) string {
	var s []string
	for _, c := range r.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			s = append(s, t.Text)
		}
	}
	return strings.Join(s, " | ")
}

// homebrainFixture returns `homebrain get` output and the picture in it.
func homebrainFixture(t *testing.T, id string) ([]byte, []byte) {
	t.Helper()
	if p := os.Getenv("HOMEBRAIN_FIXTURE"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Result struct {
				Item struct {
					Preview struct {
						DataBase64 string `json:"data_base64"`
					} `json:"preview"`
				} `json:"item"`
			} `json:"result"`
		}
		json.Unmarshal(b, &out)
		raw, err := base64.StdEncoding.DecodeString(out.Result.Item.Preview.DataBase64)
		if err != nil || len(raw) == 0 {
			t.Fatalf("fixture has no preview: %v", err)
		}
		return b, raw
	}
	img := image.NewRGBA(image.Rect(0, 0, 768, 1024))
	rng := rand.New(rand.NewSource(7))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 768; x++ {
			img.Set(x, y, color.RGBA{uint8(x / 3), uint8(y / 4), uint8(rng.Intn(256)), 255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	out, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"item": map[string]any{
		"id": id, "mime_type": "image/jpeg", "taken_at": "2026-12-08T17:36:31+00:00",
		"preview": map[string]any{"mime_type": "image/jpeg", "width": 768, "height": 1024, "data_base64": base64.StdEncoding.EncodeToString(buf.Bytes())},
	}}})
	return out, buf.Bytes()
}
