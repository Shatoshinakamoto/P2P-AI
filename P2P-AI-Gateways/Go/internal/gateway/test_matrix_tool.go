// test_matrix_tool.go -- test_matrix: the project's tests on every Linux environment the network offers, one result per
// environment (tool capability plan item 10, docs/features/tool-capability-plan.md; guide docs/features/test-matrix.md).
//
// Purpose: run_tests runs in ONE place, the sandbox runner next to the node that holds the project copy. A model that
// wants to know whether a project works on Debian, Ubuntu and UBI had no tool for it. test_matrix runs the same fixed
// test step (the run_tests framework table, node_workspace_sandbox.go) on the copy, and, when the copy's tree is
// exactly the project's current version, also on one runner of every other Linux distribution the network offers. Those
// jobs get the version's files as inputs by reference, the mechanism of POST /v1/runs (runs.go), so no second copy is
// kept anywhere. The answer has one entry per environment and never a merged verdict, plus tested_on / not_tested_on.
//
// When the copy has changes that are not in a project version yet, or the project moved past the copy, only the copy's
// environment holds that tree: the other environments are listed as not tested, with the reason. They are never given
// an older tree under the copy's name.
//
// Inputs / trust boundaries: the caller is a user key with the editor role on the project; the gates are those of
// run_tests (GATEWAY_EXEC, the agent-run tool policy and approvals, the Windows-copy refusal), because the tool is in
// the same sandbox tool table. framework and cwd are untrusted and checked by buildRunTests. The peers' answers are
// untrusted and re-validated (parseRunResult, parseTestOutput).
//
// SECURITY controls:
//   - The same step as run_tests: a fixed argv per framework, no shell, offline environment variables (CWE-78, CWE-88).
//   - Project files reach only peers at or above the call's trust level, through a grant for exactly those records, that
//     one peer and the job's life, revoked when the job ends (NIST AC-4, CWE-639, CWE-613). Inputs are the project's
//     released records, so they passed the type allow-list and the malware scan (NIST SI-3, CWE-434).
//   - Linux runners only (requirements {"os": "linux"}): the step is POSIX, so a Windows runner never gets it (NIST CM-7).
//   - Bounded: at most matrixMaxOthers other environments; each job takes the run and per-key concurrency slots, lives
//     within the call's deadline and the runner's input limits; output is cut to a head and a tail per environment
//     (CWE-400, CWE-770, NIST SC-5).
//   - Honest results: each entry names its environment and its tree ("copy" or "version N"); everything is untrusted and
//     self_reported, and there is no merged verdict (OWASP LLM09, CWE-345). No peer id, node name or address is shown
//     (CWE-200); the log line has the key, the project and counts only (NIST AU-3, CWE-532).
//
// Dependencies: Go standard library only.
package gateway

import (
	"context"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// matrixMaxOthers bounds the other environments one call tests (each is a run job on another node).
	matrixMaxOthers = 3
	// matrixOutHead and matrixOutTail are the bytes of stdout and stderr kept per environment: the head shows the first
	// failures, the tail the summary line. The full output stays on the node's runner only.
	matrixOutHead = 2000
	matrixOutTail = 2000
)

// Reasons an environment was not tested. Fixed codes: a model and a client can act on them, and none carries request or
// node data (CWE-209).
const (
	matrixCopyChanged    = "copy_has_changes"  // the copy's tree differs from the version the copy was made from
	matrixCopyNotCurrent = "copy_not_current"  // the project has a newer version than the copy
	matrixNoFiles        = "no_files"          // the project version has no files
	matrixTooLarge       = "too_large"         // more files or bytes than one run job takes
	matrixNotPortable    = "path_not_portable" // a project path the runners' path rules refuse
	matrixNotReady       = "files_not_ready"   // a file of the version is not released by the scan yet
	matrixBusy           = "busy"              // no run slot, or every runner of that environment is busy
	matrixNoEligible     = "no_eligible_node"  // only runners below the call's trust level offer it
	matrixUnavailable    = "unavailable"       // no runner of that environment can take the job now
	matrixTimeout        = "timeout"           // the job did not finish in time
	matrixNodeFailed     = "node_failed"       // the node went away or sent an invalid answer
	matrixCancelled      = "cancelled"         // the call was abandoned
)

