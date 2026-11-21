package main

// stunscmds_test.go: P2P-AI-Stuns registration (ADR-032 phase 4): the signed body matches the registry's format,
// bad settings fail closed, the registry's answer is reduced to a safe code, redirects are not followed and the
// register loop keeps trying after a refusal.

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testSeed is a fixed TEST-ONLY seed, so the canonical form and signature are reproducible.
const testSeed = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func writeKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "stuns.seed")
	if err := os.WriteFile(p, []byte(testSeed), 0o600); err != nil {
		t.Fatal(err)
	}
	seed, _ := hex.DecodeString(testSeed)
	return p, ed25519.NewKeyFromSeed(seed)
}

func TestStunsRegistrationFormat(t *testing.T) {
	_, key := writeKey(t)
	body := signStunsRegistration(key, "stun1.example.org", 3478, 1700000000)
	var d map[string]any
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// The registry refuses any other field set (verifyRegistration in master/registry/src/stuns.ts).
	if got := strings.Join(keys, ","); got != "expires_at,host,issued_at,kind,port,public_key,seq,sig,v" {
		t.Fatalf("fields %s", got)
	}
	pub := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	want := `{"expires_at":1700000900,"host":"stun1.example.org","issued_at":1700000000,"kind":"stuns_register","port":3478,"public_key":"` + pub + `","seq":1700000000,"v":1}`
	r := stunsRegistration{Host: "stun1.example.org", Port: 3478, PublicKey: pub, Seq: 1700000000, IssuedAt: 1700000000, ExpiresAt: 1700000900}
	if r.canonical() != want {
		t.Fatalf("canonical\n%s\nwant\n%s", r.canonical(), want)
	}
	sig, err := base64.StdEncoding.DecodeString(d["sig"].(string))
	if err != nil || !ed25519.Verify(key.Public().(ed25519.PublicKey), []byte(stunsRegPrefix+want), sig) {
		t.Fatal("signature does not verify over prefix + canonical JSON")
	}
	// SECURITY: the body never carries the seed.
	if strings.Contains(string(body), testSeed) {
		t.Fatal("seed in body")
	}
}

func TestValidStunsHost(t *testing.T) {
	for h, ok := range map[string]bool{
		"stun1.example.org": true, "203.0.113.7": true, "a": true,
		"": false, "Stun.example.org": false, "stun.example.org:3478": false, "999.1.1.1": false, "1.2.3": false,
		"-a.example.org": false, "a..b": false, "[::1]": false, "::1": false, "a b": false, strings.Repeat("a", 254): false,
	} {
		if validStunsHost(h) != ok {
			t.Errorf("%q: want %v", h, ok)
		}
	}
}

func TestStunsBadArguments(t *testing.T) {
	keyFile, _ := writeKey(t)
	for _, name := range []string{"STUNS_PUBLIC_HOST", "STUNS_PUBLIC_PORT", "STUNS_KEY_FILE", "STUNS_REGISTRY_URL", "STUNS_ALLOW_HTTP", "STUNS_INTERVAL_S", "STUNS_CA_FILE", "STUNS_CREATE_KEY", "STUNS_LISTEN"} {
		t.Setenv(name, "")
	}
	ok := []string{"--public-host", "stun.example.org", "--key-file", keyFile}
	for _, a := range [][]string{
		{"stuns-register"}, // no registry
		append([]string{"stuns-register", "--registry", "http://registry.example.org"}, ok...),       // http without --allow-http
		append([]string{"stuns-register", "--registry", "https://u:p@registry.example.org"}, ok...),  // credentials
		append([]string{"stuns-register", "--registry", "https://registry.example.org/?x=1"}, ok...), // query
		append([]string{"stuns-register", "--registry", "ftp://registry.example.org"}, ok...),        // scheme
		{"stuns-register", "--registry", "https://r.example.org", "--public-host", "BAD_host", "--key-file", keyFile},
		{"stuns-register", "--registry", "https://r.example.org", "--public-host", "s.example.org", "--public-port", "70000", "--key-file", keyFile},
		{"stuns-register", "--registry", "https://r.example.org", "--public-host", "s.example.org"},                                 // no key
		{"stuns-register", "--registry", "https://r.example.org", "--public-host", "s.example.org", "--key-file", "/nonexistent/k"}, // missing key, no --create-key
		{"stuns", "--interval", "30"},
		{"stuns", "--interval", "601"},
		{"stuns", "--per-source", "0"},
		{"stuns", "extra"},
	} {
		if code, _, _ := runArgs(a...); code != 2 {
			t.Errorf("%v: exit %d, want 2", a, code)
		}
	}
	// SECURITY: a key file readable by others is refused (CWE-732). Windows has no POSIX modes (an ACL protects the
	// file there, internal/reach), so this check runs on the other systems only.
	if runtime.GOOS != "windows" {
		loose := filepath.Join(t.TempDir(), "loose.seed")
		_ = os.WriteFile(loose, []byte(testSeed), 0o644)
		if code, _, _ := runArgs("stuns-register", "--registry", "https://r.example.org", "--public-host", "s.example.org", "--key-file", loose); code != 2 {
			t.Errorf("group/world-readable key accepted: exit %d", code)
		}
	}
	// The environment is read when no flag is given (the container image's way).
	t.Setenv("STUNS_INTERVAL_S", "5")
	if code, _, _ := runArgs("stuns"); code != 2 {
		t.Errorf("STUNS_INTERVAL_S=5 accepted: exit %d", code)
	}
}

