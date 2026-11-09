package gateway

// probe_test.go -- toolchain probe jobs (probe.go): the fixed probe plan, how a probe's answer
// is read (honest, stale and hostile outputs), and the whole flow over the attachment protocol:
// deny until probed, partial records, refused and busy probes, the listing, the result size
// bound and GATEWAY_RUN_PROBE=off.

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// probeRecord is a runner record with python (pip, pytest), node (npm), gcc and g++ (make) and
// a toolchain the gateway has no probe command for.
func probeRecord() *PlatformCaps {
	return &PlatformCaps{Version: 1, OS: PlatformOS{Family: "linux", Distro: "debian", Version: "12", Arch: "amd64"},
		Verification: verificationLevel, Toolchains: []Toolchain{
			{Language: "python", Version: "3.13.1", Tools: []string{"pip", "pytest"}},
			{Language: "javascript", Runtime: "node", Version: "22.11.0", Tools: []string{"npm"}},
			{Language: "c", Runtime: "gcc", Version: "12.2.0", Tools: []string{"make"}},
			{Language: "c++", Runtime: "g++", Version: "12.2.0", Tools: []string{"make"}},
			{Language: "ruby", Version: "3.3.0"},
		}}
}

func argvOf(step any) []string {
	out := []string{}
	for _, a := range step.(Map)["argv"].([]any) {
		out = append(out, a.(string))
	}
	return out
}

func TestBuildProbePlan(t *testing.T) {
	plan := buildProbePlan(probeRecord(), 16, 15)
	got := []string{}
	for _, s := range plan.steps {
		got = append(got, strings.Join(argvOf(s), " "))
		if s.(Map)["timeout_s"] != 15 {
			t.Fatalf("step timeout = %v", s.(Map)["timeout_s"])
		}
	}
	want := []string{"uname -s -m", "sh -c " + probeToolsScript + " sh make npm pip pytest",
		"python3 --version", "node --version", "gcc --version", "g++ --version"}
	eq(t, strings.Join(got, "|"), strings.Join(want, "|"), "plan steps")
	eq(t, strings.Join(plan.tools, ","), "make,npm,pip,pytest", "tools: unique and sorted")
	// ruby has no fixed command: it can never be confirmed.
	eq(t, plan.chainStep[4], -1, "no probe command for ruby")

	// The runner's step limit cuts the plan; what does not fit stays unconfirmed.
	small := buildProbePlan(probeRecord(), 3, 10)
	eq(t, len(small.steps), 3, "step limit")
	eq(t, small.chainStep[0], 2, "python fits")
	eq(t, small.chainStep[1], -1, "node does not fit")

	// The same command for two toolchains is run once.
	dup := &PlatformCaps{OS: PlatformOS{Family: "linux", Arch: "amd64"}, Toolchains: []Toolchain{
		{Language: "python", Version: "3.13.1"}, {Language: "python", Version: "3.12.0"}}}
	dp := buildProbePlan(dup, 16, 15)
	eq(t, len(dp.steps), 2, "uname + one python3 step, no tools step")
	eq(t, dp.chainStep[0], dp.chainStep[1], "shared step")
	eq(t, dp.toolsStep, -1, "no tools to check")

	// SECURITY: tool names are positional arguments after the fixed script, never in its text.
	for _, s := range plan.steps {
		a := argvOf(s)
		if a[0] == "sh" && (a[2] != probeToolsScript || a[3] != "sh") {
			t.Fatalf("tools step argv = %q", a)
		}
	}
}

func TestProbeOutputVersion(t *testing.T) {
	for _, c := range []struct{ out, errOut, line, want string }{
		{"Python 3.13.1\n", "", "", "3.13.1"},
		{"v22.11.0\n", "", "", "22.11.0"},
		{"go version go1.27.0 linux/amd64\n", "", "", "1.27.0"},
		{"gcc (Debian 12.2.0-14) 12.2.0\nCopyright (C) 2022\n", "", "", "12.2.0"},
		{"", "Picked up JAVA_TOOL_OPTIONS: -Dfoo=9.9.9\nopenjdk version \"21.0.5\" 2024-10-15\n", `version "`, "21.0.5"},
		{"no version here\n", "", "", ""},
		// Only the first five lines of each stream are read, as deploy/probe-platform.sh does.
		{"a\nb\nc\nd\ne\n1.2.3\n", "", "", ""},
		{"<script>alert(1)</script> 3.1\n", "", "", "3.1"},
	} {
		eq(t, probeOutputVersion(c.out, c.errOut, c.line), c.want, c.out+c.errOut)
	}
	eq(t, unameArch("x86_64"), "amd64", "x86_64")
	eq(t, unameArch("aarch64"), "arm64", "aarch64")
	eq(t, unameArch("armv7l"), "arm", "armv7l")
	eq(t, unameArch("S390X"), "s390x", "other arch lower-cased")
}

