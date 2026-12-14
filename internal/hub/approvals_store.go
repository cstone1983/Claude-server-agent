package hub

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/cstone1983/Claude-server-agent/internal/proto"
)

// Approvals are kept in approvals.json next to state.json, so a hub restart
// (an update, a reboot of its VM) no longer loses pending approvals: the
// links stay valid and check_approval keeps working. The file is written
// after every change and read once at start.

type approvalsFile struct {
	Approvals []*Approval `json:"approvals"`
}

// apprSaveMu serialises writes so a slower, older snapshot can't overwrite
// a newer one.
var apprSaveMu sync.Mutex

func (h *Hub) approvalsPath() string {
	return filepath.Join(h.cfg.StateDir, "approvals.json")
}

// saveApprovals writes all approvals to disk. Call it without h.appr.mu held.
func (h *Hub) saveApprovals() {
	apprSaveMu.Lock()
	defer apprSaveMu.Unlock()
	h.appr.mu.Lock()
	f := approvalsFile{Approvals: make([]*Approval, 0, len(h.appr.m))}
	for _, ap := range h.appr.m {
		cp := *ap
		f.Approvals = append(f.Approvals, &cp)
	}
	b, err := json.MarshalIndent(f, "", "  ")
	h.appr.mu.Unlock()
	if err != nil {
		slog.Error("saving approvals", "err", err)
		return
	}
	path := h.approvalsPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		slog.Error("saving approvals", "err", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		slog.Error("saving approvals", "err", err)
	}
}

// restartLostResult is the result of an approved action that was running
// when the hub stopped: it may have run, so it must not run again.
const restartLostResult = "approved, but the hub restarted while this action was running and its result was lost. Check the server (e.g. its audit_log) before retrying."

// loadApprovals reads approvals.json at start. A missing or unreadable file
// just means no saved approvals.
func (h *Hub) loadApprovals() {
	b, err := os.ReadFile(h.approvalsPath())
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Error("reading approvals", "err", err)
		}
		return
	}
	var f approvalsFile
	if err := json.Unmarshal(b, &f); err != nil {
		slog.Error("reading approvals", "err", err)
		return
	}
	h.appr.mu.Lock()
	defer h.appr.mu.Unlock()
	for _, ap := range f.Approvals {
		if ap == nil || ap.ID == "" {
			continue
		}
		ap.decided = make(chan struct{})
		if ap.Status == StatusExecuting {
			ap.Status = StatusExecuted
			ap.Result = &proto.Result{Error: restartLostResult}
		}
		if ap.Status != StatusPending {
			close(ap.decided)
		}
		h.appr.m[ap.ID] = ap
	}
}
