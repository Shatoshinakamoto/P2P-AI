package gateway

// probe.go -- toolchain probe jobs (platform roadmap section 3 and phase 4,
// docs/features/probe-jobs.md).
//
// Purpose: a sandbox runner reports which toolchains its image has (the capability record v1 in
// its "sandbox" record, written by deploy/probe-platform.sh at start-up). Before a run that asks
// for toolchains ("requirements") goes to a runner, the gateway checks the claim itself: it sends
// the runner one small run_job of fixed commands ("python3 --version", "command -v pytest",
// "uname -s -m", ...) and compares the output with the record. Only what the probe confirms is
// used to match requirements. A runner whose record says windows (the Windows VM release,
// docs/features/volunteer-windows-vm.md) has no uname and no sh: its OS step is a fixed Windows
// PowerShell command (probeWindowsOS), and its tools step is left out (its tools stay
// unconfirmed, deny by default).
//
// Flow: capabilities message with a sandbox record (node_attach.go) -> once the peer is routed
// (syncNode), probeStartLocked marks it "pending" and starts probeRunner -> signed run_job with
// origin "admin" -> node ->
// runner (no network, same isolation as any job) -> evidence -> parseRunResult (runs.go)
// re-validates it -> evaluateProbe builds the confirmed view -> startRun matches requirements
// against that view only.
//
// Inputs / trust boundaries:
//   - The record and the probe's output both come from the peer: untrusted. The output passes
//     the same allow-list re-validation as any run result (runs.go parseRunResult), and only
//     version numbers matching a fixed pattern and "have <tool>" lines naming a tool the gateway
//     asked about are read from it.
//   - The probe's commands are fixed in this file. Nothing from the record reaches a command
//     line except tool names, which are allow-listed (platToolRe) and passed as positional
//     arguments to a fixed script, never parsed as shell code (CWE-78).
//
// Security controls:
//   - Deny by default (NIST AC-3, CWE-345): while probing is on, a run with requirements goes
//     only to a runner whose probe confirmed them; "pending" and "failed" runners match none.
//     Runs without requirements are not affected.
//   - Least privilege (NIST AC-6): the probe runs inside the runner like any job (no network,
//     read-only root, dropped capabilities, rlimits); it adds no permission. Its result may use
//     only the normal body limit (GATEWAY_MAX_BODY_BYTES), not the larger run result bound
//     (CWE-770), and at most probeMaxInFlight probes run gateway-wide.
//   - Bounded retries (CWE-400): a busy runner is retried every probeRetryEvery for at most
//     probeMaxWait; then the probe is "failed" until the node sends its capabilities again.
//   - Audit (NIST AU-2, AU-3): one log line per finished probe with peer, state and counts.
//     Never the command output (CWE-532).
//   - Honesty: a probe cannot prove anything about a dishonest peer, which can fake the
//     output. It catches stale and misconfigured records (a toolchain not on the jobs' PATH, a
//     different version, a tool that is missing). The level is reported as "probed", never
//     "verified"; signed image manifests (roadmap section 3, item 2) are the stronger check.
//
// Dependencies: Go standard library only.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Probe limits. A probe is a handful of "--version" calls: a minute is plenty, and a runner whose
// limits are lower gets its own limit.
const (
	probeWallS       = 60
	probeStepS       = 15
	probeMaxInFlight = 8
	probeRetryEvery  = 2 * time.Second
	probeMaxWait     = 5 * time.Minute
	probeMaxTools    = runMaxArgs - 4 // argv is sh, -c, the script, $0, then the tools
	probeLevel       = "probed"
)

// Probe states, as listed by GET /v1/peers/capabilities.
const (
	probePending = "pending" // queued, running, or waiting for the runner to be free
	probePassed  = "passed"  // every claimed toolchain, tool and the OS were confirmed
	probePartial = "partial" // some were confirmed; only those are matched
	probeFailed  = "failed"  // nothing was confirmed, or the probe could not run
)

