// connectors_api.go -- the HTTP routes of remote MCP connectors (ADR-058 phase CN1):
//
//	GET    /v1/connectors                    the allowed connectors with this key's sign-in state   (API key)
//	POST   /v1/connectors/{id}/connect       start a sign-in: {authorize_url, expires_at}           (API key)
//	DELETE /v1/connectors/{id}               revoke at the service (best effort) and delete here     (API key)
//	GET    /v1/connectors/oauth/callback     the service sends the person's browser back here       (no key: state)
//	GET    /v1/connectors/{id}/tools         the tools this key gets from the connector (CN2)       (API key)
//	GET    /v1/connectors/settings           this key's connector_trust and connector_approvals     (API key)
//	PUT    /v1/connectors/settings           change them: {connector_trust, connector_approvals}    (API key)
//
// Inputs: API keys, connector ids (path), and the callback's code, state, iss and error query values (untrusted).
// Outputs: JSON views without tokens, and a small static HTML page for the callback.
//
// Security controls:
//   - Every keyed route checks the key and GATEWAY_CONNECTORS (deny by default, NIST AC-3, CM-7); a key sees
//     and changes only its own sign-ins (CWE-639). Account tokens cannot use these routes (accountRouteScope).
//   - The callback needs no key: the single-use, short-lived state proves which key started the sign-in
//     (connector_oauth.go). Unknown states count as failures for the client address (NIST AC-7).
//   - The callback page is static text with a deny-all CSP, no referrer, no caching, and never shows the
//     code or a token; error values from the service are not echoed (CWE-79, CWE-598, CWE-200).
//   - Connected, refused, failed and revoked sign-ins are written to the audit trail with key id and connector,
//     never with codes or tokens (NIST AU-2, AU-12; CWE-532).
//
// Dependencies: Go standard library only.
package gateway

import (
	"context"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
)

// connectorRoute serves /v1/connectors and below. handled is false for paths that are not connector routes.
func (g *Gateway) connectorRoute(w http.ResponseWriter, r *http.Request, ip string) (handled bool, e *apiErr) {
	p, m := r.URL.Path, r.Method
	if p != "/v1/connectors" && !strings.HasPrefix(p, "/v1/connectors/") {
		return false, nil
	}
	if p == "/v1/connectors/oauth/callback" {
		if m != http.MethodGet {
			return true, newErr(405, "method not allowed", "method_not_allowed")
		}
		g.connectorCallback(w, r, ip)
		return true, nil
	}
	k, e := g.auth(ip, r, false)
	if e != nil {
		return true, e
	}
	if !g.connectorsAllowed(k) {
		return true, newErr(403, "this gateway does not offer connectors to this key (GATEWAY_CONNECTORS)", "connectors_not_allowed")
	}
	if p == "/v1/connectors" {
		if m != http.MethodGet {
			return true, newErr(405, "method not allowed", "method_not_allowed")
		}
		ids := make([]string, 0, len(g.conns.catalog))
		for id := range g.conns.catalog {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		data := make([]any, 0, len(ids))
		for _, id := range ids {
			data = append(data, g.conns.view(k.ID, g.conns.catalog[id]))
		}
		return true, ok(w, Map{"object": "list", "data": data})
	}
	if p == "/v1/connectors/settings" {
		return true, g.connectorSettingsRoute(w, r, k, ip)
	}
	rest := strings.TrimPrefix(p, "/v1/connectors/")
	id, action, _ := strings.Cut(rest, "/")
	c := g.conns.catalog[id]
	// SECURITY: the id must be a listed one; nothing else is looked up or echoed (CWE-20).
	if !connectorIDRe.MatchString(id) || c == nil {
		return true, newErr(404, "no such connector", "not_found")
	}
	switch {
	case action == "connect" && m == http.MethodPost:
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		addr, err := g.conns.begin(ctx, k.ID, c)
		if err != nil {
			log.Printf("connectors: sign-in to %s could not start: %v", c.ID, err)
			return true, newErr(502, "the sign-in could not start: "+err.Error(), "connector_unavailable")
		}
		return true, ok(w, Map{"object": "connector.authorization", "id": c.ID, "authorize_url": addr,
			"expires_at": g.conns.now().Add(connectorStateTTL).Unix()})
	case action == "" && m == http.MethodDelete:
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		had, err := g.conns.revoke(ctx, k.ID, c.ID)
		if err != nil {
			return true, newErr(500, "the sign-in could not be deleted", "internal")
		}
		if had {
			g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "DELETE", Path: "/v1/connectors/" + c.ID, KeyID: k.ID, IP: ip, Status: 200})
		}
		return true, ok(w, Map{"object": "connector", "id": c.ID, "deleted": had, "state": "not_connected"})
	case action == "" && m == http.MethodGet:
		return true, ok(w, g.conns.view(k.ID, c))
	case action == "tools" && m == http.MethodGet:
		// The Tools view shows these before a person switches a connector on (ADR-058 s2.4). The descriptions
		// are the service's text, cleaned and capped; clients show them as text, never as markup.
		ctx, cancel := context.WithTimeout(r.Context(), connectorCallTimeout)
		defer cancel()
		tools, err := g.conns.listTools(ctx, k.ID, c)
		if e := connectorAPIErr(err); e != nil {
			return true, e
		}
		data := make([]any, 0, len(tools))
		for _, t := range tools {
			access := map[bool]string{true: "read", false: "write"}[t.Read]
			data = append(data, Map{"name": connectorModelName(c.ID, t.Remote), "tool": t.Remote, "connector": c.ID,
				"connector_access": access, "description": t.Desc, "parameters": t.Schema})
		}
		return true, ok(w, Map{"object": "list", "connector": c.ID, "data": data})
	}
	return true, newErr(405, "method not allowed", "method_not_allowed")
}

