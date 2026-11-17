// File: passkeys.go — passkey (WebAuthn) sign-in for universal accounts: the sign-in page's
// "Sign in with a passkey" button, adding a passkey right after a password sign-in, and the
// account API to list and remove passkeys. webauthn.go verifies the browser's answers.
//
// Flow:
//   - Sign in: the page asks POST /authorize/passkey/options for a challenge (bound to the page's
//     CSRF cookie), the browser asks the authenticator (navigator.credentials.get, discoverable
//     credential, user verification required) and submits the form with the answer in "passkey".
//     authorizeSubmit verifies it and continues exactly like a password sign-in (authorization code).
//   - Add: after a password (and TOTP) sign-in with "Add a passkey on this device" ticked, the
//     service shows a page with a registration challenge instead of redirecting at once. The browser
//     creates the passkey and posts it to POST /authorize/passkey/register; whether it was added or
//     not, the person is then signed in to the app. "Not now" posts to /authorize/passkey/skip.
//   - Manage: GET /v1/me/passkeys and DELETE /v1/me/passkeys/{id} (account scope).
//
// Inputs: browser requests (untrusted); the person's account state.
// Outputs: HTML, JSON, the static script /static/passkey.js, audit records.
// Trust boundary: browser (untrusted) -> this service.
// Security controls:
//   - Challenges: 32 random bytes, single use, 2 minutes to sign in and 5 minutes to add, held in
//     memory only and bounded (CWE-294, CWE-400). A sign-in challenge is bound to the form's CSRF
//     cookie; an add challenge to its own HttpOnly SameSite=Strict cookie plus a matching form value,
//     and every POST also passes the Origin check (CWE-352).
//   - A passkey can only be added by someone who has just signed in with the password (and TOTP when
//     on); the page's state lives on the server, keyed by a 256-bit token (NIST IA-5, CWE-287).
//   - A passkey sign-in is refused for disabled accounts and ignores the password lockout, which
//     protects against password guessing that a passkey is not open to (NIST AC-7).
//   - Every credential id is unique across accounts; at most 10 passkeys per account (CWE-400).
//   - Only public keys are stored (Store), never secrets; audit records name the account and the
//     passkey id only (NIST AU-2, AU-3, CWE-532).
//   - The script is a static file under script-src 'self'; no inline script, so the page keeps a
//     strict CSP (CWE-79, ASVS V14.4).
//
// Dependencies: Go standard library.
package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxPasskeys bounds the passkeys of one account.
const maxPasskeys = 10

const (
	passkeySignInTTL = 2 * time.Minute
	passkeyAddTTL    = 5 * time.Minute
	maxPending       = 10000
)

// validStoredPasskey checks a passkey read from the state file.
func validStoredPasskey(pk *Passkey) bool {
	id, err := b64u.DecodeString(pk.ID)
	if err != nil || len(id) < 16 || len(id) > 1023 {
		return false
	}
	der, err := b64u.DecodeString(pk.PublicKey)
	if err != nil {
		return false
	}
	if _, err := parsePub(der, pk.Alg); err != nil {
		return false
	}
	_, nerr := cleanName(pk.Name)
	return nerr == nil && pk.Name != ""
}

// newChallenge returns 32 bytes from the OS CSPRNG.
func newChallenge() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error()) // fail closed: no weak fallback
	}
	return b
}

// ttlMap is a small bounded map of short-lived entries (challenges, pending additions).
type ttlMap[T any] struct {
	mu sync.Mutex
	m  map[string]ttlEntry[T]
}

type ttlEntry[T any] struct {
	v       T
	expires time.Time
}

func newTTLMap[T any]() *ttlMap[T] { return &ttlMap[T]{m: map[string]ttlEntry[T]{}} }

