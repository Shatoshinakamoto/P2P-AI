package gateway

// windows_only_tools_test.go -- the os-windows toolkit (os_windows_tools.go: services_status, event_log_tail): each tool
// has a Windows build and no Linux one, its script reaches PowerShell unchanged and only reads, its arguments travel as
// data in the environment and hostile ones are refused; on a Linux copy the tools are refused at every call (no job is
// sent), hidden from the tool list, refused when an agent run names them and skipped by bundles (windows_only); on a
// Windows copy they send their PowerShell build. The scripts themselves run on Windows in the node module
// (sys_windows_test.go TestGatewayOSToolScripts, PC batch).

import (
	"strings"
	"testing"
)

// windowsOnlyScripts maps each Windows-only tool to its script.
var windowsOnlyScripts = map[string]string{"services_status": windowsServicesScript, "event_log_tail": windowsEventLogScript}

func TestWindowsOnlyToolSteps(t *testing.T) {
	for name, script := range windowsOnlyScripts {
		spec := sandboxTools[name]
		if spec.build != nil || spec.buildWindows == nil || !windowsOnlyTool(name) || !windowsSandboxTool(name) {
			t.Fatalf("%s must have a Windows build and no Linux one", name)
		}
		if workspaceTools[name].Toolkit != "os-windows" || !workspaceTools[name].ExecFixed {
			t.Fatalf("%s: toolkit %q, fixed %v", name, workspaceTools[name].Toolkit, workspaceTools[name].ExecFixed)
		}
		step, e := spec.buildWindows(Map{})
		if e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		// SECURITY: fixed program and options, the constant script last, nothing Go's Windows quoting would change
		// (CWE-78, CWE-88); the script only reads.
		want := append(append([]string{}, windowsPowerShell...), script)
		eq(t, strings.Join(step.argv, "\x00"), strings.Join(want, "\x00"), name+" argv")
		if strings.Contains(script, `"`) || strings.Contains(script, "\\'") || strings.HasSuffix(script, `\`) {
			t.Fatalf("%s: the script needs quoting on Windows", name)
		}
		if !sandboxStepFits(step) || len(script) > runMaxArgBytes {
			t.Fatalf("%s: the step does not fit a runner", name)
		}
		for _, verb := range []string{"Remove-", "Set-", "Invoke-", "Clear-", "Stop-", "Start-", "Restart-", "New-", "Limit-", "Write-EventLog"} {
			if strings.Contains(script, verb) {
				t.Fatalf("%s: the script must only read (%s)", name, verb)
			}
		}
	}
	// The other sandbox tools are not Windows-only.
	for _, n := range []string{"os_info", "packages_list", "run_command", "run_tests", "process_start"} {
		if windowsOnlyTool(n) {
			t.Fatalf("%s is not Windows-only", n)
		}
	}

	// services_status: the filter is data in the environment; the argv is the same for every filter.
	plain, _ := windowsServices(Map{})
	got, e := windowsServices(Map{"filter": "Spooler"})
	if e != nil || strings.Join(got.argv, "\x00") != strings.Join(plain.argv, "\x00") || got.env[windowsToolFilterEnv] != "Spooler" {
		t.Fatalf("filtered step: %v %v %v", got.argv, got.env, e)
	}
	if _, has := plain.env[windowsToolFilterEnv]; has {
		t.Fatal("no filter, no environment entry")
	}
	// SECURITY: the packages_list allow-list; PowerShell syntax, spaces, quotes and long text are refused.
	for _, bad := range []any{"'; Stop-Service *; '", "$(Get-Process)", "a b", "`n", "x\"y", strings.Repeat("a", 65), "", 7} {
		if _, e := windowsServices(Map{"filter": bad}); e == nil {
			t.Fatalf("filter %q accepted", bad)
		}
	}

	// event_log_tail: defaults, the allow-listed values, the same argv for every value.
	def, e := windowsEventLog(Map{})
	if e != nil || def.env[windowsToolLogEnv] != "System" || def.env[windowsToolCountEnv] != "20" {
		t.Fatalf("defaults: %v %v", def.env, e)
	}
	app, e := windowsEventLog(Map{"log": "Application", "count": float64(50)})
	if e != nil || app.env[windowsToolLogEnv] != "Application" || app.env[windowsToolCountEnv] != "50" ||
		strings.Join(app.argv, "\x00") != strings.Join(def.argv, "\x00") {
		t.Fatalf("Application, 50: %v %v %v", app.argv, app.env, e)
	}
	// SECURITY: other logs (Security needs administrator rights and holds sign-in data), script text, fractions,
	// strings and out-of-range counts are refused (CWE-20, CWE-400).
	for _, bad := range []Map{{"log": "Security"}, {"log": "system"}, {"log": "System; Get-Process"}, {"log": 1},
		{"count": float64(0)}, {"count": float64(51)}, {"count": 2.5}, {"count": "5"}, {"count": float64(-1)}} {
		if _, e := windowsEventLog(bad); e == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	// The script checks the values once more (defence in depth): the same allow-list and range.
	if !strings.Contains(windowsEventLogScript, `@('System', 'Application') -notcontains $l`) ||
		!strings.Contains(windowsEventLogScript, `$n -gt 50`) {
		t.Fatal("the script does not check the log and the count")
	}
}

func TestWindowsOnlyToolsOnLinuxCopy(t *testing.T) {
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	before := toolJobs(sn)
	for name := range windowsOnlyScripts {
		r := ae.call("POST", toolPath(pid, name), owner, Map{"arguments": Map{}})
		if r.status != 409 || errCode(r) != "tool_unavailable" || !strings.Contains(r.text, "Windows") {
			t.Fatalf("%s on a Linux copy: %d %s", name, r.status, r.text)
		}
	}
	eq(t, toolJobs(sn), before, "nothing sent to the Linux runner")
	// Agent runs: refused at the start; a bundle that names them leaves them out with windows_only.
	if r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "read_file", "services_status")); r.status != 409 ||
		errCode(r) != "tool_unavailable" || !strings.Contains(r.text, "copy the project with") {
		t.Fatalf("run with services_status on a Linux copy: %d %s", r.status, r.text)
	}
	b := toolBundle{Name: "t", Version: "0", Tools: []string{"os_info", "services_status", "event_log_tail"}}
	usable, skipped := ae.gw.bundleTools(b, ae.gw.Keys.lookup(ae.userKey(0)), roleOwner, false)
	if u := "," + strings.Join(usable, ",") + ","; strings.Contains(u, ",services_status,") || strings.Contains(u, ",event_log_tail,") || !skippedFor(skipped, "services_status", "windows_only") ||
		!skippedFor(skipped, "event_log_tail", "windows_only") {
		t.Fatalf("bundle on Linux: %v %v", usable, skipped)
	}
}

