package gateway

// windows_routing_test.go -- the gateway's side of the Windows VM release's second node
// (docs/features/volunteer-windows-vm.md, part 3b): the probe of a runner whose record says
// windows (probe.go probeWindowsOS: no uname, no sh), and the routing rules that keep work
// written for POSIX runners away from it (runs.go startRun: a run that names no OS; node_workspace.go
// startSync: project copies). Hostile and broken probe answers confirm nothing.

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// windowsRecord is the record p2psandbox.exe reports with P2P_SANDBOX_PLATFORM=auto
// (cmd/p2psandbox/main_windows.go platformRecord).
func windowsRecord() Map {
	return Map{"capabilities_version": 1.0, "os": Map{"family": "windows", "arch": "amd64"},
		"image": Map{"name": "p2p-sandbox-windows"}}
}

func windowsSandbox() Map {
	return Map{"version": "0.4.0", "network": "none", "limits": Map{"max_wall_s": 600.0, "max_steps": 16.0},
		"platform": windowsRecord()}
}

// winAnswers answers a probe the way Windows PowerShell does on an x64 Windows: CRLF lines.
func winAnswers(out string) probeAnswers {
	return probeAnswers{versions: map[string]string{"powershell.exe": out, "python": "Python 3.13.1\r\n"}}
}

func TestBuildProbePlanWindows(t *testing.T) {
	rec := &PlatformCaps{OS: PlatformOS{Family: "windows", Arch: "amd64"}, Toolchains: []Toolchain{
		{Language: "python", Version: "3.13.1", Tools: []string{"pip", "pytest"}},
		{Language: "javascript", Runtime: "node", Version: "22.11.0"},
	}}
	plan := buildProbePlan(rec, 16, 15)
	got := []string{}
	for _, s := range plan.steps {
		got = append(got, strings.Join(argvOf(s), " "))
	}
	want := []string{strings.Join(probeWindowsOS, " "), "python --version", "node --version"}
	eq(t, strings.Join(got, "|"), strings.Join(want, "|"), "windows plan: PowerShell OS step, python (not python3), node")
	eq(t, plan.windows, true, "windows plan")
	// SECURITY: no sh on Windows: the tools cannot be checked, so there is no tools step and
	// they stay unconfirmed (deny by default).
	eq(t, plan.toolsStep, -1, "no tools step on windows")
	eq(t, plan.unameStep, 0, "OS step first")
	for _, s := range plan.steps {
		if a := argvOf(s); a[0] == "sh" || a[0] == "uname" || a[0] == "python3" {
			t.Fatalf("POSIX command in a windows plan: %q", a)
		}
	}
	// The fixed PowerShell argument has no space, so Windows passes it unquoted and unchanged.
	if strings.ContainsAny(probeWindowsOS[len(probeWindowsOS)-1], " \t\"") {
		t.Fatal("the PowerShell command must not need quoting")
	}
	// A linux record still gets the POSIX plan.
	lin := buildProbePlan(probeRecord(), 16, 15)
	eq(t, strings.Join(argvOf(lin.steps[0]), " "), "uname -s -m", "linux OS step")
	eq(t, lin.windows, false, "linux plan")
}

