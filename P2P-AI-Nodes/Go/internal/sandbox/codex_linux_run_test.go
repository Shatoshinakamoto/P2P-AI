//go:build linux

package sandbox

// codex_linux_run_test.go -- tests of the codex-linux backend with the real p2p-codexbox-linux (ADR-039
// M11). They run only when P2P_SANDBOX_TEST_CODEXBOX names the helper, as a non-root user, on a
// computer with a system bubblewrap. P2P_SANDBOX_TEST_CODEX_BWRAP_UNFIXED=accept passes the opt-in
// for a distribution bubblewrap older than 0.12.0.

import (
	"context"
	"os"
	"strings"
	"testing"
)

func codexHelper(t *testing.T) (string, []string) {
	t.Helper()
	helper := os.Getenv("P2P_SANDBOX_TEST_CODEXBOX")
	if helper == "" || os.Geteuid() == 0 {
		t.Skip("needs P2P_SANDBOX_TEST_CODEXBOX and a non-root user")
	}
	var extra []string
	if os.Getenv("P2P_SANDBOX_TEST_CODEX_BWRAP_UNFIXED") == "accept" {
		extra = []string{"--accept-unfixed-bwrap"}
	}
	return helper, extra
}

func TestCodexLinuxProbePasses(t *testing.T) {
	helper, extra := codexHelper(t)
	rep, err := NativeCheck(helper, t.TempDir(), DefaultNativeReadRoots, extra...)
	if err != nil {
		t.Fatalf("probe: %v %+v", err, rep)
	}
	if rep.Backend != BackendCodexLinux || len(rep.Checks) < 9 {
		t.Fatalf("report: %+v", rep)
	}
}

// Without the opt-in an old bubblewrap is refused (fail closed); with 0.12.0+ the probe passes anyway.
func TestCodexLinuxProbeRefusesOldBwrapWithoutOptIn(t *testing.T) {
	helper, extra := codexHelper(t)
	if len(extra) == 0 {
		t.Skip("bubblewrap here is 0.12.0 or later")
	}
	rep, err := NativeCheck(helper, t.TempDir(), DefaultNativeReadRoots)
	if err == nil || !strings.Contains(err.Error(), "0.12.0") {
		t.Fatalf("old bubblewrap accepted without the opt-in: %v %+v", err, rep)
	}
}

// A step can write its workspace (including .git), but cannot read beside it, reach the network, or
// write system folders.
func TestCodexLinuxJobIsConfined(t *testing.T) {
	helper, extra := codexHelper(t)
	r, err := NewRunner(t.TempDir(), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	reads, _ := ParseReadRoots("")
	if !subreaperOnce {
		if err := SetSubreaper(); err != nil {
			t.Fatal(err)
		}
		subreaperOnce = true
	}
	r.NativeBox, r.ConfineExe, r.NativeReads, r.JobMemoryMB, r.JobProcs, r.Subreaper = helper, helper, reads, 4096, 256, true
	r.NativeBackend, r.NativeExtra = BackendCodexLinux, extra
	secret := r.WorkRoot + "/../codex-secret.txt"
	if err := os.WriteFile(secret, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	job := mustJob(t, map[string]any{
		"job_id": "codex-1",
		"steps": steps(
			[]string{"sh", "-c", "cat " + secret + " 2>/dev/null && echo LEAK || echo blocked"},
			[]string{"python3", "-c", "import socket\ntry:\n s=socket.socket(); s.settimeout(2); s.connect(('1.1.1.1',443))\n print('LEAK')\nexcept OSError:\n print('blocked')"},
			[]string{"sh", "-c", "mkdir -p .git/objects && echo ok > .git/HEAD && cat .git/HEAD"},
			[]string{"sh", "-c", "touch /usr/.codex-leak 2>/dev/null && echo LEAK || echo blocked"},
		),
	}, r.Limits)
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"blocked\n", "blocked\n", "ok\n", "blocked\n"}
	for i, w := range want {
		if ev.Steps[i].Stdout != w {
			t.Fatalf("step %d: %+v", i, ev.Steps[i])
		}
	}
	if r.Confinement() != BackendCodexLinux {
		t.Fatalf("confinement %q", r.Confinement())
	}
}
