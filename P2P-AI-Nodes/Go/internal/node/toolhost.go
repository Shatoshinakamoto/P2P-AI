package node

// toolhost.go - the Go node's supervisor and MCP client for a built-in toolkit (MASTER-TODO
// section 4, slice F1; design record decision D10; guide docs/features/node-workspace-tools.md).
//
// The tool host starts the toolkit (a Node.js MCP server, toolkits.go) as a child process,
// talks MCP to it over stdin/stdout (newline-delimited JSON-RPC 2.0: initialize, tools/list,
// tools/call, ping, notifications/cancelled), checks it with a ping every 30 seconds and
// restarts it when it exits, with backoff and a crash-loop limit. The node's signed
// workspace_tool command (workspace_tool.go) is the only caller.
//
// Inputs / trust boundaries: the toolkit process is treated as untrusted output: every line
// it writes is size-capped and parsed defensively, requests it sends (sampling, roots,
// elicitation) are refused, and results are passed on marked untrusted. Tool arguments are
// checked by workspace_tool.go before they get here.
//
// SECURITY controls:
//   - Least privilege for the child (CWE-250, NIST AC-6): the Node.js permission model
//     limits file reads to the toolkit folder and the workspace root and writes to the
//     workspace root, and refuses child processes, workers, native add-ons and WASI; code
//     generation from strings is off and __proto__ access throws (CWE-94, CWE-1321). With
//     network_isolation "auto" or "required" the child has no network: on Linux an empty
//     network namespace when the kernel allows it, on Windows an AppContainer with no
//     network capability and file access only to the toolkit folder and the workspace root
//     (toolhost_windows.go). It dies with the node (Linux Pdeathsig, Windows job object).
//   - No secrets reach the child: a fixed, minimal environment (no inherited variables, so
//     no NODE_OPTIONS, tokens or proxies), and neither the identity key nor the enrollment
//     token folder is readable under its permissions (CWE-200, CWE-526).
//   - Integrity: protocol version, server name and version, and the SHA-256 of the tool
//     manifest must match the pinned values, or tools stay off (NIST SI-7).
//   - Bounded resources (CWE-400, CWE-770): message size cap (a larger line kills the
//     child), concurrent call cap, per-call deadline with notifications/cancelled, a V8 heap
//     cap, a stuck write kills the child, three timeouts in a row restart it, at most five
//     restarts in ten minutes.
//   - Fail safe: a crash, timeout or bad message fails the call with a fixed error and never
//     takes the node down; errors carry fixed codes, never paths or toolkit output (CWE-209).
//   - Logs hold tool names, durations and fixed reasons only; the toolkit's stderr is
//     sanitized, truncated and rate-limited (CWE-117, CWE-532).
//
// Dependencies: Go standard library only; Node.js 22.13 or later on the machine (the
// version with the stable permission model), named by mcp_host.node_path.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// mcpProtocolVersion is the MCP version the node asks for; mcpProtocolVersions lists
	// the versions it accepts in the answer.
	mcpProtocolVersion = "2025-06-18"
	// toolMetaWorkspace is the request metadata key naming a call's workspace.
	toolMetaWorkspace = "p2p-ai/workspace_id"
	// minNodeMajor/minNodeMinor: Node.js 22.13 made the permission model stable.
	minNodeMajor, minNodeMinor = 22, 13
	// handshakeTimeout bounds start, initialize and tools/list together.
	handshakeTimeout = 15 * time.Second
	// maxRestarts restarts within restartWindow stop the supervisor (crash loop).
	maxRestarts   = 5
	restartWindow = 10 * time.Minute
	// maxBackoff is the longest wait before a restart.
	maxBackoff = 60 * time.Second
	// maxTimeoutsInRow consecutive call timeouts restart the child.
	maxTimeoutsInRow = 3
	// maxContentItems bounds the content blocks of one result.
	maxContentItems = 16
	// heapLimitMB caps the child's V8 heap.
	heapLimitMB = 256
)