func TestEvaluateProbeWindows(t *testing.T) {
	rec := &PlatformCaps{Version: 1, OS: PlatformOS{Family: "windows", Arch: "amd64"}, Verification: verificationLevel,
		Image: &PlatformImage{Name: "p2p-sandbox-windows"}, Toolchains: []Toolchain{}}
	osReq, _ := ParseRequirements(Map{"os": "windows", "arch": "amd64"})

	pr := evaluated(rec, winAnswers("Win32NT\r\nX64\r\n"))
	eq(t, pr.state, probePassed, "honest windows runner")
	eq(t, pr.osConfirmed, true, "os confirmed")
	if !osReq.Meets(pr.verified) || pr.verified.Verification != probeLevel {
		t.Fatalf("confirmed view %+v does not meet os windows", pr.verified)
	}
	// LF only, and lower case, still read.
	eq(t, evaluated(rec, winAnswers("win32nt\nx64\n")).osConfirmed, true, "lower case, LF")

	// An arm64 machine claiming amd64, another platform, extra or missing lines, hostile text:
	// nothing is confirmed, so an os requirement matches nothing.
	for _, out := range []string{
		"Win32NT\r\nArm64\r\n",
		"Unix\r\nX64\r\n",
		"Win32NT\r\n",
		"Win32NT\r\nX64\r\nX64\r\n",
		"Win32NT X64\r\n",
		"Win32NT\r\nX64; Remove-Item C:\\\r\n",
		"<b>Win32NT</b>\r\nX64\r\n",
		"",
	} {
		pr := evaluated(rec, winAnswers(out))
		if pr.osConfirmed || pr.state != probeFailed || osReq.Meets(pr.verified) {
			t.Fatalf("output %q confirmed %v state %s", out, pr.osConfirmed, pr.state)
		}
	}
	arm := *rec
	arm.OS.Arch = "arm64"
	eq(t, evaluated(&arm, winAnswers("Win32NT\r\nArm64\r\n")).osConfirmed, true, "arm64 claim and answer")
	// A failed step is never read.
	plan := buildProbePlan(rec, 16, 15)
	steps := stepsFor(plan, winAnswers("Win32NT\r\nX64\r\n"))
	steps[plan.unameStep].(Map)["exit_code"] = 1
	pr = &runProbe{claimed: rec, state: probePending}
	evaluateProbe(pr, plan, steps)
	eq(t, pr.osConfirmed, false, "failed OS step")
	// A linux record answered with the Windows output (or a windows record with uname's) confirms
	// nothing: each family is read only by its own rule.
	lin := &PlatformCaps{Version: 1, OS: PlatformOS{Family: "linux", Arch: "amd64"}, Toolchains: []Toolchain{}}
	pa := winAnswers("Win32NT\r\nX64\r\n")
	pa.uname = "Win32NT X64\n"
	eq(t, evaluated(lin, pa).osConfirmed, false, "linux record, windows answer")
	eq(t, windowsOSMatches("Linux\nx86_64\n", rec.OS), false, "windows record, uname answer")

	// Windows with a python toolchain and tools: python is checked with python.exe, the tools
	// cannot be (no sh), so the probe is partial and a tools requirement matches nothing.
	py := *rec
	py.Toolchains = []Toolchain{{Language: "python", Version: "3.13.1", Tools: []string{"pytest"}}}
	pr = evaluated(&py, winAnswers("Win32NT\r\nX64\r\n"))
	eq(t, pr.state, probePartial, "tools unconfirmed on windows")
	eq(t, strings.Join(pr.unconfirmedTools, ","), "pytest", "pytest unconfirmed")
	langReq, _ := ParseRequirements(Map{"os": "windows", "languages": []any{"python>=3.12"}})
	toolReq, _ := ParseRequirements(Map{"tools": []any{"pytest"}})
	if !langReq.Meets(pr.verified) || toolReq.Meets(pr.verified) {
		t.Fatal("windows python: language should match, tool must not")
	}
}

// winNode is a fake node whose runner is Windows: probes get PowerShell's answer, runs are
// counted.
type winNode struct {
	f    *fakeNode
	mu   sync.Mutex
	runs int
}

func newRunNode(t *testing.T, ae *attachEnv, sandbox Map, pa probeAnswers) *winNode {
	t.Helper()
	w := &winNode{f: newFakeNode(t, ae)}
	w.f.attach(enroll)
	w.f.run()
	t.Cleanup(w.f.shutdown)
	w.f.setRunJob(func(b Map) Map {
		if strings.HasPrefix(b["job_id"].(string), "probe-") {
			return probeEvidence(b, pa)
		}
		w.mu.Lock()
		w.runs++
		w.mu.Unlock()
		return evidenceFor(b, nil, "")
	})
	w.f.sendCapsWith(Map{"sandbox": sandbox, "mode": "PUBLIC"})
	return w
}

func (w *winNode) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.runs
}

