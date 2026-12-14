package hub

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/cstone1983/Claude-server-agent/internal/proto"
)

func newTestHubIn(t *testing.T, dir string) *Hub {
	t.Helper()
	cfg := &Config{StateDir: filepath.Join(dir, "s"), AuditLog: filepath.Join(dir, "a.jsonl"), PublicURL: "http://localhost"}
	cfg.applyDefaults()
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// Approvals survive a hub restart: pending ones can still be decided, decided
// ones keep their state, and an action that was running when the hub stopped
// is never run again.
func TestApprovalsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	h := newTestHubIn(t, dir)
	now := time.Now().UTC()
	add := func(id, status string) {
		ap := &Approval{ID: id, Server: "s1", Tool: "run_command", Summary: id, Status: status, CreatedAt: now, Kind: "action", decided: make(chan struct{})}
		if status != StatusPending {
			close(ap.decided)
		}
		h.appr.m[id] = ap
	}
	add("apr_pending", StatusPending)
	add("apr_approved", StatusApproved)
	add("apr_denied", StatusDenied)
	add("apr_running", StatusExecuting)
	add("apr_done", StatusExecuted)
	h.appr.m["apr_done"].Result = &proto.Result{OK: true, Text: "fine"}
	h.saveApprovals()

	h2 := newTestHubIn(t, dir)
	if n := len(h2.appr.m); n != 5 {
		t.Fatalf("restored %d approvals, want 5", n)
	}
	for id, want := range map[string]string{
		"apr_pending": StatusPending, "apr_approved": StatusApproved, "apr_denied": StatusDenied,
		"apr_running": StatusExecuted, "apr_done": StatusExecuted,
	} {
		ap := h2.appr.m[id]
		if ap.Status != want {
			t.Errorf("%s: status %q, want %q", id, ap.Status, want)
		}
		if got := isClosed(ap.decided); got != (want != StatusPending) {
			t.Errorf("%s: decided closed = %v", id, got)
		}
	}
	if r := h2.appr.m["apr_running"].Result; r == nil || r.Error != restartLostResult {
		t.Errorf("interrupted action should report the lost result, got %+v", r)
	}
	if r := h2.appr.m["apr_done"].Result; r == nil || r.Text != "fine" {
		t.Errorf("finished result not kept: %+v", r)
	}

	// The pending one can still be decided after the restart, and that is saved too.
	if _, err := h2.Decide("apr_pending", false, false, "", "test"); err != nil {
		t.Fatal(err)
	}
	h3 := newTestHubIn(t, dir)
	if st := h3.appr.m["apr_pending"].Status; st != StatusDenied {
		t.Errorf("decision after restart not saved: %q", st)
	}
}

// A hub with no approvals file starts empty, and expiry removal is saved.
func TestApprovalsExpiryIsSaved(t *testing.T) {
	dir := t.TempDir()
	h := newTestHubIn(t, dir)
	if len(h.appr.m) != 0 {
		t.Fatal("fresh hub should have no approvals")
	}
	old := time.Now().UTC().Add(-time.Duration(h.cfg.ApprovalTTLMin)*time.Minute - 25*time.Hour)
	h.appr.m["apr_old"] = &Approval{ID: "apr_old", Status: StatusDenied, CreatedAt: old, decided: make(chan struct{})}
	h.saveApprovals()
	h.expireApprovals()
	h2 := newTestHubIn(t, dir)
	if _, ok := h2.appr.m["apr_old"]; ok {
		t.Error("expired approval came back after restart")
	}
}
