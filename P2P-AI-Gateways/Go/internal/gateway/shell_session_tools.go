// shell_session_tools.go -- the shell-session toolkit: long-running processes for models in the
// sandbox runner of the node that holds a project's copy (step 4 of
// docs/features/node-net-compose-desktop-design.md; runner half docs/features/sandbox-sessions.md;
// guide docs/features/shell-session-tools.md).
//
// What it does: six sandbox-kind tools that drive one process session per project and run (or per
// project and key for direct calls through the tool routes):
//
//	process_start  {argv, cwd?, timeout_s?}                 start a program (opens the session first)
//	process_read   {proc_id, offset?, max_bytes?, wait_ms?} output after a byte offset, optional wait
//	process_write  {proc_id, data?, close_stdin?}           text to the program's input
//	process_stop   {proc_id}                                SIGTERM, then SIGKILL after 2 s
//	process_list   {}                                       the session's processes
//	session_close  {}                                       end the session and free the sandbox
//
// How it works: the first process_start of a run signs a session_open naming the project's copy
// (a snapshot, like run_command) and queues it on the node holding the copy; the node passes it to
// its runner, which keeps the session. Every later call signs one session_op. The session holds the
// node's runner (the peer's run slot) until session_close, the end of the agent run, the idle limit
// or its wall clock; the gateway's own timer frees the slot when the runner's idle limit passed.
//
// Inputs / trust boundaries: the caller is a user key with the editor role (or an agent run of one);
// argv and data are written by a model (untrusted); the node's answers are untrusted (rebuilt from
// allow-listed fields here).
//
// SECURITY controls:
//   - Deny by default: off unless GATEWAY_SHELL_SESSIONS, and like every sandbox tool only with
//     GATEWAY_WORKSPACE_TOOLS and a GATEWAY_EXEC that covers the key; the editor role is needed
//     (NIST CM-7, AC-3, AC-6, CWE-862). process_start and process_write run code the model chose, so
//     agent runs ask the owner to approve each call (access class exec); read, list, stop and close
//     run nothing new (class read).
//   - Isolation: processes run only in the runner (no network, non-root, read-only root, PID 1 that
//     kills every process at close), on a snapshot of the copy, never in the node's copy itself
//     (CWE-918, CWE-250, CWE-404). One session per project and run, so two runs never share
//     processes (NIST SC-4).
//   - Re-checked at every call: the node is still the same session of an approved node at the
//     caller's trust level that serves the key's origin (AC-3, AC-4, CWE-613).
//   - Bounded: argv, data, offsets, sizes and waits are checked before anything is signed; at most
//     maxProcSessionsPerKey sessions per key and maxProcSessions gateway-wide; the run and per-key
//     concurrency slots for each call; one call per session at a time (CWE-400, CWE-770).
//   - Untrusted output: answers are rebuilt from allow-listed fields with bounded sizes, returned with
//     untrusted:true and verification:"self_reported"; only known runner texts are passed on
//     (CWE-345, CWE-209, OWASP LLM01). Logs carry ids and outcomes, never argv or data (CWE-532).
//
// Dependencies: Go standard library only.
package gateway

import (
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	shellSessionToolkit = "shell-session"
	// Bounds the gateway checks before signing; the runner applies the same ones again
	// (P2P-AI-Nodes/Go/internal/sandbox/session.go).
	procReadMax       = 64 << 10
	procReadDefault   = 16 << 10
	procWriteMax      = 4096
	procWaitMaxMS     = 5000
	procMaxStarts     = 16
	procSessionIdleS  = 300  // the runner's default idle limit
	procSessionWallS  = 1800 // at most, and never above the runner's max_session_s
	procSessionOpenS  = 90   // how long the gateway waits for a session_open answer
	procOpMarginS     = 30   // added to an operation's own wait for the node's heartbeat
	procExpiryMarginS = 15   // the gateway frees the slot this long after the runner's idle limit
	// maxProcSessions and maxProcSessionsPerKey bound how many volunteers' runners sessions hold.
	maxProcSessions       = 32
	maxProcSessionsPerKey = 2
	// procDataMax bounds the output text in one answer: 64 KiB of bytes can become up to three
	// times as many in a JSON string when invalid UTF-8 is replaced.
	procDataMax = 3 * procReadMax
)

