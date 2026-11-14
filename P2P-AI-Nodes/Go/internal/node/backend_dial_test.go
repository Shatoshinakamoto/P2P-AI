package node

// backend_dial_test.go -- the connect to the provider Ollama is bounded by backendDialTimeout, so a crashed
// backend fails a job within seconds and the gateway can fail over (chaos load run 2026-11-14).
//
// Security: a dead backend must not hold a job and its slots for the 30 s connect timeout (NIST SC-5, CWE-400).

import (
	"syscall"
	"testing"
	"time"
)

func TestBackendDialIsBounded(t *testing.T) {
	old := backendDialTimeout
	backendDialTimeout = 300 * time.Millisecond
	t.Cleanup(func() { backendDialTimeout = old })

	allow := func(string, string, syscall.RawConn) error { return nil }
	// TEST-NET-1 (RFC 5737) is not routed: a connect there waits for the dial timeout on most hosts; where the
	// host answers "unreachable" at once, the call is fast too, which is what the bound is for.
	c, err := newClient("http://192.0.2.1:9", TLSConfig{}, time.Minute, allow)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := c.hc.Get("http://192.0.2.1:9/api/version")
	if err == nil {
		resp.Body.Close()
		t.Fatal("connect to an unrouted address succeeded")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("connect to a dead backend took %s, want about %s", d, backendDialTimeout)
	}
}
