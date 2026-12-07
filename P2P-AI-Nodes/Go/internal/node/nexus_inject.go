package node

// nexus_inject.go — ADR-039 M9 Nexus setup (plan docs/features/multi-upstream-dev-orchestrators-plan.md section 5b.2):
// the node's half of the mid-prompt injection relay.
//
// Flow: the gateway sends run_inference with "nexus_inject": true (gateway-set, only to nodes whose model engine is
// nexus-proxy). The node passes the flag to its local NEXUS proxy, which answers with a first NDJSON line carrying its
// own session id ("nexus_session") and the mode ("nexus_inject_mode": native | restart). The node keeps that id to
// itself (it is a capability for the local stream) and tells the gateway only the mode (event "inject_ready"). While
// the job streams, the gateway may send a signed "inject_job" command with the job id and the content; the node looks
// up the job's proxy session and calls POST /api/nexus/sessions/{id}/inject on its proxy with the proxy token.
//
// Inputs / trust boundaries: the gateway's command is signed (verified in node.go before dispatch); its content is
// still user text and is passed to the proxy as JSON text only. The proxy's first line is a local service's output,
// checked against allow-lists. Outputs: the proxy's mode answer, or a fixed error code.
// Security controls:
//   - CWE-639 / NIST AC-4: sessions are keyed by the executor key (upstream + job id), so one upstream can never inject
//     into another upstream's job; the proxy session id never leaves the node;
//   - CWE-20: the proxy id must be 32 lowercase hex characters (the proxy's own format), the mode native or restart;
//     the inject body has a closed shape: content 1..32 KiB, when now|after_answer, as user|context|tool_result,
//     extend_tokens 0..8192 (the proxy's caps);
//   - CWE-400 / CWE-770: at most maxInjectSessions entries (one per running job), removed when the job ends; the
//     proxy call has a 30 s timeout and its answer is read up to 64 KiB;
//   - CWE-918: the call goes only to the configured proxy base URL (same client and address policy as inference);
//   - CWE-532: content is never logged.
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxInjectSessions  = 1024
	maxInjectBytes     = 32 * 1024
	maxInjectExtend    = 8192
	injectCallTimeout  = 30 * time.Second
	maxInjectAnswerLen = 64 << 10
)

// proxySessionRe is the proxy's own session id format (nexus-proxy routes/inject.rs valid_id).
var proxySessionRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

type injectSession struct {
	proxyID string
	mode    string
}

// injectTable maps an executor key to its proxy session. Bounded (CWE-770).
type injectTable struct {
	mu sync.Mutex
	m  map[string]injectSession
}

var injects = &injectTable{m: map[string]injectSession{}}

func (t *injectTable) put(key string, s injectSession) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.m[key]; !ok && len(t.m) >= maxInjectSessions {
		return false
	}
	t.m[key] = s
	return true
}

func (t *injectTable) get(key string) (injectSession, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.m[key]
	return s, ok
}

func (t *injectTable) drop(key string) {
	t.mu.Lock()
	delete(t.m, key)
	t.mu.Unlock()
}

// wantsInject reports whether a run_inference body asks for the relay. Only a boolean true counts.
func wantsInject(body map[string]any) bool {
	v, _ := body["nexus_inject"].(bool)
	return v
}

// noteInjectSession reads the proxy's first line of an injectable stream. It returns the mode when the line opened a
// session (and records it for key), "" otherwise.
func noteInjectSession(key string, ch map[string]any) string {
	id, _ := ch["nexus_session"].(string)
	mode, _ := ch["nexus_inject_mode"].(string)
	if !proxySessionRe.MatchString(id) || (mode != "native" && mode != "restart") {
		return ""
	}
	if !injects.put(key, injectSession{proxyID: id, mode: mode}) {
		return ""
	}
	return mode
}

// injectRequest is the closed shape of an inject_job command body.
type injectRequest struct {
	JobID        string `json:"job_id"`
	Content      string `json:"content"`
	When         string `json:"when,omitempty"`
	As           string `json:"as,omitempty"`
	ExtendTokens int    `json:"extend_tokens,omitempty"`
}

// parseInjectRequest validates an inject_job body (CWE-20).
func parseInjectRequest(body map[string]any) (injectRequest, error) {
	raw, _ := json.Marshal(body)
	var r injectRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, errors.New("bad inject")
	}
	if r.Content == "" || len(r.Content) > maxInjectBytes || !utf8.ValidString(r.Content) {
		return r, errors.New("bad content")
	}
	switch r.When {
	case "", "now", "after_answer":
	default:
		return r, errors.New("bad when")
	}
	switch r.As {
	case "", "user", "context", "tool_result":
	default:
		return r, errors.New("bad as")
	}
	if r.ExtendTokens < 0 || r.ExtendTokens > maxInjectExtend {
		return r, errors.New("bad extend_tokens")
	}
	return r, nil
}

// handleInjectJob runs an inject_job command (called from node.go's command switch, in its own goroutine).
func (n *Node) handleInjectJob(cid string, body map[string]any) {
	req, err := parseInjectRequest(body)
	if err != nil {
		n.result(cid, false, "invalid_argument", "bad inject", nil)
		return
	}
	// SECURITY: the key carries this session's upstream, so one upstream can never inject into another's job (AC-4).
	key, ok := execKey(n.Upstream(), req.JobID)
	if !ok {
		n.result(cid, false, "invalid_argument", "bad job", nil)
		return
	}
	s, ok := injects.get(key)
	if !ok {
		n.result(cid, false, "not_found", "no injectable stream for this job", nil)
		return
	}
	x := n.Ol.nx
	if x == nil {
		n.result(cid, false, "unavailable", "no nexus proxy", nil)
		return
	}
	out := map[string]any{"content": req.Content}
	if req.When != "" {
		out["when"] = req.When
	}
	if req.As != "" && req.As != "user" {
		out["as"] = req.As
	}
	if req.ExtendTokens > 0 {
		out["extend_tokens"] = req.ExtendTokens
	}
	ctx, cancel := context.WithTimeout(context.Background(), injectCallTimeout)
	defer cancel()
	res, err := x.c.doCtx(ctx, "POST", "/api/nexus/sessions/"+s.proxyID+"/inject", out, x.auth)
	if err != nil {
		n.result(cid, false, "unavailable", "nexus proxy unreachable", nil)
		return
	}
	defer res.Body.Close()
	var ans map[string]any
	_ = json.NewDecoder(io.LimitReader(res.Body, maxInjectAnswerLen)).Decode(&ans)
	switch {
	case res.StatusCode == 404:
		injects.drop(key)
		n.result(cid, false, "not_found", "the stream has ended", nil)
		return
	case res.StatusCode >= 300:
		n.result(cid, false, "invalid_argument", "nexus proxy refused the injection", nil)
		return
	}
	// SECURITY: only allow-listed words of the proxy's answer go back (CWE-20, CWE-117).
	extra := map[string]any{"mode": s.mode}
	if q, ok := ans["queued"].(bool); ok {
		extra["queued"] = q
	}
	if w, _ := ans["when"].(string); w == "now" || w == "after_answer" {
		extra["when"] = w
	}
	n.result(cid, true, "", "", extra)
}