var (
	procIDRe        = regexp.MustCompile(`^p[0-9]{1,2}$`)
	procSignalRe    = regexp.MustCompile(`^[a-z0-9 ]{1,32}$`)
	procStartedAtRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	procStates      = map[string]bool{"running": true, "exited": true, "stopped": true, "timed_out": true}
	// procRunnerTexts are the runner's own fixed messages (session.go, server.go). Only these pass to
	// the model; anything else becomes the generic text of its code (CWE-209, CWE-345).
	procRunnerTexts = map[string]bool{"no such process in this session": true, "command not found": true,
		"cwd is not a directory": true, "process could not start": true, "the session is ending": true,
		"too many processes are running in this session": true, "this session started its most processes": true,
		"the process input is closed": true, "the process is not reading its input": true}
	// sessionToolNames lists the toolkit's tools (nodeToolNames offers them only on nodes with sessions).
	sessionToolNames = map[string]bool{}
)

// procSession is the gateway's record of one open session. Guarded by nodeAttach.mu.
type procSession struct {
	id        string // the runner's session id, "ses-" and 16 hex
	key       string // project id + "|" + scope
	projectID string
	scope     string // the agent run id, or "key:" + key id for direct calls
	keyID     string
	peerID    string
	peerSess  string // the peer's token hash when the session opened (a restart ends it)
	wsID      string
	manifest  string // the snapshot's manifest, as the runner reported it
	version   int64  // the copy's version when the snapshot was taken
	matches   bool   // the snapshot's manifest is the copied version's
	idle      time.Duration
	deadline  time.Time
	lastOp    time.Time
	busy      bool
	open      bool // the runner confirmed the open
	starts    int
	timer     *time.Timer
}