// probeCommand is the fixed version command for one toolchain. The keys are
// "language/runtime" as deploy/probe-platform.sh writes them, and the commands are the ones it
// runs, so an honest record and an honest probe agree.
type probeCommand struct {
	argv []string
	line string // when set, only output lines containing it are searched (java)
}

var probeCommands = map[string]probeCommand{
	"python/":         {argv: []string{"python3", "--version"}},
	"javascript/node": {argv: []string{"node", "--version"}},
	"go/":             {argv: []string{"go", "version"}},
	"rust/":           {argv: []string{"rustc", "--version"}},
	"c/gcc":           {argv: []string{"gcc", "--version"}},
	"c++/g++":         {argv: []string{"g++", "--version"}},
	"c/clang":         {argv: []string{"clang", "--version"}},
	"java/":           {argv: []string{"java", "-version"}, line: `version "`},
	// "@windows": the command on a runner whose record says windows. Windows has no python3
	// command: the python.org installer and the Store package install python.exe.
	"python/@windows": {argv: []string{"python", "--version"}},
}

// probeToolsScript prints "have NAME" for each of its arguments that is a command on the job's
// PATH, or one of the Python modules that deploy/probe-platform.sh lists as python tools (numpy,
// pandas, pyarrow: the dev-data image). A module counts when python3 finds it with
// importlib.util.find_spec, which does not import it.
// SECURITY: the tool names are positional parameters ("$t", and sys.argv[1] for python3), quoted,
// and never part of the script text, so a name cannot inject shell or Python code (CWE-78, CWE-94);
// they are also allow-listed already. Only the fixed module list is ever handed to python3; -E
// ignores PYTHON* variables and -P leaves the job's directory off sys.path (CWE-427). Not -I, which
// on RHEL/UBI also hides /usr/local site-packages, where pip installs the modules.
const probeToolsScript = `for t do if command -v "$t" >/dev/null 2>&1; then echo "have $t"; ` +
	`else case "$t" in numpy|pandas|pyarrow) python3 -E -P -c 'import importlib.util as u, sys; ` +
	`sys.exit(0 if u.find_spec(sys.argv[1]) else 1)' "$t" >/dev/null 2>&1 && echo "have $t";; esac; fi; done`

// probeWindowsOS is the OS step for a runner whose record says windows: Windows has no uname, so
// Windows PowerShell (in C:\Windows\System32\WindowsPowerShell\v1.0, on the Windows runner's
// default job PATH, part of every Windows since 7) prints the platform and the OS architecture
// from .NET, one per line: "Win32NT", then "X64" or "Arm64". No profile, no prompt, one fixed
// argument without spaces, so it reaches PowerShell unchanged; nothing from the record is in it
// (CWE-78). The Go node module runs this same argv in a confined job on Windows
// (internal/sandbox/sys_windows_test.go TestGatewayProbeOSCommand), so the two stay in step.
var probeWindowsOS = []string{"powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
	"[Environment]::OSVersion.Platform;[Runtime.InteropServices.RuntimeInformation]::OSArchitecture"}

var (
	// The same pattern deploy/probe-platform.sh uses to read a version: the first dotted number.
	probeVersionRe = regexp.MustCompile(`[0-9]{1,6}(\.[0-9]{1,6}){1,3}`)
	probeHaveRe    = regexp.MustCompile(`^have ([a-z0-9][a-z0-9+._-]{0,31})$`)
	probeUnameRe   = regexp.MustCompile(`^([A-Za-z0-9_-]{1,32}) ([A-Za-z0-9_-]{1,32})$`)
	// One line of probeWindowsOS's output: a .NET enum name.
	probeWinWordRe = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)
)

