package sandbox

// codex_linux_test.go -- portable tests of the codex-linux backend's argument building and helper path
// checks (codex_linux.go, native.go). Real-helper tests are in codex_linux_run_test.go.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Codex helper gets the runner's own options first and the job only after "--" (CWE-88).
func TestCodexLinuxArgv(t *testing.T) {
	r := &Runner{NativeReads: []string{"/opt/pack"}, JobMemoryMB: 512, NativeBackend: BackendCodexLinux,
		NativeExtra: []string{"--accept-unfixed-bwrap"}, NativeBox: "/x/p2p-codexbox-linux", ConfineExe: "/x/p2p-codexbox-linux"}
	got := strings.Join(r.nativeArgv("/w/j", "/usr/bin/env", []string{"env", "--accept-unfixed-bwrap"}), " ")
	want := "p2p-codexbox-linux exec --accept-unfixed-bwrap --workspace /w/j --read /opt/pack --mem-mb 512 -- /usr/bin/env env --accept-unfixed-bwrap"
	if got != want {
		t.Fatalf("argv:\n got %q\nwant %q", got, want)
	}
	if r.Confinement() != BackendCodexLinux {
		t.Fatalf("confinement %q", r.Confinement())
	}
	r.NativeBackend = ""
	if r.Confinement() != BackendLinuxNative {
		t.Fatalf("native confinement %q", r.Confinement())
	}
}

func TestCheckHelperPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	d := t.TempDir()
	good := filepath.Join(d, CodexLinuxHelperName)
	if err := os.WriteFile(good, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckHelperPath(good, CodexLinuxHelperName); err != nil {
		t.Fatalf("good: %v", err)
	}
	if err := os.Chmod(good, 0o775); err != nil {
		t.Fatal(err)
	}
	if CheckHelperPath(good, CodexLinuxHelperName) == nil {
		t.Fatal("group-writable helper accepted")
	}
	for _, bad := range []string{"p2p-codexbox-linux", d + "/../x/" + CodexLinuxHelperName, filepath.Join(d, "p2p-nativebox"),
		filepath.Join(d, "missing", CodexLinuxHelperName), d} {
		if CheckHelperPath(bad, CodexLinuxHelperName) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