func init() {
	toolkitVersions[shellSessionToolkit] = "0.1.0"
	// SECURITY: off unless the operator turns it on (NIST CM-7): a session holds a volunteer's runner.
	toolkitGates[shellSessionToolkit] = func(g *Gateway) bool { return g.Cfg.ShellSessions }
	obj := func(props Map, required ...string) Map {
		m := Map{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	procID := Map{"type": "string", "pattern": "^p[0-9]{1,2}$", "description": "The process id process_start returned, for example \"p1\"."}
	tools := []workspaceTool{
		{Name: "process_start", PathArgs: []string{"cwd"}, RootOK: map[string]bool{"cwd": true},
			Desc: "Start a long-running program in this run's sandbox session (no network, no shell), for example a " +
				"server, a REPL or a watcher. The session uses a snapshot of the workspace taken when it opens; " +
				"later file changes are not in it until session_close. Returns proc_id; read the output with process_read.",
			Params: obj(Map{
				"argv": Map{"type": "array", "minItems": 1, "maxItems": runMaxArgs, "items": Map{"type": "string", "maxLength": runMaxArgBytes},
					"description": "Program and its arguments, for example [\"python3\", \"-u\", \"-m\", \"http.server\", \"8000\"]. Not a shell string."},
				"cwd":       Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root."},
				"timeout_s": Map{"type": "integer", "minimum": 1, "maximum": procSessionWallS, "description": "Stop the program after this many seconds (default: when the session ends)."},
			}, "argv")},
		{Name: "process_read",
			Desc: "Read new output (stdout and stderr together) of a session process after a byte offset. Pass the " +
				"next_offset of the last read to continue; wait_ms waits up to 5000 ms for new output. eof is true " +
				"when the process ended and everything was read.",
			Params: obj(Map{"proc_id": procID,
				"offset":    Map{"type": "integer", "minimum": 0, "description": "Byte offset to read from (default 0)."},
				"max_bytes": Map{"type": "integer", "minimum": 1, "maximum": procReadMax, "description": fmt.Sprintf("Most bytes to return (default %d).", procReadDefault)},
				"wait_ms":   Map{"type": "integer", "minimum": 0, "maximum": procWaitMaxMS, "description": "Wait this long for output when there is none yet (default 0)."},
			}, "proc_id")},
		{Name: "process_write",
			Desc: "Send text to the input of a session process, for example one line for a REPL (end it with \\n). " +
				"close_stdin ends the input.",
			Params: obj(Map{"proc_id": procID,
				"data":        Map{"type": "string", "maxLength": procWriteMax, "description": "Text to send (at most 4096 bytes)."},
				"close_stdin": Map{"type": "boolean", "description": "Close the input after the text (default false)."},
			}, "proc_id")},
		{Name: "process_stop", Desc: "Stop a session process (SIGTERM, then SIGKILL after 2 s).",
			Params: obj(Map{"proc_id": procID}, "proc_id")},
		{Name: "process_list", Desc: "List the processes of this run's sandbox session with their state and exit code.",
			Params: obj(Map{})},
		{Name: "session_close", Desc: "Close this run's sandbox session: stop every process and free the sandbox. " +
			"The next process_start opens a new session on a fresh snapshot of the workspace.",
			Params: obj(Map{})},
	}
	for _, t := range tools {
		t.Toolkit, t.Kind, t.Exec = shellSessionToolkit, toolKindSandbox, true
		// SECURITY: start and write run what the model chose: class exec, approval in runs. The others run
		// nothing new (ExecFixed: class read; the exec policy and the editor role still apply).
		t.ExecFixed = t.Name != "process_start" && t.Name != "process_write"
		workspaceTools[t.Name] = t
		sessionToolNames[t.Name] = true
	}
}

// sessionArgs checks a call's arguments against the tool's allow-list and types and returns the
// session_op fields to sign. SECURITY: every bound the runner applies is applied here first, and
// unknown arguments are refused (CWE-20, CWE-158, CWE-400).
func sessionArgs(name string, args Map) (Map, *apiErr) {
	allowed := map[string]map[string]bool{
		"process_start": {"argv": true, "cwd": true, "timeout_s": true},
		"process_read":  {"proc_id": true, "offset": true, "max_bytes": true, "wait_ms": true},
		"process_write": {"proc_id": true, "data": true, "close_stdin": true},
		"process_stop":  {"proc_id": true}, "process_list": {}, "session_close": {},
	}[name]
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !allowed[k] {
			return nil, badToolArg("unknown argument " + safeField(k))
		}
	}
	whole := func(k string, def, lo, hi float64) (float64, *apiErr) {
		v, has := args[k]
		if !has {
			return def, nil
		}
		f, ok := v.(float64)
		if !ok || f != math.Trunc(f) || f < lo || f > hi {
			return 0, badToolArg(fmt.Sprintf("%s must be a whole number from %.0f to %.0f", k, lo, hi))
		}
		return f, nil
	}
	op := Map{}
	if allowed["proc_id"] {
		id, _ := args["proc_id"].(string)
		if !procIDRe.MatchString(id) {
			return nil, badToolArg("proc_id must be the id process_start returned, for example p1")
		}
		op["proc_id"] = id
	}
	switch name {
	case "process_start":
		l, ok := args["argv"].([]any)
		if !ok || len(l) < 1 || len(l) > runMaxArgs {
			return nil, badToolArg(fmt.Sprintf("argv must be a list of 1 to %d strings (a program and its arguments, not a shell string)", runMaxArgs))
		}
		argv := make([]any, 0, len(l))
		for _, x := range l {
			s, isStr := x.(string)
			if !isStr || len(s) > runMaxArgBytes || strings.IndexByte(s, 0) >= 0 {
				return nil, badToolArg(fmt.Sprintf("argv entries must be strings of at most %d bytes without NUL", runMaxArgBytes))
			}
			argv = append(argv, s)
		}
		if argv[0] == "" {
			return nil, badToolArg("argv[0] must name a program")
		}
		op["op"], op["argv"] = "start", argv
		if c, has := args["cwd"]; has {
			op["cwd"] = c // checked by parseToolRequest (PathArgs)
		}
		if _, has := args["timeout_s"]; has {
			f, e := whole("timeout_s", 0, 1, procSessionWallS)
			if e != nil {
				return nil, e
			}
			op["timeout_s"] = f
		}
	case "process_read":
		off, e := whole("offset", 0, 0, 1<<50)
		if e != nil {
			return nil, e
		}
		n, e := whole("max_bytes", procReadDefault, 1, procReadMax)
		if e != nil {
			return nil, e
		}
		w, e := whole("wait_ms", 0, 0, procWaitMaxMS)
		if e != nil {
			return nil, e
		}
		op["op"], op["offset"], op["max_bytes"], op["wait_ms"] = "read", off, n, w
	case "process_write":
		op["op"] = "write"
		if v, has := args["data"]; has {
			s, isStr := v.(string)
			if !isStr || len(s) > procWriteMax {
				return nil, badToolArg(fmt.Sprintf("data must be text of at most %d bytes", procWriteMax))
			}
			op["data"] = s
		}
		if v, has := args["close_stdin"]; has {
			b, isBool := v.(bool)
			if !isBool {
				return nil, badToolArg("close_stdin must be true or false")
			}
			op["close_stdin"] = b
		}
		if op["data"] == nil && op["close_stdin"] != true {
			return nil, badToolArg("give data to send, close_stdin: true, or both")
		}
	case "process_stop":
		op["op"] = "stop"
	case "process_list":
		op["op"] = "list"
	case "session_close":
		op["op"] = "close"
	}
	return op, nil
}

// sessionScope is the scope a call's session belongs to: the agent run (or mission) that made it,
// or the caller's key for direct calls.
func sessionScope(c *toolCall) string {
	if c.scope != "" {
		return c.scope
	}
	return "key:" + c.keyID
}

// runSessionTool runs one shell-session call (runSandboxTool hands these over).
func runSessionTool(a *nodeAttach, c *toolCall) (Map, *apiErr) {
	// SECURITY: deny by default: with GATEWAY_SHELL_SESSIONS off nothing is sent, whatever path
	// the call came by (NIST AC-3, CM-7).
	if !a.g.toolOffered(c.tool) {
		return nil, newErr(503, "this toolkit is not enabled on this gateway", "service_unavailable")
	}
	op, e := sessionArgs(c.tool.Name, c.args)
	if e != nil {
		return nil, e
	}
	if c.key == nil {
		return nil, newErr(403, "this gateway does not run code for this key (GATEWAY_EXEC)", "exec_not_allowed")
	}
	// SECURITY: a session call takes the run and per-key concurrency slots like any sandbox call (CWE-770).
	release, e := a.g.acquireSlots(c.key, true)
	if e != nil {
		return nil, e
	}
	defer release()
	origin := runOrigin(c.key)
	op["origin"] = origin
	skey := c.pr.ID + "|" + sessionScope(c)
	offline := a.offlineAfter()

	a.mu.Lock()
	s := a.procSessions[skey]
	if s != nil {
		if s.busy {
			a.mu.Unlock()
			e := newErr(409, "another process call of this run is running", "tool_in_progress")
			e.retry = 1
			return nil, e
		}
		if why := a.sessionGoneLocked(s, c, origin, offline); why != nil {
			a.closeSessionLocked(s, "unusable", true)
			a.mu.Unlock()
			return nil, why
		}
	}
	a.mu.Unlock()
	if s == nil {
		if op["op"] != "start" {
			if op["op"] == "close" {
				return sessionResult(c, nil, Map{"closed": false, "reason": "no session was open"}), nil
			}
			return nil, newErr(409, "no process session is open for this run; start a process with process_start first", "no_session")
		}
		var oe *apiErr
		if s, oe = a.openSession(c, skey, origin, offline); oe != nil {
			return nil, oe
		}
	}
	return a.sessionOp(c, s, op, offline)
}

// sessionGoneLocked reports why an open session can no longer be used for c (nil when it can).
// SECURITY: the same node checks as at the open, at every call (AC-3, AC-4, CWE-613). Caller holds a.mu.
func (a *nodeAttach) sessionGoneLocked(s *procSession, c *toolCall, origin string, offline time.Duration) *apiErr {
	p := a.peers[s.peerID]
	switch {
	case p == nil || p.tokenHash != s.peerSess || a.now().Sub(p.lastSeen) > offline:
		return newErr(409, "the node of the process session left or restarted; start the process again", "session_ended")
	case !a.approved(p.peerID) || p.node == nil || !p.node.Trust().Meets(c.need) || !peerServesOrigin(p.caps, origin) ||
		!hostCodeAllowed(&a.g.Cfg, p, origin):
		return newErr(409, "the node of the process session no longer takes this key's work; start the process again", "session_ended")
	case a.now().After(s.deadline) || a.now().Sub(s.lastOp) >= s.idle:
		return newErr(409, "the process session ended (idle or time limit); start the process again", "session_ended")
	}
	return nil
}

// openSession checks the project's copy and its node like a sandbox tool call, then opens a session
// there and waits for the runner to confirm it.
func (a *nodeAttach) openSession(c *toolCall, skey, origin string, offline time.Duration) (*procSession, *apiErr) {
	id := c.pr.ID
	a.wsync.mu.Lock()
	a.wsync.initLocked()
	// The copy the call names (toolCall.os; ADR-035 U1b), else the default one (resolveLocked).
	slot := a.wsync.resolveLocked(id, c.os)
	st := a.wsync.projects[slot]
	if e := a.sandboxCopyLocked(slot, st, offline); e != nil {
		a.wsync.mu.Unlock()
		return nil, e
	}
	cp := *st
	a.mu.Lock()
	p, e := a.sandboxPeerLocked(c, &cp, origin, true)
	if e == nil {
		perKey := 0
		for _, o := range a.procSessions {
			if o.keyID == c.keyID {
				perKey++
			}
		}
		// SECURITY: a key cannot hold many volunteers' runners at once (CWE-770, NIST SC-5).
		switch {
		case len(a.procSessions) >= maxProcSessions:
			e = newErr(503, "too many process sessions are open on this gateway; retry later", "busy")
			e.retry = 30
		case perKey >= maxProcSessionsPerKey:
			e = newErr(429, fmt.Sprintf("this key already has %d process sessions open; close one with session_close", maxProcSessionsPerKey), "too_many_sessions")
		}
	}
	if e != nil {
		a.mu.Unlock()
		a.wsync.mu.Unlock()
		return nil, e
	}
	now := a.now()
	wallS := min(procSessionWallS, p.sandbox.MaxSessionS)
	s := &procSession{id: "ses-" + randHex(8), key: skey, projectID: id, scope: strings.TrimPrefix(skey, id+"|"), keyID: c.keyID,
		peerID: p.peerID, peerSess: p.tokenHash, wsID: cp.WorkspaceID, version: cp.Version, busy: true,
		idle: procSessionIdleS * time.Second, deadline: now.Add(time.Duration(wallS) * time.Second), lastOp: now}
	body := Map{"session_id": s.id, "origin": origin, "wall_s": wallS, "idle_s": procSessionIdleS,
		// SECURITY: the gateway names the copy and bounds the snapshot, as for run_command (CWE-22, CWE-400).
		"workspace": Map{"workspace_id": cp.WorkspaceID, "max_files": p.sandbox.MaxWorkspaceFiles, "max_bytes": p.sandbox.MaxWorkspaceBytes}}
	cid, ch, queued := a.enqueueLocked(p, "session_open", body, true)
	if !queued {
		a.mu.Unlock()
		a.wsync.mu.Unlock()
		e := newErr(503, "the node is busy; retry shortly", "busy")
		e.retry = 5
		return nil, e
	}
	// The session holds the runner from now on, like a run (one job or session per runner).
	p.runs++
	if a.procSessions == nil {
		a.procSessions = map[string]*procSession{}
	}
	a.procSessions[skey] = s
	a.mu.Unlock()
	a.wsync.mu.Unlock()
	res, reason := a.waitResultUntil(c.ctx, ch, s.peerID, s.peerSess, cid, offline, procSessionOpenS*time.Second)
	a.mu.Lock()
	defer a.mu.Unlock()
	s.busy = false
	if reason != "" {
		// SECURITY: an open that was never confirmed is cancelled on the runner (cancel_run closes a session
		// with that id, or keeps a late open from running), and the slot is freed (CWE-404).
		if p := a.peers[s.peerID]; p != nil && p.tokenHash == s.peerSess {
			a.abandonRunLocked(s.peerID, cid, s.id)
		}
		a.closeSessionLocked(s, "open_"+reason, false)
		if reason == "timeout" {
			return nil, newErr(504, "the node did not open the process session in time", "timeout")
		}
		return nil, newErr(503, "the process session could not be opened", "unavailable")
	}
	sess, ok := sessionOpenView(res, s.id, s.wsID)
	if !ok {
		a.closeSessionLocked(s, "open_refused", true)
		return nil, sessionRefusal(res, "the node refused or could not open the process session")
	}
	s.open, s.manifest = true, sess["manifest_sha256"].(string)
	s.matches = s.manifest == cp.Manifest
	s.lastOp = a.now()
	a.armSessionTimerLocked(s)
	log.Printf("shell-session: key %s opened session %s on project %s (peer %s)", c.keyID, s.id, id, registryName(p.nodeName, p.peerID))
	return s, nil
}

// sessionOp sends one session_op and builds the tool result.
func (a *nodeAttach) sessionOp(c *toolCall, s *procSession, op Map, offline time.Duration) (Map, *apiErr) {
	a.mu.Lock()
	if a.procSessions[s.key] != s {
		a.mu.Unlock()
		return nil, newErr(409, "the process session ended; start the process again", "session_ended")
	}
	if op["op"] == "start" && s.starts >= procMaxStarts {
		a.mu.Unlock()
		return nil, newErr(429, "this session started its most processes; close it with session_close and start again", "resource_exhausted")
	}
	p := a.peers[s.peerID]
	if p == nil || p.tokenHash != s.peerSess {
		a.closeSessionLocked(s, "node_gone", false)
		a.mu.Unlock()
		return nil, newErr(409, "the node of the process session left or restarted; start the process again", "session_ended")
	}
	op["session_id"] = s.id
	cid, ch, queued := a.enqueueLocked(p, "session_op", op, true)
	if !queued {
		a.mu.Unlock()
		e := newErr(503, "the node is busy; retry shortly", "busy")
		e.retry = 5
		return nil, e
	}
	s.busy = true
	s.lastOp = a.now()
	a.mu.Unlock()
	wait := procOpMarginS * time.Second
	if w, _ := op["wait_ms"].(float64); w > 0 {
		wait += time.Duration(w) * time.Millisecond
	}
	res, reason := a.waitResultUntil(c.ctx, ch, s.peerID, s.peerSess, cid, offline, wait)
	a.mu.Lock()
	defer a.mu.Unlock()
	s.busy = false
	s.lastOp = a.now()
	if reason != "" {
		if reason == "node_offline" || reason == "node_restarted" {
			a.closeSessionLocked(s, reason, true)
			return nil, newErr(409, "the node of the process session left or restarted; start the process again", "session_ended")
		}
		a.armSessionTimerLocked(s)
		if reason == "timeout" {
			return nil, newErr(504, "the node did not answer in time", "timeout")
		}
		return nil, newErr(503, "the call was abandoned", "unavailable")
	}
	if okv, _ := res["ok"].(bool); !okv {
		if code := resultCode(res); code == "not_found" && !procRunnerTexts[resultMessage(res)] {
			// The runner no longer has the session (its idle or wall limit, or a cancel): free the slot.
			a.closeSessionLocked(s, "ended_on_runner", false)
			return nil, newErr(409, "the process session ended (idle or time limit); start the process again", "session_ended")
		}
		a.armSessionTimerLocked(s)
		return nil, sessionRefusal(res, "the sandbox refused the call")
	}
	result, _ := res["result"].(Map)
	view, ok := sessionOpView(op["op"].(string), result)
	if !ok {
		a.armSessionTimerLocked(s)
		return nil, newErr(502, "the node sent an invalid process result", "node_error")
	}
	switch op["op"] {
	case "start":
		s.starts++
	case "close":
		a.closeSessionLocked(s, "closed", false)
		view["closed"] = true
	}
	if op["op"] != "close" {
		a.armSessionTimerLocked(s)
	}
	view["session_id"] = s.id
	view["snapshot"] = Map{"workspace_id": s.wsID, "manifest_sha256": s.manifest, "matches_copy_version": s.matches, "base_version": s.version}
	return sessionResult(c, p, view), nil
}

// sessionResult wraps structured as an untrusted tool result.
func sessionResult(c *toolCall, p *attachedPeer, structured Map) Map {
	out := Map{"object": "workspace.tool_result", "project_id": c.pr.ID, "tool": c.tool.Name, "toolkit": c.tool.Toolkit,
		"is_error": false, "untrusted": true, "verification": "self_reported", "structured": structured}
	if p != nil {
		out["peer_id"], out["peer"] = p.peerID, registryName(p.nodeName, p.peerID)
	}
	return out
}

// armSessionTimerLocked (re)starts the timer that frees the session's slot once the runner's idle
// limit or the wall clock has passed without a call. Caller holds a.mu.
func (a *nodeAttach) armSessionTimerLocked(s *procSession) {
	at := s.lastOp.Add(s.idle)
	if s.deadline.Before(at) {
		at = s.deadline
	}
	d := at.Sub(a.now()) + procExpiryMarginS*time.Second
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(d, func() { a.expireSession(s) })
}

// expireSession frees a session whose idle limit or wall clock passed (the runner closed it already;
// a close is still sent in case it did not).
func (a *nodeAttach) expireSession(s *procSession) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.procSessions[s.key] != s || s.busy {
		return // closed already, or a call is running and re-arms the timer when it ends
	}
	now := a.now()
	if now.Before(s.deadline) && now.Sub(s.lastOp) < s.idle {
		a.armSessionTimerLocked(s)
		return
	}
	a.closeSessionLocked(s, "idle", true)
}