// runProbe is the probe state of one attached peer. Guarded by nodeAttach.mu.
type runProbe struct {
	fp        string        // fingerprint of the sandbox record this probe checks
	claimed   *PlatformCaps // that record (never modified)
	state     string
	reason    string // fixed code when failed: refused, invalid_result, timeout, offline, busy, queue_full, mismatch
	checkedAt time.Time
	// verified is the record cut down to what the probe confirmed, with Verification "probed".
	// nil until the probe finishes with a valid result.
	verified          *PlatformCaps
	unconfirmedChains []string // "language/runtime@version" of claimed toolchains not confirmed
	unconfirmedTools  []string
	osConfirmed       bool
}

// probePlan is the run_job a probe sends and how to read its answer.
type probePlan struct {
	steps     []any
	chainStep []int // per claimed toolchain: the index of its version step, or -1
	chainLine []string
	tools     []string // the tools asked about, sorted
	toolsStep int      // -1 when no tools are asked about
	unameStep int      // the OS step: uname, or probeWindowsOS when windows is set
	windows   bool     // the claimed record says windows
}

// probeEnabled reports whether probe jobs run: runs must be on (GATEWAY_EXEC) and probing not
// turned off (GATEWAY_RUN_PROBE=off).
func (a *nodeAttach) probeEnabled() bool {
	return a.g.Cfg.Exec != "" && a.g.Cfg.Exec != "off" && a.g.Cfg.RunProbe != "off"
}

// sandboxFingerprint identifies a sandbox record: runner version plus the platform record as
// canonical JSON (struct field order is fixed, so equal records give equal bytes).
func sandboxFingerprint(sb *sandboxCaps) string {
	raw, _ := json.Marshal(sb.Platform)
	h := sha256.Sum256(append([]byte(sb.Version+"\n"), raw...))
	return hex.EncodeToString(h[:])
}

// dropStaleProbeLocked clears p's probe state when probing is off, the runner or its record is
// gone, or the record changed, so no result is used for a record it did not check. Caller holds
// a.mu.
func (a *nodeAttach) dropStaleProbeLocked(p *attachedPeer) {
	if !a.probeEnabled() || p.sandbox == nil || p.sandbox.Platform == nil ||
		(p.probe != nil && p.probe.fp != sandboxFingerprint(p.sandbox)) {
		p.probe = nil
	}
}

// probeStartLocked updates the probe state of a routed peer (syncNode) and returns the probe to
// start, or nil. Caller holds a.mu.
//
// Rules: no sandbox, no platform record or probing off clears the state (nothing to route on);
// the same record as the current pending, passed or partial probe keeps it; anything else starts
// a new probe. A peer whose mode serves neither origin the gateway sends gets no runs at all, so
// it is not probed.
func (a *nodeAttach) probeStartLocked(p *attachedPeer) *runProbe {
	if !a.probeEnabled() || p.sandbox == nil || p.sandbox.Platform == nil || !peerServesOrigin(p.caps, "admin") {
		p.probe = nil
		return nil
	}
	fp := sandboxFingerprint(p.sandbox)
	if p.probe != nil && p.probe.fp == fp && p.probe.state != probeFailed {
		return nil
	}
	p.probe = &runProbe{fp: fp, claimed: p.sandbox.Platform, state: probePending}
	return p.probe
}

