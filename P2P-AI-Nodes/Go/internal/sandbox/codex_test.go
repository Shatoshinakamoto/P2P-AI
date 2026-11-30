package sandbox

// codex_test.go -- tests of the platform-independent Codex backend parts (codex.go) and of the
// backend fields in the info record (ADR-036). They run on every platform.

import (
	"encoding/json"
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
	raw, err := buildCodexRequest(`C:\p2p\work\j1`, `C:\p2p\work\j1\src`, `C:\Tools\go\bin\go.exe`,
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
	raw, _ := buildCodexRequest(`C:\w\j`, `C:\w\j`, `C:\x.exe`, []string{"x"}, []string{path}, 1, 1)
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
