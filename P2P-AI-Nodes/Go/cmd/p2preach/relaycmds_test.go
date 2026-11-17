package main

// relaycmds_test.go: the relay, serve and dial subcommands end to end on loopback (ADR-026 phase 1), plus their
// argument checks. The relay's throwaway certificate names 127.0.0.1, so --allow-private-relay is used; a
// deployment uses a public host name and no such flag.

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/reach"
)

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// writeCert writes a self-signed certificate for 127.0.0.1 and its key; it returns the cert and key paths (the cert is also the CA).
func writeCert(t *testing.T, dir string) (string, string) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kd, _ := x509.MarshalECPrivateKey(k)
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	_ = os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	_ = os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o600)
	return cert, key
}

func TestRelayServeDialEndToEnd(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeCert(t, dir)
	seed := make([]byte, 32)
	_, _ = rand.Read(seed)
	keyFile := filepath.Join(dir, "discovery-key")
	_ = os.WriteFile(keyFile, []byte(hex.EncodeToString(seed)), 0o600)
	id := reach.GatewayIDOf(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))

	echo, _ := net.Listen("tcp", "127.0.0.1:0")
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	rp, dp := freePort(t), freePort(t)
	relayURL := "https://127.0.0.1:" + strconv.Itoa(rp) + "/"
	go runArgs("relay", "--listen", "127.0.0.1:"+strconv.Itoa(rp), "--name", "127.0.0.1", "--cert", cert, "--key", key)
	time.Sleep(200 * time.Millisecond)
	go runArgs("serve", "--relay", relayURL, "--key-file", keyFile, "--forward", "8090="+echo.Addr().String(),
		"--ca", cert, "--allow-private-relay")
	go runArgs("dial", "--relay", relayURL, "--to", reach.RelayName(id)+":8090", "--listen", "127.0.0.1:"+strconv.Itoa(dp),
		"--ca", cert, "--allow-private-relay")
	var lastErr error
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(dp), time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = io.WriteString(c, "hello through the relay")
		b := make([]byte, 23)
		_, err = io.ReadFull(c, b)
		c.Close()
		if err == nil && string(b) == "hello through the relay" {
			return
		}
		lastErr = err
	}
	t.Fatalf("no echo through relay, serve and dial: %v", lastErr)
}

func TestRelayCommandArguments(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeCert(t, dir)
	loose := filepath.Join(dir, "loose-key")
	_ = os.WriteFile(loose, []byte(strings.Repeat("ab", 32)), 0o644)
	id := strings.Repeat("ab", 20)
	for _, args := range [][]string{
		{"relay", "--cert", cert, "--key", key},                                   // no name
		{"relay", "--name", "Bad_Name", "--cert", cert, "--key", key},             // not a host name
		{"relay", "--name", id + reach.ReachSuffix, "--cert", cert, "--key", key}, // a relay name
		{"relay", "--name", "r.example.org", "--cert", cert, "--key", cert},       // key is not a key
		{"relay", "--name", "r.example.org", "--cert", cert, "--key", key, "--max-gateways", "0"},
		{"serve", "--relay", "http://r.example.org/", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://127.0.0.1/", "--key-file", loose, "--forward", "1=a:1"},     // private without flag
		{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "1=a:1"}, // mode 0644 key
		{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "0=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "1=a"},
		{"serve", "--relay", "https://r.example.org/", "--connect", "r2.example.org", "--key-file", loose, "--forward", "1=a:1"}, // no port
		{"serve", "--relay", "https://r.example.org/", "--connect", "127.0.0.1:8443", "--key-file", loose, "--forward", "1=a:1"}, // private without flag
		{"serve", "--relay", "https://r.example.org/", "--connect", "a b:8443", "--key-file", loose, "--forward", "1=a:1"},
		{"dial", "--relay", "https://r.example.org/", "--to", "example.org:443"},
		{"dial", "--relay", "https://r.example.org/", "--to", reach.RelayName(id) + ":8090", "--listen", "0.0.0.0:18090"},
		{"dial", "--relay", "", "--to", reach.RelayName(id) + ":8090"},
		{"dial", "--relay", "https://a.org/,https://b.org/,https://c.org/,https://d.org/,https://e.org/", "--to", reach.RelayName(id) + ":1"},
	} {
		if code, _, _ := runArgs(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	allow := filepath.Join(dir, "allow")
	_ = os.WriteFile(allow, []byte("# ids\n"+id+"\nnot-an-id\n"), 0o600)
	if _, err := loadAllowIDs(allow); err == nil {
		t.Error("bad allow-list line accepted")
	}
	_ = os.WriteFile(allow, []byte("# ids\n"+id+" # gateway A\n"), 0o600)
	if m, err := loadAllowIDs(allow); err != nil || !m[id] {
		t.Errorf("allow-list: %v %v", m, err)
	}
}

func TestKeygen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "reach-key")
	code, out1, _ := runArgs("keygen", "--out", p)
	if code != 0 {
		t.Fatalf("keygen: %d", code)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	lines := strings.Fields(out1)
	if len(lines) != 2 || lines[1] != reach.RelayName(lines[0]) {
		t.Fatalf("output %q", out1)
	}
	// A second run reads the same key and prints the same id (never overwrites, CWE-59).
	if code, out2, _ := runArgs("keygen", "--out", p); code != 0 || out2 != out1 {
		t.Errorf("second run: %d %q", code, out2)
	}
	_ = os.Chmod(p, 0o644)
	if code, _, _ := runArgs("keygen", "--out", p); code != 1 {
		t.Error("a group-readable key was accepted")
	}
	if code, _, _ := runArgs("keygen"); code != 2 {
		t.Error("keygen without --out accepted")
	}
}