// fakeRegistry answers like the registry: it checks the path, content type and field set, then replies `status`.
func fakeRegistry(t *testing.T, status int, answer string, got *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/stuns/register" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, `{"error":"not_found"}`, 404)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var d map[string]any
		if json.Unmarshal(b, &d) != nil || d["kind"] != "stuns_register" {
			http.Error(w, `{"error":"malformed"}`, 400)
			return
		}
		got.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
}

// caFileOf writes the test server's certificate as a PEM CA file.
func caFileOf(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ca.pem")
	_ = os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600)
	return p
}

func TestStunsRegisterAgainstRegistry(t *testing.T) {
	keyFile, _ := writeKey(t)
	var n atomic.Int32
	ok := fakeRegistry(t, 200, `{"ok":true}`, &n)
	defer ok.Close()
	code, out, errs := runArgs("stuns-register", "--registry", ok.URL, "--ca", caFileOf(t, ok), "--public-host", "stun.example.org", "--key-file", keyFile)
	if code != 0 || !strings.Contains(out, "status 200") || n.Load() != 1 {
		t.Fatalf("exit %d out %q err %q calls %d", code, out, errs, n.Load())
	}
	// Without --ca the test CA is not trusted: verified TLS, nothing sent (NIST SC-8).
	if code, _, _ := runArgs("stuns-register", "--registry", ok.URL, "--public-host", "stun.example.org", "--key-file", keyFile); code != 1 || n.Load() != 1 {
		t.Fatalf("unverified TLS: exit %d calls %d", code, n.Load())
	}
	// A refusal: exit 1 and only the machine code is printed; anything else becomes "unknown" (CWE-117).
	bad := fakeRegistry(t, 422, `{"error":"probe_failed"}`, &n)
	defer bad.Close()
	if code, out, _ := runArgs("stuns-register", "--registry", bad.URL, "--ca", caFileOf(t, bad), "--public-host", "stun.example.org", "--key-file", keyFile); code != 1 || !strings.Contains(out, "status 422 probe_failed") {
		t.Fatalf("refusal: exit %d out %q", code, out)
	}
	evil := fakeRegistry(t, 400, `{"error":"x\nFAKE LOG LINE"}`, &n)
	defer evil.Close()
	if _, out, _ := runArgs("stuns-register", "--registry", evil.URL, "--ca", caFileOf(t, evil), "--public-host", "stun.example.org", "--key-file", keyFile); strings.Contains(out, "FAKE") || !strings.Contains(out, "unknown") {
		t.Fatalf("answer echoed: %q", out)
	}
}

func TestStunsRegisterNoRedirect(t *testing.T) {
	keyFile, _ := writeKey(t)
	var n atomic.Int32
	target := fakeRegistry(t, 200, `{"ok":true}`, &n)
	defer target.Close()
	redir := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/v1/stuns/register", http.StatusTemporaryRedirect)
	}))
	defer redir.Close()
	code, out, _ := runArgs("stuns-register", "--registry", redir.URL, "--ca", caFileOf(t, redir), "--public-host", "stun.example.org", "--key-file", keyFile)
	if code != 1 || !strings.Contains(out, "status 307") || n.Load() != 0 {
		t.Fatalf("redirect followed: exit %d out %q calls %d", code, out, n.Load())
	}
}

func TestStunsCreateKey(t *testing.T) {
	var n atomic.Int32
	srv := fakeRegistry(t, 200, `{"ok":true}`, &n)
	defer srv.Close()
	p := filepath.Join(t.TempDir(), "new.seed")
	if code, _, errs := runArgs("stuns-register", "--registry", srv.URL, "--ca", caFileOf(t, srv), "--public-host", "stun.example.org", "--key-file", p, "--create-key"); code != 0 || !strings.Contains(errs, "created a new Stuns key") {
		t.Fatalf("exit %d err %q", code, errs)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	// Windows reports POSIX modes only approximately (0666 for any writable file), so the mode is checked elsewhere.
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v", st.Mode())
	}
}

func TestStunsLoopRetriesAndStops(t *testing.T) {
	_, key := writeKey(t)
	var n atomic.Int32
	srv := fakeRegistry(t, 429, `{"error":"probe_busy"}`, &n)
	defer srv.Close()
	u, _ := registryEndpoint(srv.URL, false)
	c := stunsConfig{host: "stun.example.org", port: 3478, key: key, register: u, client: srv.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	var log strings.Builder
	done := make(chan struct{})
	go func() { stunsLoop(ctx, c, 60*time.Second, &logWriter{&log}); close(done) }()
	<-done
	// Start after 2 s, then retries after 5 s: two tries within 9 s although the interval is 60 s.
	if n.Load() < 2 {
		t.Fatalf("tries %d, want at least 2 (backoff retry)", n.Load())
	}
	if !strings.Contains(log.String(), "refused, status 429 probe_busy") {
		t.Fatalf("log %q", log.String())
	}
}

// logWriter is a goroutine-safe enough sink for the loop's log in this test (one writer).
type logWriter struct{ b *strings.Builder }

func (w *logWriter) Write(p []byte) (int, error) { return w.b.Write(p) }
