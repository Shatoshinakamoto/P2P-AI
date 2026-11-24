package gateway

// windows_os_tools_test.go -- the Windows builds of the os-linux tools (os_windows_tools.go; Windows VM release, part
// 3d): the scripts reach PowerShell unchanged (no double quote, within the argument limit, fixed options), the
// packages_list filter travels as data in the environment and never changes the script, hostile filters are refused,
// a Windows copy gets the PowerShell build and a Linux copy keeps sh, and the dev-multi-os bundle keeps the OS tools
// on a Windows copy. The scripts themselves run on Windows in the node module (sys_windows_test.go
// TestGatewayOSToolScripts, PC batch).

import (
	"strings"
	"testing"
)

// windowsOSToolScripts maps each tool with a Windows build to its script.
var windowsOSToolScripts = map[string]string{"os_info": windowsOSInfoScript, "disk_usage": windowsDiskUsageScript,
	"processes": windowsProcessesScript, "toolchains": windowsToolchainsScript, "packages_list": windowsProgramsScript}

func TestWindowsOSToolSteps(t *testing.T) {
	for name, script := range windowsOSToolScripts {
		spec := sandboxTools[name]
		if spec.buildWindows == nil || !windowsSandboxTool(name) {
			t.Fatalf("%s has no Windows build", name)
		}
		step, e := spec.buildWindows(Map{})
		if e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		// SECURITY: fixed program and options, the constant script last; nothing that Go's Windows quoting would
		// change on the way to PowerShell (CWE-78, CWE-88).
		want := append(append([]string{}, windowsPowerShell...), script)
		eq(t, strings.Join(step.argv, "\x00"), strings.Join(want, "\x00"), name+" argv")
		if strings.Contains(script, `"`) || strings.Contains(script, "\\'") || strings.HasSuffix(script, `\`) {
			t.Fatalf("%s: the script needs quoting on Windows", name)
		}
		if !sandboxStepFits(step) || len(script) > runMaxArgBytes {
			t.Fatalf("%s: the step does not fit a runner", name)
		}
		if strings.Contains(script, "Remove-") || strings.Contains(script, "Set-") || strings.Contains(script, "Invoke-") {
			t.Fatalf("%s: the script must only read", name)
		}
	}
	// Tools without a Windows build stay Linux only; run_command and the process tools run anywhere.
	for _, n := range []string{"run_tests", "git_status", "run_python", "diagnostics", "lookup_docs"} {
		if windowsSandboxTool(n) {
			t.Fatalf("%s must not run on Windows", n)
		}
	}
	if !windowsSandboxTool("run_command") || !windowsSandboxTool("process_start") {
		t.Fatal("run_command and process_start run on Windows")
	}

	// packages_list: the filter is data in the environment; the script and argv are the same for every filter.
	plain, _ := windowsPrograms(Map{})
	got, e := windowsPrograms(Map{"filter": "Microsoft.VCRedist"})
	if e != nil || strings.Join(got.argv, "\x00") != strings.Join(plain.argv, "\x00") || got.env[windowsToolFilterEnv] != "Microsoft.VCRedist" {
		t.Fatalf("filtered step: %v %v %v", got.argv, got.env, e)
	}
	if _, has := plain.env[windowsToolFilterEnv]; has {
		t.Fatal("no filter, no environment entry")
	}
	// SECURITY: the same allow-list as on Linux; PowerShell syntax, spaces, quotes and long text are refused.
	for _, bad := range []any{"'; Remove-Item C:\\ -Recurse; '", "$(Get-Process)", "a b", "`n", "x\"y", strings.Repeat("a", 65), "", 7} {
		if _, e := windowsPrograms(Map{"filter": bad}); e == nil {
			t.Fatalf("filter %q accepted", bad)
		}
		if _, e := sandboxTools["packages_list"].build(Map{"filter": bad}); e == nil {
			t.Fatalf("filter %q accepted by the Linux build", bad)
		}
	}
}

func TestWindowsOSToolsOnCopies(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	_, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nX64\r\n"))
	owner, ownerID, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}), 202, "windows copy")
	waitSync(t, ae, owner, pid)
	wsn.mu.Lock()
	wsn.manifest = ae.gw.attach.wsync.projects[copyKey(pid, syncOSWindows)].Manifest
	wsn.mu.Unlock()

	// On the Windows copy: each OS tool sends its PowerShell build; the filter goes in the job's environment.
	for name, script := range windowsOSToolScripts {
		args := Map{}
		if name == "packages_list" {
			args["filter"] = "Python"
		}
		mustStatus(t, ae.call("POST", toolPath(pid, name), owner, Map{"arguments": args}), 200, name+" on Windows")
		job := wsn.last()
		argv := toolArgv(job)
		if argv[0] != "powershell.exe" || argv[len(argv)-1] != script {
			t.Fatalf("%s on Windows sent %q", name, argv)
		}
		env, _ := job["env"].(Map)
		if name == "packages_list" && env[windowsToolFilterEnv] != "Python" {
			t.Fatalf("packages_list env %v", job["env"])
		}
		for _, a := range argv {
			if name == "packages_list" && strings.Contains(a, "Python") {
				t.Fatal("the filter must not be in the command line")
			}
		}
	}

	// The dev-multi-os bundle keeps its OS tools on a Windows copy and leaves out the Linux-only ones.
	k := ae.gw.Keys.lookup(ownerID)
	b, _ := bundleByName("dev-multi-os")
	usable, skipped := ae.gw.bundleTools(b, k, roleOwner, true)
	for _, n := range []string{"os_info", "toolchains", "packages_list", "run_command"} {
		if !strings.Contains(","+strings.Join(usable, ",")+",", ","+n+",") {
			t.Fatalf("dev-multi-os on Windows lacks %s: %v", n, usable)
		}
	}
	if !skippedFor(skipped, "test_matrix", "not_on_windows") || !skippedFor(skipped, "git_status", "not_on_windows") {
		t.Fatalf("dev-multi-os on Windows keeps Linux-only tools: %v", skipped)
	}
}

func TestOSToolsStayPOSIXOnLinux(t *testing.T) {
	// A Linux copy keeps the sh build of every OS tool.
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	for name := range windowsOSToolScripts {
		mustStatus(t, ae.call("POST", toolPath(pid, name), owner, Map{"arguments": Map{}}), 200, name+" on Linux")
		if argv := toolArgv(sn.last()); argv[0] != "sh" || argv[1] != "-c" {
			t.Fatalf("%s on Linux sent %q", name, argv)
		}
	}
}
