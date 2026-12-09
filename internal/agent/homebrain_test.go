package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cstone1983/Claude-server-agent/internal/tools"
)

const testAttachment = "f1ea4891-b4be-4e0c-92ad-5f652bb1591f"

// noisyJPEG makes a JPEG that compresses badly, so its base64 passes 64 KiB.
func noisyJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func cliOutput(id string, raw []byte, w, h int) string {
	out := map[string]any{"ok": true, "result": map[string]any{"item": map[string]any{
		"id": id, "kind": "attachment", "mime_type": "image/jpeg", "taken_at": "2026-12-08T17:36:31+00:00",
		"preview": map[string]any{"mime_type": "image/jpeg", "width": w, "height": h, "data_base64": base64.StdEncoding.EncodeToString(raw)},
	}, "links": []any{}, "attachments": []any{}, "history": []any{}}}
	b, _ := json.Marshal(out)
	return string(b) + "\n"
}

// stubCLI installs a stand-in `homebrain` that saves its stdin and argv and
// prints the given output with the given exit code.
func stubCLI(t *testing.T, stdout string, exit int) (stdinFile string) {
	t.Helper()
	dir := t.TempDir()
	outFile := filepath.Join(dir, "out.json")
	if err := os.WriteFile(outFile, []byte(stdout), 0o644); err != nil {
		t.Fatal(err)
	}
	stdinFile = filepath.Join(dir, "stdin.json")
	script := "#!/bin/sh\necho \"$@\" > " + filepath.Join(dir, "argv") + "\ncat > " + stdinFile + "\ncat " + outFile + "\nexit " + itoa(exit) + "\n"
	bin := filepath.Join(dir, "homebrain")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(SetHomebrainCLIForTest(bin))
	return stdinFile
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestHomebrainImageLargePreview(t *testing.T) {
	raw := noisyJPEG(t, 600, 800)
	if base64.StdEncoding.EncodedLen(len(raw)) < 200<<10 {
		t.Fatalf("test image too small to prove the 64 KiB cap is bypassed: %d bytes", len(raw))
	}
	stdin := stubCLI(t, cliOutput(testAttachment, raw, 600, 800), 0)
	e, auditPath := testExecutor(t, nil)

	r := call(e, "homebrain_image", tools.HomebrainImageArgs{AttachmentID: strings.ToUpper(testAttachment)})
	if !r.OK {
		t.Fatalf("not ok: %s", r.Error)
	}
	if strings.Contains(r.Text, base64.StdEncoding.EncodeToString(raw)[:40]) || len(r.Text) > 300 {
		t.Fatalf("text carries image data or is too long: %q", r.Text)
	}
	for _, want := range []string{testAttachment, "600x800", "image/jpeg", "taken_at 2026-12-08T17:36:31+00:00"} {
		if !strings.Contains(r.Text, want) {
			t.Fatalf("text %q lacks %q", r.Text, want)
		}
	}
	var got tools.HomebrainImage
	if err := json.Unmarshal(r.Data, &got); err != nil {
		t.Fatal(err)
	}
	dec, _ := base64.StdEncoding.DecodeString(got.ImageBase64)
	if !bytes.Equal(dec, raw) || got.Bytes != len(raw) || got.Width != 600 || got.Height != 800 {
		t.Fatalf("image changed on the way: %d bytes vs %d, %dx%d", len(dec), len(raw), got.Width, got.Height)
	}
	if _, err := jpeg.Decode(bytes.NewReader(dec)); err != nil {
		t.Fatalf("not a decodable JPEG: %v", err)
	}

	// The CLI got the right request: lower-cased id, preview on, default size.
	var req map[string]any
	b, _ := os.ReadFile(stdin)
	if err := json.Unmarshal(b, &req); err != nil {
		t.Fatalf("stdin %q: %v", b, err)
	}
	if req["id"] != testAttachment || req["kind"] != "attachment" || req["preview"] != true || req["preview_size"] != float64(1024) {
		t.Fatalf("unexpected request %v", req)
	}
	argv, _ := os.ReadFile(filepath.Join(filepath.Dir(stdin), "argv"))
	if strings.TrimSpace(string(argv)) != "get" {
		t.Fatalf("argv %q", argv)
	}

	// The audit log records the call but never the picture.
	log, _ := os.ReadFile(auditPath)
	if !strings.Contains(string(log), "homebrain_image") || strings.Contains(string(log), got.ImageBase64[:40]) {
		t.Fatalf("audit log missing entry or carries image data: %s", short(string(log), 400))
	}
}

func TestHomebrainImageSize(t *testing.T) {
	raw := noisyJPEG(t, 16, 16)
	stdin := stubCLI(t, cliOutput(testAttachment, raw, 16, 16), 0)
	e, _ := testExecutor(t, nil)
	r := call(e, "homebrain_image", tools.HomebrainImageArgs{AttachmentID: testAttachment, Size: 2048})
	if !r.OK {
		t.Fatal(r.Error)
	}
	b, _ := os.ReadFile(stdin)
	if !strings.Contains(string(b), `"preview_size":2048`) {
		t.Fatalf("size not passed: %s", b)
	}
	for _, bad := range []int{63, 2049, -5} {
		r := call(e, "homebrain_image", tools.HomebrainImageArgs{AttachmentID: testAttachment, Size: bad})
		if r.OK || !strings.Contains(r.Error, "between 64 and 2048") {
			t.Fatalf("size %d: %+v", bad, r)
		}
	}
}

func TestHomebrainImageRejectsBadIDs(t *testing.T) {
	stubCLI(t, "{}", 0)
	e, _ := testExecutor(t, nil)
	for _, id := range []string{"", "abc", "../../etc/passwd", testAttachment + "x", `f1ea4891-b4be-4e0c-92ad-5f652bb1591f"; rm -rf /`} {
		r := call(e, "homebrain_image", tools.HomebrainImageArgs{AttachmentID: id})
		if r.OK || !strings.Contains(r.Error, "UUID") {
			t.Fatalf("id %q accepted: %+v", id, r)
		}
	}
}

func TestHomebrainImageNoCLI(t *testing.T) {
	t.Cleanup(SetHomebrainCLIForTest("homebrain-not-installed-here"))
	e, _ := testExecutor(t, nil)
	r := call(e, "homebrain_image", tools.HomebrainImageArgs{AttachmentID: testAttachment})
	if r.OK || !strings.Contains(r.Error, "not installed") {
		t.Fatalf("%+v", r)
	}
}

func TestParseHomebrainPreviewErrors(t *testing.T) {
	jpg := noisyJPEG(t, 8, 8)
	png := []byte("\x89PNG\r\n\x1a\nrest")
	b64 := base64.StdEncoding.EncodeToString
	item := func(mod func(m map[string]any)) string {
		m := map[string]any{"id": testAttachment, "mime_type": "image/jpeg", "taken_at": nil,
			"preview": map[string]any{"mime_type": "image/jpeg", "width": 8, "height": 8, "data_base64": b64(jpg)}}
		mod(m)
		b, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"item": m}})
		return string(b)
	}
	cases := []struct {
		name string
		r    procResult
		want string
	}{
		{"timeout", procResult{TimedOut: true}, "timed out"},
		{"truncated", procResult{Truncated: true, Stdout: `{"ok":true`}, "more than 12 MiB"},
		{"not json", procResult{ExitCode: 2, Stdout: "Traceback ... SECRETBASE64", Stderr: "boom"}, "exit code 2): boom"},
		{"cli error", procResult{ExitCode: 1, Stdout: `{"ok":false,"error":"not found: attachment"}`}, "not found: attachment"},
		{"other item", procResult{Stdout: item(func(m map[string]any) { m["id"] = "00000000-0000-0000-0000-000000000000" })}, "different item"},
		{"not image", procResult{Stdout: item(func(m map[string]any) { m["mime_type"] = "application/pdf"; m["preview"] = nil })}, "not an image"},
		{"no preview", procResult{Stdout: item(func(m map[string]any) { m["preview"] = nil; m["preview_error"] = "file missing" })}, "file missing"},
		{"bad type", procResult{Stdout: item(func(m map[string]any) {
			m["preview"] = map[string]any{"mime_type": "image/svg+xml", "data_base64": b64([]byte("<svg/>"))}
		})}, "unsupported type"},
		{"bad base64", procResult{Stdout: item(func(m map[string]any) {
			m["preview"] = map[string]any{"mime_type": "image/jpeg", "data_base64": "@@@"}
		})}, "not valid base64"},
		{"wrong magic", procResult{Stdout: item(func(m map[string]any) {
			m["preview"] = map[string]any{"mime_type": "image/jpeg", "data_base64": b64(png)}
		})}, "not a image/jpeg image"},
		{"empty", procResult{Stdout: item(func(m map[string]any) {
			m["preview"] = map[string]any{"mime_type": "image/jpeg", "data_base64": ""}
		})}, "empty"},
	}
	for _, c := range cases {
		_, err := parseHomebrainPreview(c.r, testAttachment)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "SECRETBASE64") {
			t.Errorf("%s: stdout leaked into the error", c.name)
		}
	}
	got, err := parseHomebrainPreview(procResult{Stdout: item(func(m map[string]any) {
		m["preview"] = map[string]any{"mime_type": "image/png", "width": 1, "height": 2, "data_base64": b64(png)}
	})}, testAttachment)
	if err != nil || got.MIMEType != "image/png" || got.TakenAt != "" || got.Bytes != len(png) {
		t.Fatalf("png: %+v %v", got, err)
	}
}
