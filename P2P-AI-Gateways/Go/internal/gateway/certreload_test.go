// certreload_test.go -- the reloading TLS certificate (certreload.go).
//
// Checks, against a real TLS listener: a renewed pair is served to new handshakes without a
// restart; a broken renewal (key that does not match) keeps the last good pair; a later good
// pair is picked up after a broken one; the first load fails closed. Certificates are throwaway
// P-256 self-signed ones made in the test (no secret leaves the temp dir).
package gateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writePair writes a fresh self-signed cert and key for 127.0.0.1 with the given CN.
func writePair(t *testing.T, certFile, keyFile, cn string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kd, _ := x509.MarshalECPrivateKey(k)
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o600); err != nil {
		t.Fatal(err)
	}
}

// servedCN does one new handshake and returns the leaf's CN. Verification is off only because
// the test reads which self-signed leaf is served (INSECURE - TEST ONLY, loopback).
func servedCN(t *testing.T, addr string) string {
	t.Helper()
	c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // test reads the served leaf
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.ConnectionState().PeerCertificates[0].Subject.CommonName
}

// bumpTimes makes sure the files' mod times differ from the previous write.
func bumpTimes(t *testing.T, files ...string) {
	t.Helper()
	ts := time.Now().Add(time.Duration(len(files)) * time.Second)
	for _, f := range files {
		if err := os.Chtimes(f, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCertReloadOnRenewal(t *testing.T) {
	old := certCheckInterval
	certCheckInterval = 0
	defer func() { certCheckInterval = old }()
	d := t.TempDir()
	crt, key := filepath.Join(d, "crt.pem"), filepath.Join(d, "key.pem")
	writePair(t, crt, key, "first")
	g := &Gateway{Cfg: Config{TLSCert: crt, TLSKey: key}}
	tc, err := g.serverTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	if tc.MinVersion != tls.VersionTLS12 {
		t.Fatalf("MinVersion = %x", tc.MinVersion)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.NotFoundHandler(), TLSConfig: tc, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	defer srv.Close()
	addr := ln.Addr().String()

	if cn := servedCN(t, addr); cn != "first" {
		t.Fatalf("served %q, want first", cn)
	}
	// Renewal: a new pair in place, picked up by the next handshake without a restart.
	writePair(t, crt, key, "second")
	bumpTimes(t, crt, key)
	if cn := servedCN(t, addr); cn != "second" {
		t.Fatalf("after renewal served %q, want second", cn)
	}
	// Broken renewal: a new cert whose key is not on disk (the key file is from "second").
	d2 := t.TempDir()
	writePair(t, crt, filepath.Join(d2, "other-key.pem"), "broken")
	bumpTimes(t, crt)
	if cn := servedCN(t, addr); cn != "second" {
		t.Fatalf("after a broken renewal served %q, want the last good pair (second)", cn)
	}
	// Garbage in the cert file is also refused.
	if err := os.WriteFile(crt, []byte("not pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	bumpTimes(t, crt)
	if cn := servedCN(t, addr); cn != "second" {
		t.Fatalf("after a garbage cert served %q, want second", cn)
	}
	// A missing file (mid-replace) keeps serving.
	_ = os.Remove(crt)
	if cn := servedCN(t, addr); cn != "second" {
		t.Fatalf("with the cert file missing served %q, want second", cn)
	}
	// The next good pair is picked up after the failures.
	writePair(t, crt, key, "third")
	bumpTimes(t, crt, key)
	if cn := servedCN(t, addr); cn != "third" {
		t.Fatalf("after recovery served %q, want third", cn)
	}
}

func TestCertReloadInterval(t *testing.T) {
	old := certCheckInterval
	certCheckInterval = time.Hour
	defer func() { certCheckInterval = old }()
	d := t.TempDir()
	crt, key := filepath.Join(d, "crt.pem"), filepath.Join(d, "key.pem")
	writePair(t, crt, key, "first")
	r, err := newCertReloader(crt, key)
	if err != nil {
		t.Fatal(err)
	}
	writePair(t, crt, key, "second")
	bumpTimes(t, crt, key)
	c, _ := r.GetCertificate(nil)
	leaf, _ := x509.ParseCertificate(c.Certificate[0])
	if leaf.Subject.CommonName != "first" {
		t.Fatalf("re-read inside the interval: %q", leaf.Subject.CommonName)
	}
	r.mu.Lock()
	r.maybeReload(time.Now().Add(2 * time.Hour))
	r.mu.Unlock()
	c, _ = r.GetCertificate(nil)
	leaf, _ = x509.ParseCertificate(c.Certificate[0])
	if leaf.Subject.CommonName != "second" {
		t.Fatalf("not reloaded after the interval: %q", leaf.Subject.CommonName)
	}
}

func TestCertReloadFirstLoadFailsClosed(t *testing.T) {
	d := t.TempDir()
	crt, key := filepath.Join(d, "crt.pem"), filepath.Join(d, "key.pem")
	if _, err := newCertReloader(crt, key); err == nil {
		t.Fatal("missing files accepted")
	}
	writePair(t, crt, filepath.Join(d, "k2.pem"), "x")
	writePair(t, filepath.Join(d, "c2.pem"), key, "y")
	if _, err := newCertReloader(crt, key); err == nil {
		t.Fatal("mismatched pair accepted")
	}
	g := &Gateway{Cfg: Config{TLSCert: crt, TLSKey: key}}
	if _, err := g.serverTLSConfig(); err == nil {
		t.Fatal("serverTLSConfig accepted a mismatched pair")
	}
	if _, err := newCertReloader("", key); err == nil {
		t.Fatal("empty cert path accepted")
	}
}