// put stores v under key until now+ttl; false when the map is full (the caller answers 503).
func (t *ttlMap[T]) put(key string, v T, now time.Time, ttl time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, e := range t.m {
		if now.After(e.expires) {
			delete(t.m, k)
		}
	}
	if len(t.m) >= maxPending {
		return false
	}
	t.m[key] = ttlEntry[T]{v: v, expires: now.Add(ttl)}
	return true
}

// take returns and removes a live entry (single use).
func (t *ttlMap[T]) take(key string, now time.Time) (T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.m[key]
	delete(t.m, key)
	if !ok || now.After(e.expires) {
		var zero T
		return zero, false
	}
	return e.v, true
}

// pendingAdd is a signed-in person on their way back to the app, offered a new passkey.
type pendingAdd struct {
	account, device string
	req             authReq
	challenge       []byte
}

// ---- service side ----

// rp returns the RP ID (the issuer's host name) and the issuer origin.
func (s *Service) rp() rpParams {
	u, err := url.Parse(s.Cfg.Issuer)
	if err != nil {
		return rpParams{}
	}
	return rpParams{RPID: u.Hostname(), Origin: u.Scheme + "://" + u.Host}
}

// PasskeyView is what the account API shows about a passkey (no key material).
type PasskeyView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used"`
	Synced   bool   `json:"synced"`
}

// Passkeys lists an account's passkeys, oldest first.
func (s *Service) Passkeys(accountID string) []PasskeyView {
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	out := []PasskeyView{}
	if a := s.Store.accounts[accountID]; a != nil {
		for _, pk := range a.Passkeys {
			out = append(out, PasskeyView{ID: pk.ID, Name: pk.Name, Created: pk.Created, LastUsed: pk.LastUsed, Synced: pk.Synced})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created < out[j].Created })
	return out
}

// passkeyIDs returns the account's credential ids (for excludeCredentials) and whether one more fits.
func (s *Service) passkeyIDs(accountID string) ([]string, bool) {
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	a := s.Store.accounts[accountID]
	if a == nil {
		return nil, false
	}
	ids := make([]string, 0, len(a.Passkeys))
	for _, pk := range a.Passkeys {
		ids = append(ids, pk.ID)
	}
	return ids, len(a.Passkeys) < maxPasskeys
}

// AddPasskey stores a verified credential on an account.
func (s *Service) AddPasskey(accountID string, c *newCredential, name, ip string) *Error {
	der, err := marshalPub(c.Public)
	if err != nil {
		return errf(400, "invalid_passkey", "that passkey could not be added")
	}
	n, e := cleanName(name)
	if e != nil || n == "" {
		n = "Passkey"
	}
	id := b64u.EncodeToString(c.ID)
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	a := s.Store.accounts[accountID]
	switch {
	case a == nil || a.Disabled:
		return errf(404, "not_found", "no such account")
	case len(a.Passkeys) >= maxPasskeys:
		return errf(409, "too_many_passkeys", "this account already has the most passkeys allowed; remove one first")
	case s.Store.byCred[id] != nil:
		// SECURITY: a credential id belongs to one account only (WebAuthn §7.1 step 25).
		return errf(409, "passkey_exists", "that passkey is already registered")
	}
	now := s.Now().Unix()
	a.Passkeys = append(a.Passkeys, &Passkey{ID: id, PublicKey: b64u.EncodeToString(der), Alg: c.Alg, SignCount: c.SignCount, Synced: c.Synced, Name: n, Created: now})
	s.Store.byCred[id] = a
	if err := s.Store.saveLocked(); err != nil {
		a.Passkeys = a.Passkeys[:len(a.Passkeys)-1]
		delete(s.Store.byCred, id)
		return errf(500, "internal", "could not save")
	}
	s.audit("passkey_added", "account", a.ID, "passkey", id, "alg", c.Alg, "synced", c.Synced, "ip", ip)
	return nil
}