// buildProbePlan turns a claimed record into the probe's steps, within maxSteps.
//
// Order: the OS step first (uname, or probeWindowsOS for a windows record), then the tools check
// (not on Windows, which has no sh), then one version step per distinct command. Toolchains with
// no fixed command (an operator's own record may name any language), tools on Windows and what is
// past the step limit stay unconfirmed (deny by default).
func buildProbePlan(claimed *PlatformCaps, maxSteps, stepS int) *probePlan {
	plan := &probePlan{toolsStep: -1, unameStep: -1, windows: claimed.OS.Family == "windows"}
	add := func(argv []string) int {
		args := make([]any, len(argv))
		for i, s := range argv {
			args[i] = s
		}
		plan.steps = append(plan.steps, Map{"argv": args, "timeout_s": stepS})
		return len(plan.steps) - 1
	}
	if plan.windows {
		plan.unameStep = add(probeWindowsOS)
	} else {
		plan.unameStep = add([]string{"uname", "-s", "-m"})
	}
	seen := map[string]bool{}
	for _, tc := range claimed.Toolchains {
		for _, t := range tc.Tools {
			if !seen[t] && len(plan.tools) < probeMaxTools {
				seen[t] = true
				plan.tools = append(plan.tools, t)
			}
		}
	}
	sort.Strings(plan.tools)
	// SECURITY: no tools step on Windows: there is no sh, so the claimed tools cannot be checked
	// and stay unconfirmed (deny by default, CWE-345).
	if len(plan.tools) > 0 && len(plan.steps) < maxSteps && !plan.windows {
		plan.toolsStep = add(append([]string{"sh", "-c", probeToolsScript, "sh"}, plan.tools...))
	}
	byCmd := map[string]int{}
	for _, tc := range claimed.Toolchains {
		idx, line := -1, ""
		key := tc.Language + "/" + tc.Runtime
		if _, win := probeCommands[key+"@windows"]; win && plan.windows {
			key += "@windows"
		}
		if pc, known := probeCommands[key]; known {
			key := strings.Join(pc.argv, " ")
			if i, dup := byCmd[key]; dup {
				idx = i
			} else if len(plan.steps) < maxSteps {
				idx = add(pc.argv)
				byCmd[key] = idx
			}
			line = pc.line
		}
		plan.chainStep = append(plan.chainStep, idx)
		plan.chainLine = append(plan.chainLine, line)
	}
	return plan
}

// probeOutputVersion returns the first dotted number in the first five lines of stdout, then of
// stderr (java prints its version on stderr), or "" when there is none. With line set, only
// lines containing it are searched.
func probeOutputVersion(stdout, stderr, line string) string {
	var lines []string
	for _, s := range []string{stdout, stderr} {
		l := strings.Split(s, "\n")
		if len(l) > 5 {
			l = l[:5]
		}
		lines = append(lines, l...)
	}
	for _, l := range lines {
		if line != "" && !strings.Contains(l, line) {
			continue
		}
		if v := probeVersionRe.FindString(l); v != "" {
			return v
		}
	}
	return ""
}

// unameArch maps "uname -m" to the names deploy/probe-platform.sh writes.
func unameArch(m string) string {
	switch m = strings.ToLower(m); m {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	case "armv7l":
		return "arm"
	}
	return m
}

// windowsOSMatches reads probeWindowsOS's output: exactly two lines, "Win32NT" and a .NET
// architecture name, which must match the claimed family (windows) and architecture.
func windowsOSMatches(out string, claimed PlatformOS) bool {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 || !probeWinWordRe.MatchString(lines[0]) || !probeWinWordRe.MatchString(lines[1]) {
		return false
	}
	return strings.EqualFold(lines[0], "Win32NT") && claimed.Family == "windows" && windowsArch(lines[1]) == claimed.Arch
}

// windowsArch maps .NET's System.Runtime.InteropServices.Architecture names to the Go names the
// runner's record uses (cmd/p2psandbox main_windows.go reports runtime.GOARCH).
func windowsArch(a string) string {
	switch strings.ToLower(a) {
	case "x64":
		return "amd64"
	case "arm64":
		return "arm64"
	case "x86":
		return "386"
	case "arm":
		return "arm"
	}
	return ""
}