// waitProbesDone waits until n listed sandbox peers have a probe in a final state.
func waitProbesDone(t *testing.T, ae *attachEnv, key string, n int) {
	t.Helper()
	for i := 0; i < 500; i++ {
		r := ae.call("GET", "/v1/peers/capabilities", key, nil)
		done := 0
		data, _ := r.json["data"].([]any)
		for _, d := range data {
			sb, _ := d.(Map)["sandbox"].(Map)
			if pm, _ := sb["probe"].(Map); pm != nil && pm["state"] != probePending {
				done++
			}
		}
		if done == n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("probes of %d peers never finished", n)
}

func TestWindowsRunnerRouting(t *testing.T) {
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.MaxBodyBytes, c.AttachmentDir = "all", 64<<10, t.TempDir()
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	k := ae.userKey(-1)
	win := newRunNode(t, ae, windowsSandbox(), winAnswers("Win32NT\r\nX64\r\n"))
	waitProbesDone(t, ae, k, 1)
	st := probeState(t, ae, k, probePassed)
	if st["os_confirmed"] != true {
		t.Fatalf("windows probe listing = %v", st)
	}
	// The probe job asked PowerShell, never uname or sh.
	pj := win.f.runJobs()[0]
	for _, s := range pj["steps"].([]any) {
		if a := argvOf(s); a[0] != "powershell.exe" {
			t.Fatalf("windows probe step %q", a)
		}
	}

	// SECURITY: a run that names no OS never reaches the Windows runner, even when it is the only
	// one; the answer says how to ask for it.
	r := ae.call("POST", "/v1/runs", k, sandboxRunBody(nil))
	eq(t, r.status, 503, r.text)
	if !strings.Contains(r.text, `requirements {\"os\": \"windows\"}`) {
		t.Fatalf("the refusal should say how to ask for Windows: %s", r.text)
	}
	py := Map{"requirements": Map{"languages": []any{"python>=3.12"}}}
	eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(py)).status, 503, "a language without an OS: not on windows")
	eq(t, win.count(), 0, "no run reached the Windows runner")
	winReq := sandboxRunBody(Map{"requirements": Map{"os": "windows"}, "steps": []any{Map{"argv": []any{"cmd.exe", "/d", "/c", "ver"}}}})
	eq(t, ae.call("POST", "/v1/runs", k, winReq).status, 200, "a run that asks for Windows")
	eq(t, win.count(), 1, "it ran on the Windows runner")

	// A Linux runner joins: runs that name no OS go there, every time; Windows runs still go to
	// the Windows runner.
	lin := newRunNode(t, ae, probeSandbox(samplePlatform()), honestAnswers())
	waitProbesDone(t, ae, k, 2)
	for i := 0; i < 4; i++ {
		eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(nil)).status, 200, "plain run")
	}
	eq(t, lin.count(), 4, "plain runs on the Linux runner")
	eq(t, win.count(), 1, "none on the Windows runner")
	eq(t, ae.call("POST", "/v1/runs", k, winReq).status, 200, "windows run")
	eq(t, win.count(), 2, "windows run on the Windows runner")
	eq(t, lin.count(), 4, "not on the Linux runner")
	eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(Map{"requirements": Map{"os": "linux"}})).status, 200, "os linux")
	eq(t, lin.count(), 5, "os linux on the Linux runner")
}

func TestWindowsRunnerProbeMismatch(t *testing.T) {
	ae := setupAttach(t, func(c *Config) {
		c.Exec, c.MaxBodyBytes, c.AttachmentDir = "all", 64<<10, t.TempDir()
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
	})
	k := ae.userKey(-1)
	// The record claims amd64, the machine answers Arm64: the probe fails and no Windows run
	// goes there (deny by default, CWE-345).
	win := newRunNode(t, ae, windowsSandbox(), winAnswers("Win32NT\r\nArm64\r\n"))
	waitProbesDone(t, ae, k, 1)
	eq(t, probeState(t, ae, k, probeFailed)["reason"], "mismatch", "reason")
	eq(t, ae.call("POST", "/v1/runs", k, sandboxRunBody(Map{"requirements": Map{"os": "windows"}})).status, 503, "failed probe")
	eq(t, win.count(), 0, "nothing ran")
}

func TestProjectCopiesAvoidWindowsRunners(t *testing.T) {
	ae := syncEnv(t, nil)
	caps := wsCaps(100)
	caps["sandbox"] = windowsSandbox()
	wf, wm := newSyncNode(t, ae, caps)
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Copy")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")
	// The only node that can hold copies has a Windows runner: no copy.
	r := ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil)
	eq(t, r.status, 503, r.text)
	eq(t, wm.count(), 0, "nothing sent to the Windows node")
	// A node without a Windows runner joins: the copy goes there.
	lf, _ := newSyncNode(t, ae, wsCaps(100))
	r = mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy")
	if r.json["peer_id"] != lf.peer || r.json["peer_id"] == wf.peer {
		t.Fatalf("copy went to %v", r.json["peer_id"])
	}
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("copy: %v", st)
	}
	eq(t, wm.count(), 0, "still nothing on the Windows node")
}

// TestProjectCopyMovesOffLateWindowsRunner: the Windows VM boots after its node attached, so the node can hold a
// copy before its runner reports Windows. Once it does, the copy is not reused: the next copy start places it on a
// Linux node (the copy's sandbox tools run POSIX commands).
func TestProjectCopyMovesOffLateWindowsRunner(t *testing.T) {
	ae := syncEnv(t, nil)
	wf, wm := newSyncNode(t, ae, wsCaps(100)) // no runner known yet
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Late")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")
	r := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "first copy")
	eq(t, r.json["peer_id"], wf.peer, "first copy on the only node")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("first copy: %v", st)
	}
	eq(t, wm.count(), 1, "one copy on the node")
	// Its runner answers now and says Windows; a Linux node joins.
	wf.sendCapsWith(Map{"workspace": wsCaps(100)["workspace"], "sandbox": windowsSandbox()})
	lf, _ := newSyncNode(t, ae, wsCaps(100))
	// SECURITY: the ready copy on the Windows node is not reused (200 "already there"); it moves (202).
	r = mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy moves")
	eq(t, r.json["peer_id"], lf.peer, "copy moved to the Linux node")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("moved copy: %v", st)
	}
	eq(t, wm.count(), 1, "nothing new on the Windows node")
}
