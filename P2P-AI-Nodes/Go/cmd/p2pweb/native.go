//go:build linux

package main

// native.go -- `p2pweb --native-host`: the web runner on a desktop without containers (ADR-057 NB7,
// docs/features/native-web-tools.md).
//
// The host process listens on P2P_WEB_SOCKET for the node, runs the egress proxy in-process, and starts
// `p2pweb --brokered` as its child. With P2P_WEB_NATIVE=brokered (the default) the child runs inside
// p2p-nativebox, which forbids it every socket; the host passes it node connections and proxy connections
// only (internal/webbroker). With P2P_WEB_NATIVE=unsandboxed the child runs as a plain process: it still
// sends every page through the proxy, but nothing stops a compromised runner from opening its own
// connections, so it reports network "unconfined" and nodes use it only when their operator set
// web_allow_unconfined (SECURITY-WARNING, chosen by the maintainer 2026-12-07 as an explicit opt-in).
//
// Settings (environment, trust boundary: the person who runs the node), besides the runner's own
// P2P_WEB_GATEWAY_ID, P2P_WEB_GATEWAY_PUBKEY_FILE and P2P_WEB_MAX_* / P2P_WEB_TIMEOUT_S, which the child gets:
//
//	P2P_WEB_SOCKET                  node-facing Unix socket (required here, absolute, at most 100 bytes)
//	P2P_WEB_NATIVE                  brokered (default) | unsandboxed (INSECURE opt-in)
//	P2P_WEB_NATIVEBOX               absolute path of p2p-nativebox (required with brokered)
//	P2P_WEB_WORK_DIR                absolute folder for the child's empty workspace (created 0700)
//	P2P_WEB_EGRESS_MODE             docs (default: documentation sites only) | open (every public host)
//	P2P_WEB_EGRESS_ALLOW_HOSTS      mode docs: extra hosts (comma or space separated)
//	P2P_WEB_EGRESS_BLOCK_HOSTS      hosts always refused
//	P2P_WEB_EGRESS_MAX_MB_PER_DAY   1-102400 (default 500)
//	P2P_WEB_EGRESS_RATE_PER_MIN     1-6000 (default 60)
//
// Security: refuses root (CWE-250); every path checked (absolute, clean, CWE-22/CWE-426); the helper must
// be a regular file not writable by others (CWE-732); the child's environment is built from scratch so no
// proxy or secret setting leaks into it (CWE-526); the child is restarted with a growing pause, never in a
// tight loop (CWE-400).

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/egress"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/webbroker"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/webrunner"
)

// brokerProxyAddr is the proxy address the brokered runner puts in its requests. It is never dialed: the
// host answers every dial with a connection the in-process proxy serves.
const brokerProxyAddr = "egress.broker:3128"

// childEnvNames are the only settings the child receives (from this process's environment).
var childEnvNames = []string{"P2P_WEB_GATEWAY_ID", "P2P_WEB_GATEWAY_PUBKEY_FILE", "P2P_WEB_MAX_BODY_BYTES",
	"P2P_WEB_MAX_TEXT_BYTES", "P2P_WEB_TIMEOUT_S", "P2P_WEB_MAX_CONCURRENT"}

// systemRoots are what the confined child may read besides itself and the gateway key: the certificate
// folders (TLS to websites) and the dynamic loader's libraries, for a p2pweb built with cgo (release builds
// use CGO_ENABLED=0 and need none of them). Missing ones are skipped by the helper. No home folder.
var systemRoots = []string{"/etc/ssl", "/etc/pki", "/etc/ca-certificates", "/usr/share/ca-certificates",
	"/lib", "/lib64", "/usr/lib", "/usr/lib64", "/etc/ld.so.cache"}

// nativeConfig is everything --native-host checked.
type nativeConfig struct {
	sock, mode, nativebox, work, self, pubkey string
	proxy                                     *egress.Proxy
	egressMode                                egress.Mode
}