// closeSessionLocked forgets s, frees the peer's run slot and, with sendClose, queues a close for the
// runner (best effort: an idle runner closed it already). Caller holds a.mu.
//
// SECURITY: the slot is freed only on the same node session that took it (a restarted node starts
// with none); the close never waits, so a gone node cannot hold the gateway (CWE-404, CWE-400).
func (a *nodeAttach) closeSessionLocked(s *procSession, reason string, sendClose bool) {
	if a.procSessions[s.key] != s {
		return
	}
	delete(a.procSessions, s.key)
	if s.timer != nil {
		s.timer.Stop()
	}
	if p := a.peers[s.peerID]; p != nil && p.tokenHash == s.peerSess {
		if p.runs > 0 {
			p.runs--
		}
		if sendClose && s.open {
			_, _, _ = a.enqueueLocked(p, "session_op", Map{"session_id": s.id, "op": "close"}, false)
		}
	}
	log.Printf("shell-session: session %s of project %s closed (%s)", s.id, s.projectID, reason)
}

// closeSessionsFor closes every session of scope (an agent run that ended).
func (a *nodeAttach) closeSessionsFor(scope, reason string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.procSessions {
		if s.scope == scope {
			a.closeSessionLocked(s, reason, true)
		}
	}
}

// resultCode and resultMessage read a failed command result's error.
func resultCode(res Map) string {
	e, _ := res["error"].(Map)
	c, _ := e["code"].(string)
	return c
}