// evaluateProbe compares a probe's re-validated step results (runStepResult maps) with the
// claimed record and fills pr's result fields. It never trusts a step that failed to start,
// timed out or exited non-zero.
func evaluateProbe(pr *runProbe, plan *probePlan, steps []any) {
	okStep := func(i int) (Map, bool) {
		if i < 0 || i >= len(steps) {
			return nil, false
		}
		s, _ := steps[i].(Map)
		code, _ := s["exit_code"].(int)
		if s == nil || code != 0 || s["timed_out"] == true || s["start_error"] != nil {
			return nil, false
		}
		return s, true
	}
	claimed := pr.claimed
	v := *claimed
	v.Image, v.MCPToolkit = cloneImage(claimed.Image), cloneImage(claimed.MCPToolkit)
	v.MCPToolkits = append([]PlatformImage(nil), claimed.MCPToolkits...) // the confirmed view never shares the claimed slice
	v.Verification = probeLevel
	v.Toolchains = []Toolchain{}
	// OS family and architecture: "uname -s -m" (Windows: probeWindowsOS). Distro and OS version
	// are not probed; they stay as claimed when the family and architecture match, and are cleared
	// with them otherwise.
	if s, good := okStep(plan.unameStep); good {
		out, _ := s["stdout"].(string)
		if plan.windows {
			pr.osConfirmed = windowsOSMatches(out, claimed.OS)
		} else if m := probeUnameRe.FindStringSubmatch(strings.TrimSpace(out)); m != nil &&
			strings.ToLower(m[1]) == claimed.OS.Family && unameArch(m[2]) == claimed.OS.Arch {
			pr.osConfirmed = true
		}
	}
	if !pr.osConfirmed {
		v.OS = PlatformOS{}
	}
	have := map[string]bool{}
	if s, good := okStep(plan.toolsStep); good {
		asked := map[string]bool{}
		for _, t := range plan.tools {
			asked[t] = true
		}
		out, _ := s["stdout"].(string)
		for _, l := range strings.Split(out, "\n") {
			if m := probeHaveRe.FindStringSubmatch(l); m != nil && asked[m[1]] {
				have[m[1]] = true
			}
		}
	}
	claimedTools, confirmedTools := map[string]bool{}, map[string]bool{}
	confirmed := 0
	for i, tc := range claimed.Toolchains {
		for _, t := range tc.Tools {
			claimedTools[t] = true
		}
		s, good := okStep(plan.chainStep[i])
		if good {
			out, _ := s["stdout"].(string)
			errOut, _ := s["stderr"].(string)
			good = probeOutputVersion(out, errOut, plan.chainLine[i]) == tc.Version
		}
		if !good {
			pr.unconfirmedChains = append(pr.unconfirmedChains, tc.Language+"/"+tc.Runtime+"@"+tc.Version)
			continue
		}
		confirmed++
		keep := Toolchain{Language: tc.Language, Runtime: tc.Runtime, Version: tc.Version}
		for _, t := range tc.Tools {
			if have[t] {
				keep.Tools = append(keep.Tools, t)
				confirmedTools[t] = true
			}
		}
		v.Toolchains = append(v.Toolchains, keep)
	}
	for t := range claimedTools {
		if !confirmedTools[t] {
			pr.unconfirmedTools = append(pr.unconfirmedTools, t)
		}
	}
	sort.Strings(pr.unconfirmedTools)
	pr.verified = &v
	switch {
	case pr.osConfirmed && len(pr.unconfirmedChains) == 0 && len(pr.unconfirmedTools) == 0:
		pr.state = probePassed
	case pr.osConfirmed || confirmed > 0:
		pr.state = probePartial
	default:
		pr.state, pr.reason = probeFailed, "mismatch"
	}
}

func cloneImage(im *PlatformImage) *PlatformImage {
	if im == nil {
		return nil
	}
	c := *im
	return &c
}

// probeRunner runs pr for peerID until it has a result, the peer leaves, a newer record
// replaces it, or probeMaxWait passes while the runner stays busy.
func (a *nodeAttach) probeRunner(peerID string, pr *runProbe) {
	// SECURITY: a gateway-wide bound on probes in flight (CWE-770).
	a.probeSem <- struct{}{}
	defer func() { <-a.probeSem }()
	giveUp := a.now().Add(probeMaxWait)
	for {
		steps, plan, reason, retry := a.probeOnce(peerID, pr)
		if reason == "" && steps == nil && !retry {
			return // the peer left or a newer record replaced this probe
		}
		if !retry || a.now().After(giveUp) {
			a.finishProbe(peerID, pr, plan, steps, reason)
			return
		}
		time.Sleep(probeRetryEvery)
	}
}