var (
	mcpProtocolVersions = map[string]bool{"2025-06-18": true, "2025-03-26": true}
	nodeVersionRe       = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)\s*$`)
	// pingEvery is how often the supervisor checks the child, pingTimeout how long a ping
	// may take before the child counts as hung, and restartBackoff the first wait before a
	// restart (variables for tests).
	pingEvery      = 30 * time.Second
	pingTimeout    = 5 * time.Second
	restartBackoff = time.Second
	// errHostDown is returned while the child is not running.
	errHostDown = failSync("unavailable", "workspace tools are not running on this node")
)

// ToolHost supervises one toolkit process.
type ToolHost struct {
	cfg     MCPHostConfig
	kit     *toolkit
	root    string // workspace root, resolved (no links)
	limits  WorkspaceLimits
	nodeBin string
	nodeVer string
	kitDir  string
	sem     chan struct{}
	stopCh  chan struct{}
	stopped sync.Once
	wg      sync.WaitGroup

	mu       sync.Mutex
	proc     *hostProc
	state    string // "ready", "restarting", "failed", "stopped"
	restarts []time.Time
	timeouts int
	isolated bool // the current child runs in its own network namespace
}

// hostProc is one running child.
// procHandle is the running toolkit process, however it was started (os/exec, or the Windows
// AppContainer launcher in toolhost_windows.go).
type procHandle interface {
	Wait() error
	Kill() error
}

// execProc adapts an *exec.Cmd to procHandle.
type execProc struct{ cmd *exec.Cmd }

func (e execProc) Wait() error { return e.cmd.Wait() }
func (e execProc) Kill() error {
	if e.cmd.Process == nil {
		return nil
	}
	return e.cmd.Process.Kill()
}

type hostProc struct {
	cmd     procHandle
	stdin   io.WriteCloser
	wmu     sync.Mutex
	pmu     sync.Mutex
	pending map[int64]chan rpcMsg
	closed  bool
	next    atomic.Int64
	done    chan struct{} // closed when the child is gone and pending calls failed
	exitErr error         // why pending calls failed (errHostDown or an output error)
	started time.Time
	maxLine int
}

// rpcMsg is one JSON-RPC message in either direction.
type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  any             `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcErrorBody   `json:"error,omitempty"`
}

type rpcErrorBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ToolResult is the checked result of one tools/call.
type ToolResult struct {
	IsError    bool
	Structured map[string]any // structuredContent, when the toolkit sent one
	Text       string         // the joined text content, when there was no structuredContent
}

// NewToolHost checks the configuration and the Node.js runtime, extracts the toolkit, starts
// it and completes the MCP handshake. Any failure is returned (the node then refuses to
// start, so a misconfiguration is visible instead of silently disabling tools).
func NewToolHost(cfg MCPHostConfig, wm *WorkspaceManager, kit *toolkit) (*ToolHost, error) {
	if wm == nil {
		return nil, cfgErr("mcp_host needs a workspace root")
	}
	if cfg.NetworkIsolation == "required" && !netIsolationSupported {
		return nil, cfgErr("mcp_host.network_isolation \"required\" is only supported on Linux and Windows")
	}
	bin, err := checkNodeBinary(cfg.NodePath)
	if err != nil {
		return nil, err
	}
	ver, err := nodeVersion(bin)
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(wm.rootPath)
	if err != nil {
		return nil, cfgErr("cannot resolve workspace_root")
	}
	base, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return nil, cfgErr("cannot resolve the temporary folder")
	}
	// SECURITY: Node.js permission flags treat ',' as a list separator in some versions and
	// '*' as a wildcard; a path holding either would grant more than intended.
	if strings.ContainsAny(root, ",*") || strings.ContainsAny(base, ",*") {
		return nil, cfgErr("workspace_root and the temporary folder must not contain ',' or '*'")
	}
	dir, err := kit.extract(base)
	if err != nil {
		return nil, cfgErr("%v", err)
	}
	h := &ToolHost{cfg: cfg, kit: kit, root: root, limits: wm.limits, nodeBin: bin, nodeVer: ver, kitDir: dir,
		sem: make(chan struct{}, cfg.MaxConcurrent), stopCh: make(chan struct{})}
	p, iso, err := h.spawn()
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	h.proc, h.state, h.isolated = p, "ready", iso
	log.Printf("workspace tools: %s %s ready (Node.js %s, %d tools, read-only %v, network isolated %v)",
		kit.Name, kit.Version, ver, len(kit.Tools), cfg.ReadOnly, h.isolated)
	h.wg.Add(1)
	go h.supervise()
	return h, nil
}