// honestRunner answers probe argv the way a runner with have's tools and these versions does.
// It returns stdout, stderr and the exit code for one step.
type probeAnswers struct {
	uname    string
	have     map[string]bool
	versions map[string]string // argv[0] -> stdout
	fail     map[string]bool   // argv[0] -> exit 1
}

func (pa probeAnswers) answer(argv []string) (string, string, int) {
	if pa.fail[argv[0]] {
		return "", "not found", 127
	}
	switch argv[0] {
	case "uname":
		return pa.uname, "", 0
	case "sh":
		out := ""
		for _, tool := range argv[4:] {
			if pa.have[tool] {
				out += "have " + tool + "\n"
			}
		}
		return out, "", 0
	}
	if v, ok := pa.versions[argv[0]]; ok {
		return v, "", 0
	}
	return "", "", 127
}

func honestAnswers() probeAnswers {
	return probeAnswers{uname: "Linux x86_64\n",
		have:     map[string]bool{"pip": true, "pytest": true, "npm": true, "make": true},
		versions: map[string]string{"python3": "Python 3.13.1\n", "node": "v22.11.0\n", "gcc": "gcc (Debian 12.2.0-14) 12.2.0\n", "g++": "g++ (Debian 12.2.0-14) 12.2.0\n"}}
}

// stepsFor builds re-validated step results (the runStepResult shape) for plan.
func stepsFor(plan *probePlan, pa probeAnswers) []any {
	out := []any{}
	for i, s := range plan.steps {
		so, se, code := pa.answer(argvOf(s))
		out = append(out, Map{"index": i, "exit_code": code, "stdout": so, "stderr": se, "timed_out": false})
	}
	return out
}

func evaluated(rec *PlatformCaps, pa probeAnswers) *runProbe {
	pr := &runProbe{claimed: rec, state: probePending}
	plan := buildProbePlan(rec, 16, 15)
	evaluateProbe(pr, plan, stepsFor(plan, pa))
	return pr
}

