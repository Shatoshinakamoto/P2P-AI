package gateway

// master_owner.go -- NR-13 RS-6, the gateway OWNER's side of master administration (public half).
//
// The master admin console lives in P2P-AI-Private (master/registry/src/admin_route.ts, Private 5e3d6ca). Two of
// its steps need the gateway owner, and this file gives the owner both from their own gateway, with the full admin
// key only:
//
//   POST /v1/admin/master/optin           sign an opt-in for a master whose grant key this gateway already pins
//                                          (GATEWAY_MASTER_GRANT_KEYS); the owner POSTs the returned text to the
//                                          master's /v1/master/optins. scopes [] signs a withdrawal.
//   POST /v1/admin/master/released/verify check a "master_approved_profile" document that the master released after
//                                          its two-person approval, before the owner installs the profile.
//
// The master can never use these routes: a master grant maps to admin_observe / admin_propose, which the
// admin_scopes.go allow-lists do not let through, and the handler checks Role == "admin" again.
//
// Formats (they must match P2P-AI-Private master/registry/src/optin.ts and admin_route.ts byte for byte; the shared
// vector in testdata/master-owner/vector.json is checked on both sides):
//   - opt-in: signed bytes = "P2P-AI-MASTER-OPTIN-V1\n" + canonical JSON (keys sorted, no whitespace, integers only)
//     of {v:1, kind:"master_optin", discovery_id, public_key (base64), gateway, api_url, master_grant_key, scopes,
//     issued_at, expires_at}; sig is base64 Ed25519 by the gateway's DISCOVERY key, so the id the master sees is the
//     one this gateway advertises (CWE-290).
//   - released document: "P2P-AI-MASTER-APPROVED-PROFILE-V1\n" + canonical JSON of every field except sig, hex
//     Ed25519 by a pinned master grant key.
//
// Security controls:
//   - Owner-only: full admin key (NIST AC-6); off unless GATEWAY_MASTER_GRANTS=on (fail closed, CM-7).
//   - No signing oracle (CWE-347): the gateway signs only a fixed document shape under its own domain prefix, with
//     its own GATEWAY_ID and public API origin, for a master key it already pins, with scopes from a closed set and a
//     1-365 day life. Nothing caller-chosen beyond those values is signed.
//   - The API URL is this gateway's own GATEWAY_DISCOVERY_PUBLIC_URL origin (https, public; validAdvertURL), never
//     from the request (CWE-918 on the master side).
//   - Released documents: pinned keys only (CWE-347), the gateway id must be this gateway (CWE-863), the profile
//     hash is recomputed (CWE-345, SI-7), approver and applier must differ (AC-5), floats are refused rather than
//     guessed at (CWE-1286), size capped (CWE-400).
//   - Fixed error text, nothing echoed (CWE-209); no secrets logged (CWE-532).
// Dependencies: Go standard library only.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	masterOptinRoute     = "/v1/admin/master/optin"
	masterReleasedRoute  = "/v1/admin/master/released/verify"
	masterOptinDomain    = "P2P-AI-MASTER-OPTIN-V1\n"
	masterApprovedDomain = "P2P-AI-MASTER-APPROVED-PROFILE-V1\n"
	masterReleasedMax    = 32 << 10
)

// masterOptinGatewayRe is the gateway id shape the master accepts in an opt-in (optin.ts GATEWAY_RE).
var masterOptinGatewayRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// apiOrigin turns the configured public URL into the origin the master keeps: "https://host[:port]", host lower
// case, default port dropped (the same text JavaScript's URL gives, minus the final "/").
func apiOrigin(raw string) (string, bool) {
	v, ok := validAdvertURL(raw)
	if !ok {
		return "", false
	}
	u, err := url.Parse(v)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if p := u.Port(); p != "" && p != "443" {
		host += ":" + p
	}
	return "https://" + host, true
}

// signMasterOptin builds the signed opt-in text (split out for the shared-vector test).
func signMasterOptin(priv ed25519.PrivateKey, gatewayID, api, masterKey string, scopes []string, issued, expires int64) (string, error) {
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	sc := make([]any, 0, len(scopes))
	for _, s := range scopes {
		sc = append(sc, s)
	}
	doc := map[string]any{
		"v": 1, "kind": "master_optin", "discovery_id": hex.EncodeToString(sum[:])[:40],
		"public_key": base64.StdEncoding.EncodeToString(pub), "gateway": gatewayID, "api_url": api,
		"master_grant_key": masterKey, "scopes": sc, "issued_at": issued, "expires_at": expires,
	}
	c, err := canonJSON(doc)
	if err != nil {
		return "", err
	}
	doc["sig"] = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(masterOptinDomain+c)))
	out, err := json.Marshal(doc)
	return string(out), err
}

