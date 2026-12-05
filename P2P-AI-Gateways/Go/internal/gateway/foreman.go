package gateway

// foreman.go — NR-10 part 1 (brainstorm/07 TN-1): a tools node may run an agent loop itself ("foreman") and make
// its model calls THROUGH the gateway under a scoped run grant. Opt-in: GATEWAY_FOREMAN=on (default off).
// Plan: docs/restructure/NEXUS-NODES-RESTRUCTURE.md (NR-10). The node-side loop is part 2.
//
// Flow:
//
//	user --POST /v1/foreman/grants {model, max_calls, max_tokens, width, ttl_s}--> gateway
//	gateway: picks an approved, online tools-role node at the user's trust level, keeps the grant, and queues a
//	         signed "run_grant" command for it (the node verifies it like every command)
//	tools node --POST /v1/node/model_call {grant_id, messages, tools?, options?} (its own node session)--> gateway
//	gateway: checks the grant, then routes the call like an agent step (scheduler, trust, licence, quotas, NR-5/6
//	         run routes keyed by the grant id) and answers {message, usage, job_id}
//	user --GET / DELETE /v1/foreman/grants/{id}--> usage, or revoke at once
//
// The gateway stays the only router (TN-1): the tools node never learns model nodes' addresses, and model nodes
// keep their one signed link to the gateway (ADR-001).
//
// Trust boundaries and controls:
//   - The tools node is untrusted for everything it sends: the grant id must match a grant issued to THIS node's
//     session peer (CWE-639, NIST AC-3); the model is fixed by the grant, not by the node (CWE-639); messages, tools
//     and options go through the same validators as /api/chat (parseOllama: CWE-20); file ids, workspace and session
//     ids are refused, so a grant cannot read the owner's uploads (CWE-200, CWE-862).
//   - Scope and budgets (NIST AC-6, CWE-770): calls, tokens, concurrent calls (width) and expiry are enforced on
//     every call; the grant's trust floor is never below the owner key's level (NIST AC-4); the owner's own rate
//     limit and monthly quota apply (enforce); a deleted owner key ends the grant (fail closed, CWE-636).
//   - Bounded state: at most foremanMaxGrants live grants, at most foremanMaxPerKey per owner, pruned at expiry.
//   - Logs carry grant ids and counts only, never prompts or answers (CWE-532).
// Dependencies: standard library only.

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

const (
	foremanMaxGrants  = 256
	foremanMaxPerKey  = 8
	foremanMaxCalls   = 2000
	foremanMaxTokens  = 20_000_000
	foremanMaxWidth   = 8
	foremanMinTTL     = 60 * time.Second
	foremanMaxTTL     = 6 * time.Hour
	foremanGrantField = "run_grant"
)

var foremanGrantRe = regexp.MustCompile(`^fg_[0-9a-f]{24}$`)

// foremanGrant is one scoped run grant.
type foremanGrant struct {
	ID, OwnerKey, PeerID, NodeName, Model string
	Need                                  Trust
	MaxCalls, MaxTokens, Width            int
	Created, Expires                      time.Time
	Calls, Tokens, InFlight               int
	Revoked                               bool
}

func (fg *foremanGrant) view(now time.Time) Map {
	state := "active"
	switch {
	case fg.Revoked:
		state = "revoked"
	case !now.Before(fg.Expires):
		state = "expired"
	}
	return Map{"object": "foreman.grant", "id": fg.ID, "model": fg.Model, "node": fg.NodeName, "trust": fg.Need.String(),
		"max_calls": fg.MaxCalls, "max_tokens": fg.MaxTokens, "width": fg.Width, "calls": fg.Calls, "tokens": fg.Tokens,
		"in_flight": fg.InFlight, "created_at": fg.Created.Unix(), "expires_at": fg.Expires.Unix(), "state": state}
}

// foremanBook holds the live grants.
type foremanBook struct {
	mu     sync.Mutex
	grants map[string]*foremanGrant
}

var foremen = &foremanBook{grants: map[string]*foremanGrant{}}

func (b *foremanBook) pruneLocked(now time.Time) {
	for id, fg := range b.grants {
		if (fg.Revoked || !now.Before(fg.Expires)) && fg.InFlight == 0 && now.Sub(fg.Expires) > time.Hour {
			delete(b.grants, id)
		}
	}
}

// foremanOn reports whether GATEWAY_FOREMAN=on and nodes can attach.
func (g *Gateway) foremanOn() bool { return g.Cfg.Fabric.Foreman == "on" && g.attach != nil }

