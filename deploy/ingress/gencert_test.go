package main

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGenerateLocalCAProducesVerifiableServerCertificate(t *testing.T) {
	dir := t.TempDir()
	if err := generateLocalCA(dir, "localhost,127.0.0.1,my-host.lan", 30, time.Now()); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "server", "tls.crt"), filepath.Join(dir, "server", "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	caPEM, _ := os.ReadFile(filepath.Join(dir, "ca", "ca.pem"))
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("ca.pem not parsed")
	}
	for _, host := range []string{"localhost", "127.0.0.1", "my-host.lan"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: host}); err != nil {
			t.Errorf("verify %s: %v", host, err)
		}
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "evil.example"}); err == nil {
		t.Error("certificate must not verify for an unlisted name")
	}
	// The CA may sign servers but not sub-CAs, and the leaf is server-auth only.
	if len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth || leaf.IsCA {
		t.Errorf("leaf usages wrong: %v ca=%v", leaf.ExtKeyUsage, leaf.IsCA)
	}
	for _, k := range []string{"ca/ca.key", "server/tls.key"} {
		if st, err := os.Stat(filepath.Join(dir, k)); err != nil || st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s must be owner-only: %v %v", k, st, err)
		}
	}
	// A second run must not overwrite anything.
	if err := generateLocalCA(dir, "localhost", 30, time.Now()); err == nil {
		t.Error("second run overwrote existing files")
	}
}

func TestGenerateLocalCARejectsBadInput(t *testing.T) {
	for _, names := range []string{"", ",", "bad name", "a..b", "-x", "../etc", "ok;rm"} {
		if err := generateLocalCA(t.TempDir(), names, 30, time.Now()); err == nil {
			t.Errorf("names %q accepted", names)
		}
	}
	for _, days := range []int{0, -1, 398} {
		if err := generateLocalCA(t.TempDir(), "localhost", days, time.Now()); err == nil {
			t.Errorf("days %d accepted", days)
		}
	}
}