func TestEvaluateProbe(t *testing.T) {
	req := func(langs ...string) *Requirements {
		l := []any{}
		for _, s := range langs {
			l = append(l, s)
		}
		r, e := ParseRequirements(Map{"languages": l})
		if e != nil {
			t.Fatal(e.msg)
		}
		return r
	}
	// Honest runner, but ruby cannot be probed: partial, and only ruby is left out.
	pr := evaluated(probeRecord(), honestAnswers())
	eq(t, pr.state, probePartial, "ruby unconfirmed")
	eq(t, strings.Join(pr.unconfirmedChains, ","), "ruby/@3.3.0", "unconfirmed chains")
	eq(t, pr.verified.Verification, probeLevel, "level")
	eq(t, len(pr.verified.Toolchains), 4, "confirmed chains")
	if !req("python>=3.12", "javascript>=22", "c++").Meets(pr.verified) || req("ruby").Meets(pr.verified) {
		t.Fatal("confirmed view matches the wrong requirements")
	}
	// Without ruby the same runner passes.
	rec := probeRecord()
	rec.Toolchains = rec.Toolchains[:4]
	pr = evaluated(rec, honestAnswers())
	eq(t, pr.state, probePassed, "all confirmed")
	if !pr.osConfirmed || pr.verified.OS != rec.OS {
		t.Fatalf("os = %v %+v", pr.osConfirmed, pr.verified.OS)
	}
	// The claimed record is never modified.
	eq(t, rec.Verification, verificationLevel, "claimed record untouched")

	// A stale record: node was upgraded, pytest was removed.
	pa := honestAnswers()
	pa.versions["node"] = "v23.1.0\n"
	pa.have["pytest"] = false
	pr = evaluated(rec, pa)
	eq(t, pr.state, probePartial, "stale record")
	eq(t, strings.Join(pr.unconfirmedChains, ","), "javascript/node@22.11.0", "node mismatch")
	eq(t, strings.Join(pr.unconfirmedTools, ","), "npm,pytest", "npm (its chain failed) and pytest")
	tools, _ := ParseRequirements(Map{"tools": []any{"pytest"}})
	if req("javascript").Meets(pr.verified) || tools.Meets(pr.verified) || !req("python").Meets(pr.verified) {
		t.Fatal("stale parts must not match")
	}

	// A different architecture clears the OS part, so os/arch requirements fail.
	pa = honestAnswers()
	pa.uname = "Linux aarch64\n"
	pr = evaluated(rec, pa)
	eq(t, pr.osConfirmed, false, "arch mismatch")
	osReq, _ := ParseRequirements(Map{"os": "linux"})
	if osReq.Meets(pr.verified) {
		t.Fatal("unconfirmed OS matched")
	}

	// Hostile or broken outputs confirm nothing.
	hostile := probeAnswers{uname: "Linux x86_64; rm -rf /\n",
		have:     map[string]bool{},
		versions: map[string]string{"python3": "", "node": "v22.11.0.1.5\n"},
		fail:     map[string]bool{"gcc": true, "g++": true}}
	plan := buildProbePlan(rec, 16, 15)
	steps := stepsFor(plan, hostile)
	// The tools step claims tools it was not asked about, and names with shell text.
	steps[plan.toolsStep].(Map)["stdout"] = "have pip; reboot\nhave curl\nhave  pytest\nhave npm\n"
	steps[plan.toolsStep].(Map)["exit_code"] = 1 // and it failed: nothing from it is read
	pr = &runProbe{claimed: rec, state: probePending}
	evaluateProbe(pr, plan, steps)
	eq(t, pr.state, probeFailed, "nothing confirmed")
	eq(t, pr.reason, "mismatch", "reason")
	eq(t, len(pr.verified.Toolchains), 0, "no chains")

	// Honest versions, but a tools step with hostile lines: only exact "have NAME" lines for
	// names the gateway asked about count.
	steps = stepsFor(plan, honestAnswers())
	steps[plan.toolsStep].(Map)["stdout"] = "have pip; reboot\nhave curl\nhave  pytest\nhave npm\nhave make extra\n"
	pr = &runProbe{claimed: rec, state: probePending}
	evaluateProbe(pr, plan, steps)
	have := map[string]bool{}
	for _, tc := range pr.verified.Toolchains {
		for _, tl := range tc.Tools {
			have[tl] = true
		}
	}
	if !have["npm"] || have["pip"] || have["curl"] || have["pytest"] || have["make"] {
		t.Fatalf("tool lines read wrongly: %v", have)
	}
	eq(t, len(pr.verified.Toolchains), 4, "versions still confirmed")
	eq(t, pr.state, probePartial, "tools missing")
	// Timed-out and unstartable steps are not trusted either.
	plan = buildProbePlan(rec, 16, 15)
	steps = stepsFor(plan, honestAnswers())
	steps[2].(Map)["timed_out"] = true
	steps[3].(Map)["start_error"] = "not_found"
	pr = &runProbe{claimed: rec, state: probePending}
	evaluateProbe(pr, plan, steps)
	eq(t, strings.Join(pr.unconfirmedChains, ","), "python/@3.13.1,javascript/node@22.11.0", "timed out and not started")
	// Fewer steps than planned (a peer that stopped early) leaves the rest unconfirmed.
	pr = &runProbe{claimed: rec, state: probePending}
	evaluateProbe(pr, plan, steps[:1])
	eq(t, pr.osConfirmed, true, "uname step present")
	eq(t, len(pr.unconfirmedChains), 4, "version steps missing")
}

