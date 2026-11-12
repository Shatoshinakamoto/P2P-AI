// socket_test.go -- tests of p2pegress's mode socket (socket.go): the settings fail closed, the socket is created
// with mode 0660, a stale socket is replaced but no other file is ever removed (CWE-59), and the health check only
// looks at the socket.
//
//go:build linux || darwin

package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setSocketEnv(t *testing.T, path, target string) {
	t.Helper()
	t.Setenv("P2P_EGRESS_MODE", "socket")
	t.Setenv("P2P_EGRESS_SOCKET", path)
	t.Setenv("P2P_EGRESS_SOCKET_TARGET", target)
	// The limits start at their defaults in every case (t.Setenv keeps a value until the test ends).
	for _, k := range []string{"P2P_EGRESS_RATE_PER_MIN", "P2P_EGRESS_MAX_CONNS", "P2P_EGRESS_IDLE_S"} {
		t.Setenv(k, "")
	}
}

func TestLoadBridgeConfig(t *testing.T) {
	setSocketEnv(t, "/run/p2p-windows/sandbox.sock", "windows:7400")
	cfg, path, err := loadBridgeConfig()
	if err != nil || path != "/run/p2p-windows/sandbox.sock" || cfg.Target.String() != "windows:7400" ||
		cfg.MaxConns != 8 || cfg.RatePerMinute != 120 || cfg.IdleTimeout != 3900*time.Second {
		t.Fatalf("defaults: %+v %q %v", cfg, path, err)
	}
	bad := []struct{ key, value, want string }{
		{"P2P_EGRESS_SOCKET", "", "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET", "run/sandbox.sock", "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET", "/run/../etc/sandbox.sock", "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET", "/run//sandbox.sock", "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET", "/run/sand box.sock", "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET", "/" + strings.Repeat("a", 100), "P2P_EGRESS_SOCKET"},
		{"P2P_EGRESS_SOCKET_TARGET", "", "P2P_EGRESS_SOCKET_TARGET"},
		{"P2P_EGRESS_SOCKET_TARGET", "8.8.8.8:7400", "P2P_EGRESS_SOCKET_TARGET"},
		{"P2P_EGRESS_SOCKET_TARGET", "127.0.0.1:7400", "P2P_EGRESS_SOCKET_TARGET"},
		{"P2P_EGRESS_SOCKET_TARGET", "windows", "P2P_EGRESS_SOCKET_TARGET"},
		{"P2P_EGRESS_MAX_CONNS", "65", "P2P_EGRESS_MAX_CONNS"},
		{"P2P_EGRESS_MAX_CONNS", "0", "P2P_EGRESS_MAX_CONNS"},
		{"P2P_EGRESS_IDLE_S", "59", "P2P_EGRESS_IDLE_S"},
		{"P2P_EGRESS_IDLE_S", "7201", "P2P_EGRESS_IDLE_S"},
		{"P2P_EGRESS_RATE_PER_MIN", "0", "P2P_EGRESS_RATE_PER_MIN"},
	}
	for _, c := range bad {
		setSocketEnv(t, "/run/p2p-windows/sandbox.sock", "windows:7400")
		t.Setenv(c.key, c.value)
		if _, _, err := loadBridgeConfig(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s=%q: want a %s error, got %v", c.key, c.value, c.want, err)
		}
	}
}

func TestListenSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "brs") // short: socket paths are limited to about 100 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	ln, err := listenSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSocket == 0 || fi.Mode().Perm() != 0o660 {
		t.Errorf("socket %v mode %v", err, fi.Mode())
	}
	if err := socketHealthy(path); err != nil {
		t.Errorf("health: %v", err)
	}
	// A stale socket (the listener is gone but the file is kept) is replaced on the next start.
	ln.SetUnlinkOnClose(false)
	_ = ln.Close()
	ln2, err := listenSocket(path)
	if err != nil {
		t.Fatalf("stale socket not replaced: %v", err)
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Errorf("connect: %v", err)
	} else {
		_ = c.Close()
	}
	_ = ln2.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("socket left after close: %v", err)
	}
	if socketHealthy(path) == nil {
		t.Error("health passed without a socket")
	}

	// SECURITY: a regular file or a link at the path is never removed or followed (CWE-59).
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := listenSocket(victim); err == nil {
		t.Error("a regular file was replaced")
	}
	link := filepath.Join(dir, "l.sock")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if _, err := listenSocket(link); err == nil {
		t.Error("a link was replaced")
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "keep" {
		t.Errorf("victim changed: %q %v", b, err)
	}
	if socketHealthy(victim) == nil {
		t.Error("health passed on a regular file")
	}
	// The folder must be a real folder.
	sub := filepath.Join(dir, "linkdir")
	if err := os.Symlink(dir, sub); err != nil {
		t.Fatal(err)
	}
	if _, err := listenSocket(filepath.Join(sub, "x.sock")); err == nil {
		t.Error("a socket was made through a linked folder")
	}
	if _, err := listenSocket(filepath.Join(dir, "missing", "x.sock")); err == nil {
		t.Error("a socket was made in a missing folder")
	}
}
