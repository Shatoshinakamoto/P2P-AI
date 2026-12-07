//go:build linux

package sandbox

// native_linux_test.go -- tests of the native backend (native.go) with the real p2p-nativebox.
// They run only when P2P_SANDBOX_TEST_NATIVEBOX names the helper and the test runs as a non-root
// user (the helper refuses nothing as root, but root would make the escape checks meaningless).
// Evidence: HistoryTest runs "nativebox" (docs/features/native-sandbox.md section 8).

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

var subreaperOnce bool

// nativeRunner switches r to the native backend, like cmd/p2psandbox setupNative does.
func nativeRunner(t *testing.T, r *Runner) {
	t.Helper()
	helper := os.Getenv("P2P_SANDBOX_TEST_NATIVEBOX")
	if helper == "" {
		t.Skip("P2P_SANDBOX_TEST_NATIVEBOX not set")
	}
	if os.Geteuid() == 0 {
		t.Skip("native backend tests need a non-root user")
	}
	reads, err := ParseReadRoots(os.Getenv("P2P_SANDBOX_READ_ROOTS"))
	if err != nil {
		t.Fatal(err)
	}
	if !subreaperOnce {
		if err := SetSubreaper(); err != nil {
			t.Fatal(err)
		}
		subreaperOnce = true
	}
	r.NativeBox, r.ConfineExe, r.NativeReads, r.JobMemoryMB, r.JobProcs, r.Subreaper = helper, helper, reads, 4096, 256, true
}

func TestNativeProbePasses(t *testing.T) {
	helper := os.Getenv("P2P_SANDBOX_TEST_NATIVEBOX")
	if helper == "" || os.Geteuid() == 0 {
		t.Skip("needs P2P_SANDBOX_TEST_NATIVEBOX and a non-root user")
	}
	rep, err := NativeCheck(helper, t.TempDir(), DefaultNativeReadRoots)
	if err != nil {
		t.Fatalf("probe: %v %+v", err, rep)
	}
	if len(rep.Checks) < 10 {
		t.Fatalf("too few checks: %+v", rep.Checks)
	}
}

// A job's step cannot open sockets, read beside its workspace, or leave a daemon behind.
func TestNativeJobIsConfinedAndReaped(t *testing.T) {
	r, err := NewRunner(t.TempDir(), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	nativeRunner(t, r)
	secret := r.WorkRoot + "/../native-secret.txt"
	if err := os.WriteFile(secret, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := "p2p-native-daemon-" + strings.ReplaceAll(t.Name(), "/", "-")
	job := mustJob(t, map[string]any{
		"job_id": "native-1",
		"steps": steps(
			[]string{"sh", "-c", "cat " + secret + " && echo LEAK || echo blocked"},
			[]string{"python3", "-c", "import socket\ntry:\n socket.socket()\n print('LEAK')\nexcept OSError:\n print('blocked')"},
			// Double fork + setsid: the classic way out of a process group.
			[]string{"sh", "-c", "setsid sh -c 'exec -a " + marker + " sleep 300' </dev/null >/dev/null 2>&1 & echo started"},
		),
	}, r.Limits)
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Steps[0].Stdout != "blocked\n" || ev.Steps[1].Stdout != "blocked\n" {
		t.Fatalf("confinement: %+v", ev.Steps[:2])
	}
	time.Sleep(200 * time.Millisecond)
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		b, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if strings.HasPrefix(string(b), marker) {
			t.Fatalf("a job daemon survived the job (pid %s)", e.Name())
		}
	}
}
