package hub

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gorilla/websocket"

	"github.com/cstone1983/Claude-server-agent/internal/audit"
	"github.com/cstone1983/Claude-server-agent/internal/policy"
	"github.com/cstone1983/Claude-server-agent/internal/proto"
	"github.com/cstone1983/Claude-server-agent/internal/tools"
)

const (
	pingInterval = 30 * time.Second
	writeWait    = 15 * time.Second
	readWait     = 90 * time.Second
)

var nameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`)

type agentConn struct {
	id     string
	ws     *websocket.Conn
	wmu    sync.Mutex
	closed chan struct{}
}

func (c *agentConn) send(env proto.Envelope) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.ws.SetWriteDeadline(time.Now().Add(writeWait))
	return c.ws.WriteJSON(env)
}

type registry struct {
	mu    sync.Mutex
	conns map[string]*agentConn // by agent ID
	// pending holds calls waiting for a result, by call ID. It belongs to the
	// registry, not to one connection, so a result the agent re-sends after a
	// reconnect still reaches the caller.
	pending map[string]chan *proto.Result
}

func (r *registry) addPending(id string) chan *proto.Result {
	ch := make(chan *proto.Result, 1)
	r.mu.Lock()
	if r.pending == nil {
		r.pending = map[string]chan *proto.Result{}
	}
	r.pending[id] = ch
	r.mu.Unlock()
	return ch
}

func (r *registry) dropPending(id string) {
	r.mu.Lock()
	delete(r.pending, id)
	r.mu.Unlock()
}

// deliver hands a result to its waiting caller; results nobody waits for
// (already delivered, or the hub restarted) are ignored.
func (r *registry) deliver(id string, res *proto.Result) bool {
	r.mu.Lock()
	ch := r.pending[id]
	delete(r.pending, id)
	r.mu.Unlock()
	if ch == nil || res == nil {
		return false
	}
	ch <- res
	return true
}

func (r *registry) get(id string) *agentConn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conns[id]
}

func (r *registry) online(id string) bool { return r.get(id) != nil }

var upgrader = websocket.Upgrader{
	ReadBufferSize: 16 << 10, WriteBufferSize: 16 << 10,
	// Agents are not browsers; there is no Origin to check.
	CheckOrigin: func(*http.Request) bool { return true },
}

// handleEnroll exchanges a join token for an agent identity.
func (h *Hub) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ip := clientIP(r)
	if !h.limiter.allow("enroll:" + ip) {
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	var req struct {
		JoinToken string   `json:"join_token"`
		Name      string   `json:"name"`
		Tags      []string `json:"tags"`
		PublicKey string   `json:"public_key"`
		Hostname  string   `json:"hostname"`
		// Replace takes over an existing server with the same name (used when
		// re-enrolling a machine, or explicitly with --replace).
		Replace bool `json:"replace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pk, err := base64.StdEncoding.DecodeString(req.PublicKey)
	if err != nil || len(pk) != ed25519.PublicKeySize {
		http.Error(w, "invalid public key", http.StatusBadRequest)
		return
	}
	if !nameRE.MatchString(req.Name) {
		http.Error(w, "invalid name (letters, digits, . _ -; max 63)", http.StatusBadRequest)
		return
	}
	var tags []string
	for _, t := range req.Tags {
		t = strings.TrimSpace(t)
		if t != "" {
			if !nameRE.MatchString(t) {
				http.Error(w, "invalid tag "+t, http.StatusBadRequest)
				return
			}
			tags = append(tags, t)
		}
	}
	var rec *AgentRec
	var replaced string
	err = h.store.Update(func(d *stateData) error {
		jt := d.JoinTokens[hashSecret(req.JoinToken)]
		if jt == nil || time.Now().After(jt.ExpiresAt) || jt.UsesLeft <= 0 {
			return errors.New("invalid or expired join token")
		}
		for id, a := range d.Agents {
			if a.Name == req.Name {
				if !req.Replace {
					// Checked before the token is consumed, so the user can retry with another name.
					return errNameTaken
				}
				replaced = id
			}
		}
		if replaced != "" {
			delete(d.Agents, replaced)
		}
		jt.UsesLeft--
		tags = append(tags, jt.Tags...)
		rec = &AgentRec{ID: randomID("agt_"), Name: req.Name, Tags: dedupe(tags), PublicKey: req.PublicKey, Hostname: oneLine(req.Hostname), EnrolledAt: time.Now().UTC()}
		d.Agents[rec.ID] = rec
		return nil
	})
	if errors.Is(err, errNameTaken) {
		http.Error(w, fmt.Sprintf("a server named %q already exists; choose another name (or use --replace to replace that server)", req.Name), http.StatusConflict)
		return
	}
	if err != nil {
		h.limiter.fail("enroll:" + ip)
		h.audit.Write(audit.Entry{Event: "enroll_failed", Server: req.Name, Error: err.Error(), Detail: map[string]string{"ip": ip}})
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if replaced != "" {
		if c := h.reg.get(replaced); c != nil {
			c.ws.Close()
		}
	}
	h.audit.Write(audit.Entry{Event: "agent_enrolled", Server: rec.Name, Detail: map[string]any{"id": rec.ID, "tags": rec.Tags, "ip": ip, "replaced": replaced}})
	writeJSON(w, http.StatusOK, map[string]string{"agent_id": rec.ID, "name": rec.Name})
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// handleAgentConnect authenticates an agent by Ed25519 signature and keeps
// its WebSocket open.
func (h *Hub) handleAgentConnect(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get(proto.HeaderAgentID)
	ts := r.Header.Get(proto.HeaderTimestamp)
	sig, _ := base64.StdEncoding.DecodeString(r.Header.Get(proto.HeaderSignature))
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Since(time.Unix(sec, 0)).Abs() > 2*time.Minute {
		http.Error(w, "stale or missing timestamp (check the server clock)", http.StatusUnauthorized)
		return
	}
	var rec AgentRec
	var ok bool
	h.store.View(func(d *stateData) {
		if a := d.Agents[id]; a != nil {
			rec, ok = *a, true
		}
	})
	if !ok {
		http.Error(w, "unknown agent (re-enroll with a join token)", http.StatusUnauthorized)
		return
	}
	pk, _ := base64.StdEncoding.DecodeString(rec.PublicKey)
	if len(pk) != ed25519.PublicKeySize || !ed25519.Verify(pk, proto.SigningPayload(id, ts), sig) {
		h.audit.Write(audit.Entry{Event: "agent_auth_failed", Server: rec.Name, Detail: map[string]string{"ip": clientIP(r)}})
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(16 << 20)
	c := &agentConn{id: id, ws: ws, closed: make(chan struct{})}

	h.reg.mu.Lock()
	if old := h.reg.conns[id]; old != nil {
		old.ws.Close()
	}
	h.reg.conns[id] = c
	h.reg.mu.Unlock()
	slog.Info("agent connected", "name", rec.Name, "ip", clientIP(r))
	h.audit.Write(audit.Entry{Event: "agent_connected", Server: rec.Name, Detail: map[string]string{"ip": clientIP(r)}})

	defer func() {
		h.reg.mu.Lock()
		if h.reg.conns[id] == c {
			delete(h.reg.conns, id)
		}
		h.reg.mu.Unlock()
		close(c.closed)
		ws.Close()
		h.touch(id, nil)
		slog.Info("agent disconnected", "name", rec.Name)
		h.audit.Write(audit.Entry{Event: "agent_disconnected", Server: rec.Name})
	}()

	h.pushRules(id)

	go func() {
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-c.closed:
				return
			case <-t.C:
				c.wmu.Lock()
				err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait))
				c.wmu.Unlock()
				if err != nil {
					ws.Close()
					return
				}
				h.touch(id, nil)
			}
		}
	}()

	ws.SetReadDeadline(time.Now().Add(readWait))
	ws.SetPongHandler(func(string) error { ws.SetReadDeadline(time.Now().Add(readWait)); return nil })
	for {
		var env proto.Envelope
		if err := ws.ReadJSON(&env); err != nil {
			return
		}
		ws.SetReadDeadline(time.Now().Add(readWait))
		switch env.Type {
		case proto.TypeHello:
			h.touch(id, env.Hello)
			if h.metrics != nil {
				go h.sampleOne(context.Background(), id)
			}
		case proto.TypeResult:
			h.reg.deliver(env.ID, env.Result)
		}
	}
}

