package node

// Tests for the gateway_proxy setting (config.go ParseConfig, httpc.go ParseGatewayProxy and NewGatewayClient;
// NODE-SPEC 10). In the all-in-one stack's remote mode the node has no route out of the stack; its gateway
// connection goes as a CONNECT tunnel through the stack's gateway relay (p2pegress mode gateway).
//
// Security checks: only http://host:port is accepted (no credentials in clear, CWE-522), the relay is allowed
// only with an https gateway so it sees TLS bytes and never the session token (CWE-319), discovery auto cannot
// use it (CWE-636), and the client tunnels to the gateway with certificate checks still on (CWE-295).

import (
	"bufio"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseGatewayProxy(t *testing.T) {
	for _, ok := range []string{"http://gateway-relay:3128", "http://10.0.0.5:8080", "http://[fd00::5]:3128", "http://relay:1/"} {
		u, err := ParseGatewayProxy(ok)
		if err != nil {
			t.Errorf("%q refused: %v", ok, err)
			continue
		}
		if u.Path != "" || u.Scheme != "http" {
			t.Errorf("%q parsed as %v", ok, u)
		}
	}
	for _, bad := range []string{
		"", "gateway-relay:3128", "https://relay:3128", "socks5://relay:1080", "http://user:pw@relay:3128",
		"http://relay", "http://relay:0", "http://relay:65536", "http://relay:abc", "http://relay:3128/x",
		"http://relay:3128?a=1", "http://relay:3128#f", "http://:3128",
	} {
		if _, err := ParseGatewayProxy(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseConfigGatewayProxyRules(t *testing.T) {
	key := strings.Repeat("a", 64)
	fixed := func(gw, proxy string) string {
		return `{"node_name":"n","gateway_url":"` + gw + `","gateway_id":"g","gateway_public_key_hex":"` + key +
			`","gateway_proxy":"` + proxy + `"}`
	}
	c, err := ParseConfig([]byte(fixed("https://gw.example.org:8443", "http://gateway-relay:3128")))
	if err != nil {
		t.Fatalf("valid relay config refused: %v", err)
	}
	if c.GatewayProxy != "http://gateway-relay:3128" {
		t.Fatalf("gateway_proxy = %q", c.GatewayProxy)
	}
	if _, err := ParseConfig([]byte(fixed("http://127.0.0.1:8080", ""))); err != nil {
		t.Fatalf("a config without the relay changed behaviour: %v", err)
	}
	bad := map[string]string{
		"plain http gateway":   fixed("http://gw.example.org:8080", "http://gateway-relay:3128"),
		"https relay":          fixed("https://gw.example.org:8443", "https://gateway-relay:3128"),
		"relay with password":  fixed("https://gw.example.org:8443", "http://u:p@gateway-relay:3128"),
		"relay without a port": fixed("https://gw.example.org:8443", "http://gateway-relay"),
		"discovery auto": `{"node_name":"n","discovery":"auto","gateway_proxy":"http://gateway-relay:3128",` +
			`"discovery_directories":["https://dir.example.org"]}`,
	}
	for name, raw := range bad {
		// Each case must fail on the relay rule itself, not on some other part of the config.
		if _, err := ParseConfig([]byte(raw)); err == nil || !strings.Contains(err.Error(), "gateway_proxy") {
			t.Errorf("%s: err = %v, want a gateway_proxy error", name, err)
		}
	}
}

// connectProxy is a minimal CONNECT relay that records each target and splices to it.
type connectProxy struct {
	ln      net.Listener
	mu      sync.Mutex
	targets []string
}

func newConnectProxy(t *testing.T) *connectProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &connectProxy{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(c)
		}
	}()
	return p
}

func (p *connectProxy) serve(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil || req.Method != http.MethodConnect {
		_, _ = io.WriteString(c, "HTTP/1.1 405 Method Not Allowed\r\n\r\n")
		return
	}
	p.mu.Lock()
	p.targets = append(p.targets, req.Host)
	p.mu.Unlock()
	up, err := net.DialTimeout("tcp", req.Host, 5*time.Second)
	if err != nil {
		_, _ = io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer up.Close()
	_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, br); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
	<-done
}

func (p *connectProxy) seen() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.targets...)
}

func TestGatewayClientTunnelsThroughTheRelay(t *testing.T) {
	gw := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"path":"` + r.URL.Path + `"}`))
	}))
	defer gw.Close()
	ca := filepath.Join(t.TempDir(), "gw-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: gw.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	proxy := newConnectProxy(t)
	c, err := NewGatewayClient(gw.URL, TLSConfig{CAFile: ca}, 5*time.Second, "http://"+proxy.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.JSON("GET", "/v1/node/ping", nil, nil)
	if err != nil {
		t.Fatalf("request through the relay: %v", err)
	}
	if out["ok"] != true || out["path"] != "/v1/node/ping" {
		t.Fatalf("reply = %v", out)
	}
	want := strings.TrimPrefix(gw.URL, "https://")
	if got := proxy.seen(); len(got) != 1 || got[0] != want {
		t.Fatalf("relay saw %v, want one CONNECT to %s", got, want)
	}

	// Certificate checks stay on through the tunnel: without the gateway's CA the request fails (CWE-295).
	strict, err := NewGatewayClient(gw.URL, TLSConfig{}, 5*time.Second, "http://"+proxy.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.JSON("GET", "/v1/node/ping", nil, nil); err == nil {
		t.Fatal("a gateway with an unknown certificate was trusted through the relay")
	}

	// No relay = a direct connection that never touches the proxy, even with HTTPS_PROXY in the environment.
	t.Setenv("HTTPS_PROXY", "http://"+proxy.ln.Addr().String())
	direct, err := NewGatewayClient(gw.URL, TLSConfig{CAFile: ca}, 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := direct.JSON("GET", "/v1/node/ping", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := proxy.seen(); len(got) != 2 {
		t.Fatalf("relay saw %d tunnels, want 2 (the direct client must not use the environment proxy)", len(got))
	}
}

func TestGatewayClientRefusesARelayForPlainHTTP(t *testing.T) {
	if _, err := NewGatewayClient("http://gw.example.org:8080", TLSConfig{}, time.Second, "http://relay:3128"); err == nil {
		t.Fatal("a relay was accepted for a plain-http gateway")
	}
	if _, err := NewGatewayClient("https://gw.example.org:8443", TLSConfig{}, time.Second, "https://relay:3128"); err == nil {
		t.Fatal("a bad relay URL was accepted")
	}
}
