// builtin_test.go tests the built-in tools node's start checks (package builtin, ADR-037 P3b): the peer id is stable
// for a data folder, the key is owner-only, and bad options start nothing (fail closed, CWE-20). Attaching to a real
// gateway is tested in the gateway (internal/gateway/gateway_sandbox_test.go).
package builtin

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestPeerIDIsStableAndKeyOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "node")
	a, err := PeerID(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PeerID(dir)
	if err != nil || a != b || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(a) {
		t.Fatalf("peer id %q then %q (%v)", a, b, err)
	}
	st, err := os.Stat(KeyFile(dir))
	// Windows has no POSIX modes (Go reports 0666 for NTFS files; access there is by ACL), so the owner-only mode is
	// checked on Unix only, where the key file must not be readable by group or others (CWE-732).
	if err != nil || (runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0) {
		t.Fatalf("key file mode %v (%v)", st.Mode(), err)
	}
	if _, err := PeerID("relative/dir"); err == nil {
		t.Fatal("relative data folder accepted")
	}
}

func TestStartRefusesBadOptions(t *testing.T) {
	good := Options{Name: "gw-sandbox", GatewayURL: "http://127.0.0.1:1", GatewayID: "gw",
		GatewayPublicKeyHex: strings.Repeat("ab", 32), EnrollToken: strings.Repeat("t", 24),
		DataDir: t.TempDir(), SandboxSocket: "/run/p2p-sandbox/sandbox.sock"}
	for name, mutate := range map[string]func(*Options){
		"bad name":     func(o *Options) { o.Name = "bad name" },
		"no socket":    func(o *Options) { o.SandboxSocket = "" },
		"bad url":      func(o *Options) { o.GatewayURL = "ftp://x" },
		"bad key":      func(o *Options) { o.GatewayPublicKeyHex = "zz" },
		"short token":  func(o *Options) { o.EnrollToken = "short" },
		"relative dir": func(o *Options) { o.DataDir = "data" },
	} {
		o := good
		mutate(&o)
		if n, err := Start(o); err == nil {
			n.Stop()
			t.Fatalf("%s: started", name)
		}
	}
	n, err := Start(good)
	if err != nil {
		t.Fatal(err)
	}
	n.Stop()
	n.Stop() // safe twice
}
