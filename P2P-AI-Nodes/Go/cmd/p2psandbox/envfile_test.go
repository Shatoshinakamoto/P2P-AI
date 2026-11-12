//go:build linux || windows

package main

// envfile_test.go -- tests of the settings file (envfile.go). Run on Linux in the cloud and on Windows on the PC.
//
// Security coverage: only P2P_SANDBOX_* keys, each once; printable values of bounded size; a bounded, regular,
// absolute file; refusals name the line, never the content (CWE-20, CWE-117).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeEnv(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "runner.env")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadEnvFile(t *testing.T) {
	p := writeEnv(t, "\xef\xbb\xbf# written by config.ps1\r\nP2P_SANDBOX_GATEWAY_ID=gw-1\r\n\r\nP2P_SANDBOX_LISTEN=10.1.2.3:7400\r\nP2P_SANDBOX_PATH=C:\\Windows\\System32;C:\\Python313\n")
	kv, err := readEnvFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"P2P_SANDBOX_GATEWAY_ID", "gw-1"}, {"P2P_SANDBOX_LISTEN", "10.1.2.3:7400"},
		{"P2P_SANDBOX_PATH", `C:\Windows\System32;C:\Python313`}}
	if len(kv) != len(want) {
		t.Fatalf("got %v", kv)
	}
	for i := range want {
		if kv[i] != want[i] {
			t.Fatalf("entry %d: got %q, want %q", i, kv[i], want[i])
		}
	}
	// An empty value is allowed (it means "the default" for the runner's settings).
	if _, err := readEnvFile(writeEnv(t, "P2P_SANDBOX_PLATFORM=\n")); err != nil {
		t.Fatalf("empty value refused: %v", err)
	}
}

func TestReadEnvFileRefuses(t *testing.T) {
	cases := map[string]string{
		"other variable":    "PATH=C:\\evil\n",
		"loader variable":   "LD_PRELOAD=/x.so\n",
		"lower case":        "p2p_sandbox_listen=1.2.3.4:7400\n",
		"no equals":         "P2P_SANDBOX_LISTEN\n",
		"space in key":      "P2P_SANDBOX_LISTEN =1.2.3.4:7400\n",
		"repeated":          "P2P_SANDBOX_KILL_ALL=1\nP2P_SANDBOX_KILL_ALL=0\n",
		"control character": "P2P_SANDBOX_GATEWAY_ID=gw\x1b[2J\n",
		"NUL":               "P2P_SANDBOX_GATEWAY_ID=gw\x00\n",
		"bare CR":           "P2P_SANDBOX_GATEWAY_ID=gw\rP2P_SANDBOX_KILL_ALL=1\n",
		"invalid UTF-8":     "P2P_SANDBOX_GATEWAY_ID=gw\xff\n",
		"long value":        "P2P_SANDBOX_PATH=" + strings.Repeat("x", 5000) + "\n",
		"too large":         strings.Repeat("# filler\n", 2000),
		"too many":          manyEnv(65),
	}
	for name, body := range cases {
		kv, err := readEnvFile(writeEnv(t, body))
		if err == nil {
			t.Errorf("%s: accepted %v", name, kv)
			continue
		}
		if strings.Contains(err.Error(), "evil") || strings.Contains(err.Error(), "\x1b") {
			t.Errorf("%s: the message echoes the content: %q", name, err)
		}
	}
	if _, err := readEnvFile("runner.env"); err == nil {
		t.Error("a relative path was accepted")
	}
	if _, err := readEnvFile(t.TempDir()); err == nil {
		t.Error("a folder was accepted")
	}
	if _, err := readEnvFile(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Error("a missing file was accepted")
	}
}

func manyEnv(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString("P2P_SANDBOX_X")
		b.WriteString(strings.Repeat("A", i+1))
		b.WriteString("=1\n")
	}
	return b.String()
}

func TestApplyEnvFile(t *testing.T) {
	t.Setenv("P2P_SANDBOX_GATEWAY_ID", "from-env")
	if err := applyEnvFile(writeEnv(t, "P2P_SANDBOX_GATEWAY_ID=from-file\n")); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("P2P_SANDBOX_GATEWAY_ID"); got != "from-file" {
		t.Fatalf("got %q", got)
	}
}
