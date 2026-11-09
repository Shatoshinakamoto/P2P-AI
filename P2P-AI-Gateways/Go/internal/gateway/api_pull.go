package gateway

// api_pull.go -- POST /api/pull: an admin asks nodes to download (pull) and load a model.
//
// Purpose: an operator can provision a model on chosen nodes through the gateway, instead of
// logging in to every machine. This is a node operation, never a gateway file operation: the
// gateway stores nothing.
//
// How it works:
//   - Attached NODE-SPEC nodes ("peer_ids"): the gateway sends each one the signed
//     load_model{model:{name,digest}} command it already uses (NODE-SPEC section 3.2) and waits
//     for the node's command_result. The node decides: it pulls only when its own operator
//     enabled allow_pull and allows the model (allowed_models or the built-in catalog), and it
//     refuses the result unless the pulled content has exactly the signed digest (ADR-005).
//   - The gateway's own local Ollama ("local": true, GATEWAY_OLLAMA_URL): Ollama /api/pull,
//     then, when a digest was given, the digest is checked in /api/tags and a mismatching
//     model is deleted again.
//
// Request: {"model": "llama3.2:1b", "digest": "sha256:<64 hex>"?, "peer_ids": ["<40 hex>"]?,
// "local": true?}. "name" is accepted for "model" (older Ollama clients). At least one target.
// Without "digest", the catalog's pinned digest is used, or, without a catalog, the digest an
// attached node already reports for that model. A digest that differs from the pin is refused.
// While a peer loads the model it shows as "provisioning" in the scheduler.
// Response: {"status": "success"|"partial"|"failed", "model", "digest", "results": [{"target",
// "ok", "error"?}]}; 200 when at least one target succeeded, otherwise 502.
//
// Inputs / trust boundaries: the admin request (authenticated, still validated); node results
// (untrusted: only a bounded error code is kept); the local Ollama (operator trusted, bounded).
//
// Security controls:
//   - NIST AC-6 / OWASP API5: admin keys only; user keys get 403.
//   - CWE-494 / ADR-005: nodes verify the signed digest after downloading; the gateway checks
//     the local Ollama's digest the same way, keeps a mismatching model out of routing
//     (rejectedLocal) and deletes it. When the delete fails the result says so
//     ("digest_mismatch_not_removed") and the model stays out of routing.
//   - CWE-494 / CWE-829: under GATEWAY_MODEL_CATALOG_FILE only allow-listed models can be pulled,
//     always with the catalog's pinned digest (models_catalog.go).
//   - CWE-345: commands are Ed25519-signed envelopes (node_attach.go sign).
//   - CWE-20: model name, digest and peer ids are validated against strict patterns.
//   - CWE-770 / NIST SC-5: one pull at a time per gateway (409 otherwise), at most 64 targets,
//     each bounded by pullTimeout.
//   - NIST AU-2 / AU-3: every request and every target's outcome is logged with the admin key
//     id (never the key), the validated model name and the target.
//
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// maxPullTargets caps the nodes one request may address (CWE-770).
const maxPullTargets = 64

// pullTimeout bounds one target's download and load; large models take minutes. A variable
// only so tests can shorten it.
var pullTimeout = 30 * time.Minute

// digestRe is a sha256 content digest, with or without the "sha256:" prefix Ollama shows.
var digestRe = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)

// loadModel sends a signed load_model command to an attached peer and waits for its result
// until wait passes or ctx ends. It reports whether the node succeeded and, if not, a short
// error code (the node's NODE-SPEC error code, or a gateway one).
//
// Preconditions: the caller is authorised (admin) and name/digest are validated.
// Security: only approved peers get commands (CWE-284); the node's error message is dropped
// and the code is length-limited (CWE-209, CWE-117).
func (a *nodeAttach) loadModel(ctx context.Context, peerID, name, digest string, wait time.Duration) (bool, string) {
	if !a.approved(peerID) {
		return false, "not_approved"
	}
	a.mu.Lock()
	p := a.peers[peerID]
	if p == nil {
		a.mu.Unlock()
		return false, "not_attached"
	}
	cid, ch, queued := a.enqueueLocked(p, "load_model", Map{"model": Map{"name": name, "digest": digest}}, true)
	a.mu.Unlock()
	if !queued {
		return false, "node_busy"
	}
	drop := func() {
		a.mu.Lock()
		if q := a.peers[peerID]; q != nil {
			delete(q.results, cid)
		}
		a.mu.Unlock()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case res := <-ch:
		if okRes, _ := res["ok"].(bool); okRes {
			return true, ""
		}
		code := "error"
		if e, _ := res["error"].(Map); e != nil {
			if c, _ := e["code"].(string); c != "" && len(c) <= 64 && modelNameRe.MatchString(c) {
				code = c
			}
		}
		return false, code
	case <-ctx.Done():
		drop()
		return false, "cancelled"
	case <-timer.C:
		drop()
		return false, "timeout"
	}
}

