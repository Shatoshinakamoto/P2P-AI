// socket.go -- mode "socket" of p2pegress: the socket bridge between a node and the Windows runner in the VM
// (internal/egress/bridge.go, docs/features/egress-proxy.md "Socket bridge", docs/commands/p2pegress.md).
//
// Settings (environment; trust boundary: the volunteer's stack configuration, deploy/volunteer/compose.windows.yml):
//
//	P2P_EGRESS_SOCKET         absolute path of the Unix socket to create, at most 100 bytes (required)
//	P2P_EGRESS_SOCKET_TARGET  host:port of the one target, a private address only (required; windows:7400)
//	P2P_EGRESS_RATE_PER_MIN   new connections per minute, 1-6000 (default 120)
//	P2P_EGRESS_MAX_CONNS      connections at the same time, 1-64 (default 8)
//	P2P_EGRESS_IDLE_S         seconds a connection may stay silent, 60-7200 (default 3900, longer than the
//	                          runner's longest job)
//
// Security: every setting fails closed (NIST CM-6, CWE-20); the socket path is checked and an existing file at that
// path is removed only when it is a socket, never followed or replaced otherwise (CWE-59); the socket is mode 0660,
// so only the bridge's user and group (the node's) can connect (CWE-732); root is refused (CWE-250).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/egress"
)

// socketPathRe is the allowed form of P2P_EGRESS_SOCKET: an absolute path of plain characters, at most 100 bytes
// (the kernel's limit for a socket path is 108).
var socketPathRe = regexp.MustCompile(`^/[A-Za-z0-9._/-]{1,99}$`)

// loadBridgeConfig builds the socket bridge's configuration and its socket path from the environment.
func loadBridgeConfig() (egress.BridgeConfig, string, error) {
	var cfg egress.BridgeConfig
	path := strings.TrimSpace(os.Getenv("P2P_EGRESS_SOCKET"))
	// SECURITY: an absolute, clean path without "..", so the socket lands where the operator's volume is (CWE-22).
	if !socketPathRe.MatchString(path) || filepath.Clean(path) != path || strings.Contains(path, "..") {
		return cfg, "", errors.New("P2P_EGRESS_SOCKET must be a clean absolute path of at most 100 bytes")
	}
	var err error
	if cfg.Target, err = egress.ParseBridgeTarget(os.Getenv("P2P_EGRESS_SOCKET_TARGET")); err != nil {
		return cfg, "", fmt.Errorf("P2P_EGRESS_SOCKET_TARGET: %w", err)
	}
	if cfg.RatePerMinute, err = envInt("P2P_EGRESS_RATE_PER_MIN", 120, 1, 6000); err != nil {
		return cfg, "", err
	}
	if cfg.MaxConns, err = envInt("P2P_EGRESS_MAX_CONNS", 8, 1, 64); err != nil {
		return cfg, "", err
	}
	idle, err := envInt("P2P_EGRESS_IDLE_S", 3900, 60, 7200)
	if err != nil {
		return cfg, "", err
	}
	cfg.IdleTimeout = time.Duration(idle) * time.Second
	return cfg, path, nil
}

// listenSocket creates the Unix socket at path with mode 0660.
//
// Security: the parent must be a real folder (not a link); a file already at path is removed only when it is a
// socket (a stale one from the last start), so the bridge never deletes or follows anything else (CWE-59). The
// socket starts with the process umask (connect needs write permission, so at most the owner can connect) and is
// then opened to the group only.
func listenSocket(path string) (*net.UnixListener, error) {
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("the folder of P2P_EGRESS_SOCKET must exist and be a folder")
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("P2P_EGRESS_SOCKET exists and is not a socket")
		}
		if err := os.Remove(path); err != nil {
			return nil, errors.New("the stale socket at P2P_EGRESS_SOCKET cannot be removed")
		}
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	if err := os.Chmod(path, 0o660); err != nil {
		_ = ln.Close()
		return nil, errors.New("the socket's mode cannot be set")
	}
	return ln, nil
}

// socketHealthy reports whether the bridge's socket exists. The check does not connect, so a health check never
// opens a connection to the runner or adds a log line; the process holds the socket while it runs and removes it
// when it stops.
func socketHealthy(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return errors.New("not a socket")
	}
	return nil
}

// runSocket runs mode socket and returns the exit code (0 clean stop or check ok, 1 failure, 2 configuration).
func runSocket(check, health bool) int {
	cfg, path, err := loadBridgeConfig()
	if err != nil {
		log.Printf("p2pegress: configuration: %v", err)
		return 2
	}
	if health {
		if err := socketHealthy(path); err != nil {
			return 1
		}
		return 0
	}
	// SECURITY: no privilege is needed (CWE-250, CIS Docker 4.1).
	if os.Geteuid() == 0 {
		log.Printf("p2pegress: refusing to run as root")
		return 2
	}
	b, err := egress.NewBridge(cfg)
	if err != nil {
		log.Printf("p2pegress: configuration: %v", err)
		return 2
	}
	if check {
		fmt.Printf("p2pegress: configuration ok (mode socket, socket %s, target %s)\n", path, cfg.Target.String())
		return 0
	}
	ln, err := listenSocket(path)
	if err != nil {
		log.Printf("p2pegress: socket: %v", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The path and the target are the volunteer's own validated settings, so they may be logged (CWE-117).
	log.Printf("p2pegress %s: listening on %s, mode socket, target %s, %d connections at most",
		version, path, cfg.Target.String(), cfg.MaxConns)
	if err := b.Serve(ctx, ln); err != nil {
		log.Printf("p2pegress: %v", err)
		return 1
	}
	return 0
}