// handleForeman serves /v1/foreman/grants[/{id}] for user and admin keys.
func (g *Gateway) handleForeman(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if !g.foremanOn() {
		return newErr(404, "foreman grants are off on this gateway", "not_found")
	}
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	if k.Role != "user" && k.Role != "admin" {
		return newErr(403, "a user key is required", "forbidden")
	}
	p := r.URL.Path
	if p == "/v1/foreman/grants" {
		if r.Method != http.MethodPost {
			return newErr(405, "method not allowed", "method_not_allowed")
		}
		if e := g.enforce(k); e != nil {
			return e
		}
		return g.createForemanGrant(w, r, k)
	}
	id := strings.TrimPrefix(p, "/v1/foreman/grants/")
	if !foremanGrantRe.MatchString(id) {
		return newErr(404, "not found", "not_found")
	}
	now := time.Now()
	foremen.mu.Lock()
	fg := foremen.grants[id]
	// SECURITY: owner-only (admins see all); someone else's grant id looks like a missing one (CWE-639).
	if fg == nil || (fg.OwnerKey != k.ID && k.Role != "admin") {
		foremen.mu.Unlock()
		return newErr(404, "not found", "not_found")
	}
	switch r.Method {
	case http.MethodGet:
		v := fg.view(now)
		foremen.mu.Unlock()
		return ok(w, v)
	case http.MethodDelete:
		fg.Revoked = true
		v := fg.view(now)
		peer := fg.PeerID
		foremen.mu.Unlock()
		g.attach.mu.Lock()
		if pp := g.attach.peers[peer]; pp != nil {
			// Best effort: the node stops its loop; the gateway refuses the grant's calls either way.
			_, _, _ = g.attach.enqueueLocked(pp, "run_grant_revoke", Map{"grant_id": id}, false)
		}
		g.attach.mu.Unlock()
		return ok(w, v)
	}
	foremen.mu.Unlock()
	return newErr(405, "method not allowed", "method_not_allowed")
}

// createForemanGrant validates the request, picks a tools node and issues the grant.
func (g *Gateway) createForemanGrant(w http.ResponseWriter, r *http.Request, k *APIKey) *apiErr {
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	for key := range b {
		switch key {
		case "model", "max_calls", "max_tokens", "width", "ttl_s", "trust":
		default:
			return newErr(400, "unknown field", "invalid_request") // SECURITY: strict allow-list (CWE-20)
		}
	}
	model, _ := b["model"].(string)
	if model == "" || len(model) > 200 || !k.MayUse(model) {
		return errModelNotFound()
	}
	whole := func(name string, def, lo, hi int) (int, bool) {
		v, has := b[name]
		if !has {
			return def, true
		}
		f, okF := v.(float64)
		return int(f), okF && f == float64(int(f)) && int(f) >= lo && int(f) <= hi
	}
	calls, ok1 := whole("max_calls", 100, 1, foremanMaxCalls)
	tokens, ok2 := whole("max_tokens", 1_000_000, 1000, foremanMaxTokens)
	width, ok3 := whole("width", 1, 1, foremanMaxWidth)
	ttl, ok4 := whole("ttl_s", 1800, int(foremanMinTTL/time.Second), int(foremanMaxTTL/time.Second))
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return newErr(400, "max_calls 1..2000, max_tokens 1000..20000000, width 1..8 and ttl_s 60..21600 must be whole numbers", "invalid_request")
	}
	// SECURITY: the grant's floor is the stricter of the request and the key's own level, never lower (NIST AC-4).
	need := g.Keys.TrustOf(k)
	if t, has := b["trust"]; has {
		ts, _ := t.(string)
		lvl, known := ParseTrust(ts)
		if !known {
			return newErr(400, "trust must be private, trusted or public", "invalid_request")
		}
		need = stricterTrust(lvl, need)
	}
	now := time.Now()
	foremen.mu.Lock()
	foremen.pruneLocked(now)
	mine := 0
	for _, fg := range foremen.grants {
		if fg.OwnerKey == k.ID && !fg.Revoked && now.Before(fg.Expires) {
			mine++
		}
	}
	if len(foremen.grants) >= foremanMaxGrants || mine >= foremanMaxPerKey {
		foremen.mu.Unlock()
		e := newErr(429, "too many foreman grants; revoke one or wait for one to expire", "rate_limit_exceeded")
		e.retry = 60
		return e
	}
	foremen.mu.Unlock()
	a := g.attach
	a.mu.Lock()
	var best *attachedPeer
	offline := a.offlineAfter()
	for _, p := range a.peers {
		// SECURITY: an approved, online tools-role node at or above the grant's level only (NIST AC-3, AC-4).
		if p.role != roleTools || p.node == nil || !a.approved(p.peerID) || a.now().Sub(p.lastSeen) > offline ||
			!p.node.Trust().Meets(need) {
			continue
		}
		if best == nil || p.active < best.active || (p.active == best.active && p.peerID < best.peerID) {
			best = p
		}
	}
	if best == nil {
		a.mu.Unlock()
		return newErr(503, "no approved tools node at the required trust level is online", "no_capacity")
	}
	fg := &foremanGrant{ID: "fg_" + randHex(12), OwnerKey: k.ID, PeerID: best.peerID, NodeName: best.node.Name, Model: model,
		Need: need, MaxCalls: calls, MaxTokens: tokens, Width: width, Created: now, Expires: now.Add(time.Duration(ttl) * time.Second)}
	body := Map{"grant_id": fg.ID, "model": model, "max_calls": calls, "max_tokens": tokens, "width": width,
		"expires_at": fg.Expires.Unix()}
	_, _, queued := a.enqueueLocked(best, foremanGrantField, body, false)
	a.mu.Unlock()
	if !queued {
		e := newErr(503, "the tools node's command queue is full; retry shortly", "busy")
		e.retry = 5
		return e
	}
	foremen.mu.Lock()
	foremen.grants[fg.ID] = fg
	v := fg.view(now)
	foremen.mu.Unlock()
	send(w, http.StatusCreated, v, nil)
	return nil
}

