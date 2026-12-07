// File: operate_test.go — tests for the "operate" scope (NR-16, docs/brainstorm/21): a gateway operator's token for a
// directory audience. Also writes the shared vector the TypeScript directory checks
// (decentralized/directory/tests/fixtures/operator-vector.json; regenerate with UPDATE_VECTOR=1).
//
// Security cases: operate never rides along by default (least privilege, NIST AC-6), is refused at the service's own
// audience, and is refused when the sign-in did not grant it (CWE-269).
package accounts

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOperateScope(t *testing.T) {
	f := newFixture(t, nil)
	id, _ := f.createAccount("op@example.org")
	a := f.h.S.Store.accounts[id]
	_, x, serr := f.h.S.NewSession(a, "p2pai-cli", "t", append(append([]string{}, DefaultScopes...), OperateScope), "127.0.0.1")
	if serr != nil {
		t.Fatal(serr)
	}
	// Default scopes at a gateway: operate is left out.
	tok, scopes, e := f.h.S.IssueAccess(x, "gw-a", nil)
	if e != nil || contains(scopes, OperateScope) {
		t.Fatalf("default token carries operate: %v %v", scopes, e)
	}
	if c, err := Verify(tok, f.h.S.publicKeys(), "http://accounts.test", "gw-a", f.now); err != nil || c.HasScope(OperateScope) {
		t.Fatalf("gateway token: %v", err)
	}
	// Asked for by name at a directory audience: issued, verifies, pairwise subject for that audience.
	tok, scopes, e = f.h.S.IssueAccess(x, "p2p-ai-directory", []string{OperateScope})
	if e != nil || len(scopes) != 1 {
		t.Fatalf("operate token: %v %v", scopes, e)
	}
	c, err := Verify(tok, f.h.S.publicKeys(), "http://accounts.test", "p2p-ai-directory", f.now)
	if err != nil || !c.HasScope(OperateScope) || c.Sub != f.h.S.Keys.PairwiseSubject(id, "p2p-ai-directory") {
		t.Fatalf("operate claims: %+v %v", c, err)
	}
	// Refused at the service's own audience.
	if _, _, e := f.h.S.IssueAccess(x, "http://accounts.test", []string{OperateScope}); e == nil || e.Code != "invalid_scope" {
		t.Fatalf("operate at the issuer: %v", e)
	}
	// Refused when the sign-in did not grant it.
	_, y, _ := f.h.S.NewSession(a, "p2pai-cli", "t", DefaultScopes, "127.0.0.1")
	if _, _, e := f.h.S.IssueAccess(y, "p2p-ai-directory", []string{OperateScope}); e == nil || e.Code != "invalid_scope" {
		t.Fatalf("operate without the grant: %v", e)
	}
}

// TestOperatorVector writes or checks the fixed vector the TypeScript directory verifies. The key comes from a fixed
// test seed (0x33 repeated), never a real key.
func TestOperatorVector(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = 0x33
	}
	k := &Keys{Signing: ed25519.NewKeyFromSeed(seed), Pairwise: make([]byte, 32)}
	pub := k.Signing.Public().(ed25519.PublicKey)
	k.KeyID = KeyIDOf(pub)
	now := time.Unix(1_800_000_000, 0)
	sign := func(c Claims) string {
		s, err := k.Sign(c)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := Claims{Iss: "https://accounts.example", Sub: k.PairwiseSubject("acct-1", "p2p-ai-directory"), Aud: "p2p-ai-directory",
		Iat: now.Unix(), Exp: now.Add(5 * time.Minute).Unix(), Jti: "j0000000000000001", Scope: OperateScope, ClientID: "p2pai-cli"}
	other := base
	other.Sub, other.Jti = k.PairwiseSubject("acct-2", "p2p-ai-directory"), "j0000000000000002"
	chat := base
	chat.Scope, chat.Jti = "chat", "j0000000000000003"
	vec := map[string]any{
		"issuer": "https://accounts.example", "audience": "p2p-ai-directory", "now": now.Unix(),
		"key": b64u.EncodeToString(pub), "kid": k.KeyID,
		"token": sign(base), "sub": base.Sub, "token_other": sign(other), "sub_other": other.Sub,
		"token_chat_only": sign(chat),
	}
	got, _ := json.MarshalIndent(vec, "", "  ")
	path := filepath.Join("..", "..", "..", "..", "decentralized", "directory", "tests", "fixtures", "operator-vector.json")
	if os.Getenv("UPDATE_VECTOR") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("vector missing (run with UPDATE_VECTOR=1): %v", err)
	}
	// A checkout made before .gitattributes pinned this file to LF can still hold CRLF on Windows; line endings
	// are not part of the vector, every other byte is still compared.
	if strings.ReplaceAll(string(want), "\r\n", "\n") != string(got)+"\n" {
		t.Fatal("operator vector changed; regenerate with UPDATE_VECTOR=1 and update the directory tests")
	}
	// The vector's tokens verify with the Go verifier itself.
	if _, err := Verify(vec["token"].(string), map[string]ed25519.PublicKey{k.KeyID: pub}, "https://accounts.example", "p2p-ai-directory", now); err != nil {
		t.Fatal(err)
	}
}

// TestOperateNeedsMultiFactor: a sign-in that asks for "operate" with a password alone is refused; with password plus
// TOTP it is issued (NIST SP 800-63B AAL2). Passkey sign-ins pass the same check through usedPasskey.
func TestOperateNeedsMultiFactor(t *testing.T) {
	f := newFixture(t, nil)
	id, otp := f.createAccount("op2@example.org")
	q := authQuery("p2pai-cli", "http://127.0.0.1:53111/cb")
	q.Set("scope", "chat operate")
	resp, body := f.signIn(noRedirect(), q, "op2@example.org", otp, "")
	if resp.StatusCode != 403 || !strings.Contains(body, "passkey or an authenticator code") {
		t.Fatalf("password-only operate sign-in: %d", resp.StatusCode)
	}
	if !strings.Contains(f.logs.String(), "operate_needs_mfa") {
		t.Fatal("refusal not audited")
	}
	// Without "operate" the same password sign-in still works.
	q2 := authQuery("p2pai-cli", "http://127.0.0.1:53111/cb")
	if resp, _ := f.signIn(noRedirect(), q2, "op2@example.org", otp, ""); resp.StatusCode != 303 {
		t.Fatalf("plain sign-in: %d", resp.StatusCode)
	}
	// With TOTP on the account, password + code gets "operate".
	sec, _ := NewTOTPSecret()
	raw, _ := b32.DecodeString(sec)
	f.h.S.Store.accounts[id].TOTP = sec
	resp, _ = f.signIn(noRedirect(), q, "op2@example.org", otp, totpCode(raw, f.now.Unix()/30))
	if resp.StatusCode != 303 {
		t.Fatalf("password + TOTP operate sign-in: %d", resp.StatusCode)
	}
}