// checkNodeBinary resolves mcp_host.node_path to a regular, executable file.
//
// SECURITY: an absolute path only, never a PATH lookup, so a planted "node" earlier on the
// PATH cannot be started (CWE-426, CWE-427).
func checkNodeBinary(p string) (string, error) {
	if p == "" || !filepath.IsAbs(p) {
		return "", cfgErr("mcp_host.node_path must be an absolute path")
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", cfgErr("mcp_host.node_path does not exist")
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() {
		return "", cfgErr("mcp_host.node_path is not a regular file")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
		return "", cfgErr("mcp_host.node_path is not executable")
	}
	return real, nil
}

// nodeVersion runs `node --version` (minimal environment, 10 s, 64 bytes of output) and
// checks it is at least 22.13.
func nodeVersion(bin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = toolEnv()
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &out, n: 64}
	if err := cmd.Run(); err != nil {
		return "", cfgErr("mcp_host.node_path did not run")
	}
	m := nodeVersionRe.FindStringSubmatch(out.String())
	if m == nil {
		return "", cfgErr("mcp_host.node_path did not report a Node.js version")
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < minNodeMajor || (major == minNodeMajor && minor < minNodeMinor) {
		return "", cfgErr("mcp_host needs Node.js %d.%d or later (found %s)", minNodeMajor, minNodeMinor, strings.TrimSpace(out.String()))
	}
	return "v" + m[1] + "." + m[2] + "." + m[3], nil
}

// toolEnv is the whole environment of the child.
//
// SECURITY: nothing is inherited from the node (CWE-526): no NODE_OPTIONS (which could load
// code), no proxy settings, no tokens. Windows needs SystemRoot for the C runtime.
func toolEnv() []string {
	env := []string{"LANG=C.UTF-8", "TZ=UTC"}
	if runtime.GOOS == "windows" {
		if v := os.Getenv("SystemRoot"); v != "" {
			env = append(env, "SystemRoot="+v)
		}
	}
	return env
}

// limitedWriter keeps at most n bytes and drops the rest.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

// nodeArgs is the child's command line (see server.mjs).
func (h *ToolHost) nodeArgs() []string {
	args := []string{
		"--permission",
		"--allow-fs-read=" + h.kitDir,
		"--allow-fs-read=" + h.root,
		"--allow-fs-write=" + h.root,
		"--disallow-code-generation-from-strings",
		"--disable-proto=throw",
		"--max-old-space-size=" + strconv.Itoa(heapLimitMB),
		filepath.Join(h.kitDir, h.kit.Entry),
		"--root", h.root,
		"--max-file-bytes", strconv.FormatInt(h.limits.MaxFileBytes, 10),
		"--max-workspace-bytes", strconv.FormatInt(h.limits.MaxWorkspaceBytes, 10),
		"--max-entries", strconv.Itoa(h.limits.MaxEntries),
		"--max-output-bytes", strconv.Itoa(h.cfg.MaxOutputBytes),
	}
	if h.cfg.ReadOnly {
		args = append(args, "--read-only")
	}
	return args
}

// spawn starts a child and completes the handshake. It reports whether the child runs in
// its own network namespace.
func (h *ToolHost) spawn() (*hostProc, bool, error) {
	isolate := netIsolationSupported && h.cfg.NetworkIsolation != "off"
	p, err := h.start(isolate)
	if err != nil && isolate && h.cfg.NetworkIsolation == "auto" {
		// Containers usually forbid new namespaces (seccomp): the process cannot even be
		// created. Run without, as "auto" allows.
		log.Printf("workspace tools: network isolation unavailable here; running the toolkit without it (network_isolation auto)")
		isolate = false
		p, err = h.start(false)
	}
	if err != nil {
		return nil, false, err
	}
	if err := h.shake(p); err != nil {
		// SECURITY: fall back only when the child never answered initialize (an AppContainer
		// that cannot reach something the runtime needs). A toolkit that answered and was
		// refused (wrong server, version, MCP version or manifest) is refused here, so it never
		// gets a second, unisolated run with network access (fail closed, CWE-636).
		if !isolate || h.cfg.NetworkIsolation != "auto" || !errors.Is(err, errNoInitialize) {
			return nil, false, err
		}
		// "auto" then runs without isolation, and says so.
		log.Printf("workspace tools: the toolkit did not start with network isolation; running it without (network_isolation auto)")
		if p, err = h.start(false); err != nil {
			return nil, false, err
		}
		if err := h.shake(p); err != nil {
			return nil, false, err
		}
		return p, false, nil
	}
	return p, isolate, nil
}

// shake runs the handshake with its deadline and kills the child if it fails.
func (h *ToolHost) shake(p *hostProc) error {
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	if err := h.handshake(ctx, p); err != nil {
		p.kill()
		<-p.done
		return err
	}
	return nil
}

// start launches the child process and its reader goroutines.
func (h *ToolHost) start(isolate bool) (*hostProc, error) {
	if isolate && containedStart {
		// Windows: an AppContainer without network capabilities (toolhost_windows.go).
		// Node's module loader resolves the entry script with its JavaScript realpath, which
		// lstat()s every folder from the drive root down. An AppContainer may not read C:\ or
		// the user's profile folders, so that walk fails with EPERM before the toolkit runs.
		// --preserve-symlinks(-main) skips the walk for modules. SECURITY: this changes only how
		// module paths are named, not what may be read: the kit folder holds only the files
		// toolkit.go wrote and checked (no links), and the AppContainer plus --permission still
		// limit reads to the kit and workspace folders. The kit's own realpath of the workspace
		// root uses the native call (GetFinalPathNameByHandle), which needs no ancestor access.
		args := append([]string{"--preserve-symlinks", "--preserve-symlinks-main"}, h.nodeArgs()...)
		proc, stdin, stdout, stderr, err := startContained(h.nodeBin, args, toolEnv(), h.kitDir, h.kitDir, h.root)
		if err != nil {
			log.Printf("workspace tools: cannot start the toolkit in an AppContainer: %v", err) // fixed step names and Windows error codes only, no paths (CWE-209)
			return nil, errors.New("workspace tools: cannot start the toolkit with network isolation")
		}
		return h.run(proc, stdin, stdout, stderr), nil
	}
	cmd := exec.Command(h.nodeBin, h.nodeArgs()...)
	cmd.Env = toolEnv()
	cmd.Dir = h.kitDir
	cmd.SysProcAttr = toolProcAttr(isolate)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.New("workspace tools: cannot create pipes")
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errors.New("workspace tools: cannot create pipes")
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, errors.New("workspace tools: cannot create pipes")
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("workspace tools: cannot start the toolkit")
	}
	return h.run(execProc{cmd}, stdin, stdout, stderr), nil
}