func (h *Hub) touch(id string, hello *proto.Hello) {
	h.store.Update(func(d *stateData) error {
		a := d.Agents[id]
		if a == nil {
			return nil
		}
		a.LastSeen = time.Now().UTC()
		if hello != nil {
			a.Hostname, a.OS, a.Kernel, a.Arch, a.AgentVersion = oneLine(hello.Hostname), oneLine(hello.OS), oneLine(hello.Kernel), oneLine(hello.Arch), oneLine(hello.AgentVersion)
		}
		return nil
	})
}

// oneLine keeps what an agent says about itself from passing for lines of the
// hub's own in lists that Claude reads.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	return truncate(s, 200)
}

var errNameTaken = errors.New("name taken")

// errNotSent means the call never reached the agent, so it did not run.
var errNotSent = errors.New("could not send to the agent")

var errWrongKind = errors.New("not sent")

var errOffline = errors.New("server is offline (its agent is not connected to the hub)")

// callAgent sends one call and waits for the result.
func (h *Hub) callAgent(ctx context.Context, agentID string, call *proto.Call) (*proto.Result, error) {
	// The last gate, whatever led here (a tool, an approval, a page, a check):
	// a tablet never gets a server's tool, nor a server a tablet's.
	if def, ok := tools.Get(call.Tool); ok && h.store != nil {
		var wrong string
		h.store.View(func(d *stateData) {
			if a := d.Agents[agentID]; a != nil && !def.RunsOn(a.isTablet()) {
				wrong = wrongKind(a, call.Tool)
			}
		})
		if wrong != "" {
			return nil, fmt.Errorf("%w: %s", errWrongKind, wrong)
		}
	}
	c := h.reg.get(agentID)
	if c == nil {
		return nil, errOffline
	}
	id := randomID("c_")
	ch := h.reg.addPending(id)
	defer h.reg.dropPending(id)
	send := c.send
	if h.testSend != nil {
		send = func(env proto.Envelope) error { return h.testSend(c, env) }
	}
	if err := send(proto.Envelope{Type: proto.TypeCall, ID: id, Call: call}); err != nil {
		return nil, fmt.Errorf("%w: %v", errNotSent, err)
	}
	timeout := time.NewTimer(time.Duration(h.cfg.CallTimeoutSec) * time.Second)
	defer timeout.Stop()
	select {
	case res := <-ch:
		return res, nil
	case <-c.closed:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timeout.C:
		return nil, errors.New("timed out waiting for the agent")
	}
	// The connection dropped. The agent keeps running the command and re-sends
	// the result when it reconnects, so wait a while for that.
	grace := time.NewTimer(reconnectGrace)
	defer grace.Stop()
	select {
	case res := <-ch:
		return res, nil
	case <-grace.C:
		return nil, errors.New("agent disconnected while running the command and did not come back in time (it may still have run)")
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timeout.C:
		return nil, errors.New("timed out waiting for the agent")
	}
}

