package composebroker

// server_test.go -- the broker's socket API and its fail-closed paths against a fake engine: envelopes (signature,
// type, replay), a network that keeps a host address, an image that does not come from its registry, and clean-up
// after each refusal. SECURITY: these are the checks that run before any container of a stranger starts.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

// fakeEngine answers the Engine API calls the runner makes before a container starts.
type fakeEngine struct {
	mu          sync.Mutex
	gateway     string   // IPAM gateway of created networks ("" = none, as Engine 28+ with inhibit_ipv4)
	inhibit     string   // the inhibit_ipv4 option the network reports
	repoDigests []string // of every image
	created     []string // "network NAME" / "volume NAME" / "container NAME"
	removed     []string
	server      string
}

func (f *fakeEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	if p == "/_ping" {
		w.Header().Set("Api-Version", "1.52")
		_, _ = w.Write([]byte("OK"))
		return
	}
	p = strings.TrimPrefix(p, "/v1.47")
	js := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case p == "/version":
		js(200, map[string]string{"Version": f.server, "Os": "linux"})
	case p == "/images/create":
		_, _ = w.Write([]byte(`{"status":"Pulling"}` + "\n" + `{"status":"Downloaded"}` + "\n"))
	case strings.HasPrefix(p, "/images/") && strings.HasSuffix(p, "/json"):
		js(200, map[string]any{"Id": "sha256:" + strings.Repeat("1", 64), "RepoDigests": f.repoDigests, "Size": 1 << 20})
	case p == "/networks/create":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.created = append(f.created, "network "+body["Name"].(string))
		js(201, map[string]string{"Id": "net1"})
	case p == "/networks/net1" && r.Method == http.MethodGet:
		js(200, map[string]any{"Id": "net1", "Internal": true,
			"Options": map[string]string{"com.docker.network.bridge.inhibit_ipv4": f.inhibit},
			"IPAM":    map[string]any{"Config": []map[string]string{{"Gateway": f.gateway}}}})
	case p == "/volumes/create":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.created = append(f.created, "volume "+body["Name"].(string))
		js(201, map[string]any{})
	case p == "/containers/json":
		js(200, []any{})
	case p == "/networks" && r.Method == http.MethodGet:
		js(200, []map[string]string{{"Id": "net1"}})
	case p == "/volumes" && r.Method == http.MethodGet:
		js(200, map[string]any{"Volumes": []any{}})
	case r.Method == http.MethodDelete:
		f.removed = append(f.removed, p)
		w.WriteHeader(204)
	default:
		js(500, map[string]string{"message": "unexpected " + r.Method + " " + p})
	}
}

// startFake serves f on a Unix socket in a temporary folder and returns its path.
func startFake(t *testing.T, f *fakeEngine) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: f}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

// signer signs commands the way the gateway does (NODE-SPEC 3.1).
type signer struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newSigner(t *testing.T) *signer {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &signer{pub, priv}
}

func (s *signer) envelope(cmd map[string]any, gw string) map[string]any {
	payload, _ := json.Marshal(cmd)
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	now := time.Now().Unix()
	sig := ed25519.Sign(s.priv, node.EnvelopeBytes(gw, now, now+120, nonce, payload))
	return map[string]any{"payload_b64": base64.StdEncoding.EncodeToString(payload), "signature_hex": hex.EncodeToString(sig),
		"gateway_id": gw, "issued_at_unix": now, "expires_at_unix": now + 120, "nonce_hex": hex.EncodeToString(nonce)}
}

func post(t *testing.T, srv *Server, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/compose/test", bytes.NewReader(b)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func testCmd(id string) map[string]any {
	return map[string]any{"type": "compose_up_test", "command_id": "c1", "compose_up_test": map[string]any{
		"request_id": "ct_" + id, "timeout_s": float64(60),
		"compose": map[string]any{"services": map[string]any{"app": map[string]any{"image": "busybox:1.37"}}}}}
}

