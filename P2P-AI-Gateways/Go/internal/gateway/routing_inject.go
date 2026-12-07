package gateway

// routing_inject.go — ADR-039 M9 Nexus setup (plan section 5b.2): the gateway's half of the mid-prompt injection relay.
//
// When the owner's routing setup has nexus.inject_relay on (routing_setup.go) and a streamed request to a combo of the
// nexus setup carries "nexus_inject": true, the gateway:
//  1. opens a relay session: a 128-bit id from the OS CSPRNG, bound to the requesting key, and sends it to the client
//     in the X-P2P-Nexus-Session header (with X-P2P-Nexus-Inject-Url) before the first byte of the answer;
//  2. routes the try only to attached nodes whose model engine is nexus-proxy and that report inject_relay_v1, and
//     binds the session to the node and job that got it (node_attach.go dispatchOrigin);
//  3. learns the stream's mode (native or restart) from the node's inject_ready event;
//  4. on POST /v1/nexus/sessions/{id}/inject from the SAME key, sends a signed inject_job command to that node, which
//     passes the content to its local NEXUS proxy (P2P-AI-Nodes/Go/internal/node/nexus_inject.go).
//
// A restart-mode stream (an Ollama model behind the proxy: cancel and re-prompt, labelled) takes injections only when
// the owner set nexus.allow_restart; otherwise the relay answers 409. The session ends with the answer.
//
// Inputs / trust boundaries: the client's inject request (untrusted), the node's inject_ready event and command result
// (untrusted contributor data). Outputs: 202 with the mode, or a fixed error.
// Security controls:
//   - CWE-330 / CWE-639: session ids are 128-bit CSPRNG values; a session answers only the key that opened it, and
//     unknown, malformed, ended and other keys' ids all get the same 404 (CWE-204);
//   - NIST AC-4: the inject goes only to the node and job the session is bound to, by a signed command (the node
//     checks the gateway's signature and keys the job by its upstream, so one upstream cannot reach another's job);
//   - CWE-20 / CWE-400: closed inject body (content 1..32 KiB UTF-8, when now|after_answer, as user|context|
//     tool_result, extend_tokens 0..8192, the proxy's own caps); at most injectMaxSessions open sessions, each
//     ending with its answer or after injectSessionTTL; injects per session capped at injectMaxPerSession;
//   - CWE-532: content is never logged.
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	injectMaxSessions   = 1024
	injectSessionTTL    = 4 * time.Hour
	injectMaxBytes      = 32 * 1024
	injectMaxExtend     = 8192
	injectMaxPerSession = 64
	injectCmdTimeout    = 35 * time.Second
	injectRoutePrefix   = "/v1/nexus/sessions/"
)

// injectSIDRe is the relay session id format: 32 lowercase hex characters.
var injectSIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

type injectEntry struct {
	owner   string // the key id that opened it
	peer    string // attached node peer id ("" until dispatched)
	job     string // the node's job id
	mode    string // native | restart ("" until the node said)
	restart bool   // the owner allows restart-mode injections
	count   int
	expires time.Time
}

type injectRelay struct {
	mu sync.Mutex
	m  map[string]*injectEntry
}

// injects returns the gateway's injection relay table, created on first use.
func (g *Gateway) injects() *injectRelay {
	g.relayOnce.Do(func() { g.relayTab = &injectRelay{m: map[string]*injectEntry{}} })
	return g.relayTab
}

// open starts a session for owner. ok is false when the table is full (after dropping expired entries).
func (r *injectRelay) open(owner string, allowRestart bool) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if len(r.m) >= injectMaxSessions {
		for k, e := range r.m {
			if now.After(e.expires) {
				delete(r.m, k)
			}
		}
		if len(r.m) >= injectMaxSessions {
			return "", false // SECURITY: bounded (CWE-770)
		}
	}
	sid := randHex(16) // SECURITY: 128 bits from crypto/rand (CWE-330)
	r.m[sid] = &injectEntry{owner: owner, restart: allowRestart, expires: now.Add(injectSessionTTL)}
	return sid, true
}

func (r *injectRelay) bind(sid, peer, job string) {
	r.mu.Lock()
	if e := r.m[sid]; e != nil {
		e.peer, e.job, e.mode = peer, job, ""
	}
	r.mu.Unlock()
}

func (r *injectRelay) ready(sid, mode string) {
	if mode != "native" && mode != "restart" {
		return // SECURITY: allow-listed node claim (CWE-20)
	}
	r.mu.Lock()
	if e := r.m[sid]; e != nil {
		e.mode = mode
	}
	r.mu.Unlock()
}

func (r *injectRelay) close(sid string) {
	r.mu.Lock()
	delete(r.m, sid)
	r.mu.Unlock()
}

// lookup returns a copy of the session if key owns it and it has not expired; it also counts one inject.
func (r *injectRelay) take(sid, owner string) (injectEntry, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.m[sid]
	if e == nil || e.owner != owner || time.Now().After(e.expires) {
		return injectEntry{}, "missing"
	}
	if e.peer == "" || e.mode == "" {
		return *e, "not_ready"
	}
	if e.count >= injectMaxPerSession {
		return *e, "too_many"
	}
	e.count++
	return *e, ""
}

