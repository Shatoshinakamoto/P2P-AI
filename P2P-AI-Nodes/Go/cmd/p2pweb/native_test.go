//go:build linux

package main

// native_test.go -- checks for `p2pweb --native-host` settings (ADR-057 NB7, docs/features/native-web-tools.md).
//
// Security focus: every setting fails closed (CWE-20); a helper writable by others is refused (CWE-732); the
// confined child's argv and environment are fixed lists with no proxy variables or secrets (CWE-88, CWE-526).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nativeEnv sets a valid brokered configuration in a fresh folder and returns that folder.
func nativeEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	box := filepath.Join(dir, "p2p-nativebox")
	if err := os.WriteFile(box, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(box, 0o755); err != nil { // umask may have removed bits; set them exactly
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"P2P_WEB_SOCKET":              filepath.Join(dir, "web.sock"),
		"P2P_WEB_NATIVE":              "",
		"P2P_WEB_GATEWAY_ID":          "gw-test",
		"P2P_WEB_GATEWAY_PUBKEY_FILE": filepath.Join(dir, "gateway.pub"),
		"P2P_WEB_WORK_DIR":            filepath.Join(dir, "work"),
		"P2P_WEB_NATIVEBOX":           box,
		"P2P_WEB_EGRESS_MODE":         "",
		"HTTPS_PROXY":                 "http://should-not-reach-the-child:1",
	} {
		t.Setenv(k, v)
	}
	return dir
}

func TestNativeConfigDefaultsToBrokered(t *testing.T) {
	nativeEnv(t)
	c, err := loadNativeConfig()
	if err != nil {
		t.Fatalf("valid settings refused: %v", err)
	}
	if c.mode != "brokered" {
		t.Fatalf("mode = %q, want brokered", c.mode)
	}
	cmd := c.childCommand()
	args := strings.Join(cmd.Args, " ")
	if cmd.Args[0] != c.nativebox || !strings.Contains(args, " exec --workspace ") || !strings.Contains(args, " -- "+c.self+" "+c.self+" --brokered") {
		t.Fatalf("child argv is not the confined runner: %q", args)
	}
	for _, e := range cmd.Env {
		if strings.HasPrefix(strings.ToUpper(e), "HTTPS_PROXY=") {
			t.Fatalf("proxy variable leaked into the child environment: %q", e)
		}
	}
}

func TestNativeConfigUnsandboxedRunsRunnerAlone(t *testing.T) {
	nativeEnv(t)
	t.Setenv("P2P_WEB_NATIVE", "unsandboxed")
	t.Setenv("P2P_WEB_NATIVEBOX", "") // not needed without the sandbox
	c, err := loadNativeConfig()
	if err != nil {
		t.Fatalf("unsandboxed refused: %v", err)
	}
	if cmd := c.childCommand(); len(cmd.Args) != 2 || cmd.Args[1] != "--brokered" {
		t.Fatalf("unsandboxed child argv = %q", cmd.Args)
	}
}

func TestNativeConfigRefusals(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"no socket":         func(t *testing.T, _ string) { t.Setenv("P2P_WEB_SOCKET", "") },
		"bad mode":          func(t *testing.T, _ string) { t.Setenv("P2P_WEB_NATIVE", "container") },
		"bad gateway id":    func(t *testing.T, _ string) { t.Setenv("P2P_WEB_GATEWAY_ID", "../x") },
		"relative key":      func(t *testing.T, _ string) { t.Setenv("P2P_WEB_GATEWAY_PUBKEY_FILE", "gateway.pub") },
		"unclean work dir":  func(t *testing.T, d string) { t.Setenv("P2P_WEB_WORK_DIR", d+"/a/../work") },
		"helper other name": func(t *testing.T, d string) { t.Setenv("P2P_WEB_NATIVEBOX", filepath.Join(d, "sh")) },
		"bad egress mode":   func(t *testing.T, _ string) { t.Setenv("P2P_WEB_EGRESS_MODE", "everything") },
		"rate out of range": func(t *testing.T, _ string) { t.Setenv("P2P_WEB_EGRESS_RATE_PER_MIN", "0") },
		"helper writable": func(t *testing.T, d string) {
			if err := os.Chmod(filepath.Join(d, "p2p-nativebox"), 0o777); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			dir := nativeEnv(t)
			change(t, dir)
			if _, err := loadNativeConfig(); err == nil {
				t.Fatal("accepted a setting it must refuse")
			}
		})
	}
}