// probeOnce sends the probe once and waits for its answer. It returns the re-validated steps
// on success; otherwise a reason and whether trying again later may help. (nil, nil, "", false)
// means the probe is no longer wanted.
func (a *nodeAttach) probeOnce(peerID string, pr *runProbe) (steps []any, plan *probePlan, reason string, retry bool) {
	a.mu.Lock()
	p := a.peers[peerID]
	if p == nil || p.probe != pr || p.sandbox == nil {
		a.mu.Unlock()
		return nil, nil, "", false
	}
	if p.node == nil {
		// No longer routed (approval revoked): drop the probe; routing again starts a new one.
		p.probe = nil
		a.mu.Unlock()
		return nil, nil, "", false
	}
	if p.runs > 0 {
		a.mu.Unlock()
		return nil, nil, "busy", true // a runner takes one job at a time
	}
	wall := min(probeWallS, p.sandbox.MaxWallS)
	plan = buildProbePlan(pr.claimed, min(runMaxSteps, p.sandbox.MaxSteps), min(probeStepS, wall))
	jobID := "probe-" + randHex(8)
	// SECURITY: origin "admin": the gateway itself asks, with commands fixed in this file. The
	// node still applies its own mode policy to it.
	body := Map{"job_id": jobID, "wall_s": wall, "stop_on_failure": false, "steps": plan.steps, "origin": "admin"}
	cid, ch, queued := a.enqueueLocked(p, "run_job", body, true)
	if !queued {
		a.mu.Unlock()
		return nil, plan, "queue_full", true
	}
	p.runs++
	p.probes++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if cur := a.peers[peerID]; cur != nil {
			delete(cur.results, cid)
			if cur.runs > 0 {
				cur.runs--
			}
			if cur.probes > 0 {
				cur.probes--
			}
		}
		a.mu.Unlock()
	}()
	offline := time.Duration(a.g.Cfg.HeartbeatTimeoutSec * float64(time.Second))
	deadline := time.NewTimer(time.Duration(wall+runResultMarginS) * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case res := <-ch:
			// SECURITY: the same re-validation as a client's run (runs.go); the archive bound is the
			// normal body limit, since a probe collects nothing (CWE-770).
			out, _, e := parseRunResult(res, jobID, len(plan.steps), a.g.Cfg.MaxBodyBytes)
			switch {
			case e == nil:
			case res["ok"] == true:
				return nil, plan, "invalid_result", false // an answer that failed re-validation
			case e.status == 503:
				return nil, plan, "busy", true // resource_exhausted or unavailable: try again later
			default:
				return nil, plan, "refused", false
			}
			ev, _ := out["evidence"].(Map)
			steps, _ = ev["steps"].([]any)
			return steps, plan, "", false
		case <-deadline.C:
			a.abandonRun(peerID, cid, jobID) // stop it on the runner, so a retry finds it free
			return nil, plan, "timeout", true
		case <-tick.C:
			if !a.alive(peerID, offline) {
				a.abandonRun(peerID, cid, jobID)
				return nil, plan, "offline", true
			}
			a.mu.Lock()
			cur := a.peers[peerID]
			wanted := cur != nil && cur.probe == pr
			if !wanted {
				a.abandonRunLocked(peerID, cid, jobID)
			}
			a.mu.Unlock()
			if !wanted {
				return nil, nil, "", false
			}
		}
	}
}