// probeEvidence answers a run_job body the way a runner does, step by step.
func probeEvidence(body Map, pa probeAnswers) Map {
	steps := []any{}
	for i, s := range body["steps"].([]any) {
		argv := argvOf(s)
		so, se, code := pa.answer(argv)
		args := []any{}
		for _, a := range argv {
			args = append(args, a)
		}
		steps = append(steps, Map{"index": float64(i), "argv": args, "cwd": "", "exit_code": float64(code), "timed_out": false,
			"duration_ms": 1.0, "stdout": so, "stderr": se, "stdout_bytes": float64(len(so)), "stderr_bytes": float64(len(se)),
			"truncated": false})
	}
	status := "succeeded"
	ev := Map{"job_id": body["job_id"], "runner_version": "0.1.0", "status": status,
		"started_at": "2026-11-08T07:00:00.123Z", "duration_ms": 5.0, "steps": steps}
	return Map{"ok": true, "result": Map{"evidence": ev}}
}

// probeSandbox is a sandbox record whose platform is rec.
func probeSandbox(rec Map) Map {
	return Map{"version": "0.1.0", "network": "none", "limits": Map{"max_wall_s": 600.0, "max_steps": 16.0}, "platform": rec}
}

// probeRecordMap is samplePlatform (python 3.13.1 with pip and pytest, node 22.11.0 with npm).
func probeRecordMap(nodeVersion string) Map {
	m := samplePlatform()
	m["toolchains"].([]any)[1].(Map)["version"] = nodeVersion
	return m
}

// probeState waits until the listing shows the sandbox probe in one of states, and returns it.
func probeState(t *testing.T, ae *attachEnv, key string, states ...string) Map {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last Map
	for time.Now().Before(deadline) {
		r := ae.call("GET", "/v1/peers/capabilities", key, nil)
		data, _ := r.json["data"].([]any)
		if len(data) == 1 {
			sb, _ := data[0].(Map)["sandbox"].(Map)
			last, _ = sb["probe"].(Map)
			for _, s := range states {
				if last != nil && last["state"] == s {
					return last
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("probe state %v never reached; last %v", states, last)
	return nil
}

func TestProbeEndToEnd(t *testing.T) {
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.MaxBodyBytes, c.AttachmentDir = "all", 64<<10, t.TempDir()
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	pyReq := sandboxRunBody(Map{"requirements": Map{"languages": []any{"python>=3.12"}, "tools": []any{"pytest"}}})

	// The first probe waits until released, so the pending state can be seen.
	release := make(chan struct{})
	var mu sync.Mutex
	pa := honestAnswers()
	f.setRunJob(func(b Map) Map {
		if strings.HasPrefix(b["job_id"].(string), "probe-") {
			<-release
			mu.Lock()
			defer mu.Unlock()
			return probeEvidence(b, pa)
		}
		return evidenceFor(b, nil, "")
	})
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	probeState(t, ae, k, probePending)
	// Deny by default: a claimed but unprobed runner gets no run with requirements.
	r := ae.call("POST", "/v1/runs", k, pyReq)
	eq(t, r.status, 503, r.text)
	if !strings.Contains(r.text, "probed") && !strings.Contains(r.text, "busy") {
		t.Fatalf("pending probe should be named: %s", r.text)
	}
	close(release)
	st := probeState(t, ae, k, probePassed)
	if st["checked_at"] == nil || st["os_confirmed"] != true || st["platform"].(Map)["verification"] != probeLevel {
		t.Fatalf("passed probe listing = %v", st)
	}
	jobs := f.runJobs()
	pj := jobs[0]
	if !strings.HasPrefix(pj["job_id"].(string), "probe-") || pj["origin"] != "admin" || pj["stop_on_failure"] != false ||
		pj["files"] != nil || pj["env"] != nil || pj["collect"] != nil || pj["wall_s"] != float64(probeWallS) {
		t.Fatalf("probe run_job = %v", pj)
	}
	eq(t, ae.call("POST", "/v1/runs", k, pyReq).status, 200, "probed runner takes the run")

	// The same record again does not start another probe.
	n0 := len(f.runJobs())
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	time.Sleep(100 * time.Millisecond)
	eq(t, len(f.runJobs()), n0, "no new probe for the same record")

	// A new record claims node 23, but the runner still has 22: partial; node requirements fail.
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("23.0.0")), "mode": "PUBLIC"})
	st = probeState(t, ae, k, probePartial)
	if !strings.Contains(strings.Join(anyStrings(st["unconfirmed_toolchains"]), ","), "javascript/node@23.0.0") {
		t.Fatalf("partial listing = %v", st)
	}
	r = ae.call("POST", "/v1/runs", k, sandboxRunBody(Map{"requirements": Map{"languages": []any{"javascript>=23"}}}))
	eq(t, r.status, 503, r.text)
	eq(t, ae.call("POST", "/v1/runs", k, pyReq).status, 200, "the confirmed part still routes")

	// A runner that refuses the probe: failed; requirement runs go nowhere, plain runs still do.
	f.setRunJob(func(b Map) Map {
		if strings.HasPrefix(b["job_id"].(string), "probe-") {
			return Map{"ok": false, "error": Map{"code": "permission_denied", "message": "nope"}}
		}
		return evidenceFor(b, nil, "")
	})
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.1")), "mode": "PUBLIC"})
	st = probeState(t, ae, k, probeFailed)
	eq(t, st["reason"], "refused", "reason")
	eq(t, ae.call("POST", "/v1/runs", k, pyReq).status, 503, "failed probe matches nothing")
	eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(nil)).status, 200, "runs without requirements are not affected")

	// A probe answer for another job is invalid.
	f.setRunJob(func(b Map) Map {
		if strings.HasPrefix(b["job_id"].(string), "probe-") {
			return probeEvidence(Map{"job_id": "probe-other", "steps": b["steps"]}, honestAnswers())
		}
		return evidenceFor(b, nil, "")
	})
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.2")), "mode": "PUBLIC"})
	eq(t, probeState(t, ae, k, probeFailed)["reason"], "invalid_result", "foreign evidence")

	// A busy runner is tried again (after probeRetryEvery) and then passes.
	var calls int
	f.setRunJob(func(b Map) Map {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		if first {
			return Map{"ok": false, "error": Map{"code": "resource_exhausted", "message": "busy"}}
		}
		return probeEvidence(b, honestAnswers())
	})
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	probeState(t, ae, k, probePassed)

	// The sandbox runner goes away: the probe state goes with it.
	f.sendCapsWith(Map{"mode": "PUBLIC"})
	r = ae.call("GET", "/v1/peers/capabilities", k, nil)
	if sb := r.json["data"].([]any)[0].(Map)["sandbox"]; sb != nil {
		t.Fatalf("no runner, but sandbox = %v", sb)
	}

	// SECURITY: while a probe is out, the larger run result bound does not apply (CWE-770).
	ae.gw.attach.mu.Lock()
	p := ae.gw.attach.peers[f.peer]
	p.runs, p.probes = 1, 1
	ae.gw.attach.mu.Unlock()
	st2, _ := f.post("/v1/node/command_result", f.token, Map{"command_id": "x", "ok": true, "pad": strings.Repeat("y", 100<<10)})
	eq(t, st2, 413, "probe result over the normal body limit")
	ae.gw.attach.mu.Lock()
	p.runs, p.probes = 0, 0
	ae.gw.attach.mu.Unlock()
}