// run wraps a started child and starts its reader goroutines.
func (h *ToolHost) run(cmd procHandle, stdin io.WriteCloser, stdout, stderr io.Reader) *hostProc {
	p := &hostProc{cmd: cmd, stdin: stdin, pending: map[int64]chan rpcMsg{}, done: make(chan struct{}),
		exitErr: errHostDown, started: time.Now(), maxLine: h.cfg.MaxOutputBytes + 4096}
	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		drainStderr(stderr)
	}()
	go p.readLoop(stdout, errDone)
	return p
}

// errNoInitialize means the child never answered initialize: it did not start or died at once.
var errNoInitialize = errors.New("workspace tools: the toolkit did not complete initialize")

// handshake runs initialize, notifications/initialized and tools/list and checks the answers.
func (h *ToolHost) handshake(ctx context.Context, p *hostProc) error {
	raw, err := p.request(ctx, "initialize", map[string]any{"protocolVersion": mcpProtocolVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "p2p-ai-node", "version": Version}})
	if err != nil {
		return errNoInitialize
	}
	var init struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if json.Unmarshal(raw, &init) != nil || !mcpProtocolVersions[init.ProtocolVersion] {
		return errors.New("workspace tools: the toolkit speaks an unsupported MCP version")
	}
	if init.ServerInfo.Name != h.kit.ServerName || init.ServerInfo.Version != h.kit.Version {
		return errors.New("workspace tools: the toolkit is not the expected server or version")
	}
	if err := p.notify(ctx, "notifications/initialized", map[string]any{}); err != nil {
		return errors.New("workspace tools: the toolkit stopped during initialize")
	}
	raw, err = p.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		return errors.New("workspace tools: the toolkit did not list its tools")
	}
	var list struct {
		Tools      []json.RawMessage `json:"tools"`
		NextCursor string            `json:"nextCursor"`
	}
	if json.Unmarshal(raw, &list) != nil || list.NextCursor != "" {
		return errors.New("workspace tools: the toolkit sent an invalid tool list")
	}
	digest, names, err := manifestOf(list.Tools)
	if err != nil {
		return errors.New("workspace tools: the toolkit sent an invalid tool list")
	}
	// SECURITY: fixed, pinned manifest; anything else keeps tools off (NIST SI-7).
	if digest != h.kit.Manifest || strings.Join(names, ",") != strings.Join(h.kit.toolNames(), ",") {
		return errors.New("workspace tools: the toolkit's tool manifest does not match its pinned digest")
	}
	return nil
}