// runTestMatrix runs test_matrix {framework, cwd?}.
//
// It first runs run_tests on the copy (runSandboxTool, with every check that tool has), then, when the copy's tree is
// the project's current version, one run job per other Linux distribution (matrixDistros) in parallel, and builds one
// entry per environment.
//
// Security: see the file header. The copy's call and each job take their own concurrency slots, so the matrix can never
// hold more run slots than the key's limit allows; a job that gets none is reported as busy, not queued (CWE-770).
func runTestMatrix(a *nodeAttach, c *toolCall) (Map, *apiErr) {
	// SECURITY: allow-list of argument names, then the run_tests checks (CWE-20).
	for k := range c.args {
		if k != "framework" && k != "cwd" {
			return nil, badToolArg("unknown argument " + safeField(k))
		}
	}
	step, e := buildRunTests(c.args)
	if e != nil {
		return nil, e
	}
	fw, _ := c.args["framework"].(string)

	// 1. The copy's environment: exactly run_tests (copy lock, peer choice, Windows refusal, slots, deadline).
	own := *c
	own.tool = sandboxTools["run_tests"].tool
	res, e := runSandboxTool(a, &own)
	if e != nil {
		return nil, e
	}
	st, _ := res["structured"].(Map)
	ws, _ := st["workspace"].(Map)
	peerID, _ := res["peer_id"].(string)
	baseVersion, _ := res["base_version"].(int64)
	here, hereDistro := a.matrixPeerEnv(peerID)
	if here == "" {
		here = "the copy's environment"
	}
	copyEntry := matrixEntry(here, "copy", st["status"], stepFromStructured(st), fw)

	// 2. The other environments, and whether they may test this tree at all.
	reason := ""
	switch {
	case ws["matches_copy_version"] != true:
		reason = matrixCopyChanged
	case baseVersion != c.pr.Version:
		reason = matrixCopyNotCurrent
	}
	distros, more := a.matrixDistros(c, hereDistro)
	others := make([]Map, len(distros))
	if reason != "" {
		for i, d := range distros {
			others[i] = Map{"environment": "linux " + d, "tested": false, "reason": reason}
		}
	} else {
		var wg sync.WaitGroup
		for i, d := range distros {
			wg.Add(1)
			go func(i int, d string) {
				defer wg.Done()
				others[i] = a.matrixJob(c, d, step, fw)
			}(i, d)
		}
		wg.Wait()
	}

	// 3. One entry per environment; no merged verdict.
	entries := []any{copyEntry}
	tested, notTested := []string{here}, []string{}
	isErr := copyEntry["status"] != "succeeded"
	for _, o := range others {
		entries = append(entries, o)
		env, _ := o["environment"].(string)
		if o["tested"] == true {
			tested = append(tested, env)
			isErr = isErr || o["status"] != "succeeded"
		} else {
			notTested = append(notTested, env)
		}
	}
	log.Printf("workspace tools: test_matrix key %s project %s: %d tested, %d not tested, %d more not tried",
		safeField(c.keyID), safeField(c.pr.ID), len(tested), len(notTested), more)
	structured := Map{"framework": fw, "version": c.pr.Version, "copy_version": baseVersion, "environments": entries,
		"tested_on": tested, "not_tested_on": notTested, "note": matrixNote(here, reason, len(distros), more)}
	if more > 0 {
		structured["more_environments"] = more
	}
	return Map{"object": "workspace.tool_result", "project_id": c.pr.ID, "tool": "test_matrix", "toolkit": "exec-sandbox",
		"base_version": baseVersion, "is_error": isErr, "untrusted": true, "verification": "self_reported",
		"structured": structured}, nil
}

// matrixNote is the fixed sentence a model reads next to the entries: what was tested where, and what to do when the
// other environments could not test the copy's tree.
func matrixNote(here, reason string, others, more int) string {
	extra := ""
	if more > 0 {
		extra = " " + strconv.Itoa(more) + " more environment(s) exist but were not tried (at most " +
			strconv.Itoa(matrixMaxOthers) + " others per call)."
	}
	switch {
	case others == 0:
		return "Only " + here + " is available for this project's tests: no other Linux environment exists on the " +
			"network, so nothing was tested elsewhere. Name this environment when you report the result." + extra
	case reason == matrixCopyChanged:
		return "The copy has changes that are not in a project version yet, so only " + here + " could test them; the " +
			"other environments test project versions and were not run. Commit the changes (POST " +
			"/v1/projects/{id}/workspace/sync/delta), then call test_matrix again. Report results for " + here + " only." + extra
	case reason == matrixCopyNotCurrent:
		return "The project has a newer version than the copy, so the other environments were not run on the copy's " +
			"older tree. Copy the current version again (POST /v1/projects/{id}/workspace/sync), then call test_matrix " +
			"again. Report results for " + here + " only." + extra
	}
	return "Each environment ran the same test step on the same files. Report the result of each environment " +
		"separately, do not merge them into one verdict, and name the environments that were not tested." + extra
}

// stepFromStructured reads the step fields of a sandbox tool result (sandboxToolView) for matrixEntry.
func stepFromStructured(st Map) Map {
	return Map{"exit_code": st["exit_code"], "timed_out": st["timed_out"], "duration_ms": st["duration_ms"],
		"stdout": st["stdout"], "stderr": st["stderr"]}
}