func TestWindowsOnlyToolsOnWindowsCopy(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	_, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nX64\r\n"))
	owner, ownerID, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}), 202, "windows copy")
	waitSync(t, ae, owner, pid)
	wsn.mu.Lock()
	wsn.manifest = ae.gw.attach.wsync.projects[copyKey(pid, syncOSWindows)].Manifest
	wsn.mu.Unlock()

	// Listed as available on the Windows copy.
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		e := x.(map[string]any)
		if name, _ := e["name"].(string); windowsOnlyTool(name) && e["available"] != true {
			t.Fatalf("%s not offered on a Windows copy: %v", name, e)
		}
	}
	// Each sends its PowerShell build; the arguments go in the job's environment and never in the command line.
	calls := map[string]Map{"services_status": {"filter": "Spooler"}, "event_log_tail": {"log": "Application", "count": float64(3)}}
	wantEnv := map[string]Map{"services_status": {windowsToolFilterEnv: "Spooler"},
		"event_log_tail": {windowsToolLogEnv: "Application", windowsToolCountEnv: "3"}}
	for name, args := range calls {
		mustStatus(t, ae.call("POST", toolPath(pid, name), owner, Map{"arguments": args}), 200, name+" on Windows")
		job := wsn.last()
		argv := toolArgv(job)
		if argv[0] != "powershell.exe" || argv[len(argv)-1] != windowsOnlyScripts[name] {
			t.Fatalf("%s on Windows sent %q", name, argv)
		}
		env, _ := job["env"].(Map)
		for k, v := range wantEnv[name] {
			if env[k] != v {
				t.Fatalf("%s env %v, want %s=%v", name, job["env"], k, v)
			}
		}
		for _, a := range argv {
			if strings.Contains(a, "Spooler") || strings.Contains(a, "Application'") && !strings.Contains(a, "'System', 'Application'") {
				t.Fatalf("%s: an argument reached the command line: %q", name, a)
			}
		}
	}
	// A bundle keeps them on a Windows copy.
	k := ae.gw.Keys.lookup(ownerID)
	usable, _ := ae.gw.bundleTools(toolBundle{Name: "t", Version: "0", Tools: []string{"services_status", "event_log_tail"}}, k, roleOwner, true)
	eq(t, strings.Join(usable, ","), "services_status,event_log_tail", "bundle on Windows")
}
