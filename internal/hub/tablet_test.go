package hub

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/cstone1983/Claude-server-agent/internal/agent"
	"github.com/cstone1983/Claude-server-agent/internal/policy"
	"github.com/cstone1983/Claude-server-agent/internal/proto"
	"github.com/cstone1983/Claude-server-agent/internal/tools"
	"github.com/cstone1983/Claude-server-agent/internal/totp"
)

// fakeTablet speaks the agent protocol the way the Tablet Control app does.
type fakeTablet struct {
	id string
	mu sync.Mutex
	// got are the calls it was sent, rules the last set_rules.
	got    []proto.Call
	rules  []policy.Rule
	rulesN int
}

func (f *fakeTablet) calls(tool string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.got {
		if c.Tool == tool {
			n++
		}
	}
	return n
}

func (f *fakeTablet) answer(c *proto.Call) *proto.Result {
	switch c.Tool {
	case "system_info":
		return &proto.Result{OK: true, Text: "{}", Data: json.RawMessage(`{"os":"Android 14","uptime_hours":5,"mem_total_mb":4000,"mem_available_mb":2000,"disks":[{"mount":"/data","size_gb":50,"used_pct":40}]}`)}
	case "tablet_screen":
		return &proto.Result{OK: true, Text: "a button", Data: json.RawMessage(`{"mime_type":"image/jpeg","width":1,"height":1,"image_base64":"` + base64.StdEncoding.EncodeToString([]byte("jpegbytes")) + `"}`)}
	case "tablet_device":
		if c.Approval == nil {
			return &proto.Result{NeedsApproval: &proto.NeedsApproval{ActionHash: "h1", Summary: "reboot the tablet", Why: "not allowlisted", SuggestedRule: policy.Rule{Argv: []string{"tablet", "reboot"}}}}
		}
		return &proto.Result{OK: true, Text: "rebooting"}
	case "tablet_touch":
		return &proto.Result{NeedsApproval: &proto.NeedsApproval{ActionHash: "h2", Summary: "touch the screen", Why: "every time", AskAlways: true}}
	}
	return &proto.Result{OK: true, Text: "tablet did " + c.Tool}
}

func (f *fakeTablet) run(t *testing.T, ctx context.Context, base, joinTok, name string) {
	t.Helper()
	pub, key, _ := ed25519.GenerateKey(nil)
	body, _ := json.Marshal(map[string]any{"join_token": joinTok, "name": name, "tags": []string{tools.TabletTag}, "public_key": base64.StdEncoding.EncodeToString(pub), "hostname": "SM-X200"})
	resp, err := http.Post(base+"/agent/enroll", "application/json", strings.NewReader(string(body)))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("enroll: %v %v", err, resp)
	}
	var er struct {
		AgentID string `json:"agent_id"`
	}
	json.NewDecoder(resp.Body).Decode(&er)
	f.id = er.AgentID
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	h := http.Header{}
	h.Set(proto.HeaderAgentID, f.id)
	h.Set(proto.HeaderTimestamp, ts)
	h.Set(proto.HeaderSignature, base64.StdEncoding.EncodeToString(ed25519.Sign(key, proto.SigningPayload(f.id, ts))))
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(base, "http")+"/agent/connect", h)
	if err != nil {
		t.Fatal(err)
	}
	ws.WriteJSON(proto.Envelope{Type: proto.TypeHello, Hello: &proto.Hello{Hostname: "SM-X200", OS: "Android 14", Arch: "arm64", AgentVersion: "v0.1.0"}})
	go func() { <-ctx.Done(); ws.Close() }()
	go func() {
		for {
			var env proto.Envelope
			if ws.ReadJSON(&env) != nil {
				return
			}
			switch env.Type {
			case proto.TypeSetRules:
				f.mu.Lock()
				f.rules, f.rulesN = env.Rules, f.rulesN+1
				f.mu.Unlock()
			case proto.TypeCall:
				f.mu.Lock()
				f.got = append(f.got, *env.Call)
				f.mu.Unlock()
				ws.WriteJSON(proto.Envelope{Type: proto.TypeResult, ID: env.ID, Result: f.answer(env.Call)})
			}
		}
	}()
}

