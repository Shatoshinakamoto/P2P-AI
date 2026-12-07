package main

// relaycmds_test.go: the relay, serve and dial subcommands end to end on loopback (ADR-026 phase 1), plus their
// argument checks. The relay's throwaway certificate names 127.0.0.1, so --allow-private-relay is used; a
// deployment uses a public host name and no such flag.

import (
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
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/reach"
)

func freePort(t *testing.T) int {
	// The relay command also takes its port on UDP (STUN). Windows reserves blocks of about 100 ports per protocol
	// (excluded port ranges, e.g. Hyper-V) and hands out ephemeral ports in sequence, so a free TCP port may be refused
	// for UDP (PC run r8g). A random number below the dynamic range (20000-49151) that binds on both is used instead.
	t.Helper()
	var last error
	for try := 0; try < 64; try++ {
		n, err := rand.Int(rand.Reader, big.NewInt(49152-20000))
		if err != nil {
			t.Fatal(err)
		}
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(20000+int(n.Int64())))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			last = err
			continue
		}
		pc, err := net.ListenPacket("udp", addr)
		_ = ln.Close()
		if err != nil {
			last = err
			continue
		}
		_ = pc.Close()
		return 20000 + int(n.Int64())
	}
	t.Fatal(last)
	return 0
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

// runArgsBounded runs the command like runArgs but gives up after d, so an argument case that wrongly starts a
// long-running command fails the test with a message instead of hanging the package until the go test timeout.
// The abandoned command keeps running in its goroutine until the test binary exits.
func runArgsBounded(t *testing.T, d time.Duration, args ...string) int {
	t.Helper()
	done := make(chan int, 1)
	go func() { code, _, _ := runArgs(args...); done <- code }()
	select {
	case code := <-done:
		return code
	case <-time.After(d):
		t.Errorf("%v: still running after %v (it should have been refused)", args, d)
		return -1
	}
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
	secret, short := filepath.Join(dir, "turn-secret"), filepath.Join(dir, "turn-short")
	_ = os.WriteFile(secret, []byte("test-only-turn-shared-secret-0123456789"), 0o600)
	_ = os.WriteFile(short, []byte("short"), 0o600)
	cases := [][]string{
		{"relay", "--cert", cert, "--key", key},                                   // no name
		{"relay", "--name", "Bad_Name", "--cert", cert, "--key", key},             // not a host name
		{"relay", "--name", id + reach.ReachSuffix, "--cert", cert, "--key", key}, // a relay name
		{"relay", "--name", "r.example.org", "--cert", cert, "--key", cert},       // key is not a key
		{"relay", "--name", "r.example.org", "--cert", cert, "--key", key, "--max-gateways", "0"},
		{"serve", "--relay", "http://r.example.org/", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://127.0.0.1/", "--key-file", loose, "--forward", "1=a:1"}, // private without flag
		{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "0=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "1=a"},
		{"serve", "--relay", "https://r.example.org/", "--connect", "r2.example.org", "--key-file", loose, "--forward", "1=a:1"}, // no port
		{"serve", "--relay", "https://r.example.org/", "--connect", "127.0.0.1:8443", "--key-file", loose, "--forward", "1=a:1"}, // private without flag
		{"serve", "--relay", "https://r.example.org/", "--connect", "a b:8443", "--key-file", loose, "--forward", "1=a:1"},
		{"dial", "--relay", "https://r.example.org/", "--to", "example.org:443"},
		{"dial", "--relay", "https://r.example.org/", "--to", reach.RelayName(id) + ":8090", "--listen", "0.0.0.0:18090"},
		{"dial", "--relay", "", "--to", reach.RelayName(id) + ":8090"},
		{"dial", "--relay", "https://a.org/,https://b.org/,https://c.org/,https://d.org/,https://e.org/", "--to", reach.RelayName(id) + ":1"},
		// phase 3b: rendezvous and STUN flags
		{"serve", "--rendezvous", "http://h.example.org/", "--stun", "s.example.org:3478", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--rendezvous", "https://127.0.0.1/", "--stun", "s.example.org:3478", "--key-file", loose, "--forward", "1=a:1"}, // private without flag
		{"serve", "--rendezvous", "https://h.example.org/", "--key-file", loose, "--forward", "1=a:1"},                             // no relay and no STUN
		{"serve", "--rendezvous", "https://h.example.org/", "--stun", "s.example.org:3478", "--punch=false", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--rendezvous", "https://h.example.org/", "--stun", "s.example.org:3478", "--connect", "r.example.org:1", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--stun", "s.example.org", "--key-file", loose, "--forward", "1=a:1"}, // no port
		{"serve", "--relay", "https://r.example.org/", "--stun", "a:1,b:1,c:1,d:1,e:1", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--rendezvous", "https://a.org/,https://b.org/,https://c.org/,https://d.org/,https://e.org/", "--key-file", loose, "--forward", "1=a:1"},
		// phase 4: --portmap takes off, auto or a private IPv4 router only, and needs --punch
		{"serve", "--relay", "https://r.example.org/", "--portmap", "8.8.8.8", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--portmap", "on", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--portmap", "192.168.1.1", "--punch=false", "--key-file", loose, "--forward", "1=a:1"},
		// phase 4b: --punch-tcp needs --punch
		{"serve", "--relay", "https://r.example.org/", "--punch-tcp", "--punch=false", "--key-file", loose, "--forward", "1=a:1"},
		// phase 7: TURN flags (URL syntax, secret file, lifetime, allow-lists, need --punch)
		{"serve", "--relay", "https://r.example.org/", "--turn", "stun:t.example.org", "--turn-secret-file", secret, "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--key-file", loose, "--forward", "1=a:1"},                              // no secret
		{"serve", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--turn-secret-file", short, "--key-file", loose, "--forward", "1=a:1"}, // short secret
		{"serve", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--turn-secret-file", secret, "--turn-ttl", "30s", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--turn-secret-file", secret, "--punch=false", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--turn-secret-file", secret, "--turn-lend-allow", "0.0.0.0/0", "--key-file", loose, "--forward", "1=a:1"},
		{"serve", "--relay", "https://r.example.org/", "--turn-lend", "--key-file", loose, "--forward", "1=a:1"},                                     // lend without TURN
		{"serve", "--relay", "https://r.example.org/", "--turn-peers", "--turn-peer-allow", "10.0.0.1/8", "--key-file", loose, "--forward", "1=a:1"}, // not canonical
		{"serve", "--relay", "https://r.example.org/", "--turn-peers", "--punch=false", "--key-file", loose, "--forward", "1=a:1"},
		{"dial", "--relay", "https://r.example.org/", "--turn-borrow", "--punch=false", "--to", reach.RelayName(id) + ":8090"},
		{"dial", "--relay", "https://r.example.org/", "--turn", "turn:t.example.org", "--to", reach.RelayName(id) + ":8090"}, // no secret
		{"dial", "--relay", "https://r.example.org/", "--turn-secret-file", secret, "--to", reach.RelayName(id) + ":8090"},   // secret without URL
		{"dial", "--rendezvous", "https://h.example.org/", "--to", reach.RelayName(id) + ":8090"},                            // no STUN
		{"dial", "--rendezvous", "https://h.example.org/", "--stun", "s.example.org:3478", "--punch=false", "--to", reach.RelayName(id) + ":8090"},
		{"dial", "--rendezvous", "https://h.example.org/x?y=1", "--stun", "s.example.org:3478", "--to", reach.RelayName(id) + ":8090"},
		{"rendezvous", "--key", key},
		{"rendezvous", "--cert", cert, "--key", cert},
		{"rendezvous", "--cert", cert, "--key", key, "--host", "Bad_Host"},
		{"rendezvous", "--cert", cert, "--key", key, "--host", "h.example.org:0"},
		{"rendezvous", "--cert", cert, "--key", key, "--host", id + reach.ReachSuffix},
		{"rendezvous", "--cert", cert, "--key", key, "--max-gateways", "0"},
		{"rendezvous", "--cert", cert, "--key", key, "--connects-per-min", "601"},
	}
	// SECURITY: a group-readable key is refused where POSIX modes exist (CWE-732). Windows has no such modes (the
	// key's ACL protects it there), so on Windows this key loads and serve would start for real; the case is POSIX-only.
	if runtime.GOOS != "windows" {
		cases = append(cases, []string{"serve", "--relay", "https://r.example.org/", "--key-file", loose, "--forward", "1=a:1"})
	}
	for _, args := range cases {
		if code := runArgsBounded(t, 15*time.Second, args...); code != 2 {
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
	// Windows reports no POSIX modes (Go shows 0666 or 0444), so the owner-only mode is checked on POSIX only.
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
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
	if runtime.GOOS != "windows" {
		_ = os.Chmod(p, 0o644)
		if code, _, _ := runArgs("keygen", "--out", p); code != 1 {
			t.Error("a group-readable key was accepted")
		}
	}
	if code, _, _ := runArgs("keygen"); code != 2 {
		t.Error("keygen without --out accepted")
	}
}

// TestRendezvousCommandServes starts the standalone rendezvous on loopback and checks that it speaks the protocol
// over TLS: an unsigned registration is refused and an unknown inbox token is unauthorized (fail closed).
func TestRendezvousCommandServes(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeCert(t, dir)
	port := freePort(t)
	go func() {
		_, _, _ = runArgs("rendezvous", "--cert", cert, "--key", key, "--listen", "127.0.0.1:"+strconv.Itoa(port))
	}()
	roots, err := reach.LoadCAFile(cert)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	base := "https://127.0.0.1:" + strconv.Itoa(port)
	var resp *http.Response
	for i := 0; i < 50; i++ {
		if resp, err = c.Post(base+"/v1/reach/register", "application/json", strings.NewReader(`{"v":1}`)); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad registration: %d, want 400", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, base+"/v1/reach/inbox", nil)
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("0", 64))
	if resp, err = c.Do(req); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unknown token: %d, want 401", resp.StatusCode)
	}
	// SECURITY: TLS 1.1 is refused (NIST SC-8).
	old := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MaxVersion: tls.VersionTLS11}}}
	if r, err := old.Get(base + "/v1/reach/inbox"); err == nil {
		r.Body.Close()
		t.Error("TLS 1.1 accepted")
	}
}