func resultMessage(res Map) string {
	e, _ := res["error"].(Map)
	m, _ := e["message"].(string)
	return m
}

// sessionRefusal turns a node's refusal into the tool's error: a known code keeps its status, and a
// runner text passes only when it is one of the runner's own fixed messages (CWE-209, CWE-345).
func sessionRefusal(res Map, generic string) *apiErr {
	code := resultCode(res)
	status, known := sandboxToolErrors[code]
	if !known {
		return newErr(502, "the node could not run the call", "node_error")
	}
	if code == "resource_exhausted" {
		status = 429
	}
	msg := generic + " (" + code + ")"
	if m := resultMessage(res); procRunnerTexts[m] {
		msg = m
	}
	e := newErr(status, msg, code)
	if code == "unavailable" || code == "aborted" {
		e.retry = 5
	}
	return e
}

// sessionOpenView checks a session_open answer: the session it names and its snapshot of copy wsID.
func sessionOpenView(res Map, id, wsID string) (Map, bool) {
	if okv, _ := res["ok"].(bool); !okv {
		return nil, false
	}
	result, _ := res["result"].(Map)
	sess, _ := result["session"].(Map)
	if sess == nil || sess["session_id"] != id {
		return nil, false
	}
	return snapshotView(sess["workspace"], wsID)
}