func newTestServer(t *testing.T, f *fakeEngine, s *signer) *Server {
	eng := NewEngine(startFake(t, f))
	if err := eng.Negotiate(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(NewRunner(eng, DefaultLimits()), node.NewEnvelopeVerifier("gw-test", s.pub), "none", 1)
	srv.Logf = t.Logf
	return srv
}

func errCode(out map[string]any) (string, string) {
	e, _ := out["error"].(map[string]any)
	c, _ := e["code"].(string)
	r, _ := e["reason"].(string)
	return c, r
}

func TestServerEnvelopes(t *testing.T) {
	s := newSigner(t)
	f := &fakeEngine{server: "29.0.0", inhibit: "true"}
	srv := newTestServer(t, f, s)
	other := newSigner(t)
	// SECURITY: a command signed by another key, for another gateway id, of another type, or sent twice is
	// refused before anything reaches the engine (CWE-345, CWE-294).
	if code, out := post(t, srv, map[string]any{"envelope": other.envelope(testCmd(strings.Repeat("a", 16)), "gw-test")}); code != 403 {
		t.Fatalf("other key: %d %v", code, out)
	}
	if code, out := post(t, srv, map[string]any{"envelope": s.envelope(testCmd(strings.Repeat("a", 16)), "gw-other")}); code != 403 {
		t.Fatalf("other gateway: %d %v", code, out)
	}
	wrong := testCmd(strings.Repeat("a", 16))
	wrong["type"] = "run_job"
	if code, _ := post(t, srv, map[string]any{"envelope": s.envelope(wrong, "gw-test")}); code != 400 {
		t.Fatalf("other type: %d", code)
	}
	if code, _ := post(t, srv, map[string]any{"nope": 1}); code != 400 {
		t.Fatalf("no envelope: %d", code)
	}
	if len(f.created) != 0 {
		t.Fatalf("the engine was asked for something: %v", f.created)
	}
	env := s.envelope(testCmd(strings.Repeat("b", 16)), "gw-test")
	f.repoDigests = []string{"busybox@sha256:" + strings.Repeat("ab", 32)}
	f.gateway = "172.30.0.1" // the network keeps a host address: refused below, after the pull
	if code, out := post(t, srv, map[string]any{"envelope": env}); code != 403 {
		t.Fatalf("first: %d %v", code, out)
	}
	if code, out := post(t, srv, map[string]any{"envelope": env}); code != 403 {
		t.Fatalf("replay: %d %v", code, out)
	} else if c, _ := errCode(out); c != "replay" {
		t.Fatalf("replay code %s", c)
	}
}

// TestRunnerFailsClosed: the engine made a network with a host address, or an image is not from its registry:
// the test stops before any container exists, and what was made is removed.
func TestRunnerFailsClosed(t *testing.T) {
	s := newSigner(t)
	for name, c := range map[string]struct {
		f      *fakeEngine
		reason string
	}{
		"host gateway":   {&fakeEngine{server: "29.0.0", inhibit: "true", gateway: "172.30.0.1", repoDigests: []string{"busybox@sha256:" + strings.Repeat("ab", 32)}}, "network_unsafe"},
		"no inhibit":     {&fakeEngine{server: "27.5.0", inhibit: "", repoDigests: []string{"busybox@sha256:" + strings.Repeat("ab", 32)}}, "network_unsafe"},
		"local image":    {&fakeEngine{server: "29.0.0", inhibit: "true", repoDigests: nil}, "image_origin"},
		"other registry": {&fakeEngine{server: "29.0.0", inhibit: "true", repoDigests: []string{"ghcr.io/x/busybox@sha256:" + strings.Repeat("ab", 32)}}, "image_origin"},
	} {
		f := c.f
		srv := newTestServer(t, f, s)
		code, out := post(t, srv, map[string]any{"envelope": s.envelope(testCmd(strings.Repeat("c", 16)), "gw-test")})
		gotCode, reason := errCode(out)
		if code != 403 || gotCode != "refused" || reason != c.reason {
			t.Errorf("%s: %d %s/%s", name, code, gotCode, reason)
		}
		for _, x := range f.created {
			if strings.HasPrefix(x, "container") {
				t.Errorf("%s: a container was created", name)
			}
		}
		if c.reason == "network_unsafe" && !contains(f.removed, "/networks/net1") {
			t.Errorf("%s: the unsafe network was not removed: %v", name, f.removed)
		}
	}
	// An engine older than 26.0 (CVE-2024-29018: DNS out of internal networks) runs no test.
	f := &fakeEngine{server: "25.0.3", inhibit: "true"}
	srv := newTestServer(t, f, s)
	if code, out := post(t, srv, map[string]any{"envelope": s.envelope(testCmd(strings.Repeat("d", 16)), "gw-test")}); code != 503 {
		t.Errorf("old engine: %d %v", code, out)
	}
	if info := srv.Info(); info["engine"].(map[string]any)["ok"] != false {
		t.Errorf("old engine reported ok: %v", info)
	}
}

func TestServerInfo(t *testing.T) {
	s := newSigner(t)
	f := &fakeEngine{server: "29.0.0", inhibit: "true"}
	srv := newTestServer(t, f, s)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/compose/info", nil))
	var info map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	eng, _ := info["engine"].(map[string]any)
	if rec.Code != 200 || info["network"] != "none" || eng["ok"] != true || eng["api_version"] != "1.47" {
		t.Fatalf("%d %v", rec.Code, info)
	}
	srv.Network = "direct"
	if srv.Info()["network"] != "attached" {
		t.Fatal("a broker with a network must say so")
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/other", nil))
	if rec.Code != 404 {
		t.Fatalf("other route: %d", rec.Code)
	}
}
