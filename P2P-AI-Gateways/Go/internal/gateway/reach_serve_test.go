package gateway

// reach_serve_test.go: tests of the in-process connectivity agent (ADR-026 phase 6, reach_serve.go). A real relay
// (reachagent.NewRelay) runs on loopback; the gateway's own agent registers with the discovery key and forwards only
// its node port, and a dialer reaches the gateway's TLS server through the relay by its relay name. Every refusal
// of validReachServeConfig is covered.

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/reachagent"
)

// rsCert makes a self-signed P-256 leaf for the names / IPs and a pool that trusts it.
func rsCert(t *testing.T, dns []string, ips []net.IP) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "reach-serve test"}, DNSNames: dns,
		IPAddresses: ips, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}, pool
}

func rsBase(t *testing.T) Config {
	c := DefaultConfig()
	c.TLSCert, c.TLSKey = "cert.pem", "key.pem" // only presence is checked here
	c.DiscoveryKeyFile = filepath.Join(t.TempDir(), "discovery.key")
	c.NodeListen = "0.0.0.0:8090"
	c.ReachServe, c.ReachServeRelay = "on", "https://relay.example.org"
	return c
}

func TestReachServeConfigValidation(t *testing.T) {
	cases := []struct {
		name string
		mod  func(c *Config)
		ok   bool
	}{
		{"defaults off", func(c *Config) { c.ReachServe = "off" }, true},
		{"relay", func(c *Config) {}, true},
		{"bad switch", func(c *Config) { c.ReachServe = "yes" }, false},
		{"no tls", func(c *Config) { c.TLSCert = "" }, false},
		{"no key file", func(c *Config) { c.DiscoveryKeyFile = "" }, false},
		{"own key file", func(c *Config) { c.DiscoveryKeyFile, c.ReachServeKeyFile = "", "reach.key" }, true},
		{"http relay", func(c *Config) { c.ReachServeRelay = "http://relay.example.org" }, false},
		{"private relay", func(c *Config) { c.ReachServeRelay = "https://10.1.2.3" }, false},
		{"private relay allowed", func(c *Config) { c.ReachServeRelay, c.ReachServeAllowPrivate = "https://10.1.2.3", "on" }, true},
		{"relay is a relay name", func(c *Config) { c.ReachServeRelay = "https://" + strings.Repeat("a", 40) + ".reach.p2p-ai.invalid" }, false},
		{"nothing to reach through", func(c *Config) { c.ReachServeRelay = "" }, false},
		{"rendezvous only with stun", func(c *Config) {
			c.ReachServeRelay, c.ReachServeRendezvous, c.ReachServeSTUN = "", []string{"https://rv.example.org"}, []string{"stun.example.org:3478"}
		}, true},
		{"rendezvous only, no stun", func(c *Config) { c.ReachServeRelay, c.ReachServeRendezvous = "", []string{"https://rv.example.org"} }, false},
		{"rendezvous, punch off", func(c *Config) { c.ReachServeRendezvous, c.ReachServePunch = []string{"https://rv.example.org"}, "off" }, false},
		{"five rendezvous", func(c *Config) {
			c.ReachServeRendezvous = []string{"https://a.example", "https://b.example", "https://c.example", "https://d.example", "https://e.example"}
		}, false},
		{"punch tcp", func(c *Config) { c.ReachServePunchTCP = "on" }, true},
		{"punch tcp without punch", func(c *Config) { c.ReachServePunchTCP, c.ReachServePunch = "on", "off" }, false},
		{"portmap router", func(c *Config) { c.ReachServePortMap = "192.168.1.1" }, true},
		{"portmap public router", func(c *Config) { c.ReachServePortMap = "8.8.8.8" }, false},
		{"portmap without punch", func(c *Config) { c.ReachServePortMap, c.ReachServePunch = "auto", "off" }, false},
		{"bad punch switch", func(c *Config) { c.ReachServePunch = "true" }, false},
		{"bad stun", func(c *Config) { c.ReachServeSTUN = []string{"stun.example.org"} }, false},
		{"bad punch bind", func(c *Config) { c.ReachServePunchBind = "nowhere" }, false},
		{"max conns", func(c *Config) { c.ReachServeMaxConns = 0 }, false},
		{"missing ca file", func(c *Config) { c.ReachServeCAFile = filepath.Join(t.TempDir(), "none.pem") }, false},
		{"no node port", func(c *Config) { c.NodeListen = "" }, false},
		{"api only", func(c *Config) { c.NodeListen, c.ReachServeAPI = "", "on" }, true},
		{"api and node same port", func(c *Config) { c.Listen, c.ReachServeAPI = "0.0.0.0:8090", "on" }, false},
	}
	for _, tc := range cases {
		c := rsBase(t)
		tc.mod(&c)
		s, err := validReachServeConfig(&c)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", tc.name, err, tc.ok)
		}
		if err == nil && s != nil {
			for port, target := range s.tun.Forward {
				// SECURITY: only loopback targets for an every-address listener (CWE-441).
				if !strings.HasPrefix(target, "127.0.0.1:") || port < 1 {
					t.Errorf("%s: forward %d -> %s", tc.name, port, target)
				}
			}
		}
	}
	if _, target, _ := loopbackTarget("[::]:8090"); target != "127.0.0.1:8090" {
		t.Fatalf("every-address IPv6 listener: %s", target)
	}
	if _, target, _ := loopbackTarget("10.0.0.5:8090"); target != "10.0.0.5:8090" {
		t.Fatalf("specific listener: %s", target)
	}
}