// injectBody is the closed shape of a client's inject request.
type injectBody struct {
	Content      string `json:"content"`
	When         string `json:"when,omitempty"`
	As           string `json:"as,omitempty"`
	ExtendTokens int    `json:"extend_tokens,omitempty"`
}

func parseInjectBody(b []byte) (injectBody, error) {
	var x injectBody
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // SECURITY: closed shape (CWE-20)
	if err := dec.Decode(&x); err != nil {
		return x, errors.New("body must be {content, when?, as?, extend_tokens?}")
	}
	if x.Content == "" || len(x.Content) > injectMaxBytes || !utf8.ValidString(x.Content) {
		return x, errors.New("content must be 1 to 32768 bytes of text")
	}
	switch x.When {
	case "", "now", "after_answer":
	default:
		return x, errors.New("when must be now or after_answer")
	}
	switch x.As {
	case "", "user", "context", "tool_result":
	default:
		return x, errors.New("as must be user, context or tool_result")
	}
	if x.ExtendTokens < 0 || x.ExtendTokens > injectMaxExtend {
		return x, errors.New("extend_tokens must be 0 to 8192")
	}
	return x, nil
}

// handleInject answers POST /v1/nexus/sessions/{id}/inject.
func (g *Gateway) handleInject(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	notFound := newErr(404, "no such injectable stream", "not_found") // SECURITY: one answer for every miss (CWE-204)
	rest := strings.TrimPrefix(r.URL.Path, injectRoutePrefix)
	sid, ok := strings.CutSuffix(rest, "/inject")
	if !ok || !injectSIDRe.MatchString(sid) {
		return notFound
	}
	if r.Method != http.MethodPost {
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	r.Body = http.MaxBytesReader(w, r.Body, injectMaxBytes*2)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return newErr(413, "request too large", "too_large")
	}
	body, perr := parseInjectBody(raw)
	if perr != nil {
		return newErr(400, perr.Error(), "invalid_request")
	}
	ent, why := g.injects().take(sid, k.ID)
	switch why {
	case "missing":
		return notFound
	case "not_ready":
		e := newErr(409, "the stream is not ready for injections yet", "not_ready")
		e.retry = 1
		return e
	case "too_many":
		return newErr(429, "this stream took the most injections it may", "inject_limit")
	}
	if ent.mode == "restart" && !ent.restart {
		return newErr(409, "this stream's model can only be re-prompted (restart mode), and the owner did not allow that", "restart_not_allowed")
	}
	if g.attach == nil {
		return notFound
	}
	cmd := Map{"job_id": ent.job, "content": body.Content}
	if body.When != "" {
		cmd["when"] = body.When
	}
	if body.As != "" {
		cmd["as"] = body.As
	}
	if body.ExtendTokens > 0 {
		cmd["extend_tokens"] = body.ExtendTokens
	}
	res, code := g.attach.injectJob(r.Context(), ent.peer, cmd)
	switch code {
	case "":
	case "not_found":
		g.injects().close(sid)
		return notFound
	case "busy":
		e := newErr(503, "the node's command queue is full", "busy")
		e.retry = 1
		return e
	case "timeout":
		return newErr(504, "the node did not answer the injection in time", "timeout")
	default:
		return newErr(502, "the node refused the injection", "node_refused")
	}
	out := Map{"mode": ent.mode, "queued": true}
	if q, ok := res["queued"].(bool); ok {
		out["queued"] = q
	}
	if wv, _ := res["when"].(string); wv == "now" || wv == "after_answer" {
		out["when"] = wv
	}
	send(w, 202, out, nil)
	return nil
}

// injectJob sends a signed inject_job command to peer and waits for its result. code is "" on success, else
// not_found, busy, timeout or refused.
func (a *nodeAttach) injectJob(ctx context.Context, peerID string, body Map) (Map, string) {
	a.mu.Lock()
	p := a.peers[peerID]
	if p == nil || p.departed {
		a.mu.Unlock()
		return nil, "not_found"
	}
	cid, ch, ok := a.enqueueLocked(p, "inject_job", body, true)
	a.mu.Unlock()
	if !ok {
		return nil, "busy"
	}
	t := time.NewTimer(injectCmdTimeout)
	defer t.Stop()
	select {
	case res := <-ch:
		if ok, _ := res["ok"].(bool); ok {
			return res, ""
		}
		if e, _ := res["error"].(Map); e != nil {
			if c, _ := e["code"].(string); c == "not_found" {
				return nil, "not_found"
			}
		}
		return nil, "refused"
	case <-ctx.Done():
	case <-t.C:
	}
	a.mu.Lock()
	delete(p.results, cid) // bounded: the result slot is dropped when nobody waits for it (CWE-770)
	a.mu.Unlock()
	return nil, "timeout"
}

// injectCapable reports whether n can take a relayed injectable stream: attached, nexus-proxy engine, and it said
// inject_relay_v1.
func injectCapable(n *Node) bool {
	return n.Attached && n.ModelEngine == "nexus-proxy" && n.InjectRelay
}