// manifestOf returns the manifest digest (SHA-256 of the tool list re-encoded with sorted
// keys) and the sorted tool names.
func manifestOf(tools []json.RawMessage) (string, []string, error) {
	canon := make([]any, 0, len(tools))
	names := make([]string, 0, len(tools))
	for _, raw := range tools {
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", nil, err
		}
		name, _ := v["name"].(string)
		if name == "" {
			return "", nil, errors.New("tool without a name")
		}
		names = append(names, name)
		canon = append(canon, v)
	}
	b, err := json.Marshal(canon)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(b)
	sort.Strings(names)
	return hex.EncodeToString(sum[:]), names, nil
}

// readLoop reads the child's stdout until it ends, then reaps the child and fails every
// pending call.
func (p *hostProc) readLoop(stdout io.Reader, errDone chan struct{}) {
	r := bufio.NewReaderSize(stdout, 64<<10)
	for {
		line, err := readLine(r, p.maxLine)
		if err != nil {
			if errors.Is(err, errLineTooLong) {
				// SECURITY: an oversized message is a protocol violation (CWE-400).
				log.Printf("workspace tools: the toolkit sent a message over %d bytes; restarting it", p.maxLine)
				p.setExitErr(failSync("resource_exhausted", "the tool result is larger than this node returns"))
			}
			break
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		p.dispatch(line)
	}
	p.kill()
	// The pipes must be drained before Wait (os/exec rule).
	_, _ = io.Copy(io.Discard, stdout)
	<-errDone
	_ = p.cmd.Wait()
	p.pmu.Lock()
	p.closed = true
	// done closes before the waiting calls fail, so a caller that sees its call fail also
	// sees the host as not ready.
	close(p.done)
	for id, ch := range p.pending {
		close(ch)
		delete(p.pending, id)
	}
	p.pmu.Unlock()
}

var errLineTooLong = errors.New("line too long")

// readLine returns the next line without its newline, refusing lines over max bytes.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) > max+1 {
			return nil, errLineTooLong
		}
		buf = append(buf, chunk...)
		if err == nil {
			return bytes.TrimRight(buf, "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

// dispatch routes one message from the child.
func (p *hostProc) dispatch(line []byte) {
	var m rpcMsg
	if json.Unmarshal(line, &m) != nil || m.JSONRPC != "2.0" {
		return // not a JSON-RPC message: ignored (never logged, it may hold data)
	}
	if m.Method != "" {
		if len(m.ID) > 0 && string(m.ID) != "null" {
			// SECURITY: the toolkit may not ask the node for anything (sampling, roots,
			// elicitation): deny by default.
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = p.write(ctx, rpcMsg{JSONRPC: "2.0", ID: m.ID, Error: &rpcErrorBody{Code: -32601, Message: "not supported"}})
			}()
		}
		return // notifications (progress, logging) are not used
	}
	id, err := strconv.ParseInt(string(m.ID), 10, 64)
	if err != nil {
		return
	}
	p.pmu.Lock()
	ch := p.pending[id]
	delete(p.pending, id)
	p.pmu.Unlock()
	if ch != nil {
		ch <- m
	}
}

// setExitErr records why pending calls fail (first reason wins).
func (p *hostProc) setExitErr(err error) {
	p.pmu.Lock()
	if p.exitErr == errHostDown {
		p.exitErr = err
	}
	p.pmu.Unlock()
}

// kill stops the child (idempotent).
func (p *hostProc) kill() {
	_ = p.cmd.Kill()
}

// write sends one message. A write that does not finish before ctx ends kills the child,
// which also unblocks the write (a child that stops reading must not hang the node).
func (p *hostProc) write(ctx context.Context, m rpcMsg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	p.wmu.Lock()
	defer p.wmu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := p.stdin.Write(b)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		p.kill()
		<-done
		return ctx.Err()
	}
}