func anyStrings(v any) []string {
	out := []string{}
	switch l := v.(type) {
	case []string:
		out = append(out, l...)
	case []any:
		for _, x := range l {
			s, _ := x.(string)
			out = append(out, s)
		}
	}
	return out
}

func TestProbeOffAndListingAccess(t *testing.T) {
	// GATEWAY_RUN_PROBE=off: no probe job, requirements match the self-reported record.
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.AttachmentDir, c.RunProbe = "all", t.TempDir(), "off"
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	f.setRunJob(func(b Map) Map { return evidenceFor(b, nil, "") })
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	k := ae.userKey(-1)
	eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(Map{"requirements": Map{"languages": []any{"python"}}})).status, 200, "self-reported match")
	for _, j := range f.runJobs() {
		if strings.HasPrefix(j["job_id"].(string), "probe-") {
			t.Fatal("probe sent with GATEWAY_RUN_PROBE=off")
		}
	}
	sb := ae.call("GET", "/v1/peers/capabilities", k, nil).json["data"].([]any)[0].(Map)["sandbox"].(Map)
	eq(t, sb["probe"].(Map)["state"], "off", "listing says off")

	// GATEWAY_EXEC=admin: a user key does not see sandbox records; an admin key does.
	adm := setupAttach(t, func(c *Config) { c.Exec, c.AttachmentDir, c.RunProbe = "admin", t.TempDir(), "off" })
	g := newFakeNode(t, adm)
	g.attach(enroll)
	g.run()
	defer g.shutdown()
	g.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	ue := adm.call("GET", "/v1/peers/capabilities", adm.userKey(-1), nil).json["data"].([]any)[0].(Map)
	if _, has := ue["sandbox"]; has {
		t.Fatalf("user key sees sandbox in admin exec mode: %v", ue)
	}
	ae2 := adm.call("GET", "/v1/peers/capabilities", adminKey, nil).json["data"].([]any)[0].(Map)
	if ae2["sandbox"] == nil {
		t.Fatalf("admin key should see the sandbox: %v", ae2)
	}

	// GATEWAY_RUN_PROBE accepts on and off only.
	c := DefaultConfig()
	eq(t, c.RunProbe, "on", "default on")
	c.RunProbe = "maybe"
	if validRunConfig(&c) == nil {
		t.Fatal("GATEWAY_RUN_PROBE=maybe accepted")
	}
}

