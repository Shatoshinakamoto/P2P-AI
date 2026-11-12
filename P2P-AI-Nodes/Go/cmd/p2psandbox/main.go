//go:build linux

// Command p2psandbox is the P2P-AI sandbox runner (docs/features/sandbox-runner.md,
// docs/commands/p2psandbox.md). It runs as PID 1 of its own locked-down container and serves
// gateway-signed run_job commands, forwarded by the node, on a Unix socket.
//
// Usage: p2psandbox [--check] [--version]
//
// Configuration is read from the environment (trust boundary: the operator):
//
//	P2P_SANDBOX_GATEWAY_ID           the gateway's GATEWAY_ID (required)
//	P2P_SANDBOX_GATEWAY_PUBKEY_FILE  file with the gateway's node-command public key, 64 hex (required)
//	P2P_SANDBOX_SOCKET               Unix socket path (default /run/p2p-sandbox/sandbox.sock)
//	P2P_SANDBOX_WORK_DIR             workspace root, a tmpfs (default /work)
//	P2P_SANDBOX_PLATFORM             auto (default) | off | /path/to/record.json
//	P2P_SANDBOX_MAX_WALL_S           whole-job limit, 1-3600 (default 600)
//	P2P_SANDBOX_MAX_OUTPUT_BYTES     kept bytes per stream per step, 1024-1048576 (default 131072)
//	P2P_SANDBOX_MAX_FILES_BYTES      input files per job, 0-67108864 (default 8388608)
//	P2P_SANDBOX_MAX_ARTIFACT_BYTES   output zip content, 0-67108864 (default 8388608)
//	P2P_SANDBOX_MAX_WORKSPACE_FILES  files in a project-copy snapshot, 0-65536 (default 4096; 0 = off)
//	P2P_SANDBOX_MAX_WORKSPACE_BYTES  bytes of a snapshot, 0-268435456 (default 33554432; 0 = off)
//	P2P_SANDBOX_MAX_SESSION_S        longest process session, 0-3600 (default 1800; 0 = sessions off)
//	P2P_SANDBOX_MAX_PROCS            RLIMIT_NPROC for the sandbox UID, 16-65536 (default 256)
//	P2P_SANDBOX_MAX_OPEN_FILES       RLIMIT_NOFILE, 64-65536 (default 1024)
//	P2P_SANDBOX_MAX_FILE_BYTES       RLIMIT_FSIZE, 1048576-17179869184 (default 268435456)
//	P2P_SANDBOX_CONFINE              auto (default) | require | off  -- Landlock per job (off is INSECURE)
//	P2P_SANDBOX_ALLOW_NETWORK        0 (default) | 1  -- 1 is INSECURE, DEV ONLY
//	P2P_SANDBOX_REQUIRE_PID1         1 (default) | 0  -- 0 only for tests outside a container
//
// Exit codes: 0 clean stop or --check ok, 1 runtime failure, 2 invalid configuration or an
// unsafe environment (root, network, not PID 1), 3 the sandbox detected tampering and stopped.
//
// Security: fails closed on every check above; never runs as root (CWE-250); refuses a network
// unless explicitly allowed (NIST SC-7); verifies every command's gateway signature itself
// (CWE-345); applies process limits inherited by every job (Harden); and stops if a job replaced
// its socket, so the container restarts clean (CWE-693).
package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/sandbox"
)

var gatewayIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// imageDigestRe is the only form of P2P_SANDBOX_IMAGE_DIGEST the probe is given (CWE-20).
var imageDigestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type cfgError struct{ msg string }

func (e cfgError) Error() string { return e.msg }

func envInt(name string, def, lo, hi int64) (int64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < lo || n > hi {
		return 0, cfgError{fmt.Sprintf("%s must be a whole number in %d-%d", name, lo, hi)}
	}
	return n, nil
}

func envFlag(name string, def bool) (bool, error) {
	switch os.Getenv(name) {
	case "":
		return def, nil
	case "0":
		return false, nil
	case "1":
		return true, nil
	}
	return false, cfgError{name + " must be 0 or 1"}
}