// connectorPage is the callback's static answer: a fixed sentence, no values from the request.
func connectorPage(w http.ResponseWriter, status int, sentence string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="referrer" content="no-referrer">` +
		`<title>P2P-AI connector</title></head><body><p>` + sentence + `</p><p>You can close this window.</p></body></html>`))
}

// connectorCallback finishes a sign-in. The page says only "connected" or a fixed reason.
func (g *Gateway) connectorCallback(w http.ResponseWriter, r *http.Request, ip string) {
	if g.conns == nil {
		connectorPage(w, http.StatusNotFound, "Connectors are not offered on this gateway.")
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	if len(state) != 43 { // 32 random bytes, unpadded base64url
		g.fails.Failure(ip)
		connectorPage(w, http.StatusBadRequest, "This sign-in link is not valid.")
		return
	}
	pend := g.conns.takePending(state)
	if pend == nil {
		g.fails.Failure(ip) // SECURITY: guessing states counts like guessing keys (NIST AC-7)
		connectorPage(w, http.StatusBadRequest, "This sign-in has expired or was already used. Start it again from the app.")
		return
	}
	audit := func(status int) {
		g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "GET", Path: "/v1/connectors/" + pend.connID + "/connect", KeyID: pend.keyID, IP: ip, Status: status})
	}
	if q.Get("error") != "" {
		// SECURITY: the service's error text is not echoed (CWE-79); the refusal is audited.
		audit(403)
		connectorPage(w, http.StatusOK, "The sign-in was not completed at the service. Nothing was stored.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := g.conns.finish(ctx, pend, q.Get("code"), q.Get("iss")); err != nil {
		log.Printf("connectors: sign-in to %s failed: %v", pend.connID, err)
		audit(502)
		connectorPage(w, http.StatusBadGateway, "The sign-in could not be completed. Nothing was stored. Try again from the app.")
		return
	}
	audit(200)
	connectorPage(w, http.StatusOK, "Connected.")
}

// connectorSettingsRoute serves GET and PUT /v1/connectors/settings: the key's own defaults for runs that name
// connectors (ADR-058 C2, C3). A run may still choose other values per request (per chat in the app).
//
// SECURITY: a key reads and changes only its own settings (CWE-639); both fields are required on PUT and must be
// one of the closed values (CWE-20); the change is audited without values beyond the two choices (NIST AU-2).
func (g *Gateway) connectorSettingsRoute(w http.ResponseWriter, r *http.Request, k *APIKey, ip string) *apiErr {
	view := func(st connectorSettings) Map {
		return Map{"object": "connector.settings", "connector_trust": st.Trust, "connector_approvals": st.Approvals}
	}
	switch r.Method {
	case http.MethodGet:
		return ok(w, view(g.conns.store.settingsOf(k.ID)))
	case http.MethodPut:
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	body, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	for key := range body {
		if key != "connector_trust" && key != "connector_approvals" {
			return newErr(400, "unknown field "+safeField(key), "invalid_request")
		}
	}
	trust, _ := body["connector_trust"].(string)
	approvals, _ := body["connector_approvals"].(string)
	if !validConnectorTrust(trust) {
		return newErr(400, `connector_trust must be "trusted", "any" or "own"`, "invalid_request")
	}
	if !validConnectorApprovals(approvals) {
		return newErr(400, `connector_approvals must be "reads_once" or "every_call"`, "invalid_request")
	}
	st := connectorSettings{Trust: trust, Approvals: approvals}
	if err := g.conns.store.putSettings(k.ID, st); err != nil {
		return newErr(500, "the settings could not be stored", "internal")
	}
	g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "PUT", Path: "/v1/connectors/settings", KeyID: k.ID, IP: ip, Status: 200})
	log.Printf("connectors: key %s set connector_trust=%s connector_approvals=%s", k.ID, trust, approvals)
	return ok(w, view(st))
}