func TestProbeWaitsForApproval(t *testing.T) {
	// SECURITY: an unapproved node gets no work, not even a probe (NIST AC-3).
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.AttachmentDir, c.NodeRequireApproval = "all", t.TempDir(), true
		c.NodeApprovalsFile = t.TempDir() + "/approvals.json"
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	f.setRunJob(func(b Map) Map { return probeEvidence(b, honestAnswers()) })
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	time.Sleep(200 * time.Millisecond)
	eq(t, len(f.runJobs()), 0, "probe sent to an unapproved node")
	eq(t, ae.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer}).status, 200, "approve")
	probeState(t, ae, adminKey, probePassed)
	eq(t, len(f.runJobs()), 1, "one probe after approval")
}

// TestProbeTrustLevels checks the trust filter of POST /v1/runs together with probing: a runner
// still being probed is reported as "being probed" only to a caller whose trust level it meets,
// and once probed, a caller above its level gets no_eligible_node, never the run.
//
// Security: runs reach only nodes at the caller's level (gateway-trust-levels.md item 7; NIST
// AC-4), and the probe state of a node the caller may not use is not described to it.
func TestProbeTrustLevels(t *testing.T) {
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.MaxBodyBytes, c.AttachmentDir = "all", 64<<10, t.TempDir()
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	f := newFakeNode(t, ae)
	f.attach(enroll) // GATEWAY_NODE_TRUST default: trusted
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1) // needs trusted
	priv := trustKey(t, ae.env, "private")
	pyReq := sandboxRunBody(Map{"requirements": Map{"languages": []any{"python>=3.12"}, "tools": []any{"pytest"}}})

	release := make(chan struct{})
	f.setRunJob(func(b Map) Map {
		if strings.HasPrefix(b["job_id"].(string), "probe-") {
			<-release
			return probeEvidence(b, honestAnswers())
		}
		return evidenceFor(b, nil, "")
	})
	f.sendCapsWith(Map{"sandbox": probeSandbox(probeRecordMap("22.11.0")), "mode": "PUBLIC"})
	probeState(t, ae, k, probePending)

	r := ae.call("POST", "/v1/runs", priv, pyReq)
	eq(t, r.status, 503, "private key, pending probe")
	if strings.Contains(r.text, "probed") {
		t.Fatalf("probe state of a lower node described to a private key: %s", r.text)
	}
	r = ae.call("POST", "/v1/runs", k, pyReq)
	eq(t, r.status, 503, "trusted key, pending probe")
	if !strings.Contains(r.text, "probed") {
		t.Fatalf("pending probe should be named to a trusted key: %s", r.text)
	}

	close(release)
	probeState(t, ae, k, probePassed)
	n0 := len(f.runJobs())
	wantNoEligible(t, ae.call("POST", "/v1/runs", priv, pyReq), "private key, probed trusted node")
	wantNoEligible(t, ae.call("POST", "/v1/runs", k, pyReq, "X-P2P-Trust", "private"), "header raised to private")
	eq(t, len(f.runJobs()), n0, "no run_job above the node's level")
	eq(t, ae.call("POST", "/v1/runs", k, pyReq).status, 200, "trusted key, probed trusted node")
}