// reconnectGrace is how long a call waits for its agent to reconnect and
// re-send the result after the connection dropped mid-call.
var reconnectGrace = 3 * time.Minute

// rulesFor returns the hub rules that apply to an agent.
func (h *Hub) rulesFor(a *AgentRec) []policy.Rule {
	var out []policy.Rule
	h.store.View(func(d *stateData) {
		for _, r := range d.Rules {
			if !r.Disabled && r.appliesTo(a) && isTabletRule(r.Rule) == a.isTablet() {
				rule := r.Rule
				rule.ID = r.ID
				out = append(out, rule)
			}
		}
	})
	return out
}

// isTabletRule: a tablet describes its actions as "tablet <action> …", so its
// rules start with that word. They go to tablets only and all others to servers
// only, whatever scope was chosen ("all" on a tablet's approval page).
func isTabletRule(r policy.Rule) bool {
	return len(r.Argv) > 0 && r.Argv[0] == "tablet"
}

func (h *Hub) pushRules(agentID string) {
	var rec *AgentRec
	h.store.View(func(d *stateData) {
		if a := d.Agents[agentID]; a != nil {
			cp := *a
			rec = &cp
		}
	})
	c := h.reg.get(agentID)
	if rec == nil || c == nil {
		return
	}
	rules := h.rulesFor(rec)
	if rules == nil {
		rules = []policy.Rule{}
	}
	if err := c.send(proto.Envelope{Type: proto.TypeSetRules, Rules: rules}); err != nil {
		slog.Warn("pushing rules", "agent", rec.Name, "err", err)
	}
}

func (h *Hub) pushRulesAll() {
	var ids []string
	h.store.View(func(d *stateData) {
		for id := range d.Agents {
			ids = append(ids, id)
		}
	})
	for _, id := range ids {
		h.pushRules(id)
	}
}

// resolveTargets turns a server selector into agent records.
func (h *Hub) resolveTargets(sel string, allowed []string) ([]*AgentRec, error) {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return nil, errors.New(`"server" is required: a server name, "tag:<tag>" or "all" (see list_servers)`)
	}
	var out []*AgentRec
	h.store.View(func(d *stateData) {
		for _, a := range d.Agents {
			match := false
			switch {
			case sel == "all":
				match = true
			case strings.HasPrefix(sel, "tag:"):
				match = a.HasTag(sel[4:])
			default:
				match = a.Name == sel
			}
			if match && serverAllowed(a, allowed) {
				cp := *a
				out = append(out, &cp)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) == 0 {
		return nil, fmt.Errorf("no server matches %q (see list_servers)", sel)
	}
	return out, nil
}

// serverAllowed applies an API token's server restriction (names or tag:x).
func serverAllowed(a *AgentRec, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, s := range allowed {
		if s == a.Name || s == "all" || (strings.HasPrefix(s, "tag:") && a.HasTag(s[4:])) {
			return true
		}
	}
	return false
}