// notify sends a notification.
func (p *hostProc) notify(ctx context.Context, method string, params any) error {
	return p.write(ctx, rpcMsg{JSONRPC: "2.0", Method: method, Params: params})
}

// request sends a request and waits for its answer. When ctx ends first, the toolkit gets
// notifications/cancelled for it and ctx's error is returned.
func (p *hostProc) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := p.next.Add(1)
	ch := make(chan rpcMsg, 1)
	p.pmu.Lock()
	if p.closed {
		err := p.exitErr
		p.pmu.Unlock()
		return nil, err
	}
	p.pending[id] = ch
	p.pmu.Unlock()
	if err := p.write(ctx, rpcMsg{JSONRPC: "2.0", ID: json.RawMessage(strconv.FormatInt(id, 10)), Method: method, Params: params}); err != nil {
		p.forget(id)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errHostDown
	}
	select {
	case m, ok := <-ch:
		if !ok {
			p.pmu.Lock()
			err := p.exitErr
			p.pmu.Unlock()
			return nil, err
		}
		if m.Error != nil {
			return nil, &rpcCallError{code: m.Error.Code}
		}
		return m.Result, nil
	case <-ctx.Done():
		p.forget(id)
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = p.notify(cctx, "notifications/cancelled", map[string]any{"requestId": id, "reason": "deadline"})
		return nil, ctx.Err()
	}
}

// forget drops a pending request.
func (p *hostProc) forget(id int64) {
	p.pmu.Lock()
	delete(p.pending, id)
	p.pmu.Unlock()
}

// rpcCallError is a JSON-RPC error answer (its message is not kept: it is toolkit output).
type rpcCallError struct{ code int }

func (e *rpcCallError) Error() string { return "json-rpc error " + strconv.Itoa(e.code) }

// drainStderr logs the child's stderr: control characters removed, lines cut to 200 bytes,
// at most 20 lines a minute.
//
// SECURITY: log injection and log flooding (CWE-117, CWE-400); the toolkit writes only
// fixed messages there, never arguments or contents.
func drainStderr(r io.Reader) {
	br := bufio.NewReaderSize(r, 4096)
	window := time.Now()
	n, dropped := 0, 0
	for {
		line, err := readLine(br, 4096)
		if errors.Is(err, errLineTooLong) {
			line = []byte("(line too long)")
		} else if err != nil {
			break
		}
		if time.Since(window) > time.Minute {
			if dropped > 0 {
				log.Printf("workspace tools: %d toolkit log line(s) dropped", dropped)
			}
			window, n, dropped = time.Now(), 0, 0
		}
		if n >= 20 {
			dropped++
			continue
		}
		n++
		clean := strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, string(line))
		if len(clean) > 200 {
			clean = clean[:200]
		}
		log.Printf("workspace tools: toolkit: %s", clean)
	}
}