// DeletePasskey removes one of the account's passkeys.
func (s *Service) DeletePasskey(accountID, id, ip string) bool {
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	a := s.Store.accounts[accountID]
	if a == nil || s.Store.byCred[id] != a {
		return false
	}
	keep := a.Passkeys[:0]
	for _, pk := range a.Passkeys {
		if pk.ID != id {
			keep = append(keep, pk)
		}
	}
	a.Passkeys = keep
	delete(s.Store.byCred, id)
	_ = s.Store.saveLocked()
	s.audit("passkey_removed", "account", a.ID, "passkey", id, "ip", ip)
	return true
}

// assertion is the browser's navigator.credentials.get() answer, base64url fields.
type assertion struct {
	ID                string `json:"id"`
	ClientDataJSON    string `json:"client_data"`
	AuthenticatorData string `json:"authenticator_data"`
	Signature         string `json:"signature"`
	UserHandle        string `json:"user_handle"`
}

// PasskeySignIn verifies a sign-in answer and returns the account.
// The generic error never says which check failed (CWE-204, CWE-209); the audit record does.
func (s *Service) PasskeySignIn(in assertion, challenge []byte, ip string) (*Account, *Error) {
	bad := errf(401, "invalid_passkey", "that passkey was not accepted; try again or use your password")
	cd, e1 := b64u.DecodeString(in.ClientDataJSON)
	ad, e2 := b64u.DecodeString(in.AuthenticatorData)
	sig, e3 := b64u.DecodeString(in.Signature)
	uh, e4 := b64u.DecodeString(in.UserHandle)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || len(in.ID) > 1400 {
		s.audit("passkey_sign_in_failed", "account", "unknown", "reason", "malformed", "ip", ip)
		return nil, bad
	}
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	a := s.Store.byCred[in.ID]
	if a == nil {
		s.audit("passkey_sign_in_failed", "account", "unknown", "reason", "unknown_passkey", "ip", ip)
		return nil, bad
	}
	var pk *Passkey
	for _, p := range a.Passkeys {
		if p.ID == in.ID {
			pk = p
		}
	}
	if pk == nil { // the index and the account disagree: refuse (fail closed, CWE-636)
		return nil, bad
	}
	der, _ := b64u.DecodeString(pk.PublicKey)
	pub, err := parsePub(der, pk.Alg)
	if err != nil {
		return nil, bad
	}
	// SECURITY: a discoverable credential returns the user handle; it must name the same account
	// (WebAuthn §7.2 step 6).
	if len(uh) != 0 && subtle.ConstantTimeCompare(uh, []byte(a.ID)) != 1 {
		s.audit("passkey_sign_in_failed", "account", a.ID, "reason", "user_handle", "ip", ip)
		return nil, bad
	}
	count, verr := verifyAssertion(cd, ad, sig, challenge, pub, pk.Alg, pk.SignCount, s.rp())
	if verr != nil {
		reason := "signature"
		if verr == errCloned {
			reason = "sign_count"
		}
		s.audit("passkey_sign_in_failed", "account", a.ID, "passkey", pk.ID, "reason", reason, "ip", ip)
		return nil, bad
	}
	if a.Disabled {
		s.audit("passkey_sign_in_failed", "account", a.ID, "reason", "disabled", "ip", ip)
		return nil, errBadLogin
	}
	now := s.Now().Unix()
	pk.SignCount, pk.LastUsed, a.LastLogin = count, now, now
	_ = s.Store.saveLocked()
	s.audit("sign_in", "account", a.ID, "passkey", pk.ID, "ip", ip)
	return a, nil
}

// ---- HTTP side ----

func (h *Server) passkeyScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(passkeyJS))
}

