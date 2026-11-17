package reach

// pyinterop_test.go: interop of the Go gateway agent (relay, punch answer, QUIC server) with the Python node's own
// dialer (P2P-AI-Nodes/Python/p2pnode/reach.py and reach_quic.py, ADR-026 phase 2b). Skipped unless P2P_PY_DIALER
// names a Python interpreter that has the node's requirements and aioquic installed, for example
//
//	P2P_PY_DIALER=/path/to/venv/bin/python go test -run TestPythonDialer ./internal/reach/
//
// What it proves: the Python side speaks the relay DIAL path, the PUNCH offer, the signed answer check, QUIC with the
// gateway's self-signed Ed25519 certificate and the 2-byte stream header exactly as the Go agent expects, and the Go
// agent's logs show the punched streams. On loopback, AllowLoopback stands in for two NATs (as in punch_test.go).
// Security: only test keys and certificates in a temporary folder; no address is printed by either side (CWE-532).

import (
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPythonDialerInterop(t *testing.T) {
	py := os.Getenv("P2P_PY_DIALER")
	if py == "" {
		t.Skip("set P2P_PY_DIALER to a Python with the node requirements and aioquic")
	}
	h, _ := punchHarness(t, true)
	dir := t.TempDir()
	ca := filepath.Join(dir, "relay.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: h.leaf.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	helper, err := filepath.Abs("../../../Python/tests/reach_interop_helper.py")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(py, "-I", helper, h.relayAddr, testRelayName, ca, h.id, strconv.Itoa(h.echoPort))
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	done := make(chan struct{})
	var out []byte
	go func() { out, err = cmd.CombinedOutput(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("the Python dialer did not finish:\n%s", out)
	}
	if err != nil {
		t.Fatalf("Python dialer failed: %v\n%s\nagent and relay log:\n%s", err, out, h.logs.all())
	}
	if !strings.Contains(string(out), `"result": "pass"`) {
		t.Fatalf("Python dialer did not pass:\n%s", out)
	}
	time.Sleep(200 * time.Millisecond)
	logs := h.logs.all()
	for _, want := range []string{"reach relay kind=punch gateway=" + h.id + " outcome=ok", "reach punch kind=answer outcome=ok",
		"reach quic kind=stream port=7443 outcome=ok"} {
		if !strings.Contains(logs, want) {
			t.Errorf("agent log lacks %q:\n%s", want, logs)
		}
	}
	// SECURITY: no address in the Python side's output (CWE-532).
	if strings.Contains(string(out), "127.0.0.1") {
		t.Errorf("the Python dialer printed an address:\n%s", out)
	}
	t.Logf("Python dialer:\n%s", out)
}