// pullResult is one target's outcome.
type pullResult struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// pull serves POST /api/pull (admin only).
func (g *Gateway) pull(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, true)
	if e != nil {
		return e
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	model, _ := b["model"].(string)
	if model == "" {
		model, _ = b["name"].(string)
	}
	if !modelNameRe.MatchString(model) {
		return bad("model is required")
	}
	digest, _ := b["digest"].(string)
	if digest != "" && !digestRe.MatchString(digest) {
		return bad("digest must be sha256 hex")
	}
	digest = strings.TrimPrefix(digest, "sha256:")
	var peers []string
	if v, has := b["peer_ids"]; has && v != nil {
		l, okList := strList(v, maxPullTargets)
		if !okList {
			return bad("invalid peer_ids")
		}
		for _, id := range dedupStrings(l) {
			if !peerIDRe.MatchString(id) {
				return bad("invalid peer_ids")
			}
			peers = append(peers, id)
		}
	}
	local, _ := b["local"].(bool)
	if len(peers) == 0 && !local {
		return bad("no target: give peer_ids and/or local=true")
	}
	if len(peers) > 0 && g.attach == nil {
		return newErr(404, "node attachment is off", "not_found")
	}
	// SECURITY: under the operator catalog (GATEWAY_MODEL_CATALOG_FILE) only allow-listed models
	// can be pulled, and only with the pinned digest (CWE-494, CWE-345): the pin is the model's
	// identity and is used instead of a digest that nodes report (untrusted). A listed name
	// also has an allow-listed registry host (CWE-829), checked when the catalog was loaded.
	if pin, listed := g.Reg.catalog.PinnedDigest(model); !listed {
		return newErr(404, "model is not in the gateway catalog", "model_not_found")
	} else if pin != "" {
		if digest != "" && digest != pin {
			return bad("digest differs from the gateway catalog")
		}
		digest = pin
	}
	if len(peers) > 0 && digest == "" {
		digest = g.knownDigest(model)
		if digest == "" {
			return bad("digest required: no attached node reports this model")
		}
	}
	// SECURITY: one pull at a time (CWE-770): downloads are large and slow.
	if !g.pulling.CompareAndSwap(false, true) {
		e := newErr(409, "a pull is already running", "conflict")
		e.retry = 30
		return e
	}
	defer g.pulling.Store(false)
	log.Printf("pull: admin key %s requested model %s on %d node(s), local=%t", k.ID, model, len(peers), local)

	results := make([]pullResult, len(peers))
	var wg sync.WaitGroup
	for i, id := range peers {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			// The node shows as "provisioning" while it downloads (GET /v1/status, explain), and
			// automatic provisioning does not pick it for another load meanwhile.
			n := g.Reg.attachedNode(id)
			if n != nil {
				g.Reg.SetProvisioning(n, 1)
			}
			okRes, code := g.attach.loadModel(r.Context(), id, model, digest, pullTimeout)
			if n != nil {
				g.Reg.SetProvisioning(n, -1)
			}
			g.provisioner.noteAdminLoad(id, model, digest, okRes, g.settleWindow())
			results[i] = pullResult{Target: "peer:" + id, OK: okRes, Error: code}
		}(i, id)
	}
	if local {
		// SECURITY: not cancelled when the admin disconnects, so the digest check always runs once Ollama has the
		// model (CWE-494); pullTimeout still bounds it.
		okRes, code := g.pullLocal(context.WithoutCancel(r.Context()), model, digest)
		results = append(results, pullResult{Target: "local", OK: okRes, Error: code})
	}
	wg.Wait()
	good := 0
	for _, res := range results {
		log.Printf("pull: model %s on %s ok=%t error=%s", model, res.Target, res.OK, res.Error)
		if res.OK {
			good++
		}
	}
	status, code := "success", 200
	switch {
	case good == 0:
		status, code = "failed", 502
	case good < len(results):
		status = "partial"
	}
	out := Map{"status": status, "model": model, "digest": digest, "results": results}
	if digest == "" {
		out["digest"] = nil
	}
	send(w, code, out, nil)
	return nil
}

// knownDigest is the digest an attached node reports for model ("" when none does).
func (g *Gateway) knownDigest(model string) string {
	if g.attach == nil {
		return ""
	}
	for _, loaded := range g.attach.loadedDigests() {
		for _, name := range []string{model, model + ":latest", strings.TrimSuffix(model, ":latest")} {
			if d := loaded[name]; digestRe.MatchString(d) {
				return strings.TrimPrefix(d, "sha256:")
			}
		}
	}
	return ""
}

