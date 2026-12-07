//go:build windows

package sandbox

// native_windows_test.go -- end-to-end tests of the windows-mxc backend (ADR-057,
// docs/features/native-sandbox.md): the runner sends every step through p2p-nativebox.exe, which
// runs it in a Microsoft MXC ProcessContainer.
//
// They need a built p2p-nativebox.exe and Windows 11 with the native ProcessContainer API, so they
// run only when P2P_SANDBOX_TEST_NATIVEBOX_EXE names the helper (the PC batch); elsewhere they skip.
//
// Security coverage (CWE-284, NIST AC-3/AC-6/SC-7):
//   - the start-up check (CodexCheck on the nativebox helper) passes: check reports the backend,
//     a sibling file is not readable, a sibling workspace is not writable, loopback fails;
//   - a step writes its workspace but not a folder outside it nor the work root;
//   - a step cannot read a file outside its workspace (the user's files);
//   - a step cannot open a TCP connection to a port on the host's loopback;
//   - the step's exit code and output come back through the helper unchanged.
//
// Dependencies: Go standard library only.

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// mxcRunner is a runner whose steps go through the nativebox helper named by the environment.
func mxcRunner(t *testing.T) *Runner {
	t.Helper()
	helper := os.Getenv("P2P_SANDBOX_TEST_NATIVEBOX_EXE")
	if helper == "" {
		t.Skip("P2P_SANDBOX_TEST_NATIVEBOX_EXE not set (needs a built p2p-nativebox.exe and Windows 11)")
	}
	r := winRunner(t, false)
	if err := CodexCheck(helper, r.WorkRoot); err != nil {
		t.Fatalf("windows-mxc start-up check: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.ConfineExe, r.CodexHelper = exe, helper
	r.CodexHome, r.CodexProfile = os.Getenv("LOCALAPPDATA"), os.Getenv("USERPROFILE")
	return r
}

func TestMXCStepIsConfined(t *testing.T) {
	r := mxcRunner(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("mxc-secret-42"), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	res := runProbe(t, r,
		[]string{"write", "inside.txt"},
		[]string{"write", filepath.Join(outside, "new.txt")},
		[]string{"write", filepath.Join(r.WorkRoot, "planted.txt")},
		[]string{"read", secret},
		[]string{"dial", ln.Addr().String()},
	)
	if !has(res[0], "write=ok") {
		t.Fatalf("step cannot write its workspace: %q %q", res[0].Stdout, res[0].Stderr)
	}
	if !has(res[1], "write=denied") || !has(res[2], "write=denied") {
		t.Fatalf("step wrote outside its workspace: %q / %q", res[1].Stdout, res[2].Stdout)
	}
	for _, p := range []string{filepath.Join(outside, "new.txt"), filepath.Join(r.WorkRoot, "planted.txt")} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("%s exists", p)
		}
	}
	if !has(res[3], "read=denied") {
		t.Fatalf("step read a file outside its workspace: %q %q", res[3].Stdout, res[3].Stderr)
	}
	if !has(res[4], "dial=denied") {
		t.Fatalf("step reached a loopback port: %q %q", res[4].Stdout, res[4].Stderr)
	}
}

func TestMXCExitCodeAndOutputPassThrough(t *testing.T) {
	r := mxcRunner(t)
	res := runProbe(t, r, []string{"read", filepath.Join(r.WorkRoot, "does-not-exist")}, []string{"exit3"})
	if !has(res[0], "read=denied") {
		t.Fatalf("output not passed through: %q %q", res[0].Stdout, res[0].Stderr)
	}
	if res[1].ExitCode != 3 {
		t.Fatalf("exit code %d, want 3 (stderr %q)", res[1].ExitCode, res[1].Stderr)
	}
}