// probePlatform returns the sandbox's capability record v1 (or nil when off).
func probePlatform(mode string) (map[string]any, error) {
	var data []byte
	switch mode {
	case "off":
		return nil, nil
	case "", "auto":
		// SECURITY: a fixed script path and a cleared environment; output bounded below.
		cmd := exec.Command("/bin/sh", "/app/probe-platform.sh")
		cmd.Env = []string{"P2P_NODE_IMAGE_NAME=p2p-sandbox", "P2P_NODE_IMAGE_TAG=" + os.Getenv("P2P_SANDBOX_IMAGE_TAG")}
		// The registry digest the operator pulled (an image cannot know it). SECURITY: passed only
		// in its exact form, so nothing else reaches the script; the script and the gateway check it again.
		if d := os.Getenv("P2P_SANDBOX_IMAGE_DIGEST"); imageDigestRe.MatchString(d) {
			cmd.Env = append(cmd.Env, "P2P_NODE_IMAGE_DIGEST="+d)
		}
		var out bytes.Buffer
		cmd.Stdout = &out
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("platform probe: %w", err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				return nil, fmt.Errorf("platform probe failed")
			}
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("platform probe timed out")
		}
		data = out.Bytes()
	default:
		if !strings.HasPrefix(mode, "/") {
			return nil, cfgError{"P2P_SANDBOX_PLATFORM must be auto, off or an absolute path"}
		}
		rec, err := node.ReadPlatform(mode)
		if err != nil {
			return nil, cfgError{"P2P_SANDBOX_PLATFORM: " + err.Error()}
		}
		return rec, nil
	}
	if len(data) > node.MaxPlatformBytes {
		return nil, fmt.Errorf("platform probe output too large")
	}
	var rec map[string]any
	if json.Unmarshal(data, &rec) != nil || rec["capabilities_version"] != 1.0 {
		return nil, fmt.Errorf("platform probe output is not a v1 record")
	}
	return rec, nil
}

func main() {
	// SECURITY: the confinement helper modes (argv[0] p2psandbox-confine or -confine-check) run
	// before anything else: no flag parsing, no configuration (internal/sandbox/confine_linux.go).
	if code, ok := sandbox.ConfineMain(); ok {
		os.Exit(code)
	}
	os.Exit(run())
}

func run() int {
	fs := flag.NewFlagSet("p2psandbox", flag.ContinueOnError)
	check := fs.Bool("check", false, "validate the configuration and environment, print info, exit")
	ver := fs.Bool("version", false, "print the version")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	if *ver {
		fmt.Println("p2psandbox " + sandbox.Version)
		return 0
	}
	log.SetFlags(log.LstdFlags | log.LUTC)
	srv, ln, code := setup(*check)
	if code >= 0 {
		return code
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	// SECURITY: as PID 1 the runner gets no default signal handling; stop cleanly on TERM/INT.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(ctx)
	}()
	log.Printf("p2psandbox %s: serving on %s", sandbox.Version, ln.Addr())
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("p2psandbox: %v", err)
		return 1
	}
	return 0
}