// procView rebuilds one process record from allow-listed, bounded fields (CWE-345, CWE-20).
func procView(v any) (Map, bool) {
	m, _ := v.(Map)
	id, _ := m["proc_id"].(string)
	state, _ := m["state"].(string)
	exit, okExit := m["exit_code"].(float64)
	dur, okDur := m["duration_ms"].(float64)
	outB, okOut := m["output_bytes"].(float64)
	stdin, okIn := m["stdin_open"].(bool)
	if m == nil || !procIDRe.MatchString(id) || !procStates[state] || !okExit || exit != math.Trunc(exit) || exit < -1 || exit > 255 ||
		!okDur || dur < 0 || dur != math.Trunc(dur) || !okOut || outB < 0 || outB != math.Trunc(outB) || !okIn {
		return nil, false
	}
	out := Map{"proc_id": id, "state": state, "exit_code": int64(exit), "duration_ms": int64(dur), "output_bytes": int64(outB), "stdin_open": stdin}
	if sig, has := m["signal"]; has {
		s, _ := sig.(string)
		if !procSignalRe.MatchString(s) {
			return nil, false
		}
		out["signal"] = s
	}
	if at, _ := m["started_at"].(string); procStartedAtRe.MatchString(at) {
		out["started_at"] = at
	}
	// The command, shortened, so a model can tell its processes apart in process_list.
	if l, _ := m["argv"].([]any); len(l) > 0 {
		parts := []string{}
		for i, x := range l {
			s, _ := x.(string)
			if i >= 8 {
				parts = append(parts, "...")
				break
			}
			if len(s) > 200 {
				s = s[:200] + "..."
			}
			parts = append(parts, s)
		}
		out["command"] = strings.ToValidUTF8(strings.Join(parts, " "), "?")
	}
	return out, true
}

