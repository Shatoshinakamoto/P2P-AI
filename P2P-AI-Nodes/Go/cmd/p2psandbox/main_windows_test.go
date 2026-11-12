//go:build windows

package main

// main_windows_test.go -- tests of the Windows runner's configuration checks (main_windows.go). They run on Windows
// (the PC batch); the cloud compiles them.
//
// Security coverage: P2P_SANDBOX_LISTEN takes only an IPv4 address and an unprivileged port (CWE-20);
// P2P_SANDBOX_PATH takes only absolute drive-letter folders, with no variables, quotes or empty entries (CWE-426,
// CWE-22); P2P_SANDBOX_PLATFORM takes auto, off or an absolute path.
//
// Dependencies: Go standard library only.

import (
	"strings"
	"testing"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/sandbox"
)

func TestListenAddr(t *testing.T) {
	for v, want := range map[string]string{"": "127.0.0.1:7400", "127.0.0.1:7400": "127.0.0.1:7400",
		"0.0.0.0:7401": "0.0.0.0:7401"} {
		t.Setenv("P2P_SANDBOX_LISTEN", v)
		if got, err := listenAddr(); err != nil || got != want {
			t.Errorf("%q: got %q, %v", v, got, err)
		}
	}
	for _, v := range []string{"[::1]:7400", "127.0.0.1:80", "127.0.0.1:99999", "256.1.1.1:7400", "localhost:7400",
		"127.0.0.1", ":7400", "127.0.0.1:7400 ", "127.0.0.1:07400x"} {
		t.Setenv("P2P_SANDBOX_LISTEN", v)
		if _, err := listenAddr(); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

func TestJobPath(t *testing.T) {
	t.Setenv("P2P_SANDBOX_PATH", "")
	if p, err := jobPath(); err != nil || p != sandbox.DefaultWindowsPath {
		t.Fatalf("default: %q, %v", p, err)
	}
	t.Setenv("P2P_SANDBOX_PATH", `C:\Python313;C:\Program Files\Git\cmd;C:\Windows\System32`)
	if _, err := jobPath(); err != nil {
		t.Fatalf("good path refused: %v", err)
	}
	for _, v := range []string{`relative\bin`, `C:\x;%TEMP%`, `C:\a;;C:\b`, `C:\a"b`, `\\server\share`, `C:/x`,
		`C:\x;`, strings.Repeat(`C:\x;`, 16) + `C:\y`} {
		t.Setenv("P2P_SANDBOX_PATH", v)
		if _, err := jobPath(); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

func TestPlatformRecord(t *testing.T) {
	if rec, err := platformRecord("off"); err != nil || rec != nil {
		t.Fatalf("off: %v %v", rec, err)
	}
	rec, err := platformRecord("auto")
	if err != nil {
		t.Fatal(err)
	}
	if os, _ := rec["os"].(map[string]any); os == nil || os["family"] != "windows" || os["arch"] == "" {
		t.Fatalf("auto: %v", rec)
	}
	if _, err := platformRecord(`platform.json`); err == nil {
		t.Fatal("a relative platform path was accepted")
	}
}
