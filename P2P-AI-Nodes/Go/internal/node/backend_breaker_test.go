package node

// backend_breaker_test.go -- an unreachable backend makes every backend call fail at once until a probe reaches it
// again (backend_breaker.go). Security: bounded waits on a dead backend (NIST SC-5, CWE-400).

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBackendBreakerFailsFastAndRecovers(t *testing.T) {
	old := breakerProbeEvery.Load()
	breakerProbeEvery.Store(int64(50 * time.Millisecond))
	t.Cleanup(func() { breakerProbeEvery.Store(old) })

	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"models":[]}`)) })
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"version":"x"}`)) })
	srv := httptest.NewServer(mux)
	addr := srv.Listener.Addr().String()
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.Tags(); err != nil || o.Down() {
		t.Fatalf("live backend: err %v, down %v", err, o.Down())
	}

	srv.Close() // the backend is gone
	if _, err := o.Tags(); err == nil {
		t.Fatal("a call to a closed backend succeeded")
	}
	if !o.Down() {
		t.Fatal("the breaker did not open after a transport error")
	}
	start := time.Now()
	if _, err := o.Ps(); !errors.Is(err, errBackendDown) {
		t.Fatalf("open breaker: err %v, want errBackendDown", err)
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("an open breaker still waited %s", d)
	}

	// The backend comes back on the same address: the probe closes the breaker.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("cannot listen on %s again: %v", addr, err)
	}
	back := &http.Server{Handler: mux}
	go func() { _ = back.Serve(ln) }()
	t.Cleanup(func() { _ = back.Close() })
	deadline := time.Now().Add(5 * time.Second)
	for o.Down() {
		if time.Now().After(deadline) {
			t.Fatal("the breaker did not close after the backend came back")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := o.Tags(); err != nil {
		t.Fatalf("after recovery: %v", err)
	}
}

// An HTTP error from a live backend is an answer, not an outage: the breaker stays closed.
func TestBackendBreakerIgnoresHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.Tags(); err == nil {
		t.Fatal("want the 500 as an error")
	}
	if o.Down() {
		t.Fatal("an HTTP 500 opened the breaker")
	}
}

// An address the NODE-SPEC 10.1 policy refused is a configuration (or DNS rebinding) problem, not an outage: the
// caller sees the policy error itself and the breaker stays closed (as in the Python, TypeScript, Rust and C++ nodes).
func TestBackendBreakerIgnoresPolicyRefusals(t *testing.T) {
	c := &Client{base: "http://backend.test:11434", hc: &http.Client{Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, policyErr("ollama_url resolved to an address the node policy does not allow")
		},
	}}}
	withBreaker(c, &Client{})
	if _, err := c.doCtx(context.Background(), "GET", "/api/tags", nil, nil); !errors.Is(err, ErrPolicy) {
		t.Fatalf("err %v, want the policy error", err)
	}
	if c.breaker.open() {
		t.Fatal("a policy refusal opened the breaker")
	}
}
