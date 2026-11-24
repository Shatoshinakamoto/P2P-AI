// node_workspace_sandbox.go runs the sandbox workspace tools: commands, tests and read-only git
// on a snapshot of a project's node copy, in the sandbox runner of the node that holds the copy
// (platform roadmap phase 5, toolkits exec-sandbox and git; guide
// docs/features/sandbox-workspace-tools.md; NODE-SPEC section 3.2, run_job.workspace).
//
// How it works: the tools are entries of kind "sandbox" in the F2 tool table
// (node_workspace_tools.go), behind the same routes:
//
//	POST /v1/projects/{id}/workspace/tools/{tool}   {arguments?, timeout_ms?}   (editor; GATEWAY_EXEC)
//
// For a call, the gateway builds one fixed step from the tool and its checked arguments (argv,
// working folder, environment), signs a run_job whose "workspace" field names the copy and bounds
// its size, and queues it on the node that holds the copy. The node reads the copy and sends it
// with the envelope to its runner, which writes it into a fresh workspace, runs the step without
// network and discards the workspace afterwards. The answer is the step's evidence (exit code,
// output, duration) plus the snapshot's manifest, as an untrusted tool result.
//
// Tools:
//
//	exec-sandbox  run_command {argv, cwd?}               any program on the runner's PATH, no shell
//	exec-sandbox  run_tests   {framework, cwd?}          pytest | unittest | go | npm | cargo | make
//	exec-sandbox  run_python  {code, cwd?}               python3 -c with the given program (scratch_tools.go)
//	git           git_status  {cwd?}                     porcelain v1 with the branch line
//	git           git_diff    {cwd?, path?, staged?, stat?}
//	git           git_log     {cwd?, max_count?}         1-200 commits, tab-separated fields
//
// Inputs / trust boundaries: the caller is a user key with a project role; the arguments are
// written by a model or a client (untrusted); the peer's answer is untrusted (re-validated by
// parseRunResult); the copy's content is the node's own data.
//
// SECURITY controls:
//   - Deny by default: off unless GATEWAY_WORKSPACE_TOOLS (which needs GATEWAY_WORKSPACE_SYNC)
//     and GATEWAY_EXEC let the key run code; the editor role is needed, because the tools run
//     code (a project's own tests, or git with the repository's configuration) (NIST AC-3,
//     AC-6, CM-7, CWE-862).
//   - No shell, fixed programs: every tool but run_command has a fixed argv; arguments are
//     typed and allow-listed, unknown arguments are refused; run_command's argv goes to execve
//     unchanged, never through a shell (CWE-78, CWE-88).
//   - Git without side doors: hooks off, fsmonitor off, no external diff or textconv drivers,
//     no system or global configuration, no pager, no prompts (CWE-78, CWE-829); pathspecs are
//     literal and confined to the working folder (CWE-22).
//   - Isolation: the steps run in the runner (no network, non-root, read-only root, rlimits) on a
//     copy of the project, never in the node's copy itself; the runner checks the snapshot
//     against the signed bounds (CWE-918, CWE-250, CWE-400).
//   - Bounded: one call per project, the gateway-wide tool cap, the run concurrency slots
//     (GATEWAY_RUN_MAX_CONCURRENT, per-key limits), one job per runner, a deadline of 1-300 s;
//     an abandoned job is withdrawn or cancelled on the peer (CWE-400, CWE-770, NIST SC-5).
//   - Untrusted output: the peer's evidence is rebuilt from allow-listed fields and returned with
//     untrusted:true and verification:"self_reported" (CWE-345, OWASP LLM01); errors are fixed
//     codes (CWE-209); logs carry key, project, tool, peer and outcome only (NIST AU-3, CWE-532).
//
// Dependencies: Go standard library only.
package gateway

