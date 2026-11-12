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
// Inputs / trust boundaries: the scripts are constants chosen here. The only caller input is packages_list's filter,
// already checked against packageFilterRe (letters, digits and . + _ : -), and passed in the job's environment
// (P2P_TOOL_FILTER), never spliced into the script, so it is data to PowerShell and cannot start a command. The
// output comes from the runner and is untrusted data for the model (OWASP LLM01).
//
// Security controls:
//   - Fixed programs: powershell.exe with -NoLogo -NoProfile -NonInteractive and a constant -Command; no profile
//     script runs, nothing asks for input; the scripts only read (CWE-78, CWE-88, NIST CM-7).
//   - Quoting: the scripts hold no double quote and no backslash before a quote, so the command line Go builds on
//     Windows (each argument in double quotes) reaches PowerShell unchanged; a unit test checks it, and the node
//     module's Windows test runs each script in a real confined job (sys_windows_test.go, PC batch).
//   - The runner's own limits apply: no network, low integrity, job object, the step timeout (NIST SC-7, CWE-400).
//   - Bounded output: at most 200 processes and 300 programs; the gateway caps every tool result as well.
//
// Dependencies: none (constants and the sandboxStep type of node_workspace_sandbox.go). Windows PowerShell 5.1 and
// .NET Framework 4.7.1 or newer in the VM (every supported Windows 10 and 11).
package gateway

// windowsToolFilterEnv carries packages_list's filter to the Windows script as data.
const windowsToolFilterEnv = "P2P_TOOL_FILTER"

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