// supervise restarts the child when it exits and pings it while it runs.
func (h *ToolHost) supervise() {
	defer h.wg.Done()
	backoff := restartBackoff
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	for {
		h.mu.Lock()
		p := h.proc
		h.mu.Unlock()
		if p == nil {
			select {
			case <-h.stopCh:
				return
			case <-time.After(backoff):
			}
			if !h.allowRestart() {
				h.setState("failed")
				log.Printf("workspace tools: the toolkit failed %d times in %s; workspace tools stay off until the node restarts", maxRestarts, restartWindow)
				return
			}
			np, iso, err := h.spawn()
			if err != nil {
				log.Printf("workspace tools: restart failed: %v", err)
				backoff = min(backoff*2, maxBackoff)
				continue
			}
			h.mu.Lock()
			if h.state == "stopped" {
				h.mu.Unlock()
				np.kill()
				<-np.done
				return
			}
			h.proc, h.state, h.timeouts, h.isolated = np, "ready", 0, iso
			h.mu.Unlock()
			log.Printf("workspace tools: toolkit restarted")
			continue
		}
		select {
		case <-h.stopCh:
			return
		case <-p.done:
			h.mu.Lock()
			if h.proc == p {
				h.proc, h.state = nil, "restarting"
			}
			h.mu.Unlock()
			if time.Since(p.started) > time.Minute {
				backoff = restartBackoff
			} else {
				backoff = min(backoff*2, maxBackoff)
			}
			log.Printf("workspace tools: the toolkit stopped; restarting in %s", backoff)
		case <-tick.C:
			select {
			case <-p.done:
				continue // already gone (for example killed after a missed ping): handled above
			default:
			}
			// SECURITY: a child that stops answering (hung, or stuck in a loop) is replaced,
			// so a wedged toolkit cannot hold the tool host's slots forever (CWE-400).
			ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
			_, err := p.request(ctx, "ping", map[string]any{})
			cancel()
			select {
			case <-h.stopCh:
				return // Close stopped the child while the ping ran
			default:
			}
			if err != nil {
				log.Printf("workspace tools: the toolkit did not answer a ping; restarting it")
				p.kill()
			}
		}
	}
}

// allowRestart records a restart and reports whether the crash-loop limit allows it.
func (h *ToolHost) allowRestart() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	kept := h.restarts[:0]
	for _, t := range h.restarts {
		if now.Sub(t) < restartWindow {
			kept = append(kept, t)
		}
	}
	h.restarts = kept
	if len(h.restarts) >= maxRestarts {
		return false
	}
	h.restarts = append(h.restarts, now)
	return true
}

func (h *ToolHost) setState(s string) {
	h.mu.Lock()
	h.state = s
	h.mu.Unlock()
}

// Ready reports whether a child is running.
func (h *ToolHost) Ready() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.state != "ready" || h.proc == nil {
		return false
	}
	// A child that just exited is not ready, even before the supervisor has noticed, so
	// the node stops advertising tools at once.
	select {
	case <-h.proc.done:
		return false
	default:
		return true
	}
}

// Describe is the "tools" entry of the node's workspace capabilities.
func (h *ToolHost) Describe() map[string]any {
	tools := make([]map[string]any, 0, len(h.kit.Tools))
	for _, n := range h.kit.toolNames() {
		spec := h.kit.Tools[n]
		if spec.Write && h.cfg.ReadOnly {
			continue
		}
		tools = append(tools, map[string]any{"name": n, "write": spec.Write})
	}
	h.mu.Lock()
	iso := h.isolated
	h.mu.Unlock()
	return map[string]any{"toolkit": h.kit.Name, "version": h.kit.Version, "manifest_sha256": h.kit.Manifest,
		"read_only": h.cfg.ReadOnly, "network_isolated": iso, "tools": tools}
}

