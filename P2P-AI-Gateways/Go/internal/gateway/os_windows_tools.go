// os_windows_tools.go -- the Windows builds of the os-linux toolkit's tools (os_linux_tools.go), for the Windows VM of
// the all-in-one volunteer stack's "with Windows" release (part 3d; docs/features/volunteer-windows-vm.md). Requested
// by Pheonix on 2026-11-10 (OS-specific toolkits with each OS environment) and 2026-11-12 (the Windows environment).
//
// What it does: when a project's copy is on a Windows runner (POST .../workspace/sync with {"os": "windows"}), the same
// five read-only tools a model knows from Linux run one FIXED Windows PowerShell script each instead of sh:
//
//	os_info        edition, version, build and architecture (registry CurrentVersion key and .NET)
//	packages_list  installed programs from the Uninstall keys (64- and 32-bit), optional literal filter
//	disk_usage     free and total space of each ready drive
//	processes      id and name of the processes the job can see (at most 200)
//	toolchains     which of python, py, go, node, npm, gcc, cargo, rustc, git, cmake, dotnet, java exist and their
//	               first version line
//
// The tool names stay the same on both systems, so bundles and models that call os_info first (dev-multi-os) work in
// either environment; the description says which system answers how.
//
// The os-windows toolkit (0.1.0, 2026-11-12) adds two Windows-only read tools with no Linux build (the Linux sandbox
// images have no init system and no journal):
//
//	services_status  name, status, start type and display name of each service (at most 300), optional literal filter
//	event_log_tail   the newest events (1-50, default 20) of the System or Application log: time (UTC), level,
//	                 source, event id and the first line of the message (at most 200 characters)
//
// They run only on a Windows copy; on a Linux copy they are refused at every call, hidden and skipped by bundles
// (windowsOnlyTool).
//
// Inputs / trust boundaries: the scripts are constants chosen here. The only caller inputs are the filters of
// packages_list and services_status, checked against packageFilterRe (letters, digits and . + _ : -), and
// event_log_tail's log (an allow-list of two names) and count (1-50). All of them are passed in the job's environment
// (P2P_TOOL_FILTER, P2P_TOOL_LOG, P2P_TOOL_COUNT), never spliced into a script, so they are data to PowerShell and
// cannot start a command. The output comes from the runner and is untrusted data for the model (OWASP LLM01); event
// messages are text written by programs on the runner's machine (in the VM: the VM's own).
//
// Security controls:
//   - Fixed programs: powershell.exe with -NoLogo -NoProfile -NonInteractive and a constant -Command; no profile
//     script runs, nothing asks for input; the scripts only read (CWE-78, CWE-88, NIST CM-7).
//   - Quoting: the scripts hold no double quote and no backslash before a quote, so the command line Go builds on
//     Windows (each argument in double quotes) reaches PowerShell unchanged; a unit test checks it, and the node
//     module's Windows test runs each script in a real confined job (sys_windows_test.go, PC batch).
//   - The runner's own limits apply: no network, low integrity, job object, the step timeout (NIST SC-7, CWE-400).
//   - Bounded output: at most 200 processes, 300 programs, 300 services and 50 events of at most 200 characters
//     of message each; the gateway caps every tool result as well (CWE-400).
//   - Windows-only tools never reach a Linux runner (no Linux build; refused at every call, NIST CM-7).
//
// Dependencies: Go standard library only (constants, the sandboxStep type of node_workspace_sandbox.go). Windows PowerShell 5.1 and
// .NET Framework 4.7.1 or newer in the VM (every supported Windows 10 and 11).
package gateway

import (
	"fmt"
	"math"
	"strconv"
)

// windowsToolFilterEnv carries the filter of packages_list and services_status to the Windows script as data;
// windowsToolLogEnv and windowsToolCountEnv carry event_log_tail's log name and count.
const (
	windowsToolFilterEnv = "P2P_TOOL_FILTER"
	windowsToolLogEnv    = "P2P_TOOL_LOG"
	windowsToolCountEnv  = "P2P_TOOL_COUNT"
)

// windowsEventLogs is event_log_tail's allow-list of logs; System is the default. Security and the other logs are
// not offered (the Security log needs administrator rights and holds sign-in data).
var windowsEventLogs = []string{"System", "Application"}

// windowsEventMax bounds event_log_tail's count; windowsEventDefault is used when the call names none.
const (
	windowsEventMax     = 50
	windowsEventDefault = 20
)

// windowsPowerShell is the fixed program and options of every Windows script; the script is the last argument.
var windowsPowerShell = []string{"powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command"}

