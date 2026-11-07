package gateway

// node_enroll_test.go -- security tests for the experimental native NODE-SPEC enrollment routes
// (/v1/node/*).
//
// Security: these routes once let any client register itself as a compute node with no
// enrollment token, so the gateway would route users' prompts to it (CWE-306 missing
// authentication, CWE-863). The tests pin the fix: routes are off by default, need the
// enrollment token when on, and the pending-enrollment table is bounded (CWE-770).

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"testing"
)

// helloBody builds a syntactically valid hello for a fresh Ed25519 identity.
func helloBody(t *testing.T) (Map, ed25519.PrivateKey, []byte, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cn := make([]byte, 32)
	if _, err := rand.Read(cn); err != nil {
		t.Fatal(err)
	}
	peer := sha256Hex(pub)[:40]
	return Map{
		"client_nonce_hex": hex.EncodeToString(cn),
		"identity":         Map{"peer_id": peer, "public_key_hex": hex.EncodeToString(pub)},
	}, priv, cn, peer
}

func TestNativeNodeRoutesOffByDefault(t *testing.T) {
	e := setup(t, nil)
	body, _, _, _ := helloBody(t)
	for _, p := range []string{"/v1/node/hello", "/v1/node/auth", "/v1/node/capabilities",
		"/v1/node/heartbeat", "/v1/node/events", "/v1/node/command_result"} {
		if got := e.call("POST", p, enroll, body).status; got != 404 {
			t.Fatalf("%s with native nodes disabled = %d, want 404", p, got)
		}
	}
}

// The original exploit: hello + auth with an attacker-chosen key and no enrollment token
// registered a routable node. It must now be refused before any state is created.
func TestNativeNodeHelloRequiresEnrollToken(t *testing.T) {
	e := setup(t, func(c *Config) { c.NativeNodes = true })
	for _, key := range []string{"", "wrong-token-0123456789"} {
		body, priv, cn, peer := helloBody(t)
		if got := e.call("POST", "/v1/node/hello", key, body).status; got != 401 {
			t.Fatalf("hello with key %q = %d, want 401", key, got)
		}
		// Even a correct signature over guessed nonces must not register anything.
		sig := ed25519.Sign(priv, authBytes(cn, make([]byte, 32), e.gw.Cfg.GatewayID))
		r := e.call("POST", "/v1/node/auth", "", Map{"peer_id": peer, "signature_hex": hex.EncodeToString(sig)})
		if r.status != 401 {
			t.Fatalf("auth after refused hello = %d, want 401", r.status)
		}
	}
	e.gw.Reg.mu.Lock()
	n := len(e.gw.Reg.Nodes)
	e.gw.Reg.mu.Unlock()
	if n != 0 {
		t.Fatalf("refused enrollment registered %d node(s)", n)
	}
}

func TestNativeNodeEnrollWithToken(t *testing.T) {
	e := setup(t, func(c *Config) { c.NativeNodes = true })
	body, priv, cn, peer := helloBody(t)
	r := e.call("POST", "/v1/node/hello", enroll, body)
	if r.status != 200 {
		t.Fatalf("hello with enrollment token = %d %s", r.status, r.text)
	}
	sn, err := hex.DecodeString(fmt.Sprint(r.json["server_nonce_hex"]))
	if err != nil || len(sn) != 32 {
		t.Fatalf("bad server nonce %v", r.json)
	}
	bad := ed25519.Sign(priv, []byte("not the transcript"))
	if got := e.call("POST", "/v1/node/auth", "", Map{"peer_id": peer, "signature_hex": hex.EncodeToString(bad)}).status; got != 401 {
		t.Fatalf("auth with wrong signature = %d, want 401", got)
	}
	sig := ed25519.Sign(priv, authBytes(cn, sn, e.gw.Cfg.GatewayID))
	if got := e.call("POST", "/v1/node/auth", "", Map{"peer_id": peer, "signature_hex": hex.EncodeToString(sig)}).status; got != 200 {
		t.Fatalf("auth with valid signature = %d", got)
	}
}

func TestNativeNodePendingTableBounded(t *testing.T) {
	e := setup(t, func(c *Config) { c.NativeNodes = true })
	nodeEnrollMu.Lock()
	saved := nodeEnrolled
	nodeEnrolled = map[string]*nodeEnrollment{}
	for i := 0; i < maxNativeEnrollments; i++ {
		nodeEnrolled[fmt.Sprintf("peer-%d", i)] = &nodeEnrollment{Created: nowFunc(), Token: "t"}
	}
	nodeEnrollMu.Unlock()
	t.Cleanup(func() { nodeEnrollMu.Lock(); nodeEnrolled = saved; nodeEnrollMu.Unlock() })
	body, _, _, _ := helloBody(t)
	if got := e.call("POST", "/v1/node/hello", enroll, body).status; got != 503 {
		t.Fatalf("hello with a full enrollment table = %d, want 503", got)
	}
}

func TestNativeNodesNeedEnrollToken(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AdminKey, cfg.SigningKey, cfg.EnrollToken, cfg.NativeNodes = adminKey, signKey, "", true
	if err := cfg.Validate(); err == nil {
		t.Fatal("GATEWAY_NATIVE_NODES without GATEWAY_ENROLL_TOKEN must be rejected")
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_ENROLL_TOKEN": enroll,
		"GATEWAY_SIGNING_KEY": signKey, "GATEWAY_NATIVE_NODES": "true"}
	c, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil || !c.NativeNodes {
		t.Fatalf("GATEWAY_NATIVE_NODES=true not parsed: %v %v", c.NativeNodes, err)
	}
}

// Regression: a valid TLS pair used to end Validate's switch early, so the checks after it
// (attachment size, workspace dir, native-node token) were skipped whenever TLS was on.
func TestValidateTLSDoesNotSkipLaterChecks(t *testing.T) {
	fixture := filepath.Join("..", "..", "..", "Rust", "tests", "fixtures")
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.TLSCert = filepath.Join(fixture, "tls-test-cert.pem")
		c.TLSKey = filepath.Join(fixture, "tls-test-key.pem")
		c.Listen = "0.0.0.0:8443"
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("valid TLS config rejected: %v", c.Validate())
	}
	for name, mutate := range map[string]func(*Config){
		"empty workspace dir":        func(c *Config) { c.WorkspaceDir = "" },
		"tiny attachment cap":        func(c *Config) { c.MaxAttachmentBytes = 1 },
		"native nodes without token": func(c *Config) { c.EnrollToken, c.NativeNodes = "", true },
	} {
		c := base()
		mutate(&c)
		if c.Validate() == nil {
			t.Fatalf("%s accepted when TLS is configured", name)
		}
	}
}
