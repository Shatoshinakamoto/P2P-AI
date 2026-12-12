package gateway

// discovery_operator_admin.go -- NR-18 follow-up: the desktop app's "Sign this gateway in" hands the operator refresh
// token to this gateway over its admin API instead of the operator copying it into a file by hand.
//
// Routes (admin key only, and only when GATEWAY_DISCOVERY_OPERATOR=on or GATEWAY_FEDERATION_OPERATOR=on):
//
//	PUT    /v1/admin/discovery/operator  {"refresh_token": "p2prt_..."}  stores it in GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE
//	DELETE /v1/admin/discovery/operator                                 removes the file (publishing stops until the next sign-in)
//
// Inputs / trust boundaries: the admin caller (already authenticated as admin by g.auth) and its JSON body. The body is
// a secret: it is never logged, echoed or kept in memory after the write.
//
// Security:
//   - Least privilege: admin key only (NIST AC-6); user keys, master grants without apply, and anonymous callers get
//     the usual 401/403 from g.auth. 404 when the feature is off, so nothing is written for a gateway that did not opt in.
//   - Input: body at most 4 KiB, strict JSON with exactly one field, token shape checked against the account service's
//     refresh-token format (CWE-20, CWE-400).
//   - Secret storage: written with writeFileAtomic (0600 temporary file, fsync, rename) like the rotation path, so the
//     file never holds a half token and never becomes group/other readable (CWE-732, NIST SC-28). Never logged
//     (CWE-532); the answer carries no token.
//   - Audit: admin changes land in the gateway's admin change log (method, path, key id, address; NIST AU-2, AU-12).
//   - The signer's last error is cleared after a new token is stored, so the admin status shows the next round's result.
// Dependencies: Go standard library only.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
)

// operatorAdminMaxBody caps the PUT body.
const operatorAdminMaxBody = 4 << 10

// discoveryOperatorAdmin serves PUT/DELETE /v1/admin/discovery/operator. Caller has checked the admin key.
func (g *Gateway) discoveryOperatorAdmin(w http.ResponseWriter, r *http.Request) *apiErr {
	op := g.sharedOperatorSigner()
	if op == nil {
		return newErr(404, "operator sign-in is off (GATEWAY_DISCOVERY_OPERATOR, GATEWAY_FEDERATION_OPERATOR)", "not_found")
	}
	path := g.Cfg.DiscoveryOperatorRefreshFile
	switch r.Method {
	case http.MethodDelete:
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return newErr(500, "could not remove the operator sign-in", "internal")
		}
		op.setLastErr("signed out on this gateway")
		return ok(w, Map{"stored": false})
	case http.MethodPut:
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, operatorAdminMaxBody+1))
	dec.DisallowUnknownFields()
	// SECURITY: strict body, one field, bounded (CWE-20, CWE-400).
	if err := dec.Decode(&in); err != nil || dec.More() {
		return newErr(400, "body must be {\"refresh_token\": \"...\"}", "bad_request")
	}
	tok := strings.TrimSpace(in.RefreshToken)
	if !operatorRefreshRe.MatchString(tok) {
		return newErr(400, "refresh_token is not an account-service refresh token", "bad_request")
	}
	// SECURITY: one writer with the rotation path (same mutex), atomic 0600 write (CWE-362, CWE-732).
	op.mu.Lock()
	err := writeFileAtomic(path, []byte(tok+"\n"))
	op.mu.Unlock()
	if err != nil {
		return newErr(500, "could not store the operator sign-in", "internal")
	}
	op.setLastErr("")
	aud := g.Cfg.DiscoveryOperatorAudience
	if aud == "" {
		aud = g.Cfg.FederationOperatorAudience
	}
	return ok(w, Map{"stored": true, "audience": aud})
}

// setLastErr sets the admin status reason (fixed text only, never a token).
func (o *operatorSigner) setLastErr(s string) {
	o.smu.Lock()
	o.lastErr = s
	o.smu.Unlock()
}