// matrixEntry builds one environment's entry from a validated step (runStepResult or sandboxToolView fields): the
// status, exit code, the test counts read from the output, and a head and tail of each stream.
//
// SECURITY: the fields come from parseRunResult's allow-list; the output is cut (CWE-400) and stays untrusted data.
func matrixEntry(env, tree string, status any, s Map, fw string) Map {
	stdout, _ := s["stdout"].(string)
	stderr, _ := s["stderr"].(string)
	e := Map{"environment": env, "tree": tree, "tested": true, "status": status, "exit_code": s["exit_code"],
		"timed_out": s["timed_out"], "duration_ms": s["duration_ms"],
		"stdout": matrixClip(stdout), "stderr": matrixClip(stderr)}
	if tests := parseTestOutput(fw, stdout, stderr); tests != nil {
		e["tests"] = tests
	}
	return e
}

// matrixClip keeps the head and the tail of s, cut on character boundaries, with the number of bytes left out between.
func matrixClip(s string) string {
	if len(s) <= matrixOutHead+matrixOutTail+64 {
		return s
	}
	head, _ := capUTF8(s, matrixOutHead)
	tail := strings.TrimPrefix(tailUTF8(s, matrixOutTail), "[...]")
	return head + "\n[" + strconv.Itoa(len(s)-len(head)-len(tail)) + " bytes left out]\n" + tail
}

// matrixPeerEnv returns the environment line (peerEnv) and the Linux distribution of the runner of peerID, as routing
// sees it (the probe-confirmed record when probing is on). "" when the peer is gone or has no record.
func (a *nodeAttach) matrixPeerEnv(peerID string) (env, distro string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.peers[peerID]
	if p == nil || p.sandbox == nil {
		return "", ""
	}
	if plat, _ := a.routingPlatform(p, &Requirements{OS: runOSLinux}); plat != nil {
		distro = plat.OS.Distro
	} else if p.sandbox.Platform != nil {
		distro = p.sandbox.Platform.OS.Distro
	}
	return peerEnv(p), distro
}

// matrixDistros lists the Linux distributions, other than the copy's (skip), that some runner could test this project
// on now: an approved, routed, live peer at or above the call's trust level, serving the key's origin, with a Linux
// runner that takes inputs by reference and whose (probe-confirmed) record names a distribution. Sorted; at most
// matrixMaxOthers, with the number left out.
//
// SECURITY: the same peer rules as startRun, so a distribution is listed only where a job can go (NIST AC-3, AC-4); the
// list holds distribution words from validated records only (platform_caps.go platWordRe), never node names (CWE-200).
func (a *nodeAttach) matrixDistros(c *toolCall, skip string) (list []string, more int) {
	origin := runOrigin(c.key)
	offline := a.offlineAfter()
	linux := &Requirements{OS: runOSLinux}
	seen := map[string]bool{}
	a.mu.Lock()
	now := a.now()
	for _, p := range a.peers {
		if p.node == nil || p.sandbox == nil || !p.sandbox.Inputs || now.Sub(p.lastSeen) > offline ||
			!peerServesOrigin(p.caps, origin) || !hostCodeAllowed(&a.g.Cfg, p, origin) || !p.node.Trust().Meets(c.need) ||
			runnerFamily(p) != runOSLinux {
			continue
		}
		plat, _ := a.routingPlatform(p, linux)
		if plat == nil || !linux.Meets(plat) || plat.OS.Distro == "" || plat.OS.Distro == skip {
			continue
		}
		seen[plat.OS.Distro] = true
	}
	a.mu.Unlock()
	for d := range seen {
		list = append(list, d)
	}
	sort.Strings(list)
	if len(list) > matrixMaxOthers {
		more, list = len(list)-matrixMaxOthers, list[:matrixMaxOthers]
	}
	return list, more
}

