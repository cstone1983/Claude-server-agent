package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/cstone1983/Claude-server-agent/internal/audit"
	"github.com/cstone1983/Claude-server-agent/internal/policy"
	"github.com/cstone1983/Claude-server-agent/internal/proto"
	"github.com/cstone1983/Claude-server-agent/internal/tools"
)

// homebrainBin is the Home Brain CLI the homebrain_image tool runs (looked up
// on the agent's fixed PATH). Tests point it at a stand-in script.
var homebrainBin = "homebrain"

const (
	// homebrainMaxOutput caps this one tool's stdout. It is far above the
	// usual max_output_bytes because a 2048 px preview arrives as base64 in
	// the CLI's JSON; the hub reads agent messages up to 16 MiB.
	homebrainMaxOutput = 12 << 20
	// homebrainMaxImage caps the decoded preview.
	homebrainMaxImage = 6 << 20
	homebrainTimeout  = 90 * time.Second
)

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// imageMagic: the preview types an MCP image block may carry, by their first bytes.
var imageMagic = map[string][]byte{
	"image/jpeg": {0xFF, 0xD8, 0xFF},
	"image/png":  {0x89, 'P', 'N', 'G'},
	"image/webp": []byte("RIFF"),
	"image/gif":  []byte("GIF8"),
}

// homebrainImage runs `homebrain get` with a preview for one attachment and
// returns the picture as structured data for the hub. It is read-tier: the
// command line is fixed, the only inputs are a UUID and a number, and `get`
// changes nothing. The base64 is kept out of the result text and the audit log.
func (e *Executor) homebrainImage(ctx context.Context, call *proto.Call, a tools.HomebrainImageArgs) *proto.Result {
	id := strings.ToLower(strings.TrimSpace(a.AttachmentID))
	if !uuidRE.MatchString(id) {
		return errResult("attachment_id must be a Home Brain attachment id (a UUID)")
	}
	size := a.Size
	if size == 0 {
		size = tools.HomebrainPreviewDefault
	}
	if size < tools.HomebrainPreviewMin || size > tools.HomebrainPreviewMax {
		return errResult("size must be between %d and %d pixels", tools.HomebrainPreviewMin, tools.HomebrainPreviewMax)
	}
	if _, err := lookPath(homebrainBin); err != nil {
		return errResult("the homebrain CLI is not installed on this server (homebrain_image only works on the Home Brain server)")
	}
	req, _ := json.Marshal(map[string]any{"id": id, "kind": "attachment", "preview": true, "preview_size": size})
	summary := fmt.Sprintf("homebrain get (image preview) attachment %s size %d", id, size)

	r := runProcess(ctx, procSpec{Argv: []string{homebrainBin, "get"}, Stdin: string(req), Timeout: homebrainTimeout}, homebrainMaxOutput)
	ec := r.ExitCode
	detail := map[string]any{"stdout_bytes": len(r.Stdout), "timed_out": r.TimedOut}
	entry := audit.Entry{Event: "executed", Caller: call.Caller, Tool: call.Tool, Summary: summary, Tier: policy.TierRead,
		ExitCode: &ec, DurationMS: r.DurationMS, Detail: detail}

	img, err := parseHomebrainPreview(r, id)
	if err != nil {
		entry.Error = err.Error()
		e.audit.Write(entry)
		return errResult("%v", err)
	}
	detail["image_bytes"] = img.Bytes
	e.audit.Write(entry)

	taken := img.TakenAt
	if taken == "" {
		taken = "unknown"
	}
	text := fmt.Sprintf("Home Brain attachment %s: %dx%d %s preview (%d KB), taken_at %s",
		img.AttachmentID, img.Width, img.Height, img.MIMEType, (img.Bytes+1023)/1024, taken)
	return dataResult(text, img)
}

// parseHomebrainPreview checks the CLI's output and pulls the preview out of it.
func parseHomebrainPreview(r procResult, id string) (tools.HomebrainImage, error) {
	var none tools.HomebrainImage
	if r.TimedOut {
		return none, fmt.Errorf("homebrain get timed out after %s", homebrainTimeout)
	}
	if r.Truncated {
		return none, fmt.Errorf("homebrain get printed more than %d MiB; try a smaller size", homebrainMaxOutput>>20)
	}
	var out struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Result struct {
			Item struct {
				ID       string  `json:"id"`
				MIMEType string  `json:"mime_type"`
				TakenAt  *string `json:"taken_at"`
				Preview  *struct {
					MIMEType   string `json:"mime_type"`
					Width      int    `json:"width"`
					Height     int    `json:"height"`
					DataBase64 string `json:"data_base64"`
				} `json:"preview"`
				PreviewError string `json:"preview_error"`
			} `json:"item"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		// Never echo stdout here: on a partial success it can hold base64.
		return none, fmt.Errorf("homebrain get failed (exit code %d): %s", r.ExitCode, short(r.Stderr, 500))
	}
	if !out.OK || r.ExitCode != 0 {
		msg := out.Error
		if msg == "" {
			msg = short(r.Stderr, 500)
		}
		return none, fmt.Errorf("homebrain get failed (exit code %d): %s", r.ExitCode, short(msg, 500))
	}
	it := out.Result.Item
	if !strings.EqualFold(it.ID, id) {
		return none, fmt.Errorf("homebrain returned a different item than attachment %s", id)
	}
	if !strings.HasPrefix(it.MIMEType, "image/") {
		return none, fmt.Errorf("attachment %s is %q, not an image", id, it.MIMEType)
	}
	pv := it.Preview
	if pv == nil {
		why := it.PreviewError
		if why == "" {
			why = "no preview returned"
		}
		return none, fmt.Errorf("no preview for attachment %s: %s", id, short(why, 500))
	}
	magic, ok := imageMagic[pv.MIMEType]
	if !ok {
		return none, fmt.Errorf("preview has unsupported type %q", pv.MIMEType)
	}
	if base64.StdEncoding.DecodedLen(len(pv.DataBase64)) > homebrainMaxImage+3 {
		return none, fmt.Errorf("preview is larger than %d MiB; try a smaller size", homebrainMaxImage>>20)
	}
	raw, err := base64.StdEncoding.DecodeString(pv.DataBase64)
	if err != nil {
		return none, fmt.Errorf("preview is not valid base64")
	}
	if len(raw) == 0 || len(raw) > homebrainMaxImage {
		return none, fmt.Errorf("preview is empty or larger than %d MiB", homebrainMaxImage>>20)
	}
	if !bytes.HasPrefix(raw, magic) {
		return none, fmt.Errorf("preview data is not a %s image", pv.MIMEType)
	}
	taken := ""
	if it.TakenAt != nil {
		taken = *it.TakenAt
	}
	return tools.HomebrainImage{AttachmentID: id, MIMEType: pv.MIMEType, Width: pv.Width, Height: pv.Height,
		TakenAt: taken, Bytes: len(raw), ImageBase64: pv.DataBase64}, nil
}

func short(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// SetHomebrainCLIForTest points homebrain_image at another program (an
// absolute path) and returns a function that restores the default. Tests only.
func SetHomebrainCLIForTest(path string) (restore func()) {
	old := homebrainBin
	homebrainBin = path
	return func() { homebrainBin = old }
}