import (
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ceilings for the snapshot limits a node reports (P2P-AI-Nodes/Go/internal/node/sandbox_workspace.go).
const (
	runMaxWorkspaceFiles = 65536
	runMaxWorkspaceBytes = 256 << 20
	// sandboxToolSetupS is added to a call's deadline for the job's wall clock: writing the
	// snapshot into the runner's workspace before the step starts.
	sandboxToolSetupS = 10
	// gitLogDefault and gitLogMax bound git_log's max_count.
	gitLogDefault = 20
	gitLogMax     = 200
)

// sandboxStep is the one step a sandbox tool runs.
type sandboxStep struct {
	argv []string
	cwd  string
	env  Map
}

// sandboxStepFits reports whether a built step is within what every sandbox runner accepts: 1 to runMaxArgs
// arguments of at most runMaxArgBytes bytes each, a non-empty program, no NUL byte.
//
// A tool's builder is gateway code, so a step that does not fit is a gateway bug, not a caller error. Checking it
// here turns the node's confusing invalid_argument into a clear answer and a log line (the diagnostics tool sent a
// 6019-byte program until 2026-11-11 and every real runner refused it). SECURITY: the runner enforces the same
// limits itself; this is the earlier, clearer check, not the control (CWE-770).
func sandboxStepFits(st sandboxStep) bool {
	if len(st.argv) < 1 || len(st.argv) > runMaxArgs || st.argv[0] == "" {
		return false
	}
	for _, a := range st.argv {
		if len(a) > runMaxArgBytes || strings.IndexByte(a, 0) >= 0 {
			return false
		}
	}
	return true
}

// sandboxToolSpec describes a sandbox tool beyond its table entry: the arguments it accepts and
// how it builds its step from them (already checked against PathArgs by parseToolRequest).
type sandboxToolSpec struct {
	tool workspaceTool
	args map[string]bool // every argument the tool accepts
	// build builds the step for a Linux runner. Nil: a Windows-only tool (os-windows: buildWindows set,
	// windowsOnlyTool), which never runs on a Linux copy.
	build func(args Map) (sandboxStep, *apiErr)
	// buildWindows, when set, builds the step for a Windows runner (os_windows_tools.go: fixed PowerShell
	// scripts); the tool then runs on a Windows copy too (windowsSandboxTool). Nil: Linux runners only,
	// unless the tool runs the caller's own argv (run_command).
	buildWindows func(args Map) (sandboxStep, *apiErr)
	// needTool, when set, is a tool the copy's runner must list in its capability record (a toolchain's tools,
	// deploy/probe-platform.sh), for tools that run a program only an opt-in image has (desktop_commander_tools.go).
	// A runner that does not list it gets no job: 409 tool_unavailable.
	needTool string
}

// gitPrefix runs git with its side doors closed, whatever the repository's .git/config says:
// no hooks, no fsmonitor program, file modes ignored (the snapshot's files are written 0600),
// no colours or pager.
var gitPrefix = []string{"git", "--no-pager", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
	"-c", "core.fileMode=false", "-c", "color.ui=false", "-c", "core.pager=cat"}

// gitEnv keeps system and user configuration out and never prompts.
var gitEnv = Map{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_TERMINAL_PROMPT": "0", "GIT_OPTIONAL_LOCKS": "0"}

// testFrameworks are run_tests' frameworks: a fixed argv and an environment that keeps the
// tool offline and quiet (the sandbox has no network anyway; these make the failure fast).
var testFrameworks = map[string]sandboxStep{
	"pytest":   {argv: []string{"python3", "-m", "pytest", "-q", "-p", "no:cacheprovider"}, env: Map{"PYTHONDONTWRITEBYTECODE": "1"}},
	"unittest": {argv: []string{"python3", "-m", "unittest", "discover", "-q"}, env: Map{"PYTHONDONTWRITEBYTECODE": "1"}},
	"go":       {argv: []string{"go", "test", "./..."}, env: Map{"GOPROXY": "off", "GOTOOLCHAIN": "local", "GOTELEMETRY": "off"}},
	"npm": {argv: []string{"npm", "test", "--silent"}, env: Map{"NPM_CONFIG_OFFLINE": "true", "NPM_CONFIG_UPDATE_NOTIFIER": "false",
		"NPM_CONFIG_FUND": "false", "NPM_CONFIG_AUDIT": "false"}},
	"cargo": {argv: []string{"cargo", "test", "--offline", "--quiet"}, env: Map{"CARGO_NET_OFFLINE": "true", "CARGO_TERM_COLOR": "never"}},
	"make":  {argv: []string{"make", "test"}, env: Map{}},
}

// sandboxTools is the sandbox tool table, by name.
var sandboxTools = map[string]sandboxToolSpec{}

func init() {
	// The versions the registry manifests (deploy/toolkits/exec-sandbox.json, git.json) must carry; TestToolkitRegistryMatchesTable
	// compares them, so the tool table and the registry cannot drift apart (ADR-019).
	// 0.2.0 adds run_python (scratch_tools.go), 0.3.0 test_matrix, 0.4.0 rerun_failures (rerun_failures_tool.go).
	toolkitVersions["exec-sandbox"] = "0.4.0"
	// toolkitVersions["git"] is set by git_read_tools.go, which adds git_show, git_blame and git_grep (0.2.0).
	cwdOnly := map[string]bool{"cwd": true}
	// Desc and Params describe each tool to a model in agent runs (workspaceTool, slice E1). They
	// match the checks of the build functions below, which stay the authority: a schema is only a
	// hint to the model, and every argument is checked again here (CWE-20).
	cwd := Map{"type": "string", "maxLength": 4096,
		"description": "Folder to run in, relative to the workspace root; empty for the root."}
	schema := func(props Map, required ...string) Map {
		props["cwd"] = cwd
		m := Map{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	frameworks := make([]string, 0, len(testFrameworks))
	for name := range testFrameworks {
		frameworks = append(frameworks, name)
	}
	sort.Strings(frameworks)
	specs := []sandboxToolSpec{
		{tool: workspaceTool{Name: "run_command", Toolkit: "exec-sandbox", PathArgs: []string{"cwd"}, RootOK: cwdOnly,
			Desc: "Run one program on a snapshot of the workspace in the sandbox (no network, no shell). " +
				"Changes to the snapshot are not kept.",
			Params: schema(Map{"argv": Map{"type": "array", "minItems": 1, "maxItems": runMaxArgs,
				"items":       Map{"type": "string", "maxLength": runMaxArgBytes},
				"description": "Program and its arguments, for example [\"python3\", \"-m\", \"build\"]. Not a shell string."}}, "argv")},
			args: map[string]bool{"argv": true, "cwd": true}, build: buildRunCommand},
		{tool: workspaceTool{Name: "run_tests", Toolkit: "exec-sandbox", PathArgs: []string{"cwd"}, RootOK: cwdOnly,
			Desc: "Run the project's tests with a known test runner on a snapshot of the workspace in the sandbox.",
			Params: schema(Map{"framework": Map{"type": "string", "enum": frameworks,
				"description": "Test runner to use."}}, "framework")},
			args: map[string]bool{"framework": true, "cwd": true}, build: buildRunTests},
		// test_matrix runs run_tests' step on the copy and, when the copy is the project's current version, on one
		// runner of every other Linux distribution the network offers (test_matrix_tool.go). Same arguments, gates
		// and approvals as run_tests; refused on a Windows copy (no Windows build).
		{tool: workspaceTool{Name: "test_matrix", Toolkit: "exec-sandbox", PathArgs: []string{"cwd"}, RootOK: cwdOnly,
			Desc: "Run the project's tests with a known test runner on every Linux environment the network offers " +
				"(the copy's own, and each other distribution when the copy has no uncommitted changes). " +
				"Answers one result per environment and which environments were not tested.",
			Params: schema(Map{"framework": Map{"type": "string", "enum": frameworks,
				"description": "Test runner to use."}}, "framework")},
			args: map[string]bool{"framework": true, "cwd": true}, build: buildRunTests},
		{tool: workspaceTool{Name: "git_status", Toolkit: "git", PathArgs: []string{"cwd"}, RootOK: cwdOnly,
			Desc: "Show git status of the workspace: the branch and which files are changed, staged or untracked and not committed yet " +
				"(read only; hooks, pagers and external tools are off).",
			Params: schema(Map{})},
			args: map[string]bool{"cwd": true}, build: buildGitStatus},
		{tool: workspaceTool{Name: "git_diff", Toolkit: "git", PathArgs: []string{"cwd", "path"}, RootOK: cwdOnly,
			Desc: "Show the git diff of the workspace: the changed lines that are not committed yet (read only), " +
				"optionally for one path, staged changes or a summary.",
			Params: schema(Map{
				"path":   Map{"type": "string", "maxLength": 4096, "description": "Only this file or folder, relative to the workspace root and inside cwd."},
				"staged": Map{"type": "boolean", "description": "Diff of staged changes (default false)."},
				"stat":   Map{"type": "boolean", "description": "Only a summary per file (default false)."}})},
			args: map[string]bool{"cwd": true, "path": true, "staged": true, "stat": true}, build: buildGitDiff},
		{tool: workspaceTool{Name: "git_log", Toolkit: "git", PathArgs: []string{"cwd"}, RootOK: cwdOnly,
			Desc: "List recent commits of the workspace's git history (read only): hash, author, date and subject.",
			Params: schema(Map{"max_count": Map{"type": "integer", "minimum": 1, "maximum": gitLogMax,
				"description": fmt.Sprintf("Most commits to list (default %d).", gitLogDefault)}})},
			args: map[string]bool{"cwd": true, "max_count": true}, build: buildGitLog},
	}
	for _, s := range specs {
		s.tool.Kind, s.tool.Exec = toolKindSandbox, true
		// SECURITY: the git tools run one fixed read-only program with fixed flags (gitPrefix); only
		// run_command and run_tests run what the caller names.
		s.tool.ExecFixed = s.tool.Toolkit == "git"
		sandboxTools[s.tool.Name] = s
		workspaceTools[s.tool.Name] = s.tool
	}
	toolRunners[toolKindSandbox] = runSandboxTool
}

// execAllowed reports whether GATEWAY_EXEC lets key run code: "all" for every key, "admin" for
// admin keys only, "off" (the default) for none.
func (g *Gateway) execAllowed(k *APIKey) bool {
	switch g.Cfg.Exec {
	case "all":
		return k != nil
	case "admin":
		return k != nil && k.Role == "admin"
	}
	return false
}

// badToolArg is the 400 for an argument a sandbox tool does not accept.
func badToolArg(msg string) *apiErr { return newErr(400, msg, "invalid_request") }

// toolCwd returns the cwd argument as a runner path ("" for the workspace root).
//
// SECURITY: parseToolRequest already checked it as a workspace path; the runner's narrower
// rule (ASCII allow-list) is applied too, so a refusal is a clear 400 here (CWE-22).
func toolCwd(args Map) (string, *apiErr) {
	cwd, _ := args["cwd"].(string)
	clean, okPath := cleanRunPath(cwd)
	if !okPath || clean != cwd {
		return "", badToolArg("invalid path in argument cwd")
	}
	return clean, nil
}

// buildRunCommand: run_command {argv, cwd?}.
//
// SECURITY: argv is a list of strings handed to execve; a string (a shell command line) is
// refused, so nothing is ever parsed by a shell (CWE-78). Bounds match POST /v1/runs.
func buildRunCommand(args Map) (sandboxStep, *apiErr) {
	list, isList := args["argv"].([]any)
	if !isList || len(list) == 0 || len(list) > runMaxArgs {
		return sandboxStep{}, badToolArg("argv must be a list of 1-64 strings (no shell)")
	}
	argv := make([]string, 0, len(list))
	for _, v := range list {
		s, isStr := v.(string)
		if !isStr || len(s) > runMaxArgBytes || strings.IndexByte(s, 0) >= 0 {
			return sandboxStep{}, badToolArg("argv has an invalid entry")
		}
		argv = append(argv, s)
	}
	if argv[0] == "" {
		return sandboxStep{}, badToolArg("argv[0] is empty")
	}
	cwd, e := toolCwd(args)
	return sandboxStep{argv: argv, cwd: cwd, env: Map{}}, e
}

// buildRunTests: run_tests {framework, cwd?}.
func buildRunTests(args Map) (sandboxStep, *apiErr) {
	name, _ := args["framework"].(string)
	fw, known := testFrameworks[name]
	if !known {
		return sandboxStep{}, badToolArg("framework must be one of cargo, go, make, npm, pytest, unittest")
	}
	cwd, e := toolCwd(args)
	return sandboxStep{argv: append([]string(nil), fw.argv...), cwd: cwd, env: fw.env}, e
}

// gitStep builds a git step: the fixed prefix, then sub.
func gitStep(args Map, sub ...string) (sandboxStep, *apiErr) {
	cwd, e := toolCwd(args)
	return sandboxStep{argv: append(append([]string(nil), gitPrefix...), sub...), cwd: cwd, env: gitEnv}, e
}

// buildGitStatus: git_status {cwd?}.
func buildGitStatus(args Map) (sandboxStep, *apiErr) {
	return gitStep(args, "status", "--porcelain=v1", "--branch", "--untracked-files=all")
}

// optBool reads an optional boolean argument.
func optBool(args Map, key string) (bool, *apiErr) {
	v, present := args[key]
	if !present || v == nil {
		return false, nil
	}
	b, isBool := v.(bool)
	if !isBool {
		return false, badToolArg(key + " must be true or false")
	}
	return b, nil
}

// buildGitDiff: git_diff {cwd?, path?, staged?, stat?}.
//
// SECURITY: no external diff or textconv programs (CWE-829); path is a workspace path that must
// lie inside cwd, passed as a literal pathspec after "--", so it can be neither an option nor a
// glob or magic pathspec (CWE-88, CWE-22).
func buildGitDiff(args Map) (sandboxStep, *apiErr) {
	staged, e := optBool(args, "staged")
	if e != nil {
		return sandboxStep{}, e
	}
	stat, e := optBool(args, "stat")
	if e != nil {
		return sandboxStep{}, e
	}
	sub := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color"}
	if staged {
		sub = append(sub, "--cached")
	}
	if stat {
		sub = append(sub, "--stat")
	}
	if p, present := args["path"].(string); present {
		cwd, _ := args["cwd"].(string)
		rel, okPath := cleanRunPath(p)
		switch {
		case !okPath || rel != p || rel == "":
			return sandboxStep{}, badToolArg("invalid path in argument path")
		case cwd == "":
		case rel == cwd:
			rel = ""
		case strings.HasPrefix(rel, cwd+"/"):
			rel = strings.TrimPrefix(rel, cwd+"/")
		default:
			return sandboxStep{}, badToolArg("path must be inside cwd")
		}
		if rel != "" {
			sub = append(sub, "--", ":(literal)"+rel)
		}
	}
	return gitStep(args, sub...)
}

// buildGitLog: git_log {cwd?, max_count?}.
func buildGitLog(args Map) (sandboxStep, *apiErr) {
	n, okNum := wholeIn(args, "max_count", 1, gitLogMax, gitLogDefault)
	if !okNum {
		return sandboxStep{}, badToolArg("max_count must be a whole number from 1 to 200")
	}
	return gitStep(args, "log", "--no-color", "--no-decorate", "--max-count="+strconv.Itoa(n), "--format=%H%x09%an%x09%aI%x09%s")
}

// sandboxToolErrors maps a peer's run_job error codes to the tool route's statuses.
var sandboxToolErrors = map[string]int{"invalid_argument": 400, "permission_denied": 403, "not_found": 409,
	"failed_precondition": 409, "aborted": 409, "resource_exhausted": 422, "unavailable": 503}

// runSandboxTool runs a checked call in the sandbox runner of the node holding the project's
// ready copy.
func runSandboxTool(a *nodeAttach, c *toolCall) (Map, *apiErr) {
	if sessionToolNames[c.tool.Name] {
		return runSessionTool(a, c) // the shell-session toolkit (shell_session_tools.go)
	}
	if c.tool.Name == "test_matrix" {
		return runTestMatrix(a, c) // run_tests on the copy, then on the other Linux environments (test_matrix_tool.go)
	}
	spec, known := sandboxTools[c.tool.Name]
	if !known {
		return nil, newErr(404, "no such workspace tool", "unknown_tool")
	}
	// SECURITY: allow-list of argument names, then typed checks per tool (CWE-20).
	names := make([]string, 0, len(c.args))
	for k := range c.args {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if !spec.args[k] {
			return nil, badToolArg("unknown argument " + safeField(k))
		}
	}
	// The Linux and Windows builds (os_windows_tools.go) are made from the same checked arguments before any
	// lock; the Windows one is used when the copy's runner turns out to be Windows (below). A Windows-only tool
	// has no Linux build: sandboxPeerLocked refuses it on any other runner.
	var step, winStep sandboxStep
	var e *apiErr
	if spec.build != nil {
		if step, e = spec.build(c.args); e != nil {
			return nil, e
		}
	}
	winStep = step
	if spec.buildWindows != nil {
		if winStep, e = spec.buildWindows(c.args); e != nil {
			return nil, e
		}
	}
	if spec.build == nil {
		step = winStep
	}
	if !sandboxStepFits(step) || !sandboxStepFits(winStep) {
		// A bug in this gateway's tool, not in the request: say so instead of sending a step the runner will
		// refuse. The log names the tool only (CWE-532: arguments can hold project text).
		log.Printf("workspace tools: %s built a step that no sandbox runner accepts (argument count or size)", c.tool.Name)
		return nil, newErr(500, "this tool's command does not fit a sandbox runner; this is a gateway bug", "internal")
	}
	if c.key == nil {
		return nil, newErr(403, "this gateway does not run code for this key (GATEWAY_EXEC)", "exec_not_allowed")
	}
	// SECURITY: a sandbox call is a run: it takes the run and per-key concurrency slots
	// (GATEWAY_RUN_MAX_CONCURRENT, GATEWAY_MAX_CONCURRENT_PER_KEY) (CWE-770).
	release, e := a.g.acquireSlots(c.key, true)
	if e != nil {
		return nil, e
	}
	defer release()
	id := c.pr.ID
	offline := a.offlineAfter()
	origin := runOrigin(c.key)
	a.wsync.mu.Lock()
	a.wsync.initLocked()
	// The copy the call names (toolCall.os; ADR-035 U1b), else the default one (resolveLocked).
	slot := a.wsync.resolveLocked(id, c.os)
	st := a.wsync.projects[slot]
	fail := func(e *apiErr) (Map, *apiErr) {
		a.wsync.mu.Unlock()
		return nil, e
	}
	if e := a.sandboxCopyLocked(slot, st, offline); e != nil {
		return fail(e)
	}
	a.mu.Lock()
	p, e := a.sandboxPeerLocked(c, st, origin, false)
	if e != nil {
		a.mu.Unlock()
		return fail(e)
	}
	if runnerFamily(p) == syncOSWindows {
		// SECURITY: sandboxPeerLocked let only windowsSandboxTool tools through; a fixed tool gets its
		// PowerShell build, run_command keeps the caller's argv (CWE-78: no shell string either way).
		step = winStep
	}
	// The deadline: the call's, within the runner's step and wall limits.
	stepS := int(math.Ceil(c.timeout.Seconds()))
	wallS := min(stepS+sandboxToolSetupS, p.sandbox.MaxWallS)
	stepS = min(stepS, wallS, p.sandbox.MaxStepS)
	jobID := "tool-" + randHex(8)
	body := Map{"job_id": jobID, "origin": origin, "wall_s": wallS, "stop_on_failure": true,
		"steps": []any{Map{"argv": toAnyList(step.argv), "cwd": step.cwd, "timeout_s": stepS}},
		"env":   step.env,
		// SECURITY: the gateway names the copy and bounds the snapshot; the node reads only that
		// copy, and the runner refuses a snapshot over these bounds (CWE-22, CWE-400).
		"workspace": Map{"workspace_id": st.WorkspaceID, "max_files": p.sandbox.MaxWorkspaceFiles,
			"max_bytes": p.sandbox.MaxWorkspaceBytes}}
	cid, ch, queued := a.enqueueLocked(p, "run_job", body, true)
	if !queued {
		a.mu.Unlock()
		e := newErr(503, "the node is busy; retry shortly", "busy")
		e.retry = 5
		return fail(e)
	}
	p.runs++
	name := registryName(p.nodeName, p.peerID)
	a.mu.Unlock()
	a.wsync.tools[slot] = true
	a.wsync.toolCalls++
	cp := *st // the copy cannot change while the call runs (sync and delta refuse)
	a.wsync.mu.Unlock()
	defer func() {
		a.wsync.mu.Lock()
		delete(a.wsync.tools, slot)
		a.wsync.toolCalls--
		a.wsync.mu.Unlock()
	}()
	defer a.finishRun(cp.PeerID, cid)
	res, reason := a.waitResultUntil(c.ctx, ch, cp.PeerID, cp.session, cid, offline,
		time.Duration(wallS+runResultMarginS)*time.Second)
	if reason != "" {
		// The client left, the wait timed out or the node went away: stop the job there too.
		a.abandonRun(cp.PeerID, cid, jobID)
		switch reason {
		case "timeout":
			return nil, newErr(504, "the node did not answer in time", "timeout")
		case "client_gone", "gateway_stopping":
			return nil, newErr(503, "the call was abandoned", "unavailable")
		default: // node_offline, node_restarted
			return nil, newErr(409, "the node that held the copy left or restarted; copy the project again", "copy_stale")
		}
	}
	return sandboxToolView(res, jobID, name, &cp, c, a.g.Cfg.RunMaxResultBytes)
}

// sandboxCopyLocked runs the copy-state checks of a sandbox call on copy slot id (copyKey): a ready copy, no
// sync, delta or other tool call running, room under the tool cap, and its node still the same
// session. Caller holds a.wsync.mu. The same checks as runHostTool (node_workspace_tools.go).
func (a *nodeAttach) sandboxCopyLocked(id string, st *projectSync, offline time.Duration) *apiErr {
	switch {
	case st != nil && st.State == "pending":
		return newErr(409, "a copy of this project is still running", "sync_in_progress")
	case st == nil || st.State != "ready":
		return newErr(409, "no copy of this project is on a node; start one with POST .../workspace/sync", "no_copy")
	case a.wsync.deltaRunningLocked(id):
		return newErr(409, "the copy's changes are being collected", "delta_in_progress")
	case a.wsync.tools[id]:
		e := newErr(409, "another tool call on this project is running", "tool_in_progress")
		e.retry = 1
		return e
	case a.wsync.toolCalls >= maxConcurrentToolCalls:
		e := newErr(503, "too many tool calls are running; retry shortly", "busy")
		e.retry = 1
		return e
	case a.peerState(st.PeerID, st.session, offline) != "":
		return newErr(409, "the node that held the copy left or restarted; copy the project again", "copy_stale")
	}
	return nil
}

// windowsSandboxTool reports whether the sandbox tool name may run on a Windows runner (Windows VM
// release, parts 3c and 3d): run_command and the process-session tools (process_start and the others),
// which run the program the caller names (argv, no shell) and so work on Windows as on Linux, and the
// tools with a Windows build (os_windows_tools.go: os_info and the other os-linux tools). Every other
// sandbox tool runs a fixed POSIX program (sh, git, df, ...) that a Windows runner does not have.
func windowsSandboxTool(name string) bool {
	return name == "run_command" || sessionToolNames[name] || sandboxTools[name].buildWindows != nil
}

// windowsOnlyTool reports whether the sandbox tool name runs only on a Windows runner: it has a Windows build and no
// Linux one (the os-windows toolkit: services_status, event_log_tail). On a Linux copy it is refused at every call
// (sandboxPeerLocked), left out of the tool list (nodeToolNames), refused when an agent run names it and skipped by
// bundles (windows_only).
func windowsOnlyTool(name string) bool {
	s, known := sandboxTools[name]
	return known && s.build == nil && s.buildWindows != nil
}

// sandboxPeerLocked returns the node holding the copy st when it may take c's sandbox work now:
// approved, at the caller's trust level, with a runner that takes snapshots (and process sessions
// when sessions is true), serving origin, and its runner free. Caller holds a.mu.
func (a *nodeAttach) sandboxPeerLocked(c *toolCall, st *projectSync, origin string, sessions bool) (*attachedPeer, *apiErr) {
	p := a.peers[st.PeerID]
	switch {
	case p == nil || !a.approved(p.peerID):
		// SECURITY: a node whose approval was removed gets no more calls (AC-3).
		return nil, newErr(409, "the node that holds the copy is not approved", "tools_unsupported")
	case p.node == nil || !p.node.Trust().Meets(c.need):
		// SECURITY: the same check as runHostTool, at every call: the step's argv and the copy's
		// files are the caller's data, so they never reach a node below the caller's level, even
		// if it held the copy before an admin lowered it. No fallback to another node; a new copy
		// with a key at the level moves the project (trust.go, NIST AC-4).
		e := errNoEligibleNode()
		e.msg = "the node that holds the copy is below the required trust level; copy the project again"
		return nil, e
	case p.sandbox == nil || !p.sandbox.Workspace:
		return nil, newErr(409, "the node that holds the copy has no sandbox runner that takes workspace snapshots", "tool_unavailable")
	case runnerFamily(p) == syncOSWindows && !windowsSandboxTool(c.tool.Name):
		// SECURITY: deny by default on Windows: only the tools that run the caller's own argv are
		// sent there; the others would run POSIX commands that Windows does not have. Checked at
		// every call, not only when the tools are offered (NIST AC-3, CM-7).
		return nil, newErr(409, "this tool runs Linux commands and the copy is on a Windows runner; use run_command or the process tools", "tool_unavailable")
	case runnerFamily(p) != syncOSWindows && windowsOnlyTool(c.tool.Name):
		// SECURITY: a Windows-only tool has no Linux build; it never reaches another runner (NIST CM-7).
		return nil, newErr(409, `this tool runs Windows commands and the copy is not on a Windows runner; copy the project with {"os": "windows"}`, "tool_unavailable")
	case sandboxTools[c.tool.Name].needTool != "" && !runnerHasTool(p, sandboxTools[c.tool.Name].needTool):
		// SECURITY: deny by default: an opt-in program is used only where the runner says it is installed (NIST CM-7).
		return nil, newErr(409, "the sandbox runner of the node that holds the copy does not have this tool's program "+
			"("+sandboxTools[c.tool.Name].needTool+"); it needs the desktop-commander-debian12 runner image", "tool_unavailable")
	case sessions && !p.sandbox.Sessions:
		return nil, newErr(409, "the node that holds the copy has no sandbox runner that keeps process sessions", "tool_unavailable")
	case !peerServesOrigin(p.caps, origin) || !hostCodeAllowed(&a.g.Cfg, p, origin):
		return nil, newErr(403, "the node that holds the copy does not run jobs for this key", "origin_denied")
	case p.runs > 0:
		// A runner takes one job or session at a time (a run, a probe, another project's tool call or
		// a process session, shell_session_tools.go).
		msg := "the sandbox of the node that holds the copy is busy; retry shortly"
		for _, s := range a.procSessions {
			if s.peerID == p.peerID && s.projectID == c.pr.ID {
				msg = "a process session holds the sandbox of the node that holds the copy; close it with session_close"
			}
		}
		e := newErr(503, msg, "busy")
		e.retry = 5
		return nil, e
	}
	return p, nil
}

// toAnyList converts argv for a Map body.
func toAnyList(l []string) []any {
	out := make([]any, len(l))
	for i, s := range l {
		out[i] = s
	}
	return out
}

// sandboxToolView checks the peer's run_job answer and builds the tool result.
//
// SECURITY: parseRunResult rebuilds the evidence from allow-listed fields, checks the job id
// (no replay of another job's answer) and drops any archive; the snapshot record must name this
// copy and have bounded numbers and a digest. The result is data for the model (untrusted:true,
// self_reported), never instructions (CWE-345, CWE-20, OWASP LLM01).
func sandboxToolView(res Map, jobID, peerName string, cp *projectSync, c *toolCall, maxBytes int64) (Map, *apiErr) {
	if okv, _ := res["ok"].(bool); !okv {
		e, _ := res["error"].(Map)
		code, _ := e["code"].(string)
		status, known := sandboxToolErrors[code]
		if !known {
			return nil, newErr(502, "the node could not run the tool", "node_error")
		}
		ae := newErr(status, "the node refused or could not finish the call ("+code+")", code)
		if code == "unavailable" || code == "aborted" {
			ae.retry = 5
		}
		return nil, ae
	}
	out, _, e := parseRunResult(res, jobID, 1, maxBytes)
	if e != nil {
		return nil, newErr(502, "the node sent an invalid tool result", "node_error")
	}
	ev, _ := out["evidence"].(Map)
	steps, _ := ev["steps"].([]any)
	result, _ := res["result"].(Map)
	rawEv, _ := result["evidence"].(Map)
	snap, ok := snapshotView(rawEv["workspace"], cp.WorkspaceID)
	if len(steps) != 1 || !ok {
		return nil, newErr(502, "the node sent an invalid tool result", "node_error")
	}
	s, _ := steps[0].(Map)
	snap["matches_copy_version"] = snap["manifest_sha256"] == cp.Manifest
	structured := Map{"job_id": jobID, "status": ev["status"], "runner_version": ev["runner_version"],
		"exit_code": s["exit_code"], "timed_out": s["timed_out"], "duration_ms": s["duration_ms"],
		"stdout": s["stdout"], "stderr": s["stderr"], "stdout_bytes": s["stdout_bytes"], "stderr_bytes": s["stderr_bytes"],
		"truncated": s["truncated"], "workspace": snap}
	for _, k := range []string{"signal", "start_error"} {
		if v, has := s[k]; has {
			structured[k] = v
		}
	}
	// run_tests and rerun_failures: the numbers and failures read from the framework's output (test_results.go).
	if c.tool.Name == "run_tests" || c.tool.Name == "rerun_failures" {
		fw, _ := c.args["framework"].(string)
		stdout, _ := s["stdout"].(string)
		stderr, _ := s["stderr"].(string)
		if tests := parseTestOutput(fw, stdout, stderr); tests != nil {
			structured["tests"] = tests
		}
	}
	// diagnostics: the findings read from the fixed checker script's output (quality_tools.go).
	if c.tool.Name == "diagnostics" {
		stdout, _ := s["stdout"].(string)
		if d := parseDiagnostics(stdout); d != nil {
			structured["diagnostics"] = d
		}
	}
	// format_check: the lines a formatter would change, read from the fixed program's output (format_tools.go).
	if c.tool.Name == "format_check" {
		stdout, _ := s["stdout"].(string)
		if d := parseDiagnostics(stdout); d != nil {
			structured["format"] = d
		}
	}
	// lookup_docs: the documentation read from the fixed program's LOOKUP line (docs_tools.go).
	if c.tool.Name == "lookup_docs" {
		stdout, _ := s["stdout"].(string)
		if d := parseLookupDocs(stdout); d != nil {
			structured["docs"] = d
		}
	}
	isErr := ev["status"] != "succeeded"
	return Map{"object": "workspace.tool_result", "project_id": c.pr.ID, "tool": c.tool.Name, "toolkit": c.tool.Toolkit,
		"peer_id": cp.PeerID, "peer": peerName, "base_version": cp.Version, "is_error": isErr, "untrusted": true,
		"verification": "self_reported", "structured": structured}, nil
}

// snapshotView validates the evidence's workspace record: it must name copy wsID, with whole,
// bounded counts and a SHA-256 manifest.
func snapshotView(v any, wsID string) (Map, bool) {
	m, _ := v.(Map)
	files, okFiles := m["files"].(float64)
	size, okSize := m["bytes"].(float64)
	digest, _ := m["manifest_sha256"].(string)
	if m == nil || m["workspace_id"] != wsID || !okFiles || !okSize || files < 0 || files > runMaxWorkspaceFiles ||
		files != math.Trunc(files) || size < 0 || size > runMaxWorkspaceBytes || size != math.Trunc(size) || !runSHA256Re.MatchString(digest) {
		return nil, false
	}
	return Map{"workspace_id": wsID, "files": int64(files), "bytes": int64(size), "manifest_sha256": digest}, true
}