// matrixJob runs the test step on one runner of distribution distro, with the project's current version as inputs by
// reference, and returns its entry. It never fails the call: every problem is an entry with tested:false and a fixed
// reason.
//
// SECURITY: the request is built here and checked by parseRunRequest and resolveRunInputs like a client's POST
// /v1/runs (path rules, sizes, record ownership and release); the grant names exactly these records, the chosen peer
// and the job's life, and is revoked when the job ends (CWE-639, CWE-613); startRun picks only a peer at or above
// c.need (NIST AC-4); an abandoned job is cancelled on the peer (CWE-400).
func (a *nodeAttach) matrixJob(c *toolCall, distro string, step sandboxStep, fw string) Map {
	g := a.g
	env := "linux " + distro
	tree := "version " + strconv.FormatInt(c.pr.Version, 10)
	skip := func(reason string) Map {
		return Map{"environment": env, "tree": tree, "tested": false, "reason": reason}
	}
	if len(c.pr.Files) == 0 {
		return skip(matrixNoFiles)
	}
	if len(c.pr.Files) > runMaxFiles {
		return skip(matrixTooLarge)
	}
	paths := make([]string, 0, len(c.pr.Files))
	for p := range c.pr.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	inputs := make([]any, 0, len(paths))
	for _, p := range paths {
		inputs = append(inputs, Map{"project_id": c.pr.ID, "path": p})
	}
	// The call's deadline, as for run_tests (runSandboxTool): the step gets it, the job a little more for setup.
	stepS := max(1, int(math.Ceil(c.timeout.Seconds())))
	wallS := min(stepS+sandboxToolSetupS, runMaxWallS)
	st := Map{"argv": toAnyList(step.argv), "timeout_s": float64(stepS)}
	if step.cwd != "" {
		st["cwd"] = step.cwd
	}
	body := Map{"wall_s": float64(wallS), "stop_on_failure": true, "steps": []any{st}, "env": step.env, "inputs": inputs,
		"requirements": Map{"os": runOSLinux, "distro": distro}}
	rr, e := parseRunRequest(body)
	if e != nil {
		return skip(matrixNotPortable) // the step is fixed, so only a project path can be refused here
	}
	if e := g.resolveRunInputs(c.key, rr); e != nil {
		switch e.status {
		case 409:
			return skip(matrixNotReady)
		case 400:
			return skip(matrixTooLarge)
		}
		return skip(matrixUnavailable)
	}
	release, e := g.acquireSlots(c.key, true)
	if e != nil {
		return skip(matrixBusy)
	}
	defer release()
	jobID := "matrix-" + randHex(8)
	rr.body["job_id"] = jobID
	ttl := time.Duration(rr.wallS+runResultMarginS) * time.Second
	grantHash := ""
	// Lock order: wsync.mu before a.mu (startRun), so the grant exists before the node can receive the command.
	a.wsync.mu.Lock()
	a.wsync.initLocked()
	peerID, _, cid, ch, e := a.startRun(rr, rr.body, runOrigin(c.key), c.need, func(pid string) {
		tok, h := a.grantFilesLocked(pid, rr.inputOwner, rr.refs, ttl)
		rr.body["input_grant"], grantHash = tok, h
	})
	a.wsync.mu.Unlock()
	if grantHash != "" {
		defer a.revokeGrant(grantHash)
	}
	if e != nil {
		switch {
		case e.code == "no_eligible_node":
			return skip(matrixNoEligible)
		case e.code == "no_capacity" && e.msg == errMsgRunnersBusy:
			return skip(matrixBusy)
		}
		return skip(matrixUnavailable)
	}
	defer a.finishRun(peerID, cid)
	if label, _ := a.matrixPeerEnv(peerID); label != "" {
		env = label
	}
	res, e := a.awaitRunCtx(c.ctx, peerID, ch, time.Duration(rr.wallS+runResultMarginS)*time.Second)
	if e != nil {
		// The call was abandoned, the wait timed out or the peer went away: stop the job there too.
		a.abandonRun(peerID, cid, jobID)
		switch e.code {
		case "timeout":
			return skip(matrixTimeout)
		case "cancelled":
			return skip(matrixCancelled)
		}
		return skip(matrixNodeFailed)
	}
	out, _, e := parseRunResult(res, jobID, 1, g.Cfg.RunMaxResultBytes)
	if e != nil {
		return skip(matrixNodeFailed)
	}
	ev, _ := out["evidence"].(Map)
	steps, _ := ev["steps"].([]any)
	if len(steps) != 1 {
		return skip(matrixNodeFailed)
	}
	s, _ := steps[0].(Map)
	return matrixEntry(env, tree, ev["status"], s, fw)
}

// awaitRunCtx is awaitRun for callers without an HTTP request (test_matrix): it waits for the run's command_result,
// the peer going offline, the deadline, or ctx ending. On any error the caller cancels the job (abandonRun).
func (a *nodeAttach) awaitRunCtx(ctx context.Context, peerID string, ch chan Map, wait time.Duration) (Map, *apiErr) {
	offline := time.Duration(a.g.Cfg.HeartbeatTimeoutSec * float64(time.Second))
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case res := <-ch:
			return res, nil
		case <-ctx.Done():
			return nil, newErr(499, "the call was abandoned", "cancelled")
		case <-deadline.C:
			return nil, newErr(504, "the peer did not return the run in time", "timeout")
		case <-tick.C:
			if !a.alive(peerID, offline) {
				return nil, newErr(502, "the peer went offline during the run", "node_failed")
			}
		}
	}
}