// sessionOpView rebuilds the runner's answer to one operation.
func sessionOpView(op string, result Map) (Map, bool) {
	if result == nil {
		return nil, false
	}
	nonNeg := func(k string, hi float64) (int64, bool) {
		f, ok := result[k].(float64)
		return int64(f), ok && f >= 0 && f <= hi && f == math.Trunc(f)
	}
	procs := func() ([]any, bool) {
		l, ok := result["procs"].([]any)
		if !ok || len(l) > procMaxStarts {
			return nil, false
		}
		out := make([]any, 0, len(l))
		for _, x := range l {
			pv, ok := procView(x)
			if !ok {
				return nil, false
			}
			out = append(out, pv)
		}
		return out, true
	}
	switch op {
	case "start", "stop":
		pv, ok := procView(result["proc"])
		return Map{"proc": pv}, ok
	case "read":
		pv, okP := procView(result["proc"])
		data, okD := result["data"].(string)
		from, okF := nonNeg("offset", 1<<50)
		next, okN := nonNeg("next_offset", 1<<50)
		dropped, okDr := nonNeg("dropped_bytes", 1<<50)
		eof, okE := result["eof"].(bool)
		if !okP || !okD || len(data) > procDataMax || !okF || !okN || !okDr || !okE || next < from {
			return nil, false
		}
		return Map{"proc": pv, "data": data, "offset": from, "next_offset": next, "dropped_bytes": dropped, "eof": eof}, true
	case "write":
		n, okW := nonNeg("written", procWriteMax)
		full, okF := result["stdin_full"].(bool)
		open, okO := result["stdin_open"].(bool)
		return Map{"written": n, "stdin_full": full, "stdin_open": open}, okW && okF && okO
	case "list", "close":
		l, ok := procs()
		return Map{"procs": l}, ok
	}
	return nil, false
}