// pullLocal pulls model into the gateway's own Ollama (the static node) and, when digest is
// set, checks the result and deletes a mismatching model (CWE-494).
func (g *Gateway) pullLocal(ctx context.Context, model, digest string) (bool, string) {
	ep := ""
	g.Reg.mu.Lock()
	for _, n := range g.Reg.Nodes {
		if n.IsStatic {
			ep = n.Endpoint
		}
	}
	g.Reg.mu.Unlock()
	if ep == "" {
		return false, "no_local_ollama"
	}
	// A separate client: the shared one stops waiting for headers after GATEWAY_NODE_TIMEOUT_SEC,
	// and a non-streamed pull only answers when the download is done. Redirects are not
	// followed, as for every node call (CWE-601, SSRF defence).
	client := &http.Client{Timeout: pullTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	call := func(method, path string, body Map) (*http.Response, error) {
		raw, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, method, ep+path, bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return client.Do(req)
	}
	resp, err := call("POST", "/api/pull", Map{"model": model, "stream": false})
	if err != nil {
		return false, "unreachable"
	}
	var st struct{ Status string }
	derr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st)
	resp.Body.Close()
	if resp.StatusCode != 200 || derr != nil || st.Status != "success" {
		return false, "pull_failed"
	}
	if digest != "" {
		// The local Ollama's tags; unreadable when the call fails or the answer is an error, oversized or malformed.
		var tags struct {
			Models []struct{ Name, Digest string }
		}
		readable := false
		if resp, err := call("GET", "/api/tags", nil); err == nil {
			derr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&tags)
			resp.Body.Close()
			readable = derr == nil && resp.StatusCode == http.StatusOK
		}
		same := func(name string) bool { return name == model || modelBase(name) == modelBase(model) }
		match := false
		for _, m := range tags.Models {
			if readable && same(m.Name) && strings.TrimPrefix(m.Digest, "sha256:") == digest {
				match = true
			}
		}
		if !match {
			// SECURITY: content that does not match the requested digest, or whose digest cannot be read back, is
			// kept out of routing and removed again (CWE-494, fail closed). The rejection is recorded first, so
			// the model stays out of service even when the delete fails.
			if !readable {
				g.rejectLocal(modelBase(model), anyDigest)
			}
			for _, m := range tags.Models {
				if readable && same(m.Name) {
					g.rejectLocal(m.Name, m.Digest)
				}
			}
			removed := false
			if dresp, err := call("DELETE", "/api/delete", Map{"model": model}); err == nil {
				removed = dresp.StatusCode == http.StatusOK
				dresp.Body.Close()
			}
			g.RefreshLocal() // routing drops the rejected model at once
			code := "digest_mismatch"
			switch {
			case !readable:
				code = "digest_unverified"
			case !removed:
				code = "digest_mismatch_not_removed"
			}
			if !readable || !removed {
				log.Printf("pull: SECURITY: model %s could not be verified or deleted from the local Ollama (%s); it is not routed, check and remove it by hand", model, code)
			}
			return false, code
		}
	}
	g.clearRejectedLocal(model) // the admin pulled this name again and it passed (or no digest was asked)
	g.RefreshLocal()            // the catalog shows the new model at once
	return true, ""
}

// rejectLocal records that the local Ollama's model name, with digest, failed a pull's digest check.
// Input is bounded: names come from the admin-validated pull and the local Ollama's /api/tags.
func (g *Gateway) rejectLocal(name, digest string) {
	g.rejMu.Lock()
	defer g.rejMu.Unlock()
	if g.rejectedLocal == nil {
		g.rejectedLocal = map[string]string{}
	}
	g.rejectedLocal[name] = strings.TrimPrefix(digest, "sha256:")
}

// anyDigest is stored for a local model name whose pull could not be checked: every digest of it is rejected
// until a later pull of that name passes.
const anyDigest = "*"

// isRejectedLocal reports whether the local Ollama's model name currently has a rejected digest.
// A different digest (the admin replaced the content) is routed again, unless the name was rejected with
// anyDigest (by itself or by its form without ":latest").
func (g *Gateway) isRejectedLocal(name, digest string) bool {
	g.rejMu.Lock()
	defer g.rejMu.Unlock()
	if d, has := g.rejectedLocal[name]; has && (d == anyDigest || d == strings.TrimPrefix(digest, "sha256:")) {
		return true
	}
	return g.rejectedLocal[modelBase(name)] == anyDigest
}

// clearRejectedLocal forgets rejections for model (and its ":latest" form) after a successful pull.
func (g *Gateway) clearRejectedLocal(model string) {
	g.rejMu.Lock()
	defer g.rejMu.Unlock()
	for name := range g.rejectedLocal {
		if modelBase(name) == modelBase(model) {
			delete(g.rejectedLocal, name)
		}
	}
}