// Call runs one tool in workspace wsID. The caller has validated the tool name and its path
// arguments (workspace_tool.go) and holds the workspace's lock.
func (h *ToolHost) Call(ctx context.Context, wsID, tool string, args map[string]any) (*ToolResult, error) {
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	case <-ctx.Done():
		return nil, failSync("resource_exhausted", "too many tool calls at once")
	}
	h.mu.Lock()
	p := h.proc
	ready := h.state == "ready"
	h.mu.Unlock()
	if p == nil || !ready {
		return nil, errHostDown
	}
	raw, err := p.request(ctx, "tools/call", map[string]any{"name": tool, "arguments": args,
		"_meta": map[string]any{toolMetaWorkspace: wsID}})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			h.noteTimeout(p)
			return nil, failSync("deadline_exceeded", "the tool did not finish in time")
		}
		var ce *rpcCallError
		if errors.As(err, &ce) {
			if ce.code == -32602 {
				return nil, failSync("invalid_argument", "the toolkit refused the call")
			}
			return nil, failSync("internal", "the toolkit refused the call")
		}
		var se *syncErr
		if errors.As(err, &se) {
			return nil, se
		}
		return nil, errHostDown
	}
	h.mu.Lock()
	h.timeouts = 0
	h.mu.Unlock()
	return parseToolResult(raw)
}

// noteTimeout counts a timed-out call; maxTimeoutsInRow in a row restart the child.
func (h *ToolHost) noteTimeout(p *hostProc) {
	h.mu.Lock()
	h.timeouts++
	restart := h.timeouts >= maxTimeoutsInRow && h.proc == p
	if restart {
		h.timeouts = 0
	}
	h.mu.Unlock()
	if restart {
		log.Printf("workspace tools: %d calls in a row timed out; restarting the toolkit", maxTimeoutsInRow)
		p.kill()
	}
}

// parseToolResult checks a CallToolResult: text content only, at most maxContentItems
// blocks, structuredContent an object.
func parseToolResult(raw json.RawMessage) (*ToolResult, error) {
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		IsError           bool            `json:"isError"`
	}
	bad := failSync("internal", "the toolkit sent an invalid result")
	if json.Unmarshal(raw, &r) != nil || len(r.Content) > maxContentItems {
		return nil, bad
	}
	out := &ToolResult{IsError: r.IsError}
	if len(r.StructuredContent) > 0 && string(r.StructuredContent) != "null" {
		if json.Unmarshal(r.StructuredContent, &out.Structured) != nil || out.Structured == nil {
			return nil, bad
		}
		return out, nil
	}
	var sb strings.Builder
	for _, c := range r.Content {
		// SECURITY: only text is passed on; images, audio and embedded resources are not
		// part of this toolkit and are refused rather than forwarded.
		if c.Type != "text" {
			return nil, bad
		}
		sb.WriteString(c.Text)
	}
	out.Text = sb.String()
	return out, nil
}

// Close stops the child and the supervisor and removes the toolkit folder.
func (h *ToolHost) Close() {
	h.stopped.Do(func() {
		h.mu.Lock()
		h.state = "stopped"
		p := h.proc
		h.proc = nil
		h.mu.Unlock()
		close(h.stopCh)
		if p != nil {
			// Closing stdin lets the toolkit finish and exit; it is killed after 2 seconds.
			_ = p.stdin.Close()
			select {
			case <-p.done:
			case <-time.After(2 * time.Second):
				p.kill()
				<-p.done
			}
		}
		h.wg.Wait()
		_ = os.RemoveAll(h.kitDir)
	})
}

// String is used in logs and errors (no paths).
func (h *ToolHost) String() string { return fmt.Sprintf("%s %s", h.kit.Name, h.kit.Version) }