// setup validates everything and opens the socket. code >= 0 means "exit with code".
func setup(checkOnly bool) (*sandbox.Server, net.Listener, int) {
	die := func(code int, err error) (*sandbox.Server, net.Listener, int) {
		fmt.Fprintln(os.Stderr, "p2psandbox:", err)
		return nil, nil, code
	}
	if !sandbox.Supported() {
		return die(2, errors.New("the sandbox runner needs Linux"))
	}
	// SECURITY: never as root (CWE-250, CIS Docker 4.1).
	if os.Geteuid() == 0 {
		return die(2, errors.New("refusing to run as root; run as a dedicated non-root UID"))
	}
	requirePID1, err := envFlag("P2P_SANDBOX_REQUIRE_PID1", true)
	if err != nil {
		return die(2, err)
	}
	if requirePID1 && os.Getpid() != 1 {
		return die(2, errors.New("must be PID 1 of its own container (no init wrapper), so leftover job processes can be killed"))
	}
	allowNet, err := envFlag("P2P_SANDBOX_ALLOW_NETWORK", false)
	if err != nil {
		return die(2, err)
	}
	network := "none"
	if err := sandbox.CheckNoNetwork(); err != nil {
		if !allowNet {
			return die(2, err)
		}
		// SECURITY-WARNING: INSECURE - DEV ONLY. Jobs can reach the network. The runner says so
		// in its info record, and gateways refuse to send jobs to it.
		network = "present"
		log.Printf("p2psandbox: WARNING: %v; continuing because P2P_SANDBOX_ALLOW_NETWORK=1 (INSECURE, DEV ONLY)", err)
	}
	gid := os.Getenv("P2P_SANDBOX_GATEWAY_ID")
	if !gatewayIDRe.MatchString(gid) {
		return die(2, cfgError{"P2P_SANDBOX_GATEWAY_ID is missing or invalid"})
	}
	raw, err := os.ReadFile(os.Getenv("P2P_SANDBOX_GATEWAY_PUBKEY_FILE"))
	if err != nil {
		return die(2, cfgError{"P2P_SANDBOX_GATEWAY_PUBKEY_FILE is missing or unreadable"})
	}
	pub, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(pub) != 32 {
		return die(2, cfgError{"P2P_SANDBOX_GATEWAY_PUBKEY_FILE must hold 64 hex characters"})
	}
	lim := sandbox.DefaultLimits()
	var v int64
	if v, err = envInt("P2P_SANDBOX_MAX_WALL_S", int64(lim.MaxWallS), 1, 3600); err != nil {
		return die(2, err)
	}
	lim.MaxWallS, lim.MaxStepS = int(v), int(v)
	if v, err = envInt("P2P_SANDBOX_MAX_OUTPUT_BYTES", int64(lim.MaxOutputBytes), 1024, 1<<20); err != nil {
		return die(2, err)
	}
	lim.MaxOutputBytes = int(v)
	if lim.MaxFilesBytes, err = envInt("P2P_SANDBOX_MAX_FILES_BYTES", lim.MaxFilesBytes, 0, 64<<20); err != nil {
		return die(2, err)
	}
	if lim.MaxArtifact, err = envInt("P2P_SANDBOX_MAX_ARTIFACT_BYTES", lim.MaxArtifact, 0, 64<<20); err != nil {
		return die(2, err)
	}
	// SECURITY: snapshot bounds cap the request the runner reads and the tmpfs it fills
	// (CWE-400, CWE-770); 0 turns project-copy snapshots off (sandbox workspace tools refused).
	if v, err = envInt("P2P_SANDBOX_MAX_WORKSPACE_FILES", int64(lim.MaxWorkspaceFiles), 0, 65536); err != nil {
		return die(2, err)
	}
	lim.MaxWorkspaceFiles = int(v)
	if lim.MaxWorkspaceBytes, err = envInt("P2P_SANDBOX_MAX_WORKSPACE_BYTES", lim.MaxWorkspaceBytes, 0, 256<<20); err != nil {
		return die(2, err)
	}
	// Process sessions (session.go): a session holds the runner while it is open, so the operator
	// bounds how long; 0 turns them off and the runner refuses every session_open (NIST CM-7).
	if v, err = envInt("P2P_SANDBOX_MAX_SESSION_S", int64(lim.MaxSessionS), 0, 3600); err != nil {
		return die(2, err)
	}
	lim.MaxSessionS = int(v)
	procs, err := envInt("P2P_SANDBOX_MAX_PROCS", 256, 16, 65536)
	if err != nil {
		return die(2, err)
	}
	nofile, err := envInt("P2P_SANDBOX_MAX_OPEN_FILES", 1024, 64, 65536)
	if err != nil {
		return die(2, err)
	}
	fsize, err := envInt("P2P_SANDBOX_MAX_FILE_BYTES", 256<<20, 1<<20, 16<<30)
	if err != nil {
		return die(2, err)
	}
	work := os.Getenv("P2P_SANDBOX_WORK_DIR")
	if work == "" {
		work = "/work"
	}
	runner, err := sandbox.NewRunner(work, lim)
	if err != nil {
		return die(2, cfgError{"P2P_SANDBOX_WORK_DIR: " + err.Error()})
	}
	runner.KillAll = os.Getpid() == 1
	if runner.KillAll {
		// SECURITY: empty /dev/shm after every job (only safe once reap has killed every job process).
		runner.ShmDir = "/dev/shm"
	}
	if err := setupConfinement(runner, work); err != nil {
		return die(2, err)
	}
	plat, err := probePlatform(os.Getenv("P2P_SANDBOX_PLATFORM"))
	if err != nil {
		var ce cfgError
		if errors.As(err, &ce) {
			return die(2, err)
		}
		// The record is a routing hint; without it the sandbox still works, it just matches no
		// requirements.
		log.Printf("p2psandbox: %v; serving without a platform record", err)
	}
	srv := &sandbox.Server{Runner: runner, Verifier: node.NewEnvelopeVerifier(gid, pub), Platform: plat, Network: network}
	if checkOnly {
		out, _ := json.MarshalIndent(srv.Info(), "", "  ")
		fmt.Println(string(out))
		return nil, nil, 0
	}
	// SECURITY: limits every job process inherits; no_new_privs; non-dumpable (sys_linux.go).
	if err := sandbox.Harden(sandbox.HardenOptions{MaxOpenFiles: uint64(nofile), MaxFileBytes: uint64(fsize), MaxProcs: uint64(procs)}); err != nil {
		return die(2, fmt.Errorf("hardening failed: %w", err))
	}
	sock := os.Getenv("P2P_SANDBOX_SOCKET")
	if sock == "" {
		sock = "/run/p2p-sandbox/sandbox.sock"
	}
	if !strings.HasPrefix(sock, "/") || len(sock) > 100 {
		return die(2, cfgError{"P2P_SANDBOX_SOCKET must be an absolute path of at most 100 bytes"})
	}
	// A socket left by an earlier run (or by a job) is removed; anything else is refused.
	if fi, err := os.Lstat(sock); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return die(2, cfgError{"P2P_SANDBOX_SOCKET exists and is not a socket"})
		}
		_ = os.Remove(sock)
	}
	old := syscall.Umask(0o117) // socket created 0660: the node's group may connect, others not
	ln, err := net.Listen("unix", sock)
	syscall.Umask(old)
	if err != nil {
		return die(1, fmt.Errorf("listen: %w", err))
	}
	mine, err := os.Lstat(sock)
	if err != nil {
		return die(1, fmt.Errorf("socket: %w", err))
	}
	srv.AfterJob = func() error {
		// SECURITY: a job runs as the same UID and could replace the socket file to intercept
		// the node's next request. All job processes are gone by now, so checking here is
		// race-free; on a mismatch the runner stops and the container restarts clean (CWE-693).
		cur, err := os.Lstat(sock)
		if err != nil || !os.SameFile(mine, cur) {
			return errors.New("the socket was replaced during a job")
		}
		return nil
	}
	srv.Fatal = func(err error) {
		log.Printf("p2psandbox: stopping: %v", err)
		os.Exit(3)
	}
	return srv, ln, -1
}

