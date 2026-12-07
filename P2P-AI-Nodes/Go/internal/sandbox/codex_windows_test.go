//go:build windows

package sandbox

// codex_windows_test.go -- Windows-only checks of the codex step helper's plumbing (codex_windows.go):
// the helper process gets the runner's LOCALAPPDATA (its setup home) and USERPROFILE and the step's argv reaches the
// program once. Found in the PC end-to-end run of 2026-11-30 (probe jobs answered setup_required, then
// CreateProcessWithLogonW 267 while USERPROFILE pointed at the workspace).

import (
	"strings"
	"testing"
)

func TestHelperEnvReplacesLocalAppDataAnyCase(t *testing.T) {
	got := helperEnv([]string{"PATH=C:\\Windows", "localappdata=C:\\ws\\.tmp\\LocalAppData", "TEMP=C:\\ws\\.tmp",
		"UserProfile=C:\\ws"}, `C:\Users\u\AppData\Local`, `C:\Users\u`)
	n := 0
	for _, kv := range got {
		if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, "LOCALAPPDATA") {
			n++
			if v != `C:\Users\u\AppData\Local` {
				t.Fatalf("LOCALAPPDATA = %q", v)
			}
		}
	}
	if n != 1 || len(got) != 4 || got[3] != `USERPROFILE=C:\Users\u` {
		t.Fatalf("helperEnv = %q", got)
	}
}

func TestConfineArgvCarriesHomeAndArgvOnce(t *testing.T) {
	r := &Runner{CodexHelper: `C:\h\p2p-winbox-codex.exe`, CodexHome: `C:\Users\u\AppData\Local`, CodexProfile: `C:\Users\u`}
	r.Limits.MaxOutputBytes, r.Limits.MaxStepS = 4096, 60
	a := r.confineArgv(`C:\ws`, `C:\Windows\System32\cmd.exe`, []string{"cmd.exe", "/c", "echo"})
	// a[0] is the helper mode name; CodexExec gets a[1:].
	args := a[1:]
	if args[3] != r.CodexHome || args[4] != r.CodexProfile || args[5] != `C:\ws` || args[6] != `C:\Windows\System32\cmd.exe` {
		t.Fatalf("args = %q", args)
	}
	req, err := buildCodexRequest(BackendCodexElevated, `C:\ws`, `C:\ws`, args[6], args[7:], nil, 60, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(req), `"args":["/c","echo"]`) {
		t.Fatalf("request args: %s", req)
	}
}