// tabletHub is a hub with one real server agent ("web01") and one tablet
// ("kitchen").
func tabletHub(t *testing.T) (*Hub, *fakeTablet, *agent.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := &Config{StateDir: filepath.Join(dir, "hub"), AuditLog: filepath.Join(dir, "hub-audit.jsonl"), TOTPSecret: totp.NewSecret(), ApprovalWaitSec: 1, PublicURL: "http://placeholder"}
	cfg.applyDefaults()
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	srv.Start()
	cfg.PublicURL = srv.URL
	srv.Config.Handler = h.Handler()
	ctx, cancel := context.WithCancel(context.Background())
	tok := randomToken("csa_join_", 24)
	h.store.Update(func(d *stateData) error {
		d.JoinTokens[hashSecret(tok)] = &JoinToken{ExpiresAt: time.Now().Add(time.Hour), UsesLeft: 2}
		return nil
	})
	ad := filepath.Join(dir, "web01")
	os.MkdirAll(ad, 0o700)
	p := filepath.Join(ad, "agent.yaml")
	os.WriteFile(p, []byte("key_file: "+ad+"/agent.key\npolicy_file: "+ad+"/policy.yaml\nhub_rules_file: "+ad+"/hub-rules.yaml\naudit_log: "+ad+"/audit.jsonl\nhub_url: x\nagent_id: x\n"), 0o600)
	ac, err := agent.Enroll(p, srv.URL, tok, "web01", []string{"home"}, false)
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.New(ac)
	if err != nil {
		t.Fatal(err)
	}
	go ag.Run(ctx)
	f := &fakeTablet{}
	f.run(t, ctx, srv.URL, tok, "kitchen")
	h.store.Update(func(d *stateData) error { d.Agents[f.id].Tags = []string{"home", tools.TabletTag}; return nil })
	waitFor(t, func() bool { return h.reg.online(ac.AgentID) && h.reg.online(f.id) })
	t.Cleanup(func() {
		cancel()
		waitFor(t, func() bool { return !h.reg.online(ac.AgentID) && !h.reg.online(f.id) })
		srv.Close()
		time.Sleep(100 * time.Millisecond)
	})
	return h, f, ac
}

func invoke(h *Hub, tool, args string) Outcome {
	return h.Invoke(context.Background(), Caller{Name: "test"}, tool, json.RawMessage(args))
}

// Server tools never reach a tablet: "all" leaves it out, and by name or tag
// it answers with a clear error while the servers still run.
func TestServerToolsLeaveTabletsAlone(t *testing.T) {
	h, f, _ := tabletHub(t)
	o := invoke(h, "run_command", `{"server":"all","argv":["uname","-s"]}`)
	if o.IsError || len(o.Results) != 1 || o.Results[0].Server != "web01" || strings.Contains(o.Text, "kitchen") {
		t.Fatalf("all: %+v", o)
	}
	if o = invoke(h, "system_info", `{"server":"all"}`); len(o.Results) != 1 {
		t.Fatalf("system_info on all should mean servers: %+v", o)
	}
	o = invoke(h, "run_command", `{"server":"tag:home","argv":["uname","-s"]}`)
	if o.IsError || !strings.Contains(o.Text, "Linux") || !strings.Contains(o.Text, "kitchen is a tablet") {
		t.Fatalf("tag: %+v", o)
	}
	for _, d := range tools.All {
		if d.HubOnly || d.RunsOn(true) {
			continue
		}
		if o = invoke(h, d.Name, `{"server":"kitchen"}`); !o.IsError || !strings.Contains(o.Text, "is a tablet") {
			t.Fatalf("%s reached a tablet: %+v", d.Name, o)
		}
		if n := f.calls(d.Name); n != 0 {
			t.Fatalf("%s was sent to the tablet", d.Name)
		}
	}
	if o = invoke(h, "audit_log", `{"server":"kitchen"}`); o.IsError {
		t.Fatalf("audit_log works on tablets: %+v", o)
	}
}

