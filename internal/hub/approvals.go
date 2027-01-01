package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cstone1983/Claude-server-agent/internal/audit"
	"github.com/cstone1983/Claude-server-agent/internal/policy"
	"github.com/cstone1983/Claude-server-agent/internal/proto"
	"github.com/cstone1983/Claude-server-agent/internal/tools"
)

const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusDenied    = "denied"
	StatusExpired   = "expired"
	StatusExecuting = "executing"
	StatusExecuted  = "executed"
)

type Approval struct {
	ID         string          `json:"id"`
	AgentID    string          `json:"agent_id"`
	Server     string          `json:"server"`
	ServerTags []string        `json:"server_tags"`
	Tool       string          `json:"tool"`
	Args       json.RawMessage `json:"args"`
	Caller     string          `json:"caller"`
	Hash       string          `json:"action_hash"`
	Summary    string          `json:"summary"`
	Why        string          `json:"why"`
	Reason     string          `json:"reason,omitempty"`
	Suggested  policy.Rule     `json:"suggested_rule"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	DecidedAt  time.Time       `json:"decided_at,omitempty"`
	RuleID     string          `json:"rule_id,omitempty"`
	Result     *proto.Result   `json:"result,omitempty"`
	URL        string          `json:"url"`
	// Kind is "action" (run something on a server) or "rule" (Claude asks to
	// add an allow rule; approving adds it for RuleScope).
	Kind      string `json:"kind"`
	RuleScope string `json:"rule_scope,omitempty"`
	// AskAlways: needs its own OK every time (never bulk-approved, never
	// turned into an "always allow" rule). Hands-off mode covers it on a
	// tablet, not on a server.
	AskAlways bool `json:"ask_always,omitempty"`
	// Auto: approved by hands-off mode, not by a person.
	Auto bool `json:"auto,omitempty"`

	decided chan struct{}
	ran     chan struct{} // closed when an approved action finished running
	lastErr string
}

type approvals struct {
	mu sync.Mutex
	m  map[string]*Approval
}

func (a *approvals) get(id string) *Approval {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.m[id]
}

// snapshot copies an approval for safe reading.
func (a *approvals) snapshot(id string) (Approval, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ap := a.m[id]
	if ap == nil {
		return Approval{}, false
	}
	return *ap, true
}

func (a *approvals) list() []Approval {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []Approval
	for _, ap := range a.m {
		out = append(out, *ap)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (h *Hub) expireApprovals() {
	ttl := time.Duration(h.cfg.ApprovalTTLMin) * time.Minute
	changed := false
	h.appr.mu.Lock()
	for id, ap := range h.appr.m {
		age := time.Since(ap.CreatedAt)
		if ap.Status == StatusPending && age > ttl {
			ap.Status = StatusExpired
			close(ap.decided)
			changed = true
		}
		if age > ttl+24*time.Hour {
			delete(h.appr.m, id)
			changed = true
		}
	}
	h.appr.mu.Unlock()
	if changed {
		h.saveApprovals()
	}
}

func (h *Hub) newApproval(agent *AgentRec, call *proto.Call, na *proto.NeedsApproval) *Approval {
	var reason struct {
		Reason string `json:"reason"`
	}
	json.Unmarshal(call.Args, &reason)
	if mustAskAlone(call.Tool, call.Args) {
		na.AskAlways = true
	}
	if !ruleFits(na.SuggestedRule, agent.isTablet()) {
		na.SuggestedRule = policy.Rule{}
	}
	id := randomToken("apr_", 12)
	ap := &Approval{
		ID: id, AgentID: agent.ID, Server: agent.Name, ServerTags: agent.Tags, Tool: call.Tool, Args: call.Args,
		Caller: call.Caller, Hash: na.ActionHash, Summary: na.Summary, Why: na.Why, Reason: reason.Reason,
		Suggested: na.SuggestedRule, Status: StatusPending, CreatedAt: time.Now().UTC(),
		URL: h.cfg.PublicURL + "/approve/" + id, decided: make(chan struct{}), Kind: "action", AskAlways: na.AskAlways,
	}
	auto := h.autoApproveCovers(agent, na.AskAlways)
	if auto {
		ap.Status, ap.Auto, ap.DecidedAt = StatusApproved, true, ap.CreatedAt
		close(ap.decided)
	}
	h.appr.mu.Lock()
	h.appr.m[id] = ap
	h.appr.mu.Unlock()
	h.saveApprovals()
	// The suggested rule is logged so the activity page can turn this action
	// into an "always allow" rule later, also after a hub restart.
	h.audit.Write(audit.Entry{Event: "approval_requested", Server: agent.Name, Tool: call.Tool, Caller: call.Caller, Summary: na.Summary, ApprovalID: id,
		Detail: requestDetail{Rule: na.SuggestedRule, AskAlways: na.AskAlways}})
	if auto {
		h.audit.Write(audit.Entry{Event: "approval_auto_granted", Server: agent.Name, Tool: call.Tool, Caller: call.Caller, Summary: na.Summary, ApprovalID: id})
		return ap
	}
	go h.notify(*ap)
	return ap
}

// mustAskAlone lists the tablet actions that no rule can allow for good: they
// are asked about every time, except while hands-off mode is on. The
// tablet's app says so itself; the hub doesn't leave it to the tablet's word.
func mustAskAlone(tool string, args json.RawMessage) bool {
	var a struct {
		Action string `json:"action"`
	}
	json.Unmarshal(args, &a)
	switch tool {
	case "tablet_touch", "tablet_shell":
		return true
	case "tablet_app":
		return a.Action == "uninstall"
	case "tablet_device":
		return a.Action == "release"
	}
	return false
}

// ruleFits reports whether a rule that an agent suggested may become an
// "always allow" rule. The agent words it, so a tablet's may only be about
// tablets, in plain words, and a server's never about tablets: otherwise one
// approval with the scope "all" would reach the other kind.
func ruleFits(r policy.Rule, tablet bool) bool {
	if !tablet {
		return !isTabletRule(r)
	}
	if !isTabletRule(r) || len(r.Argv) < 2 || r.AnyArg != nil || r.NotArgs != nil || r.As != "" || r.Shell != "" || r.WritePaths != nil || r.ReadPaths != nil {
		return false
	}
	for _, w := range r.Argv {
		if !strings.HasPrefix(w, "=") && strings.ContainsAny(w, "*?|") {
			return false
		}
	}
	return true
}

var errRuleKind = errors.New("this action cannot be always-allowed: the rule for it does not fit the kind of device it came from")

func (ap *Approval) fromTablet() bool {
	return slices.Contains(ap.ServerTags, tools.TabletTag)
}

// Decide approves or denies a pending approval. If always is set, a rule is
// added for scope ("server", "tag:<t>" or "all") and pushed to agents.
func (h *Hub) Decide(id string, approve, always bool, scope, via string) (*Approval, error) {
	h.appr.mu.Lock()
	ap := h.appr.m[id]
	if ap == nil {
		h.appr.mu.Unlock()
		return nil, errors.New("no such approval (it may have expired)")
	}
	if ap.Status != StatusPending {
		st := ap.Status
		h.appr.mu.Unlock()
		return nil, fmt.Errorf("approval is already %s", st)
	}
	ap.DecidedAt = time.Now().UTC()
	if ap.Kind == "rule" {
		res, err := h.decideRule(ap, approve, via)
		h.saveApprovals()
		return res, err
	}
	if approve {
		ap.Status = StatusApproved
		ap.Auto = via == "auto-approve"
	} else {
		ap.Status = StatusDenied
	}
	close(ap.decided)
	snap := *ap
	h.appr.mu.Unlock()
	h.saveApprovals()
	if h.tg != nil {
		go h.tg.decided(snap, via)
	}

	ev := "approval_denied"
	if approve {
		ev = "approval_granted"
	}
	h.audit.Write(audit.Entry{Event: ev, Server: snap.Server, Tool: snap.Tool, Summary: snap.Summary, ApprovalID: id, Detail: map[string]any{"always": always, "scope": scope, "via": via}})

	if approve && always && !snap.AskAlways {
		s, err := ruleScopeFor(snap, scope)
		if err != nil {
			return &snap, err
		}
		r := snap.Suggested
		if !ruleFits(r, snap.fromTablet()) || r.IsEmpty() {
			return &snap, errRuleKind
		}
		r.Comment = "from approval of: " + truncate(snap.Summary, 120)
		ruleID, err := h.addRule(s, r, id)
		if err != nil {
			return &snap, err
		}
		h.appr.mu.Lock()
		ap.RuleID = ruleID
		h.appr.mu.Unlock()
		h.saveApprovals()
	}
	return &snap, nil
}

// proposeRule records Claude's request to always allow something. Nothing is
// allowed until the user approves it.
func (h *Hub) proposeRule(caller Caller, r policy.Rule, scope, reason string) *Approval {
	id := randomToken("apr_", 12)
	ap := &Approval{
		ID: id, Server: scopeLabel(scope), Tool: "request_rule", Caller: caller.Name, Kind: "rule", RuleScope: scope,
		Summary: r.Describe() + "\non " + scopeLabel(scope), Why: "Claude asked to allow this without approval from now on",
		Reason: reason, Suggested: r, Status: StatusPending, CreatedAt: time.Now().UTC(),
		URL: h.cfg.PublicURL + "/approve/" + id, decided: make(chan struct{}),
	}
	h.appr.mu.Lock()
	h.appr.m[id] = ap
	h.appr.mu.Unlock()
	h.saveApprovals()
	h.audit.Write(audit.Entry{Event: "rule_requested", Caller: caller.Name, Summary: ap.Summary, ApprovalID: id})
	go h.notify(*ap)
	return ap
}

// decideRule finishes a rule request. Called with h.appr.mu held.
func (h *Hub) decideRule(ap *Approval, approve bool, via string) (*Approval, error) {
	defer close(ap.decided)
	if !approve {
		ap.Status = StatusDenied
		snap := *ap
		h.appr.mu.Unlock()
		h.audit.Write(audit.Entry{Event: "rule_request_denied", Summary: snap.Summary, ApprovalID: snap.ID, Detail: map[string]string{"via": via}})
		return &snap, nil
	}
	r, scope := ap.Suggested, ap.RuleScope
	if r.Comment == "" {
		r.Comment = "requested by " + ap.Caller
	}
	h.appr.mu.Unlock()
	ruleID, err := h.addRule(scope, r, ap.ID)
	h.appr.mu.Lock()
	if err != nil {
		ap.Status = StatusDenied
		snap := *ap
		h.appr.mu.Unlock()
		return &snap, err
	}
	ap.Status, ap.RuleID = StatusExecuted, ruleID
	ap.Result = &proto.Result{OK: true, Text: "Rule added: " + r.String() + " on " + scopeLabel(scope) + ". It runs without approval from now on."}
	snap := *ap
	h.appr.mu.Unlock()
	return &snap, nil
}

// addRule stores a hub rule and pushes it to agents. An identical rule with
// the same scope is not added twice (e.g. when bulk-approving one command on
// several servers with scope "all"); its ID is returned instead.
func (h *Hub) addRule(scope string, r policy.Rule, approvalID string) (string, error) {
	var id string
	added := false
	err := h.store.Update(func(d *stateData) error {
		for _, x := range d.Rules {
			if x.Scope == scope && sameRule(x.Rule, r) {
				id = x.ID
				return nil
			}
		}
		hr := &HubRule{ID: randomID("rule_"), Scope: scope, Rule: r, ApprovalID: approvalID, CreatedAt: time.Now().UTC()}
		d.Rules = append(d.Rules, hr)
		id, added = hr.ID, true
		return nil
	})
	if err != nil {
		return "", err
	}
	if added {
		h.audit.Write(audit.Entry{Event: "rule_added", Summary: r.String(), Detail: map[string]string{"id": id, "scope": scope}})
		go h.pushRulesAll()
	}
	return id, nil
}

func sameRule(a, b policy.Rule) bool {
	a.ID, b.ID, a.Comment, b.Comment = "", "", "", ""
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// waitDecision waits up to d for the user to decide.
func (h *Hub) waitDecision(ctx context.Context, ap *Approval, d time.Duration) {
	select {
	case <-ap.decided:
	case <-time.After(d):
	case <-ctx.Done():
	}
}

// executeApproved runs an approved action exactly once.
func (h *Hub) executeApproved(ctx context.Context, id string, maxTier string) (*proto.Result, string, error) {
	h.endStaleAuto(id)
	h.appr.mu.Lock()
	ap := h.appr.m[id]
	if ap == nil {
		h.appr.mu.Unlock()
		return nil, "", errors.New("no such approval")
	}
	switch ap.Status {
	case StatusExecuted:
		res := ap.Result
		h.appr.mu.Unlock()
		return res, StatusExecuted, nil
	case StatusExecuting:
		ran := ap.ran
		h.appr.mu.Unlock()
		if ran == nil {
			return nil, StatusExecuting, nil
		}
		return h.awaitApproved(ctx, ap, ran, executeWait)
	case StatusApproved:
		ap.Status = StatusExecuting
	default:
		st := ap.Status
		h.appr.mu.Unlock()
		return nil, st, nil
	}
	call := &proto.Call{Tool: ap.Tool, Args: ap.Args, Caller: ap.Caller, MaxTier: maxTier, Approval: &proto.Approval{ID: ap.ID, ActionHash: ap.Hash}}
	agentID := ap.AgentID
	ap.ran = make(chan struct{})
	ran := ap.ran
	h.appr.mu.Unlock()
	h.saveApprovals()

	// Run detached from the caller: a client that stops waiting (tool-call
	// timeouts are about a minute) must not abort the action or let it run
	// twice. The result is kept for the next check_approval.
	go func() {
		defer close(ran)
		res, err := h.callAgent(context.Background(), agentID, call)
		h.appr.mu.Lock()
		defer h.saveApprovals() // runs after the unlock below (defers run last-in, first-out)
		defer h.appr.mu.Unlock()
		switch {
		case err == nil && res != nil && res.NeedsApproval != nil:
			// What was approved is no longer what would happen (e.g. a setting
			// changed in between), so the agent did nothing.
			ap.Status = StatusExecuted
			ap.Result = &proto.Result{Error: "approved, but nothing ran: it would now do something else than what was approved (" + res.NeedsApproval.Summary + "). Run the action again to ask for that."}
		case err == nil:
			ap.Status, ap.Result = StatusExecuted, res
		case errors.Is(err, errOffline) || errors.Is(err, errNotSent):
			ap.Status = StatusApproved // never reached the server: allow a retry
			ap.lastErr = err.Error()
		default:
			// It may have run (e.g. the agent disconnected mid-way): don't run it again.
			ap.Status = StatusExecuted
			ap.Result = &proto.Result{Error: "approved, but the result was lost: " + err.Error() + ". Check the server (e.g. its audit_log) before retrying."}
		}
	}()
	return h.awaitApproved(ctx, ap, ran, executeWait)
}

// endStaleAuto ends an approval that only hands-off mode gave, for an action
// that needs its own OK every time, when it didn't run before the mode ended:
// it would be used at a time when the user is asked again.
func (h *Hub) endStaleAuto(id string) {
	snap, ok := h.appr.snapshot(id)
	if !ok || snap.Status != StatusApproved || !snap.Auto || !snap.AskAlways || h.autoApproveCovers(h.agentByID(snap.AgentID), true) {
		return
	}
	h.appr.mu.Lock()
	ap := h.appr.m[id]
	ended := ap != nil && ap.Status == StatusApproved
	if ended {
		ap.Status = StatusExpired
	}
	h.appr.mu.Unlock()
	if ended {
		h.saveApprovals()
		h.audit.Write(audit.Entry{Event: "approval_auto_ended", Server: snap.Server, Tool: snap.Tool, Summary: snap.Summary, ApprovalID: id})
	}
}

// executeWait is how long a caller waits for an approved action before
// getting "still running" (kept under typical tool-call timeouts).
var executeWait = 40 * time.Second

func (h *Hub) awaitApproved(ctx context.Context, ap *Approval, ran chan struct{}, wait time.Duration) (*proto.Result, string, error) {
	select {
	case <-ran:
	case <-time.After(wait):
	case <-ctx.Done():
	}
	h.appr.mu.Lock()
	defer h.appr.mu.Unlock()
	switch ap.Status {
	case StatusExecuted:
		return ap.Result, StatusExecuted, nil
	case StatusApproved:
		return nil, StatusApproved, errors.New(ap.lastErr)
	}
	return nil, ap.Status, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