// setupConfinement turns on Landlock job confinement (internal/sandbox/confine_linux.go) as
// P2P_SANDBOX_CONFINE says: "auto" (default) confines when the kernel supports it and warns
// otherwise, "require" refuses to start without it, "off" runs jobs unconfined. Before turning it
// on, the helper is run once end to end in the work root, so a kernel or seccomp profile that
// blocks Landlock is found at start-up rather than by every job failing with 126.
//
// SECURITY: deny-write-by-default for job processes outside their workspace (CWE-284, NIST AC-6);
// "require" is the fail-closed choice for operators whose hosts all support Landlock.
func setupConfinement(r *sandbox.Runner, work string) error {
	mode := os.Getenv("P2P_SANDBOX_CONFINE")
	switch mode {
	case "", "auto", "require":
	case "off":
		// SECURITY-WARNING: jobs can change any file the runner's UID can, including its socket.
		log.Printf("p2psandbox: WARNING: job confinement is off (P2P_SANDBOX_CONFINE=off)")
		return nil
	default:
		return cfgError{"P2P_SANDBOX_CONFINE must be auto, require or off"}
	}
	abi := sandbox.LandlockABI()
	exe, err := os.Executable()
	if err == nil && abi >= 1 {
		err = sandbox.ConfineCheck(exe, work)
	} else if err == nil {
		err = errors.New("the kernel has no Landlock (Linux 5.13+ with Landlock enabled)")
	}
	if err != nil {
		if mode == "require" {
			return fmt.Errorf("P2P_SANDBOX_CONFINE=require: %w", err)
		}
		log.Printf("p2psandbox: WARNING: jobs run unconfined: %v", err)
		return nil
	}
	r.ConfineExe, r.ConfineABI = exe, abi
	log.Printf("p2psandbox: jobs confined with Landlock ABI %d", abi)
	return nil
}