func TestTabletTools(t *testing.T) {
	h, _, _ := tabletHub(t)
	for _, name := range []string{"tablet_status", "tablet_app", "tablet_device", "tablet_screen", "tablet_touch"} {
		if o := invoke(h, name, `{"server":"web01"}`); !o.IsError || !strings.Contains(o.Text, "not a tablet") {
			t.Fatalf("%s on a server: %+v", name, o)
		}
		def, _ := tools.Get(name)
		for _, sel := range []string{"all", "tag:tablet"} {
			o := invoke(h, name, `{"server":"`+sel+`"}`)
			if def.OneTarget != (o.IsError && strings.Contains(o.Text, "one tablet at a time")) {
				t.Fatalf("%s on %s: %+v", name, sel, o)
			}
			if !def.OneTarget && (len(o.Results) != 1 || o.Results[0].Server != "kitchen") {
				t.Fatalf("%s on %s went to %+v", name, sel, o.Results)
			}
		}
	}
	// The picture becomes an image block, and its base64 never goes into text.
	o := invoke(h, "tablet_screen", `{"server":"kitchen"}`)
	r := toolResult("tablet_screen", o)
	if len(r.Content) != 2 || strings.Contains(o.Text, base64.StdEncoding.EncodeToString([]byte("jpegbytes"))) {
		t.Fatalf("tablet_screen: %+v", r)
	}
	// Restricted API tokens are restricted for tablets too.
	o = h.Invoke(context.Background(), Caller{Name: "api:x", Servers: []string{"web01"}}, "tablet_status", json.RawMessage(`{"server":"kitchen"}`))
	if !o.IsError {
		t.Fatalf("a token for web01 reached the tablet: %+v", o)
	}
}

func TestTabletApprovalsAndRules(t *testing.T) {
	h, f, ac := tabletHub(t)
	// A server rule for "all" doesn't go to the tablet.
	if _, err := h.addRule("all", policy.Rule{Argv: []string{"systemctl", "restart", "**"}}, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { b, _ := os.ReadFile(ac.HubRulesFile); return strings.Contains(string(b), "systemctl") })

	o := invoke(h, "tablet_device", `{"server":"kitchen","action":"reboot"}`)
	if len(o.Results) != 1 || !o.Results[0].Pending || f.calls("tablet_device") != 1 {
		t.Fatalf("reboot should wait for approval: %+v", o)
	}
	id := o.Results[0].ApprovalID
	// Always, for "all": the rule reaches the tablet and no server.
	if _, err := h.Decide(id, true, true, "all", "test"); err != nil {
		t.Fatal(err)
	}
	o = invoke(h, "check_approval", `{"approval_id":"`+id+`"}`)
	if o.IsError || !strings.Contains(o.Text, "rebooting") {
		t.Fatalf("approved reboot: %+v", o)
	}
	waitFor(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.rules) == 1 })
	f.mu.Lock()
	if f.rules[0].Argv[1] != "reboot" {
		t.Fatalf("tablet rules: %+v", f.rules)
	}
	f.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	if b, _ := os.ReadFile(ac.HubRulesFile); strings.Contains(string(b), "tablet") || !strings.Contains(string(b), "systemctl") {
		t.Fatalf("server rules: %s", b)
	}

	// Hands-off mode covers a reboot, never touching.
	if _, err := h.setAutoApprove(time.Hour, "all", true, "test"); err != nil {
		t.Fatal(err)
	}
	if o = invoke(h, "tablet_device", `{"server":"kitchen","action":"reboot"}`); o.IsError || o.Results[0].Pending {
		t.Fatalf("hands-off reboot: %+v", o)
	}
	if o = invoke(h, "tablet_touch", `{"server":"kitchen","action":"start"}`); !o.Results[0].Pending {
		t.Fatalf("hands-off mode must not cover touching: %+v", o)
	}
}

func TestListServersShowsTablets(t *testing.T) {
	h, f, ac := tabletHub(t)
	h.releases = newTestReleases("v9.9.9")
	h.store.Update(func(d *stateData) error { d.Agents[ac.AgentID].AgentVersion = "v0.1.1 (x)"; return nil })
	waitFor(t, func() bool { return h.healthOf(f.id) != nil })
	o := invoke(h, "list_servers", `{}`)
	var line, health string
	ls := strings.Split(o.Text, "\n")
	for i, l := range ls {
		if strings.HasPrefix(l, "kitchen") {
			line, health = l, ls[i+1]
		}
	}
	if !strings.Contains(line, "Android 14") || !strings.Contains(line, "tablet app v0.1.0") || strings.Contains(line, "UPDATE AVAILABLE") || strings.Contains(health, "load") || !strings.Contains(health, "mem 50%, disk /data 40%") {
		t.Fatalf("tablet line: %q / %q", line, health)
	}
	if !strings.Contains(o.Text, "1 server(s) can be updated") {
		t.Fatalf("only the server counts for updates: %s", o.Text)
	}
	for _, v := range h.serverViews() {
		if v.Name == "kitchen" && v.UpdateAvailable {
			t.Fatal("the dashboard offers a hub update for a tablet")
		}
	}
}

func newTestReleases(latest string) *releaseWatcher {
	w := newReleaseWatcher()
	w.latest = latest
	return w
}
