package reach

// relaycert_test.go: tests of volunteer relays with a pinned self-signed certificate (relaycert.go, relayTLS pin
// mode, ParseRelayURL /pin/ paths): a gateway tunnel and a dialer reach each other through such a relay by its pinned
// URL alone, a wrong pin fails closed, the certificate and pin survive a restart, and odd URLs are refused.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParsePinnedRelayURL(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	ep, err := ParseRelayURL("https://203.0.113.7:8443/pin/"+pin, false)
	if err != nil || ep.Pin != pin || ep.Addr != "203.0.113.7:8443" || ep.Name != "203.0.113.7" {
		t.Fatalf("pinned URL: %+v %v", ep, err)
	}
	if ep, err := ParseRelayURL("https://relay.example.org/", false); err != nil || ep.Pin != "" {
		t.Fatalf("plain URL: %+v %v", ep, err)
	}
	for _, bad := range []string{
		"https://relay.example.org/pin/" + strings.Repeat("AB", 32), // upper case
		"https://relay.example.org/pin/" + pin[:62],                 // short
		"https://relay.example.org/pin/" + pin + "/x",               // extra path
		"https://relay.example.org/other",                           // any other path
		"https://relay.example.org/pin/" + pin + "?x=1",             // query
		"https://relay.example.org/pin%2F" + pin,                    // encoded slash
		"https://10.0.0.1/pin/" + pin,                               // private address
	} {
		if _, err := ParseRelayURL(bad, false); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestRelayCertPersistsAndChecksName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay")
	c1, pin1, err := LoadOrCreateRelayCert(dir, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	c2, pin2, err := LoadOrCreateRelayCert(dir, "127.0.0.1")
	if err != nil || pin1 != pin2 || string(c1.Certificate[0]) != string(c2.Certificate[0]) {
		t.Fatalf("pin changed across restarts: %s %s %v", pin1, pin2, err)
	}
	if runtime.GOOS != "windows" {
		for _, f := range []string{relayKeyFile, relayCertFile} {
			st, err := os.Stat(filepath.Join(dir, f))
			if err != nil || st.Mode().Perm() != 0o600 {
				t.Fatalf("%s mode: %v %v", f, st.Mode(), err)
			}
		}
		// SECURITY: a folder others can write is refused (CWE-732).
		open := filepath.Join(t.TempDir(), "open")
		if err := os.Mkdir(open, 0o777); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(open, 0o777)
		if _, _, err := LoadOrCreateRelayCert(open, "127.0.0.1"); err == nil {
			t.Fatal("world-writable state folder accepted")
		}
	}
	// A different name is refused instead of silently reissuing (the pin would change).
	if _, _, err := LoadOrCreateRelayCert(dir, "relay.example.org"); err == nil {
		t.Fatal("stored certificate reused for another name")
	}
	if got := PinnedRelayURL("203.0.113.7", 8443, pin1); got != "https://203.0.113.7:8443/pin/"+pin1 {
		t.Fatalf("url: %s", got)
	}
}

// TestPinnedRelayEndToEnd: a volunteer relay with a self-signed certificate carries a gateway's tunnel and a dial,
// trusted only by the pin in its URL; a dialer or tunnel with another pin fails closed (CWE-295).
func TestPinnedRelayEndToEnd(t *testing.T) {
	cert, pin, err := LoadOrCreateRelayCert(filepath.Join(t.TempDir(), "relay"), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRelay(RelayConfig{Name: "127.0.0.1", TLS: &tls.Config{Certificates: []tls.Certificate{cert}},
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
	go func() { _ = r.Serve(ctx, ln) }()
	port := ln.Addr().(*net.TCPAddr).Port
	ep, err := ParseRelayURL(PinnedRelayURL("127.0.0.1", port, pin), true)
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	id := GatewayIDOf(key.Public().(ed25519.PublicKey))
	target := echoServer(t, ctx)
	reg := make(chan struct{}, 4)
	go func() {
		_ = RunTunnel(ctx, TunnelConfig{RelayAddr: ep.Addr, RelayName: ep.Name, RelayPin: ep.Pin, Key: key,
			Forward: map[int]string{7443: target}, Logf: func(string, ...any) {}, OnRegistered: func() { reg <- struct{}{} }})
	}()
	select {
	case <-reg:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel did not register through the pinned relay")
	}
	d := &Dialer{Relays: []RelayEndpoint{ep}, Timeout: 3 * time.Second}
	c, err := d.DialGateway(ctx, id, 7443)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte("hello"))
	buf := make([]byte, 5)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "hello" {
		t.Fatalf("echo: %q %v", buf, err)
	}
	c.Close()
	// SECURITY: another pin, or no pin (CA chain) for a self-signed relay, fails closed (CWE-295).
	for _, p := range []string{strings.Repeat("00", 32), ""} {
		bad := ep
		bad.Pin = p
		d2 := &Dialer{Relays: []RelayEndpoint{bad}, Timeout: 2 * time.Second}
		if c, err := d2.DialGateway(ctx, id, 7443); err == nil {
			c.Close()
			t.Fatalf("relay trusted with pin %q", p)
		}
	}
}
