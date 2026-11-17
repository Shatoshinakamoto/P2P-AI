// File: passkeys_test.go — tests of passkey (WebAuthn) sign-in, with a software authenticator
// written here (ES256 and Ed25519 keys, CBOR encoded like a real one). Covers the full flows over
// HTTP and malicious inputs: wrong origin or RP ID, replayed and foreign challenges, missing user
// verification, a cloned authenticator's sign count, a wrong user handle, weak and off-curve keys,
// CSRF on every route, a credential registered twice, damaged state files, and random CBOR.
package accounts

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ---- a tiny CBOR encoder for the test authenticator ----

func cborHead(major byte, n uint64) []byte {
	switch {
	case n < 24:
		return []byte{major<<5 | byte(n)}
	case n < 256:
		return []byte{major<<5 | 24, byte(n)}
	case n < 65536:
		return []byte{major<<5 | 25, byte(n >> 8), byte(n)}
	}
	b := []byte{major<<5 | 26, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(b[1:], uint32(n))
	return b
}

func cInt(v int64) []byte {
	if v >= 0 {
		return cborHead(0, uint64(v))
	}
	return cborHead(1, uint64(-1-v))
}
func cBytes(b []byte) []byte { return append(cborHead(2, uint64(len(b))), b...) }
func cText(s string) []byte  { return append(cborHead(3, uint64(len(s))), s...) }
func cMap(pairs ...[]byte) []byte {
	out := cborHead(5, uint64(len(pairs)/2))
	for _, p := range pairs {
		out = append(out, p...)
	}
	return out
}

// softAuth is a software authenticator holding one credential.
type softAuth struct {
	id    []byte
	ec    *ecdsa.PrivateKey
	ed    ed25519.PrivateKey
	count uint32
	user  []byte
	flags byte
}

func newSoftAuth(t *testing.T, ed bool) *softAuth {
	a := &softAuth{id: make([]byte, 32), flags: flagUP | flagUV}
	_, _ = rand.Read(a.id)
	if ed {
		_, a.ed, _ = ed25519.GenerateKey(rand.Reader)
	} else {
		a.ec, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	return a
}

func (a *softAuth) coseKey() []byte {
	if a.ed != nil {
		return cMap(cInt(1), cInt(1), cInt(3), cInt(coseEdDSA), cInt(-1), cInt(6), cInt(-2), cBytes(a.ed.Public().(ed25519.PublicKey)))
	}
	pb, _ := a.ec.PublicKey.Bytes() // 0x04 || X || Y
	return cMap(cInt(1), cInt(2), cInt(3), cInt(coseES256), cInt(-1), cInt(1), cInt(-2), cBytes(pb[1:33]), cInt(-3), cBytes(pb[33:65]))
}

func authDataFor(rpID string, flags byte, count uint32, attested []byte) []byte {
	h := sha256.Sum256([]byte(rpID))
	b := append(h[:], flags)
	b = binary.BigEndian.AppendUint32(b, count)
	return append(b, attested...)
}

func clientData(typ string, ch []byte, origin string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": b64u.EncodeToString(ch), "origin": origin, "crossOrigin": false})
	return b
}

// create answers navigator.credentials.create().
func (a *softAuth) create(rpID, origin string, ch []byte, coseKey []byte) (cd, attObj []byte) {
	att := make([]byte, 16) // AAGUID of zeros ("none" attestation)
	att = binary.BigEndian.AppendUint16(att, uint16(len(a.id)))
	att = append(att, a.id...)
	att = append(att, coseKey...)
	ad := authDataFor(rpID, a.flags|flagAT, a.count, att)
	return clientData("webauthn.create", ch, origin), cMap(cText("fmt"), cText("none"), cText("attStmt"), cMap(), cText("authData"), cBytes(ad))
}

// get answers navigator.credentials.get().
func (a *softAuth) get(rpID, origin string, ch []byte) assertion {
	a.count++
	ad := authDataFor(rpID, a.flags, a.count, nil)
	cd := clientData("webauthn.get", ch, origin)
	h := sha256.Sum256(cd)
	msg := append(append([]byte(nil), ad...), h[:]...)
	var sig []byte
	if a.ed != nil {
		sig = ed25519.Sign(a.ed, msg)
	} else {
		d := sha256.Sum256(msg)
		sig, _ = ecdsa.SignASN1(rand.Reader, a.ec, d[:])
	}
	return assertion{ID: b64u.EncodeToString(a.id), ClientDataJSON: b64u.EncodeToString(cd), AuthenticatorData: b64u.EncodeToString(ad),
		Signature: b64u.EncodeToString(sig), UserHandle: b64u.EncodeToString(a.user)}
}

const (
	testRPID   = "accounts.test"
	testOrigin = "http://accounts.test"
)

var (
	challengeRe = regexp.MustCompile(`data-challenge="([^"]+)"`)
	regRe       = regexp.MustCompile(`data-reg="([^"]+)"`)
	userRe      = regexp.MustCompile(`data-user="([^"]+)"`)
)

// post sends a request with the client's cookies and an Origin header.
func (f *fixture) post(c *http.Client, path, ctype, body, origin string) (*http.Response, string) {
	f.t.Helper()
	req, _ := http.NewRequest("POST", f.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", ctype)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := c.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

// openPage loads the sign-in page and returns the form values to post and the CSRF token.
func (f *fixture) openPage(c *http.Client, q url.Values) (url.Values, string) {
	f.t.Helper()
	resp, err := c.Get(f.srv.URL + "/authorize?" + q.Encode())
	if err != nil {
		f.t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	m := csrfRe.FindStringSubmatch(string(page))
	if m == nil {
		f.t.Fatalf("no csrf: %s", page)
	}
	form := url.Values{}
	for k, v := range q {
		form[k] = v
	}
	form.Set("csrf", m[1])
	return form, m[1]
}

// addPasskey signs in with the password, ticks "add a passkey", and registers a.
// It returns the register answer.
func (f *fixture) addPasskey(c *http.Client, email, pw string, a *softAuth, mutate func(cd, ao []byte) ([]byte, []byte)) (int, map[string]any) {
	f.t.Helper()
	form, _ := f.openPage(c, authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb"))
	form.Set("email", email)
	form.Set("password", pw)
	form.Set("device", "phone")
	form.Set("add_passkey", "1")
	resp, page := f.post(c, "/authorize", "application/x-www-form-urlencoded", form.Encode(), testOrigin)
	if resp.StatusCode != 200 || !strings.Contains(page, "Add a passkey") {
		f.t.Fatalf("add page: %d %s", resp.StatusCode, page)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
		f.t.Fatalf("add page CSP: %s", csp)
	}
	ch, _ := b64u.DecodeString(challengeRe.FindStringSubmatch(page)[1])
	a.user, _ = b64u.DecodeString(userRe.FindStringSubmatch(page)[1])
	reg := regRe.FindStringSubmatch(page)[1]
	cd, ao := a.create(testRPID, testOrigin, ch, a.coseKey())
	if mutate != nil {
		cd, ao = mutate(cd, ao)
	}
	body, _ := json.Marshal(map[string]string{"reg": reg, "id": b64u.EncodeToString(a.id), "client_data": b64u.EncodeToString(cd), "attestation_object": b64u.EncodeToString(ao)})
	resp, out := f.post(c, "/authorize/passkey/register", "application/json", string(body), testOrigin)
	res := map[string]any{}
	_ = json.Unmarshal([]byte(out), &res)
	return resp.StatusCode, res
}

// passkeySignIn runs the sign-in page's passkey button with a, letting mutate change the answer.
func (f *fixture) passkeySignIn(c *http.Client, a *softAuth, mutate func(ch []byte) assertion) (*http.Response, string) {
	f.t.Helper()
	f.now = f.now.Add(61 * time.Second) // a fresh per-IP rate-limit window for each attempt
	form, csrf := f.openPage(c, authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb"))
	resp, out := f.post(c, "/authorize/passkey/options", "application/json", `{"csrf":"`+csrf+`"}`, testOrigin)
	if resp.StatusCode != 200 {
		f.t.Fatalf("options: %d %s", resp.StatusCode, out)
	}
	var o struct {
		Challenge string `json:"challenge"`
		RPID      string `json:"rp_id"`
	}
	_ = json.Unmarshal([]byte(out), &o)
	if o.RPID != testRPID {
		f.t.Fatalf("rp id %q", o.RPID)
	}
	ch, _ := b64u.DecodeString(o.Challenge)
	var as assertion
	if mutate != nil {
		as = mutate(ch)
	} else {
		as = a.get(testRPID, testOrigin, ch)
	}
	j, _ := json.Marshal(as)
	form.Set("passkey", string(j))
	return f.post(c, "/authorize", "application/x-www-form-urlencoded", form.Encode(), testOrigin)
}

// setUp makes an account with its own password (MustChange cleared) and returns email and password.
func (f *fixture) setUp(email string) string {
	f.t.Helper()
	_, otp := f.createAccount(email)
	_, at := f.fullSignIn(email, otp)
	pw := "a much longer passphrase 42"
	resp, body := f.do("POST", "/v1/me/password", at, "application/json", `{"current":"`+otp+`","new":"`+pw+`"}`)
	if resp.StatusCode != 200 {
		f.t.Fatalf("password: %d %s", resp.StatusCode, body)
	}
	return pw
}

func TestPasskeyAddAndSignIn(t *testing.T) {
	for _, ed := range []bool{false, true} {
		f := newFixture(t, nil)
		pw := f.setUp("pk@example.org")
		a := newSoftAuth(t, ed)
		st, res := f.addPasskey(noRedirect(), "pk@example.org", pw, a, nil)
		if st != 200 || res["added"] != true || !strings.HasPrefix(res["redirect"].(string), "http://127.0.0.1:53111/cb?") {
			t.Fatalf("register (ed=%v): %d %v", ed, st, res)
		}
		// The code from the add page works like any sign-in.
		loc, _ := url.Parse(res["redirect"].(string))
		if st, out := f.tokenCall(url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "client_id": {"p2p-ai-ide"},
			"redirect_uri": {"http://127.0.0.1:53111/cb"}, "code_verifier": {verifier}}); st != 200 {
			t.Fatalf("token after add: %d %v", st, out)
		}
		resp, body := f.passkeySignIn(noRedirect(), a, nil)
		if resp.StatusCode != 303 || !strings.Contains(resp.Header.Get("Location"), "code=") {
			t.Fatalf("passkey sign-in (ed=%v): %d %s", ed, resp.StatusCode, body)
		}
		if !strings.Contains(f.logs.String(), `"event":"passkey_added"`) || !regexp.MustCompile(`"event":"sign_in","account":"[^"]+","passkey"`).MatchString(f.logs.String()) {
			t.Fatalf("audit: %s", f.logs.String())
		}
	}
}

func TestPasskeySignInAttacks(t *testing.T) {
	f := newFixture(t, nil)
	pw := f.setUp("pk@example.org")
	a := newSoftAuth(t, false)
	if st, res := f.addPasskey(noRedirect(), "pk@example.org", pw, a, nil); st != 200 || res["added"] != true {
		t.Fatalf("register: %d %v", st, res)
	}
	refused := func(name string, mutate func(ch []byte) assertion) {
		t.Helper()
		resp, body := f.passkeySignIn(noRedirect(), a, mutate)
		if resp.StatusCode == 303 {
			t.Fatalf("%s: signed in", name)
		}
		if strings.Contains(body, "signature") || strings.Contains(body, "sign_count") {
			t.Fatalf("%s: the page says which check failed: %s", name, body)
		}
	}
	refused("phishing origin", func(ch []byte) assertion { return a.get(testRPID, "https://accounts-test.evil.example", ch) })
	refused("other RP ID", func(ch []byte) assertion { return a.get("evil.example", testOrigin, ch) })
	refused("foreign challenge", func(ch []byte) assertion { return a.get(testRPID, testOrigin, newChallenge()) })
	refused("no user verification", func(ch []byte) assertion {
		a.flags = flagUP
		defer func() { a.flags = flagUP | flagUV }()
		return a.get(testRPID, testOrigin, ch)
	})
	refused("wrong user handle", func(ch []byte) assertion {
		as := a.get(testRPID, testOrigin, ch)
		as.UserHandle = b64u.EncodeToString([]byte("acct_someoneelse"))
		return as
	})
	refused("bad signature", func(ch []byte) assertion {
		as := a.get(testRPID, testOrigin, ch)
		sig, _ := b64u.DecodeString(as.Signature)
		sig[len(sig)-1] ^= 1
		as.Signature = b64u.EncodeToString(sig)
		return as
	})
	refused("unknown credential", func(ch []byte) assertion { return newSoftAuth(t, false).get(testRPID, testOrigin, ch) })
	// A good sign-in moves the stored counter to 11; a clone whose counter is behind it is refused.
	a.count = 10
	if resp, _ := f.passkeySignIn(noRedirect(), a, nil); resp.StatusCode != 303 {
		t.Fatalf("good sign-in refused: %d", resp.StatusCode)
	}
	refused("cloned authenticator", func(ch []byte) assertion {
		a.count = 3
		return a.get(testRPID, testOrigin, ch)
	})
	a.count = 100
	// Replay: the same answer twice. The second has no live challenge.
	c := noRedirect()
	var saved assertion
	if resp, _ := f.passkeySignIn(c, a, func(ch []byte) assertion { saved = a.get(testRPID, testOrigin, ch); return saved }); resp.StatusCode != 303 {
		t.Fatalf("good sign-in refused: %d", resp.StatusCode)
	}
	form, _ := f.openPage(c, authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb"))
	j, _ := json.Marshal(saved)
	form.Set("passkey", string(j))
	if resp, _ := f.post(c, "/authorize", "application/x-www-form-urlencoded", form.Encode(), testOrigin); resp.StatusCode == 303 {
		t.Fatal("replayed answer signed in")
	}
	// The options route needs the page's CSRF cookie and value, and this origin.
	c2 := noRedirect()
	_, csrf := f.openPage(c2, authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb"))
	if resp, _ := f.post(c2, "/authorize/passkey/options", "application/json", `{"csrf":"wrong"}`, testOrigin); resp.StatusCode != 403 {
		t.Fatalf("options with a wrong csrf: %d", resp.StatusCode)
	}
	if resp, _ := f.post(c2, "/authorize/passkey/options", "application/json", `{"csrf":"`+csrf+`"}`, "https://evil.example"); resp.StatusCode != 403 {
		t.Fatalf("options from another origin: %d", resp.StatusCode)
	}
	// A disabled account cannot sign in with its passkey.
	var id string
	for _, acct := range f.h.S.List() {
		id = acct.ID
	}
	if resp, _ := f.do("POST", "/v1/admin/accounts/"+id+"/disable", adminKey, "", ""); resp.StatusCode != 200 {
		t.Fatalf("disable: %d", resp.StatusCode)
	}
	if resp, _ := f.passkeySignIn(noRedirect(), a, nil); resp.StatusCode == 303 {
		t.Fatal("disabled account signed in with a passkey")
	}
}

func TestPasskeyRegistrationAttacks(t *testing.T) {
	f := newFixture(t, nil)
	pw := f.setUp("pk@example.org")
	notAdded := func(name string, a *softAuth, mutate func(cd, ao []byte) ([]byte, []byte)) {
		t.Helper()
		st, res := f.addPasskey(noRedirect(), "pk@example.org", pw, a, mutate)
		// The person still goes on to the app (they proved the password), but nothing is stored.
		if st != 200 || res["added"] != false || res["redirect"] == nil {
			t.Fatalf("%s: %d %v", name, st, res)
		}
	}
	a := newSoftAuth(t, false)
	notAdded("phishing origin", a, func(cd, ao []byte) ([]byte, []byte) {
		var m map[string]any
		_ = json.Unmarshal(cd, &m)
		m["origin"] = "https://evil.example"
		cd, _ = json.Marshal(m)
		return cd, ao
	})
	notAdded("wrong ceremony type", a, func(cd, ao []byte) ([]byte, []byte) {
		return []byte(strings.Replace(string(cd), "webauthn.create", "webauthn.get", 1)), ao
	})
	notAdded("other RP ID", a, func(cd, ao []byte) ([]byte, []byte) {
		ch := regexp.MustCompile(`"challenge":"([^"]+)"`).FindStringSubmatch(string(cd))[1]
		raw, _ := b64u.DecodeString(ch)
		return a.create("evil.example", testOrigin, raw, a.coseKey())
	})
	notAdded("no user verification", a, func(cd, ao []byte) ([]byte, []byte) {
		ch := regexp.MustCompile(`"challenge":"([^"]+)"`).FindStringSubmatch(string(cd))[1]
		raw, _ := b64u.DecodeString(ch)
		a.flags = flagUP
		defer func() { a.flags = flagUP | flagUV }()
		return a.create(testRPID, testOrigin, raw, a.coseKey())
	})
	weak, _ := rsa.GenerateKey(rand.Reader, 2048)
	notAdded("RSA 2048", a, func(cd, ao []byte) ([]byte, []byte) {
		ch := regexp.MustCompile(`"challenge":"([^"]+)"`).FindStringSubmatch(string(cd))[1]
		raw, _ := b64u.DecodeString(ch)
		k := cMap(cInt(1), cInt(3), cInt(3), cInt(coseRS256), cInt(-1), cBytes(weak.N.Bytes()), cInt(-2), cBytes(big.NewInt(int64(weak.E)).Bytes()))
		return a.create(testRPID, testOrigin, raw, k)
	})
	notAdded("point not on the curve", a, func(cd, ao []byte) ([]byte, []byte) {
		ch := regexp.MustCompile(`"challenge":"([^"]+)"`).FindStringSubmatch(string(cd))[1]
		raw, _ := b64u.DecodeString(ch)
		x := make([]byte, 32)
		x[31] = 1
		k := cMap(cInt(1), cInt(2), cInt(3), cInt(coseES256), cInt(-1), cInt(1), cInt(-2), cBytes(x), cInt(-3), cBytes(x))
		return a.create(testRPID, testOrigin, raw, k)
	})
	notAdded("damaged attestation object", a, func(cd, ao []byte) ([]byte, []byte) { return cd, ao[:len(ao)-5] })
	if n := len(f.h.S.Passkeys(f.h.S.List()[0].ID)); n != 0 {
		t.Fatalf("%d passkeys stored after refused registrations", n)
	}
	// The same credential cannot be registered by two accounts.
	if st, res := f.addPasskey(noRedirect(), "pk@example.org", pw, a, nil); st != 200 || res["added"] != true {
		t.Fatalf("good register: %d %v", st, res)
	}
	pw2 := f.setUp("other@example.org")
	if st, res := f.addPasskey(noRedirect(), "other@example.org", pw2, a, nil); res["added"] != false {
		t.Fatalf("credential added to a second account: %d %v", st, res)
	}
	// Register and skip need the add cookie, the matching value and this origin.
	c := noRedirect()
	form, _ := f.openPage(c, authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb"))
	form.Set("email", "pk@example.org")
	form.Set("password", pw)
	form.Set("add_passkey", "1")
	_, page := f.post(c, "/authorize", "application/x-www-form-urlencoded", form.Encode(), testOrigin)
	reg := regRe.FindStringSubmatch(page)[1]
	if resp, _ := f.post(noRedirect(), "/authorize/passkey/skip", "application/x-www-form-urlencoded", "reg="+reg, testOrigin); resp.StatusCode != 403 {
		t.Fatalf("skip without the cookie: %d", resp.StatusCode)
	}
	if resp, _ := f.post(c, "/authorize/passkey/skip", "application/x-www-form-urlencoded", "reg="+reg, "https://evil.example"); resp.StatusCode != 403 {
		t.Fatalf("skip from another origin: %d", resp.StatusCode)
	}
	resp, _ := f.post(c, "/authorize/passkey/skip", "application/x-www-form-urlencoded", "reg="+reg, testOrigin)
	if resp.StatusCode != 303 || !strings.Contains(resp.Header.Get("Location"), "code=") {
		t.Fatalf("skip: %d", resp.StatusCode)
	}
	if resp, _ := f.post(c, "/authorize/passkey/skip", "application/x-www-form-urlencoded", "reg="+reg, testOrigin); resp.StatusCode == 303 {
		t.Fatal("skip worked twice")
	}
}

func TestPasskeyAccountAPIAndStore(t *testing.T) {
	f := newFixture(t, nil)
	pw := f.setUp("pk@example.org")
	a := newSoftAuth(t, true)
	if st, res := f.addPasskey(noRedirect(), "pk@example.org", pw, a, nil); res["added"] != true {
		t.Fatalf("register: %d %v", st, res)
	}
	_, at := f.fullSignIn("pk@example.org", pw)
	resp, body := f.do("GET", "/v1/me/passkeys", at, "", "")
	var list struct {
		Passkeys []map[string]any `json:"passkeys"`
	}
	_ = json.Unmarshal([]byte(body), &list)
	if resp.StatusCode != 200 || len(list.Passkeys) != 1 || list.Passkeys[0]["name"] != "phone" || strings.Contains(body, "public_key") {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	if _, me := f.do("GET", "/v1/me", at, "", ""); !strings.Contains(me, `"passkeys":1`) {
		t.Fatalf("me: %s", me)
	}
	// The state file keeps the passkey; it signs in after a restart.
	st2, err := OpenStore(f.dir)
	if err != nil || len(st2.byCred) != 1 {
		t.Fatalf("reload: %v", err)
	}
	// Another account's token cannot remove it.
	pw2 := f.setUp("other@example.org")
	_, at2 := f.fullSignIn("other@example.org", pw2)
	id := list.Passkeys[0]["id"].(string)
	if resp, _ := f.do("DELETE", "/v1/me/passkeys/"+id, at2, "", ""); resp.StatusCode != 404 {
		t.Fatalf("delete by another account: %d", resp.StatusCode)
	}
	if resp, _ := f.do("DELETE", "/v1/me/passkeys/"+id, at, "", ""); resp.StatusCode != 200 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if resp, _ := f.passkeySignIn(noRedirect(), a, nil); resp.StatusCode == 303 {
		t.Fatal("removed passkey still signs in")
	}
	// The page script is served, and the sign-in page CSP allows only this service's script.
	resp, js := f.do("GET", "/static/passkey.js", "", "", "")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") || strings.Contains(js, "eval(") || strings.Contains(js, "innerHTML") {
		t.Fatalf("script: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	pg, _ := noRedirect().Get(f.srv.URL + "/authorize?" + authQuery("p2p-ai-ide", "http://127.0.0.1:53111/cb").Encode())
	pg.Body.Close()
	if csp := pg.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
		t.Fatalf("sign-in CSP: %s", csp)
	}
	// Browsers send "Origin: null" on a form POST from a no-referrer page, which the Origin check
	// refuses; the sign-in page therefore uses same-origin (found by the browser test).
	if rp := pg.Header.Get("Referrer-Policy"); rp != "same-origin" {
		t.Fatalf("sign-in Referrer-Policy: %q", rp)
	}
}

func TestPasskeyDamagedStateRefused(t *testing.T) {
	f := newFixture(t, nil)
	pw := f.setUp("pk@example.org")
	if _, res := f.addPasskey(noRedirect(), "pk@example.org", pw, newSoftAuth(t, false), nil); res["added"] != true {
		t.Fatal("register failed")
	}
	path := filepath.Join(f.dir, "accounts.json")
	orig, _ := os.ReadFile(path)
	for name, edit := range map[string]func(string) string{
		"bad key": func(s string) string {
			return regexp.MustCompile(`"public_key": "[^"]+"`).ReplaceAllString(s, `"public_key": "AAAA"`)
		},
		"weak alg": func(s string) string { return strings.Replace(s, `"alg": -7`, `"alg": -257`, 1) },
		"short id": func(s string) string {
			return regexp.MustCompile(`"id": "[A-Za-z0-9_-]{40,}"`).ReplaceAllString(s, `"id": "AAAA"`)
		},
		"unknown field": func(s string) string { return strings.Replace(s, `"sign_count"`, `"x": 1, "sign_count"`, 1) },
	} {
		if err := writeFileAtomic(path, []byte(edit(string(orig)))); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(f.dir); err == nil {
			t.Fatalf("%s: damaged passkey accepted", name)
		}
	}
}

func TestCBORHostileInput(t *testing.T) {
	// Deep nesting, huge lengths, indefinite lengths and random bytes never panic or allocate wildly.
	deep := []byte{}
	for i := 0; i < 20; i++ {
		deep = append(deep, 0x81)
	}
	for _, b := range [][]byte{deep, {0x5b, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, {0x5f}, {0xbf}, {0xa2, 0x01}, {0xa2, 0x01, 0x01, 0x01, 0x01}, {0xfb}, {0xc0, 0x01}} {
		if _, _, err := cborDecode(b); err == nil {
			t.Fatalf("% x decoded", b)
		}
	}
	buf := make([]byte, 64)
	for i := 0; i < 20000; i++ {
		_, _ = rand.Read(buf)
		_, _, _ = cborDecode(buf)
		_, _ = verifyRegistration(buf[:16], buf, buf, buf[:32], rpParams{RPID: testRPID, Origin: testOrigin})
	}
	var _ crypto.PublicKey
}

func FuzzCBOR(f *testing.F) {
	f.Add([]byte{0xa1, 0x01, 0x02})
	f.Fuzz(func(t *testing.T, b []byte) { _, _, _ = cborDecode(b) })
}