// passkeyOptions answers the sign-in page's request for a challenge.
func (h *Server) passkeyOptions(w http.ResponseWriter, r *http.Request) {
	ip := h.clientIP(r)
	if h.limited(w, h.limits, ip) {
		return
	}
	var in struct {
		CSRF string `json:"csrf"`
	}
	if e := readJSON(r, &in); e != nil {
		writeErr(w, e)
		return
	}
	c, err := r.Cookie("p2pa_csrf")
	if err != nil || c.Value == "" || !h.sameOrigin(r) || subtle.ConstantTimeCompare([]byte(c.Value), []byte(in.CSRF)) != 1 {
		h.S.audit("csrf_refused", "ip", ip, "route", "passkey_options")
		writeErr(w, errf(403, "csrf", "the form expired; reload the page"))
		return
	}
	ch := newChallenge()
	if !h.signInChallenges.put(digest(c.Value), ch, h.S.Now(), passkeySignInTTL) {
		writeErr(w, errf(503, "busy", "the service is busy; try again in a minute"))
		return
	}
	writeJSON(w, 200, map[string]any{"challenge": b64u.EncodeToString(ch), "rp_id": h.S.rp().RPID, "timeout": passkeySignInTTL.Milliseconds()})
}

// passkeyFromForm verifies the "passkey" field of a sign-in form submission.
func (h *Server) passkeyFromForm(r *http.Request, raw, ip string) (*Account, *Error) {
	bad := errf(401, "invalid_passkey", "that passkey was not accepted; try again or use your password")
	c, err := r.Cookie("p2pa_csrf")
	if err != nil || c.Value == "" {
		return nil, bad
	}
	ch, ok := h.signInChallenges.take(digest(c.Value), h.S.Now())
	if !ok {
		return nil, errf(401, "invalid_passkey", "the passkey request expired; try again")
	}
	var in assertion
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if len(raw) > 8192 || dec.Decode(&in) != nil {
		return nil, bad
	}
	return h.S.PasskeySignIn(in, ch, ip)
}

