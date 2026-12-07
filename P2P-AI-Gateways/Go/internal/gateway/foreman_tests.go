package gateway

// foreman_tests.go — NR-10 follow-up (docs/restructure/NEXUS-NODES-RESTRUCTURE.md, docs/features/foreman-run-grants.md
// "Grant-scoped test runs"): a foreman loop may run the project's tests, under its run grant, without a person
// signing each run_job.
//
// Flow:
//
//	user --POST /v1/foreman/grants {..., project_id, max_test_runs: N}--> gateway (N 1..50; default 0 = no tests)
//	tools node loop: the model calls run_tests {framework, cwd?}
//	tools node --POST /v1/node/foreman_test {grant_id, framework, cwd?}--> gateway
//	gateway: checks the grant, then runs the exec-sandbox run_tests tool on the grant's project copy exactly as
//	         POST /v1/projects/{id}/workspace/tools/run_tests does for the grant's owner (signed run_job, fixed argv
//	         per framework, runner without network, a snapshot of the copy), and answers the untrusted evidence.
//
// The node never builds or signs a run_job and never chooses a program: it names one of the six frameworks
// (cargo, go, make, npm, pytest, unittest) and optionally a working folder; the gateway's buildRunTests makes the
// fixed argv. The gateway stays the only signer (ADR-001) and the runner verifies the signature as for any job.
//
// Trust boundaries and controls:
//   - The tools node is untrusted: the grant must be one issued to THIS node session (CWE-639); only the fields
//     framework and cwd are accepted, checked by the run_tests tool's own allow-lists (CWE-20, CWE-22, CWE-78).
//   - Deny by default (NIST AC-3, AC-6, CM-7): max_test_runs is 0 unless the owner asks; asking needs a project, the
//     editor role on it and GATEWAY_EXEC for the owner key, all checked at grant creation AND again on every run (a
//     role or exec setting taken away later ends test runs at once). GATEWAY_WORKSPACE_TOOLS must be on.
//   - Budget (CWE-770): at most max_test_runs runs per grant and one at a time; each also takes the owner key's run
//     slots (GATEWAY_RUN_MAX_CONCURRENT, per-key limit) inside runSandboxTool; deadline 1-300 s (default 120 s).
//   - Same copy only: the run uses the project copy the grant named; if the copy was replaced meanwhile, the run is
//     refused (409 copy_changed) rather than testing a folder the loop never saw (CWE-367).
//   - Logs carry grant id, project and outcome only (execWorkspaceTool), never the output (CWE-532).
// Dependencies: Go standard library only.

import (
	"context"
	"net/http"
	"time"
)

const (
	foremanMaxTestRuns  = 50                // per grant
	foremanTestTimeout  = 120 * time.Second // default per run; the runner's step limit still applies
	foremanTestToolName = "run_tests"
)

// foremanTestRunsFromBody reads the optional max_test_runs of a grant request. It returns the count and an error
// for a bad value. Checks that need the project and key are in foremanTestRunsAllowed.
func foremanTestRunsFromBody(b Map) (int, *apiErr) {
	v, has := b["max_test_runs"]
	if !has {
		return 0, nil
	}
	f, isNum := v.(float64)
	if !isNum || f != float64(int(f)) || f < 0 || f > foremanMaxTestRuns {
		return 0, newErr(400, "max_test_runs must be a whole number from 0 to 50", "invalid_request")
	}
	return int(f), nil
}

// foremanTestRunsAllowed reports, as a fail-closed error, whether owner k may let a grant run tests in project pid:
// workspace tools on, the run_tests tool offered, GATEWAY_EXEC covering k, and the editor role on the project.
func (g *Gateway) foremanTestRunsAllowed(k *APIKey, pid string) (*Project, *apiErr) {
	if pid == "" {
		return nil, newErr(400, "max_test_runs needs project_id (tests run on the project's copy)", "invalid_request")
	}
	if e := g.toolsEnabled(); e != nil {
		return nil, e
	}
	t, known := workspaceTools[foremanTestToolName]
	if !known || !g.toolOffered(t) {
		return nil, newErr(503, "the run_tests tool is not enabled on this gateway", "service_unavailable")
	}
	// SECURITY: the same gates as a direct run_tests call (runWorkspaceTool): GATEWAY_EXEC and the editor role.
	if !g.execAllowed(k) {
		return nil, newErr(403, "this gateway does not run code for this key (GATEWAY_EXEC)", "exec_not_allowed")
	}
	pr, role, err := g.projects.Get(k.ID, pid)
	if err != nil {
		return nil, projectErr(err)
	}
	if !roleAtLeast(role, roleEditor) {
		return nil, projectErr(errForbiddenRole)
	}
	return pr, nil
}