// cleanAbs reports whether p is an absolute, clean path without NUL.
func cleanAbs(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && !strings.ContainsRune(p, 0)
}

// loadNativeConfig reads and checks the host settings. SECURITY: allow-lists and ranges, fail closed (CWE-20).
func loadNativeConfig() (*nativeConfig, error) {
	c := &nativeConfig{}
	sock, err := socketPath()
	if err != nil {
		return nil, err
	}
	if os.Getenv("P2P_WEB_SOCKET") == "" {
		return nil, errors.New("P2P_WEB_SOCKET is required with --native-host")
	}
	c.sock = sock
	switch c.mode = strings.TrimSpace(os.Getenv("P2P_WEB_NATIVE")); c.mode {
	case "":
		c.mode = "brokered"
	case "brokered", "unsandboxed":
	default:
		return nil, errors.New("P2P_WEB_NATIVE must be brokered or unsandboxed")
	}
	if !gatewayIDRe.MatchString(os.Getenv("P2P_WEB_GATEWAY_ID")) {
		return nil, errors.New("P2P_WEB_GATEWAY_ID is missing or invalid")
	}
	c.pubkey = os.Getenv("P2P_WEB_GATEWAY_PUBKEY_FILE")
	if !cleanAbs(c.pubkey) {
		return nil, errors.New("P2P_WEB_GATEWAY_PUBKEY_FILE must be an absolute path")
	}
	if c.self, err = os.Executable(); err != nil {
		return nil, errors.New("cannot find this program's own path")
	}
	if c.self, err = filepath.EvalSymlinks(c.self); err != nil {
		return nil, errors.New("cannot resolve this program's own path")
	}
	c.work = os.Getenv("P2P_WEB_WORK_DIR")
	if !cleanAbs(c.work) {
		return nil, errors.New("P2P_WEB_WORK_DIR must be an absolute, clean folder path")
	}
	if c.mode == "brokered" {
		c.nativebox = os.Getenv("P2P_WEB_NATIVEBOX")
		if !cleanAbs(c.nativebox) || filepath.Base(c.nativebox) != "p2p-nativebox" {
			return nil, errors.New("P2P_WEB_NATIVEBOX must be the absolute path of p2p-nativebox")
		}
		fi, err := os.Stat(c.nativebox)
		// SECURITY: a helper others could replace would run with this user's rights (CWE-732, CWE-426).
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
			return nil, errors.New("P2P_WEB_NATIVEBOX must be a regular file not writable by group or others")
		}
	}
	var cfg egress.Config
	switch m := egress.Mode(strings.TrimSpace(os.Getenv("P2P_WEB_EGRESS_MODE"))); m {
	case "", egress.ModeDocs:
		cfg.Policy.Mode = egress.ModeDocs
	case egress.ModeOpen:
		cfg.Policy.Mode = egress.ModeOpen
	default:
		return nil, errors.New("P2P_WEB_EGRESS_MODE must be docs or open")
	}
	c.egressMode = cfg.Policy.Mode
	if cfg.Policy.Allow, err = egress.ParseHostList(egress.DefaultDocsHosts + " " + os.Getenv("P2P_WEB_EGRESS_ALLOW_HOSTS")); err != nil {
		return nil, fmt.Errorf("P2P_WEB_EGRESS_ALLOW_HOSTS: %w", err)
	}
	if cfg.Policy.Block, err = egress.ParseHostList(os.Getenv("P2P_WEB_EGRESS_BLOCK_HOSTS")); err != nil {
		return nil, fmt.Errorf("P2P_WEB_EGRESS_BLOCK_HOSTS: %w", err)
	}
	mb, err := envInt("P2P_WEB_EGRESS_MAX_MB_PER_DAY", 500, 1, 102400)
	if err != nil {
		return nil, err
	}
	cfg.MaxBytesPerDay = mb << 20
	rate, err := envInt("P2P_WEB_EGRESS_RATE_PER_MIN", 60, 1, 6000)
	if err != nil {
		return nil, err
	}
	cfg.RatePerMinute = int(rate)
	if c.proxy, err = egress.New(cfg); err != nil {
		return nil, err
	}
	return c, nil
}