// The scripts. Each holds single quotes only (see the quoting control in the header).
const (
	windowsOSInfoScript = `$k = Get-ItemProperty -Path 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'; ` +
		`'ProductName: ' + $k.ProductName; 'EditionID: ' + $k.EditionID; 'DisplayVersion: ' + $k.DisplayVersion; ` +
		`'Build: ' + $k.CurrentBuild + '.' + $k.UBR; ` +
		`if ([int]$k.CurrentBuild -ge 22000) { 'Note: build 22000 or later is Windows 11, whatever ProductName says' }; ` +
		`'Version: ' + [Environment]::OSVersion.VersionString; ` +
		`'Architecture: ' + [Runtime.InteropServices.RuntimeInformation]::OSArchitecture`
	windowsDiskUsageScript = `[System.IO.DriveInfo]::GetDrives() | Where-Object { $_.IsReady } | ForEach-Object { ` +
		`'{0} {1} {2} MB free of {3} MB' -f $_.Name, $_.DriveFormat, ` +
		`[math]::Floor($_.AvailableFreeSpace / 1MB), [math]::Floor($_.TotalSize / 1MB) }`
	windowsProcessesScript = `Get-Process | Sort-Object Id | Select-Object -First 200 | ` +
		`ForEach-Object { '{0} {1}' -f $_.Id, $_.ProcessName }`
	// go prints its version with "go version"; the others take --version. The first line is enough.
	windowsToolchainsScript = `foreach ($c in @('python', 'py', 'go', 'node', 'npm', 'gcc', 'cargo', 'rustc', 'git', 'cmake', 'dotnet', 'java')) { ` +
		`$cmd = Get-Command -Name $c -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1; ` +
		`if ($cmd) { $a = if ($c -eq 'go') { 'version' } else { '--version' }; ` +
		`$v = & $cmd.Source $a 2>&1 | Select-Object -First 1; $c + ': ' + [string]$v } ` +
		`else { $c + ': not installed' } }`
	// The filter is read from the environment and compared as plain text (IndexOf, no wildcards or patterns).
	windowsProgramsScript = `$f = $env:P2P_TOOL_FILTER; ` +
		`$keys = @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'); ` +
		`Get-ItemProperty -Path $keys -ErrorAction SilentlyContinue | ` +
		`Where-Object { $_.DisplayName -and (-not $f -or $_.DisplayName.IndexOf($f, [StringComparison]::OrdinalIgnoreCase) -ge 0) } | ` +
		`Sort-Object DisplayName -Unique | Select-Object -First 300 | ForEach-Object { $_.DisplayName + ' ' + $_.DisplayVersion }`
	// services_status: the filter matches the service name or its display name as plain text. A property the job
	// may not read (low integrity) is shown as unknown instead of ending the script.
	windowsServicesScript = `$f = $env:P2P_TOOL_FILTER; ` +
		`Get-Service -ErrorAction SilentlyContinue | ` +
		`Where-Object { -not $f -or $_.Name.IndexOf($f, [StringComparison]::OrdinalIgnoreCase) -ge 0 -or ` +
		`([string]$_.DisplayName).IndexOf($f, [StringComparison]::OrdinalIgnoreCase) -ge 0 } | ` +
		`Sort-Object Name | Select-Object -First 300 | ForEach-Object { ` +
		`$t = try { [string]$_.StartType } catch { 'unknown' }; '{0} {1} {2} {3}' -f $_.Name, $_.Status, $t, $_.DisplayName }`
	// event_log_tail: the log and count come from the environment; the gateway allowed only the logs and counts above.
	// The script checks them once more and prints an error line instead of a stack trace when the log cannot be read.
	windowsEventLogScript = `$l = $env:P2P_TOOL_LOG; $n = 0; ` +
		`if (@('System', 'Application') -notcontains $l -or -not [int]::TryParse($env:P2P_TOOL_COUNT, [ref]$n) -or $n -lt 1 -or $n -gt 50) { 'error: bad log or count'; exit 2 }; ` +
		`try { Get-WinEvent -LogName $l -MaxEvents $n -ErrorAction Stop | ForEach-Object { ` +
		`$m = [string]$_.Message; if ($m) { $m = ($m -split '\r?\n')[0] }; if ($m.Length -gt 200) { $m = $m.Substring(0, 200) }; ` +
		`'{0} {1} {2} {3} {4}' -f $_.TimeCreated.ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ', [Globalization.CultureInfo]::InvariantCulture), $_.LevelDisplayName, $_.ProviderName, $_.Id, $m } } ` +
		`catch { 'error: ' + $_.Exception.GetType().Name }`
)

// windowsScriptStep is the step that runs script in Windows PowerShell, with env as the job's environment.
func windowsScriptStep(script string, env Map) sandboxStep {
	return sandboxStep{argv: append(append([]string{}, windowsPowerShell...), script), env: env}
}