// nodeModelCall is POST /v1/node/model_call on the node listener: a tools node's model call under its grant.
func (a *nodeAttach) nodeModelCall(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	p, e := a.session(r, ip)
	if e != nil {
		return e
	}
	g := a.g
	if !g.foremanOn() {
		return newErr(404, "not found", "not_found")
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	gid, _ := b["grant_id"].(string)
	delete(b, "grant_id")
	for key := range b {
		switch key {
		case "messages", "tools", "options":
		default:
			return newErr(400, "unknown field", "invalid_request") // SECURITY: strict allow-list (CWE-20)
		}
	}
	now := time.Now()
	foremen.mu.Lock()
	fg := foremen.grants[gid]
	if !foremanGrantRe.MatchString(gid) || fg == nil || fg.PeerID != p.peerID {
		// SECURITY: a grant is usable only by the node it was issued to (CWE-639); others look missing.
		foremen.mu.Unlock()
		return newErr(404, "grant not found", "not_found")
	}
	model := fg.Model
	foremen.mu.Unlock()
	// Validate before anything is counted, so a malformed body never spends the budget.
	// SECURITY: the model is the grant's, never the node's choice; the validators are the chat API's (CWE-20).
	b["model"] = model
	c, e := parseOllama(b, false)
	if e != nil {
		return e
	}
	if len(c.Attachments) > 0 || c.WorkspaceID != "" || c.SessionID != "" {
		// SECURITY: a grant cannot read the owner's files, workspaces or sessions (CWE-200, CWE-862).
		return newErr(400, "file ids, workspace_id and session_id are not allowed in foreman calls", "invalid_request")
	}
	foremen.mu.Lock()
	switch {
	case fg.Revoked || !now.Before(fg.Expires):
		foremen.mu.Unlock()
		return newErr(410, "the grant has ended", "grant_ended")
	case fg.Calls >= fg.MaxCalls || fg.Tokens >= fg.MaxTokens:
		foremen.mu.Unlock()
		return newErr(429, "the grant's budget is spent", "budget_exhausted")
	case fg.InFlight >= fg.Width:
		foremen.mu.Unlock()
		e := newErr(429, "the grant's width is in use; retry when a call ends", "concurrency_limit")
		e.retry = 2
		return e
	}
	fg.Calls++
	fg.InFlight++
	owner, need, id := fg.OwnerKey, fg.Need, fg.ID
	foremen.mu.Unlock()
	// release ends the call; a call that never reached a node (refund true) gives its call back.
	release := func(tokens int, refund bool) {
		foremen.mu.Lock()
		fg.InFlight--
		fg.Tokens += tokens
		if refund {
			fg.Calls--
		}
		foremen.mu.Unlock()
	}
	key := g.Keys.lookup(owner)
	if key == nil {
		release(0, true)
		return newErr(410, "the grant's owner key no longer exists", "grant_ended") // fail closed (CWE-636)
	}
	if e := g.enforce(key); e != nil {
		release(0, true)
		return e
	}
	ctx, cancel := context.WithDeadline(r.Context(), now.Add(foremanMaxTTL))
	defer cancel()
	res, jobID, _, pt, ct, e := g.completeOnceEngine(withRunID(ctx, id), key, stricterTrust(need, g.Keys.TrustOf(key)), model, "",
		c.Messages, c.Tools, c.Options, nil, true, nil, licence.Accepted{})
	release(pt+ct, e != nil && jobID == "")
	if e != nil {
		return e
	}
	return ok(w, Map{"object": "foreman.model_call", "grant_id": id, "job_id": jobID, "message": res["message"],
		"done_reason": res["done_reason"], "usage": Map{"prompt_tokens": pt, "completion_tokens": ct}})
}
