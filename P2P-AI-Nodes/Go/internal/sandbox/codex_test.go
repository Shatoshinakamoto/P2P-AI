package sandbox

// codex_test.go -- tests of the platform-independent Codex backend parts (codex.go) and of the
// backend fields in the info record (ADR-036). They run on every platform.

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildCodexRequestNarrowsToTheJob(t *testing.T) {
	env := []string{
		`PATH=C:\Windows\System32;C:\Tools\go\bin`,
		`SystemRoot=C:\Windows`, // refused by the helper: dropped
		`COMSPEC=C:\Windows\System32\cmd.exe`,
		`=C:=C:\work`, // per-drive folder entry: dropped
		`GOFLAGS=-mod=vendor`,
		`BAD-NAME=x`, // outside the helper's allow-list: dropped
		`ProgramFiles(x86)=C:\Program Files (x86)`,
	}
	raw, err := buildCodexRequest(BackendCodexElevated, `C:\p2p\work\j1`, `C:\p2p\work\j1\src`, `C:\Tools\go\bin\go.exe`,
		[]string{"go", "test", "./..."}, env, 600, 1<<17)
	if err != nil {
		t.Fatal(err)
	}
	var r codexRequest
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Backend != BackendCodexElevated || r.Origin != "model" || r.Network {
		t.Fatalf("backend/origin/network = %q/%q/%v", r.Backend, r.Origin, r.Network)
	}
	if len(r.WritableRoots) != 1 || r.WritableRoots[0] != `C:\p2p\work\j1` {
		t.Fatalf("writable roots = %v", r.WritableRoots)
	}
	if len(r.Args) != 2 || r.Args[0] != "test" || r.Program != `C:\Tools\go\bin\go.exe` {
		t.Fatalf("program/args = %q %v", r.Program, r.Args)
	}
	for _, k := range []string{"SystemRoot", "COMSPEC", "", "BAD-NAME"} {
		if _, ok := r.Env[k]; ok {
			t.Fatalf("%q forwarded", k)
		}
	}
	if r.Env["GOFLAGS"] != "-mod=vendor" || r.Env["ProgramFiles(x86)"] == "" {
		t.Fatalf("env = %v", r.Env)
	}
	if len(r.ReadRoots) != 2 || r.ReadRoots[1] != `C:\Tools\go\bin` {
		t.Fatalf("read roots = %v", r.ReadRoots)
	}
}

func TestBuildCodexRequestCapsReadRoots(t *testing.T) {
	path := "PATH="
	for i := 0; i < 40; i++ {
		path += `C:\t` + string(rune('a'+i%26)) + ";"
	}
	raw, _ := buildCodexRequest(BackendCodexElevated, `C:\w\j`, `C:\w\j`, `C:\x.exe`, []string{"x"}, []string{path}, 1, 1)
	var r codexRequest
	_ = json.Unmarshal(raw, &r)
	if len(r.ReadRoots) != codexMaxReadRoots {
		t.Fatalf("read roots = %d", len(r.ReadRoots))
	}
}

func TestInfoReportsBackendOnlyWhenSet(t *testing.T) {
	r, err := NewRunner(t.TempDir(), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Runner: r, Network: "none"}
	if _, ok := s.Info()["backend"]; ok {
		t.Fatal("a runner without a backend (Linux) must not report one")
	}
	s.Isolation, s.Backend, s.Backends = "host-os", BackendCodexElevated, []string{BackendCodexElevated}
	info := s.Info()
	if info["backend"] != BackendCodexElevated || info["isolation"] != "host-os" {
		t.Fatalf("info = %v", info)
	}
}

// TestHelperBackendByFileName: each Windows helper only ever gets its own backend name (ADR-057).
func TestHelperBackendByFileName(t *testing.T) {
	cases := map[string]string{
		`C:\p2p\bin\p2p-nativebox.exe`:    BackendWindowsMXC,
		`C:\p2p\bin\P2P-NativeBox.EXE`:    BackendWindowsMXC,
		`C:\p2p\bin\p2p-winbox-codex.exe`: BackendCodexElevated,
		`C:\p2p\p2p-nativebox.exe\x.exe`:  BackendCodexElevated,
	}
	for helper, want := range cases {
		if got := HelperBackend(helper); got != want {
			t.Errorf("HelperBackend(%q) = %q, want %q", helper, got, want)
		}
	}
	if a := helperArgs(`C:\x\p2p-nativebox.exe`); len(a) != 1 || a[0] != "run" {
		t.Errorf("nativebox args = %v", a)
	}
	if a := helperArgs(`C:\x\p2p-winbox-codex.exe`); len(a) != 0 {
		t.Errorf("codex args = %v", a)
	}
	raw, err := buildCodexRequest(BackendWindowsMXC, `C:\w\j`, `C:\w\j`, `C:\x.exe`, []string{"x"}, nil, 1, 1)
	if err != nil || !strings.Contains(string(raw), `"backend":"windows-mxc"`) || !strings.Contains(string(raw), `"origin":"model"`) {
		t.Fatalf("request %s, %v", raw, err)
	}
}

// TestConfinementNamesTheHelperBackend: the info record names the backend that really confines jobs.
func TestConfinementNamesTheHelperBackend(t *testing.T) {
	r := &Runner{ConfineExe: "x", CodexHelper: `C:\b\p2p-nativebox.exe`}
	if got := r.Confinement(); got != BackendWindowsMXC {
		t.Fatalf("got %q", got)
	}
	r.CodexHelper = `C:\b\p2p-winbox-codex.exe`
	if got := r.Confinement(); got != BackendCodexElevated {
		t.Fatalf("got %q", got)
	}
}