// windowsFixed builds a tool's Windows step from a fixed script; the tool takes no arguments.
func windowsFixed(script string) func(Map) (sandboxStep, *apiErr) {
	return func(Map) (sandboxStep, *apiErr) { return windowsScriptStep(script, Map{}), nil }
}

// windowsPrograms builds packages_list's Windows step.
//
// Security: the filter was checked by the Linux build first (runSandboxTool builds both from the same arguments), and is
// checked here again; it travels in the environment, never in the script (CWE-78).
func windowsPrograms(a Map) (sandboxStep, *apiErr) {
	env := Map{}
	if v, has := a["filter"]; has {
		f, _ := v.(string)
		if !packageFilterRe.MatchString(f) {
			return sandboxStep{}, badToolArg("filter may only hold letters, digits and . + _ : - (1-64)")
		}
		env[windowsToolFilterEnv] = f
	}
	return windowsScriptStep(windowsProgramsScript, env), nil
}

// windowsServices builds services_status's Windows step: the optional filter, checked like packages_list's, travels in
// the environment.
//
// Security: allow-list of the filter's characters and length (CWE-20); never part of the script (CWE-78).
func windowsServices(a Map) (sandboxStep, *apiErr) {
	env := Map{}
	if v, has := a["filter"]; has {
		f, _ := v.(string)
		if !packageFilterRe.MatchString(f) {
			return sandboxStep{}, badToolArg("filter may only hold letters, digits and . + _ : - (1-64)")
		}
		env[windowsToolFilterEnv] = f
	}
	return windowsScriptStep(windowsServicesScript, env), nil
}

// windowsEventLog builds event_log_tail's Windows step from log (one of windowsEventLogs, default System) and count
// (a whole number 1-windowsEventMax, default windowsEventDefault). Both travel in the environment.
//
// Security: allow-lists for both (CWE-20); the count bounds the output (CWE-400); neither is part of the script
// (CWE-78).
func windowsEventLog(a Map) (sandboxStep, *apiErr) {
	log := "System"
	if v, has := a["log"]; has {
		s, _ := v.(string)
		ok := false
		for _, l := range windowsEventLogs {
			ok = ok || s == l
		}
		if !ok {
			return sandboxStep{}, badToolArg("log must be System or Application")
		}
		log = s
	}
	count := windowsEventDefault
	if v, has := a["count"]; has {
		// JSON numbers arrive as float64; a fraction, a string or a value out of range is refused.
		f, isNum := v.(float64)
		if !isNum || f != math.Trunc(f) || f < 1 || f > windowsEventMax {
			return sandboxStep{}, badToolArg(fmt.Sprintf("count must be a whole number from 1 to %d", windowsEventMax))
		}
		count = int(f)
	}
	return windowsScriptStep(windowsEventLogScript, Map{windowsToolLogEnv: log, windowsToolCountEnv: strconv.Itoa(count)}), nil
}

func init() {
	toolkitVersions["os-windows"] = "0.1.0" // 2026-11-12: services_status, event_log_tail (Windows VM release)
	specs := []sandboxToolSpec{
		{tool: workspaceTool{Name: "services_status", Toolkit: "os-windows",
			Desc: "List the Windows services of the sandbox with their status and start type (read only; Windows copies only); optionally only services whose name contains a text.",
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"filter": Map{"type": "string", "maxLength": 64, "description": "Only services whose name or display name contains this text (letters, digits and . + _ : -)."}}}},
			args: map[string]bool{"filter": true}, buildWindows: windowsServices},
		{tool: workspaceTool{Name: "event_log_tail", Toolkit: "os-windows",
			Desc: "Show the newest events of the sandbox's Windows System or Application log: time, level, source, id and the first line of the message (read only; Windows copies only).",
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"log":   Map{"type": "string", "enum": []string{"System", "Application"}, "description": "Which log (default System)."},
				"count": Map{"type": "integer", "minimum": 1, "maximum": windowsEventMax, "description": "How many of the newest events (default 20)."}}}},
			args: map[string]bool{"log": true, "count": true}, buildWindows: windowsEventLog},
	}
	for _, s := range specs {
		// SECURITY: fixed, read-only scripts chosen by the gateway: no approval, no caller-chosen program; no Linux
		// build, so windowsOnlyTool keeps them off Linux runners (NIST CM-7).
		s.tool.Kind, s.tool.Exec, s.tool.ExecFixed = toolKindSandbox, true, true
		sandboxTools[s.tool.Name] = s
		workspaceTools[s.tool.Name] = s.tool
	}
}