// foremanTest is POST /v1/node/foreman_test on the node listener: one grant-scoped run_tests call.
func (a *nodeAttach) foremanTest(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	p, e := a.session(r, ip)
	if e != nil {
		return e
	}
	g := a.g
	if !g.foremanOn() {
		return newErr(404, "not found", "not_found")
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	gid, _ := b["grant_id"].(string)
	args := Map{}
	for key, v := range b {
		switch key {
		case "grant_id":
		case "framework", "cwd":
			args[key] = v // checked by buildRunTests / toolCwd below (CWE-20, CWE-22)
		default:
			return newErr(400, "unknown field", "invalid_request") // SECURITY: strict allow-list (CWE-20)
		}
	}
	now := time.Now()
	foremen.mu.Lock()
	fg := foremen.grants[gid]
	if !foremanGrantRe.MatchString(gid) || fg == nil || fg.PeerID != p.peerID {
		// SECURITY: only the node the grant was issued to; others look missing (CWE-639).
		foremen.mu.Unlock()
		return newErr(404, "grant not found", "not_found")
	}
	switch {
	case fg.Revoked || fg.Report != nil || !now.Before(fg.Expires):
		foremen.mu.Unlock()
		return newErr(410, "the grant has ended", "grant_ended")
	case fg.MaxTestRuns == 0:
		foremen.mu.Unlock()
		return newErr(403, "this grant does not include test runs", "test_runs_not_granted")
	case fg.TestRuns >= fg.MaxTestRuns:
		foremen.mu.Unlock()
		return newErr(429, "the grant's test runs are spent", "budget_exhausted")
	case fg.TestInFlight:
		foremen.mu.Unlock()
		e := newErr(429, "a test run of this grant is already running", "concurrency_limit")
		e.retry = 5
		return e
	}
	fg.TestRuns++
	fg.TestInFlight = true
	owner, pid, wsID, need, id := fg.OwnerKey, fg.ProjectID, fg.WorkspaceID, fg.Need, fg.ID
	foremen.mu.Unlock()
	refund := true // a run refused before it was queued gives its count back
	defer func() {
		foremen.mu.Lock()
		fg.TestInFlight = false
		if refund {
			fg.TestRuns--
		}
		foremen.mu.Unlock()
	}()
	key := g.Keys.lookup(owner)
	if key == nil {
		return newErr(410, "the grant's owner key no longer exists", "grant_ended") // fail closed (CWE-636)
	}
	if e := g.enforce(key); e != nil {
		return e
	}
	// SECURITY: re-check the owner's rights now, not only at grant time (NIST AC-3, AC-2(4) changes take effect).
	pr, e := g.foremanTestRunsAllowed(key, pid)
	if e != nil {
		return e
	}
	// SECURITY: same copy as the grant named (CWE-367).
	a.wsync.mu.Lock()
	a.wsync.initLocked()
	st := a.wsync.projects[a.wsync.resolveLocked(pid, "")]
	same := st != nil && st.State == "ready" && st.WorkspaceID == wsID && st.PeerID == p.peerID
	a.wsync.mu.Unlock()
	if !same {
		return newErr(409, "the project copy this grant works on changed or is gone", "copy_changed")
	}
	// The six frameworks and cwd are checked here as for a direct call; a bad argument is a 400 that is refunded.
	if _, e := buildRunTests(args); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), foremanTestTimeout+time.Duration(sandboxToolSetupS+runResultMarginS)*time.Second)
	defer cancel()
	refund = false
	res, e := g.execWorkspaceTool(&toolCall{ctx: withRunID(ctx, id), pr: pr, keyID: key.ID, key: key,
		need: stricterTrust(need, g.Keys.TrustOf(key)), tool: workspaceTools[foremanTestToolName], args: args,
		timeout: foremanTestTimeout}, "foreman grant "+id)
	if e != nil {
		// A refusal before the job was queued (node busy, run slots full) gives the run back; anything after the
		// job was queued (timeout, node left) counts.
		refund = e.code == "busy" || e.status == 429
		return e
	}
	return ok(w, Map{"object": "foreman.test_run", "grant_id": id, "result": res})
}