// childCommand builds the child: p2p-nativebox exec (brokered) or the runner alone (unsandboxed).
//
// SECURITY: argv is a fixed list (CWE-88); the environment is built from scratch with only childEnvNames
// (no HTTP_PROXY, no secrets, CWE-526); read roots are this program, the gateway's public key and the CA
// folders only, so the runner cannot read the person's files (NIST AC-6).
func (c *nativeConfig) childCommand() *exec.Cmd {
	runner := []string{c.self, "--brokered"}
	var argv []string
	if c.mode == "brokered" {
		argv = []string{c.nativebox, "exec", "--workspace", c.work, "--read", c.self, "--read", c.pubkey}
		for _, r := range systemRoots {
			argv = append(argv, "--read", r)
		}
		// After "--" the helper takes the program, then the program's whole argv (argv[0] first).
		argv = append(argv, "--mem-mb", "4096", "--", c.self)
		argv = append(argv, runner...)
	} else {
		argv = runner
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = c.work
	env := []string{"PATH=/usr/bin:/bin", "HOME=" + c.work, "TMPDIR=" + c.work}
	for _, k := range childEnvNames {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	cmd.Env = env
	cmd.Stderr = os.Stderr
	return cmd
}

// runNativeHost is `p2pweb --native-host`. Exit codes as the runner: 0 clean stop or --check ok, 1 runtime
// failure, 2 invalid configuration or root.
func runNativeHost(checkOnly bool) int {
	die := func(code int, err error) int {
		fmt.Fprintln(os.Stderr, "p2pweb:", err)
		return code
	}
	// SECURITY: never as root (CWE-250).
	if os.Geteuid() == 0 {
		return die(2, errors.New("refusing to run as root; run as the desktop user"))
	}
	c, err := loadNativeConfig()
	if err != nil {
		return die(2, err)
	}
	if c.mode == "unsandboxed" {
		// SECURITY-WARNING: INSECURE opt-in. The runner can open its own connections (LAN, host).
		log.Printf("p2pweb: WARNING: P2P_WEB_NATIVE=unsandboxed: the web runner is not confined; nodes use it only with web_allow_unconfined")
	}
	if checkOnly {
		fmt.Printf("p2pweb: native host configuration ok (runner %s, egress mode %s)\n", c.mode, c.egressMode)
		return 0
	}
	if err := os.MkdirAll(c.work, 0o700); err != nil {
		return die(2, errors.New("P2P_WEB_WORK_DIR cannot be created"))
	}
	if fi, err := os.Lstat(c.sock); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return die(2, errors.New("P2P_WEB_SOCKET exists and is not a socket"))
		}
		_ = os.Remove(c.sock)
	}
	old := syscall.Umask(0o177) // SECURITY: socket 0600: only this user (the node runs as the same user)
	ln, err := net.Listen("unix", c.sock)
	syscall.Umask(old)
	if err != nil {
		return die(1, fmt.Errorf("listen: %w", err))
	}
	defer ln.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	h := &webbroker.Host{Proxy: c.proxy, Command: c.childCommand, Logf: log.Printf}
	log.Printf("p2pweb %s: native host on %s, runner %s, egress mode %s", webrunner.Version, c.sock, c.mode, c.egressMode)
	conns := webbroker.Accept(ln)
	pause := time.Second
	for {
		start := time.Now()
		err := h.Run(ctx, conns)
		if ctx.Err() != nil {
			return 0
		}
		log.Printf("p2pweb: the web runner stopped (%v); restarting in %s", err, pause)
		if time.Since(start) > time.Minute {
			pause = time.Second
		}
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(pause):
		}
		if pause < time.Minute {
			pause *= 2
		}
	}
}