// TestReachServeEndToEnd: the gateway's own agent registers at a loopback relay with the discovery key, and a dialer
// reaches the gateway's node port by its relay name through that relay; TLS of the gateway runs end to end; a port
// that is not forwarded is refused by the relay path.
func TestReachServeEndToEnd(t *testing.T) {
	relayCert, relayPool := rsCert(t, nil, []net.IP{net.ParseIP("127.0.0.1")})
	relay, err := reachagent.NewRelay(reachagent.RelayConfig{Name: "127.0.0.1", TLS: &tls.Config{Certificates: []tls.Certificate{relayCert}},
		ConnectTimeout: 2 * time.Second, Logf: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = relay.Serve(ctx, ln) }()

	// The discovery key decides the relay name (and the advert's gateway id).
	keyFile := filepath.Join(t.TempDir(), "discovery.key")
	seed := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(seed)
	if err := os.WriteFile(keyFile, []byte(hex.EncodeToString(seed)), 0o600); err != nil {
		t.Fatal(err)
	}
	id := reachagent.GatewayIDOf(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	name := reachagent.RelayName(id)

	// Stand-in for the gateway's node listener: a TLS server with a certificate for the relay name.
	gwCert, gwPool := rsCert(t, []string{name}, nil)
	node := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "node port "+r.URL.Path)
	}))
	node.TLS = &tls.Config{Certificates: []tls.Certificate{gwCert}}
	node.StartTLS()
	defer node.Close()

	cfg := DefaultConfig()
	cfg.TLSCert, cfg.TLSKey, cfg.DiscoveryKeyFile = "cert.pem", "key.pem", keyFile
	cfg.NodeListen = node.Listener.Addr().String()
	_, nodePort, _ := net.SplitHostPort(cfg.NodeListen)
	cfg.ReachServe, cfg.ReachServeRelay, cfg.ReachServeAllowPrivate, cfg.ReachServePunch = "on", "https://"+ln.Addr().String(), "on", "off"
	caFile := filepath.Join(t.TempDir(), "relay-ca.pem")
	writePEMCert(t, caFile, relayCert.Certificate[0])
	cfg.ReachServeCAFile = caFile
	g := &Gateway{Cfg: cfg, stop: make(chan struct{})}
	if err := g.startReachServe(); err != nil {
		t.Fatal(err)
	}
	defer close(g.stop)
	deadline := time.Now().Add(5 * time.Second)
	for !relay.Registered(id) {
		if time.Now().After(deadline) {
			t.Fatal("the in-process agent did not register at the relay")
		}
		time.Sleep(20 * time.Millisecond)
	}
	d := &reachagent.Dialer{Relays: []reachagent.RelayEndpoint{{Addr: ln.Addr().String(), Name: "127.0.0.1"}}, RootCAs: relayPool, Timeout: 3 * time.Second}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext:     func(ctx context.Context, _, addr string) (net.Conn, error) { return d.DialContext(ctx, addr) },
		TLSClientConfig: &tls.Config{RootCAs: gwPool, MinVersion: tls.VersionTLS12}}}
	resp, err := client.Get("https://" + name + ":" + nodePort + "/v1/node/hello")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "node port /v1/node/hello" {
		t.Fatalf("answer: %q", body)
	}
	// SECURITY: only the node port is forwarded; another port of the same gateway is refused (CWE-441).
	if _, err := client.Get("https://" + name + ":1/"); err == nil {
		t.Fatal("a port that is not forwarded was reachable")
	}
}

func writePEMCert(t *testing.T, path string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
}