var addPage = template.Must(template.New("a").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Add a passkey · P2P-AI account</title><link rel="stylesheet" href="/static/style.css"></head>
<body><main>
<h1>Add a passkey</h1>
<p>Next time, sign in with your fingerprint, face or device PIN instead of your password. The passkey only works on {{.Host}}, so a fake site cannot use it.</p>
<p class="err" role="alert" id="pk-msg" hidden></p>
<div id="pk-add" data-challenge="{{.Challenge}}" data-rpid="{{.RPID}}" data-user="{{.User}}" data-email="{{.Email}}" data-display="{{.Display}}" data-exclude="{{.Exclude}}" data-reg="{{.Reg}}"></div>
<button type="button" id="pk-create">Add a passkey</button>
<form method="post" action="/authorize/passkey/skip"><input type="hidden" name="reg" value="{{.Reg}}"><button type="submit" class="secondary">Not now</button></form>
</main><script src="/static/passkey.js"></script></body></html>`))

type addData struct {
	Host, Challenge, RPID, User, Email, Display, Exclude, Reg string
}

// startAdd shows the "Add a passkey" page to a person who has just signed in with the password.
func (h *Server) startAdd(w http.ResponseWriter, r *http.Request, a *authReq, acct *Account, device string) bool {
	ids, room := h.S.passkeyIDs(acct.ID)
	if !room {
		return false
	}
	tok := randomToken("")
	p := &pendingAdd{account: acct.ID, device: device, req: *a, challenge: newChallenge()}
	if !h.pendingAdds.put(digest(tok), p, h.S.Now(), passkeyAddTTL) {
		return false
	}
	http.SetCookie(w, &http.Cookie{Name: "p2pa_reg", Value: tok, Path: "/authorize/passkey", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: int(passkeyAddTTL.Seconds())})
	http.SetCookie(w, &http.Cookie{Name: "p2pa_csrf", Value: "", Path: "/authorize", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	rp := h.S.rp()
	u, _ := url.Parse(h.S.Cfg.Issuer)
	host := ""
	if u != nil {
		host = u.Host
	}
	// form-action: "Not now" posts here and is then redirected to the app's one validated origin.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self' "+a.redirectURL.Scheme+"://"+a.redirectURL.Host)
	w.Header().Set("Referrer-Policy", "same-origin") // see renderPage: the Origin check needs it
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(200)
	display := acct.Name
	if display == "" {
		display = acct.Email
	}
	_ = addPage.Execute(w, addData{Host: host, Challenge: b64u.EncodeToString(p.challenge), RPID: rp.RPID, User: b64u.EncodeToString([]byte(acct.ID)),
		Email: acct.Email, Display: display, Exclude: strings.Join(ids, ","), Reg: tok})
	return true
}

// takeAdd checks the add cookie against the posted value and returns the pending addition (single use).
func (h *Server) takeAdd(r *http.Request, posted string) (*pendingAdd, bool) {
	c, err := r.Cookie("p2pa_reg")
	if err != nil || c.Value == "" || !h.sameOrigin(r) || subtle.ConstantTimeCompare([]byte(c.Value), []byte(posted)) != 1 {
		return nil, false
	}
	return h.pendingAdds.take(digest(c.Value), h.S.Now())
}

func clearAddCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "p2pa_reg", Value: "", Path: "/authorize/passkey", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// passkeyRegister receives navigator.credentials.create()'s answer. Added or not, the person then
// goes on to the app, signed in (they already proved the password).
func (h *Server) passkeyRegister(w http.ResponseWriter, r *http.Request) {
	ip := h.clientIP(r)
	var in struct {
		Reg               string `json:"reg"`
		ID                string `json:"id"`
		ClientDataJSON    string `json:"client_data"`
		AttestationObject string `json:"attestation_object"`
	}
	if e := readJSON(r, &in); e != nil {
		writeErr(w, e)
		return
	}
	p, ok := h.takeAdd(r, in.Reg)
	if !ok {
		h.S.audit("csrf_refused", "ip", ip, "route", "passkey_register")
		writeErr(w, errf(403, "expired", "this page expired; sign in again"))
		return
	}
	clearAddCookie(w, r)
	added := false
	rawID, e1 := b64u.DecodeString(in.ID)
	cd, e2 := b64u.DecodeString(in.ClientDataJSON)
	ao, e3 := b64u.DecodeString(in.AttestationObject)
	if e1 == nil && e2 == nil && e3 == nil {
		if c, err := verifyRegistration(rawID, cd, ao, p.challenge, h.S.rp()); err == nil {
			added = h.S.AddPasskey(p.account, c, p.device, ip) == nil
		}
	}
	if !added {
		h.S.audit("passkey_add_failed", "account", p.account, "ip", ip)
	}
	dest, e := h.issueCode(&p.req, p.account, p.device)
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, 200, map[string]any{"added": added, "redirect": dest})
}

// passkeySkip is "Not now": go on to the app without adding a passkey.
func (h *Server) passkeySkip(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderPage(w, r, 400, pageData{Fatal: "The form could not be read."}, nil)
		return
	}
	p, ok := h.takeAdd(r, r.PostForm.Get("reg"))
	if !ok {
		h.renderPage(w, r, 403, pageData{Fatal: "This page expired. Go back to the app and sign in again."}, nil)
		return
	}
	clearAddCookie(w, r)
	dest, e := h.issueCode(&p.req, p.account, p.device)
	if e != nil {
		h.renderPage(w, r, e.Status, pageData{Fatal: e.Msg}, nil)
		return
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// ---- account API ----

func (h *Server) listPasskeys(w http.ResponseWriter, r *http.Request, c acctCtx) {
	writeJSON(w, 200, map[string]any{"passkeys": h.S.Passkeys(c.id)})
}

func (h *Server) deletePasskey(w http.ResponseWriter, r *http.Request, c acctCtx) {
	if !h.S.DeletePasskey(c.id, r.PathValue("id"), c.ip) {
		writeErr(w, errf(404, "not_found", "no such passkey"))
		return
	}
	writeJSON(w, 200, map[string]bool{"removed": true})
}

// passkeyJS runs on the sign-in page and the "Add a passkey" page. It only talks to this service.
// SECURITY: no inline script and no eval; values come from data attributes the server HTML-escaped.
const passkeyJS = `"use strict";
(function () {
  if (!window.PublicKeyCredential || !navigator.credentials) return;
  function b64u(buf) {
    var s = "", b = new Uint8Array(buf);
    for (var i = 0; i < b.length; i++) s += String.fromCharCode(b[i]);
    return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function unb64u(s) {
    s = s.replace(/-/g, "+").replace(/_/g, "/");
    while (s.length % 4) s += "=";
    var r = atob(s), b = new Uint8Array(r.length);
    for (var i = 0; i < r.length; i++) b[i] = r.charCodeAt(i);
    return b;
  }
  function show(el, text) { if (el) { el.textContent = text; el.hidden = false; } }

  // Sign-in page: "Sign in with a passkey".
  var form = document.getElementById("signin");
  var btn = document.getElementById("pk-signin");
  if (form && btn) {
    btn.hidden = false;
    var offer = document.getElementById("pk-offer");
    if (offer) offer.hidden = false;
    btn.addEventListener("click", function () {
      var msg = document.getElementById("pk-msg");
      btn.disabled = true;
      fetch("/authorize/passkey/options", {method: "POST", headers: {"Content-Type": "application/json"},
        credentials: "same-origin", body: JSON.stringify({csrf: form.elements.csrf.value})})
        .then(function (r) { if (!r.ok) throw new Error("options"); return r.json(); })
        .then(function (o) {
          return navigator.credentials.get({publicKey: {challenge: unb64u(o.challenge), rpId: o.rp_id,
            timeout: o.timeout, userVerification: "required", allowCredentials: []}});
        })
        .then(function (c) {
          form.elements.passkey.value = JSON.stringify({id: c.id, client_data: b64u(c.response.clientDataJSON),
            authenticator_data: b64u(c.response.authenticatorData), signature: b64u(c.response.signature),
            user_handle: c.response.userHandle ? b64u(c.response.userHandle) : ""});
          form.elements.email.required = false;
          form.elements.password.required = false;
          if (form.elements.code) form.elements.code.required = false;
          form.submit();
        })
        .catch(function () { btn.disabled = false; show(msg, "No passkey was used. Try again or sign in with your password."); });
    });
  }

  // "Add a passkey" page.
  var add = document.getElementById("pk-add");
  var create = document.getElementById("pk-create");
  if (add && create) {
    var d = add.dataset;
    create.addEventListener("click", function () {
      create.disabled = true;
      var exclude = d.exclude ? d.exclude.split(",").map(function (id) { return {type: "public-key", id: unb64u(id)}; }) : [];
      navigator.credentials.create({publicKey: {challenge: unb64u(d.challenge), rp: {id: d.rpid, name: "P2P-AI account"},
        user: {id: unb64u(d.user), name: d.email, displayName: d.display},
        pubKeyCredParams: [{type: "public-key", alg: -7}, {type: "public-key", alg: -8}, {type: "public-key", alg: -257}],
        authenticatorSelection: {residentKey: "required", requireResidentKey: true, userVerification: "required"},
        attestation: "none", excludeCredentials: exclude, timeout: 300000}})
        .then(function (c) {
          return fetch("/authorize/passkey/register", {method: "POST", headers: {"Content-Type": "application/json"},
            credentials: "same-origin", body: JSON.stringify({reg: d.reg, id: c.id,
              client_data: b64u(c.response.clientDataJSON), attestation_object: b64u(c.response.attestationObject)})});
        })
        .then(function (r) { if (!r.ok) throw new Error("register"); return r.json(); })
        .then(function (j) { window.location.assign(j.redirect); })
        .catch(function () { create.disabled = false; show(document.getElementById("pk-msg"), "The passkey was not added. Try again, or choose Not now."); });
    });
  }
})();
`