// finishProbe records the outcome on the peer if pr is still its current probe, and logs it.
func (a *nodeAttach) finishProbe(peerID string, pr *runProbe, plan *probePlan, steps []any, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.peers[peerID]
	if p == nil || p.probe != pr {
		return
	}
	if reason != "" || plan == nil {
		pr.state, pr.reason, pr.verified = probeFailed, reason, nil
	} else {
		evaluateProbe(pr, plan, steps)
		// A record the probe fully confirmed, whose image digest a verified manifest lists with
		// the same claims, is raised one level. A partial probe is never raised: the claims it
		// left out are exactly the ones the manifest could not vouch for.
		if a.g.manifest != nil && pr.state == probePassed && pr.verified != nil &&
			a.g.manifest.Check(pr.claimed).State == manifestMatched {
			pr.verified.Verification = manifestLevel
		}
	}
	pr.checkedAt = a.now()
	state := pr.state
	if pr.reason != "" {
		state += " (" + pr.reason + ")"
	}
	// AU-2/AU-3: which peer, the outcome and the counts. Never the output (CWE-532); the reason
	// is a fixed code and the peer name is sanitized (CWE-117).
	log.Printf("run probe: peer %s %s; toolchains unconfirmed %d of %d, tools unconfirmed %d, os confirmed %t",
		registryName(p.nodeName, p.peerID), state, len(pr.unconfirmedChains), len(pr.claimed.Toolchains),
		len(pr.unconfirmedTools), pr.osConfirmed)
}

// routingPlatform is the record a run's requirements are matched against for p, and whether
// p's own record would have matched while its probe is not done. Caller holds a.mu.
func (a *nodeAttach) routingPlatform(p *attachedPeer, req *Requirements) (plat *PlatformCaps, waiting bool) {
	if !a.probeEnabled() || req == nil {
		return p.sandbox.Platform, false
	}
	if p.probe != nil && (p.probe.state == probePassed || p.probe.state == probePartial) {
		return p.probe.verified, false
	}
	// The claimed record is self_reported by definition, so while the probe is pending it is
	// matched without the minimum level: the level is what the probe is about to decide.
	claimedReq := *req
	claimedReq.Verification = ""
	return nil, p.probe != nil && p.probe.state == probePending && claimedReq.Meets(p.sandbox.Platform)
}

// probeListing is the public view of p's sandbox for GET /v1/peers/capabilities, or nil when
// p has no runner. Caller holds a.mu. Only allow-listed values are included (CWE-79, CWE-117).
func (a *nodeAttach) probeListing(p *attachedPeer) Map {
	if p.sandbox == nil {
		return nil
	}
	var plat any
	if p.sandbox.Platform != nil {
		plat = p.sandbox.Platform
	}
	// isolation is one of three fixed words (parseSandboxCaps), never node text (CWE-79).
	out := Map{"runner_version": p.sandbox.Version, "platform": plat, "isolation": p.sandbox.Isolation}
	if a.g.manifest != nil {
		// Shown whether or not probing is on: it says what the signed manifest makes of the claim.
		out["image_manifest"] = a.g.manifest.Check(p.sandbox.Platform).listing()
	}
	switch {
	case !a.probeEnabled():
		out["probe"] = Map{"state": "off"}
	case p.probe == nil:
		out["probe"] = Map{"state": "none"}
	default:
		pm := Map{"state": p.probe.state}
		if p.probe.reason != "" {
			pm["reason"] = p.probe.reason
		}
		if !p.probe.checkedAt.IsZero() {
			pm["checked_at"] = p.probe.checkedAt.UTC().Format(time.RFC3339)
		}
		if p.probe.verified != nil {
			pm["os_confirmed"] = p.probe.osConfirmed
			pm["unconfirmed_toolchains"] = append([]string{}, p.probe.unconfirmedChains...)
			pm["unconfirmed_tools"] = append([]string{}, p.probe.unconfirmedTools...)
			pm["platform"] = p.probe.verified
		}
		out["probe"] = pm
	}
	return out
}

// sandboxListings returns probeListing for every attached peer by registry name.
func (a *nodeAttach) sandboxListings() map[string]Map {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]Map{}
	for _, p := range a.peers {
		if l := a.probeListing(p); l != nil {
			out[registryName(p.nodeName, p.peerID)] = l
		}
	}
	return out
}