// handleMasterOwner serves the two owner routes. adminGuard already checked the key; the role is checked again.
func (g *Gateway) handleMasterOwner(w http.ResponseWriter, r *http.Request, k *APIKey) *apiErr {
	st := g.masterGrants()
	if st == nil {
		return newErr(404, "master grants are off on this gateway", "not_found")
	}
	if r.Method != http.MethodPost {
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	// SECURITY: owner only; a master grant (admin_observe/admin_propose) never reaches these (NIST AC-6).
	if k == nil || k.Role != "admin" {
		return newErr(403, "admin key required", "forbidden")
	}
	if r.URL.Path == masterOptinRoute {
		return g.masterOptin(w, r, st)
	}
	return g.masterReleasedVerify(w, r, st)
}

func (g *Gateway) masterOptin(w http.ResponseWriter, r *http.Request, st *masterGrantState) *apiErr {
	b, e := g.readBodyLimit(w, r, 1024)
	if e != nil {
		return e
	}
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	mk, _ := b["master_grant_key"].(string)
	days, isNum := b["days"].(float64)
	rawScopes, isList := b["scopes"].([]any)
	if len(b) != 3 || !hex64Re.MatchString(mk) || !isNum || days != float64(int64(days)) || days < 1 || days > 365 || !isList || len(rawScopes) > 2 {
		return bad(`body must be {"master_grant_key":"<64 hex>","scopes":[...],"days":1-365}`)
	}
	pinned := false
	for _, key := range st.keys {
		if hex.EncodeToString(key) == mk {
			pinned = true
		}
	}
	// SECURITY: only a master this owner already pins in GATEWAY_MASTER_GRANT_KEYS (no oracle for other keys).
	if !pinned {
		return newErr(403, "that master key is not in GATEWAY_MASTER_GRANT_KEYS", "forbidden")
	}
	scopes := []string{}
	for _, s := range rawScopes {
		v, _ := s.(string)
		scopes = append(scopes, v)
	}
	switch strings.Join(scopes, ",") {
	case "", "observe", "observe,propose":
	default:
		return bad(`scopes must be [], ["observe"] or ["observe","propose"]`)
	}
	if g.disc == nil {
		return newErr(409, "an opt-in is signed with the discovery key: turn on GATEWAY_DISCOVERY_ADVERTISE", "conflict")
	}
	if !masterOptinGatewayRe.MatchString(g.Cfg.GatewayID) {
		return newErr(409, "GATEWAY_ID must be 1-64 of A-Z a-z 0-9 . _ - for a master opt-in", "conflict")
	}
	api, ok := apiOrigin(g.Cfg.DiscoveryPublicURL)
	if !ok {
		return newErr(409, "GATEWAY_DISCOVERY_PUBLIC_URL must be a public https URL", "conflict")
	}
	now := time.Now().Unix()
	text, err := signMasterOptin(g.disc.priv, g.Cfg.GatewayID, api, mk, scopes, now, now+int64(days)*86400)
	if err != nil {
		return newErr(500, "internal error", "internal")
	}
	send(w, 200, Map{"optin": text, "post_to": "/v1/master/optins"}, nil)
	return nil
}

// errReleased is the one refusal for a released document (fixed text, CWE-209).
func errReleased() *apiErr {
	return newErr(400, "not a valid released profile for this gateway", "invalid_request")
}

// toCanon converts a json.Number-decoded value into what canonJSON writes; floats are refused (CWE-1286).
func toCanon(v any, depth int) (any, error) {
	if depth > 6 {
		return nil, errors.New("too deep")
	}
	switch x := v.(type) {
	case nil, bool, string:
		return x, nil
	case json.Number:
		if strings.ContainsAny(x.String(), ".eE") {
			return nil, errors.New("only integers")
		}
		i, err := x.Int64()
		if err != nil || i > 1<<53-1 || i < -(1<<53-1) {
			return nil, errors.New("only safe integers")
		}
		return i, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			c, err := toCanon(e, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			c, err := toCanon(e, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	}
	return nil, errors.New("unsupported")
}

// verifyReleasedProfile checks a released document against the pinned keys and this gateway's id.
func verifyReleasedProfile(raw []byte, keys []ed25519.PublicKey, gatewayID string) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil || dec.More() || doc == nil {
		return nil, false
	}
	sigHex, _ := doc["sig"].(string)
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, false
	}
	delete(doc, "sig")
	cv, err := toCanon(doc, 0)
	if err != nil {
		return nil, false
	}
	c, err := canonJSON(cv)
	if err != nil {
		return nil, false
	}
	ok := false
	for _, k := range keys {
		if ed25519.Verify(k, []byte(masterApprovedDomain+c), sig) { // SECURITY: pinned keys only (CWE-347)
			ok = true
			break
		}
	}
	m := cv.(map[string]any)
	if !ok || m["kind"] != "master_approved_profile" || m["gateway"] != gatewayID || m["v"] != int64(1) {
		return nil, false
	}
	// SECURITY: the profile must hash to the approved hash (CWE-345); the approver differs from the applier (AC-5).
	pc, err := canonJSON(m["profile"])
	sum := sha256.Sum256([]byte(pc))
	if err != nil || m["profile_hash"] != hex.EncodeToString(sum[:]) || m["approver"] == m["applier"] {
		return nil, false
	}
	return m, true
}

func (g *Gateway) masterReleasedVerify(w http.ResponseWriter, r *http.Request, st *masterGrantState) *apiErr {
	r.Body = http.MaxBytesReader(w, r.Body, masterReleasedMax) // SECURITY: bounded (CWE-400)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return newErr(413, "request too large", "too_large")
	}
	m, ok := verifyReleasedProfile(raw, st.keys, g.Cfg.GatewayID)
	if !ok {
		return errReleased()
	}
	send(w, 200, Map{"valid": true, "gateway": m["gateway"], "proposal": m["proposal"], "profile_hash": m["profile_hash"],
		"author": m["author"], "approver": m["approver"], "applier": m["applier"], "profile": m["profile"]}, nil)
	return nil
}
