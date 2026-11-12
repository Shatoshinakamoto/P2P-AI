// os_linux_tools.go -- the os-linux toolkit (ADR-019, requested by Pheonix 2026-11-10): read-only
// inspection of the Linux sandbox environment a model works in, without a shell.
//
// What it does: five sandbox-kind tools that each run one FIXED script in the sandbox runner:
//
//	os_info        /etc/os-release and the kernel name, release and machine
//	packages_list  installed packages (dpkg or rpm, whichever the image has), optional literal filter
//	disk_usage     df -hP of the sandbox's mounts
//	processes      pid and command name of the processes the sandbox can see
//	toolchains     which of python3, go, node, gcc, cargo, git, make exist and their first version line
//
// Services and journal tools are not offered: the sandbox images have no init system, so there is
// nothing to report. Version 0.2.0 (2026-11-12, Windows VM release part 3d): each tool also has a Windows build, a fixed
// PowerShell script (os_windows_tools.go), used when the project's copy is on a Windows runner; the names stay the same.
//
// Security: the scripts are constants chosen by the gateway; the only caller input is the
// packages_list filter, checked against a narrow allow-list and passed as a positional parameter
// to grep -F (never spliced into the script), so it cannot start a command (CWE-78, CWE-88). The
// tools run in the sandbox runner (no network, resource limits, signed job) like every sandbox
// tool, are read-only (ExecFixed) and need no approval; their output is untrusted data for the
// model (OWASP LLM01), and the "self_reported" evidence label applies (CWE-345).
package gateway

import "regexp"

// packageFilterRe is what packages_list's filter may contain: package-name characters only.
var packageFilterRe = regexp.MustCompile(`^[A-Za-z0-9.+_:-]{1,64}$`)

const (
	osInfoScript    = `cat /etc/os-release 2>/dev/null; uname -srm`
	diskUsageScript = `df -hP`
	// processes reads /proc directly: minimal images may lack ps.
	processesScript = `for p in /proc/[0-9]*; do n=$(cat "$p/comm" 2>/dev/null) && printf '%s %s\n' "${p#/proc/}" "$n"; done | head -n 200`
	// $1 is the optional literal filter; the output is capped at 300 lines.
	packagesScript = `if command -v dpkg-query >/dev/null 2>&1; then dpkg-query -W -f '${Package} ${Version}\n'; ` +
		`elif command -v rpm >/dev/null 2>&1; then rpm -qa --qf '%{NAME} %{VERSION}-%{RELEASE}\n'; ` +
		`else echo "no package manager database in this image"; fi | sort | ` +
		`{ if [ -n "$1" ]; then grep -F -i -- "$1"; else cat; fi; } | head -n 300`
	toolchainsScript = `for c in python3 go node npm gcc g++ cargo rustc git make; do ` +
		`if command -v "$c" >/dev/null 2>&1; then printf '%s: ' "$c"; "$c" --version 2>&1 | head -n 1; else printf '%s: not installed\n' "$c"; fi; done`
)

func init() {
	toolkitVersions["os-linux"] = "0.2.0" // 0.2.0: Windows builds of every tool (os_windows_tools.go)
	script := func(s string, extra ...string) sandboxStep {
		return sandboxStep{argv: append([]string{"sh", "-c", s, "sh"}, extra...), env: Map{}}
	}
	fixed := func(s string) func(Map) (sandboxStep, *apiErr) {
		return func(Map) (sandboxStep, *apiErr) { return script(s), nil }
	}
	empty := func() Map { return Map{"type": "object", "properties": Map{}, "additionalProperties": false} }
	specs := []sandboxToolSpec{
		{tool: workspaceTool{Name: "os_info", Toolkit: "os-linux", Desc: "Show the operating system of the sandbox (read only): on Linux /etc/os-release and the kernel, on Windows the edition, version, build and architecture.", Params: empty()},
			args: map[string]bool{}, build: fixed(osInfoScript), buildWindows: windowsFixed(windowsOSInfoScript)},
		{tool: workspaceTool{Name: "packages_list", Toolkit: "os-linux", Desc: "List the packages installed in the sandbox (read only): on Linux dpkg or rpm, on Windows the installed programs; optionally only names containing a text.",
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"filter": Map{"type": "string", "maxLength": 64, "description": "Only packages whose name contains this text (letters, digits and . + _ : -)."}}}},
			args: map[string]bool{"filter": true}, build: func(a Map) (sandboxStep, *apiErr) {
				f, _ := a["filter"].(string)
				if _, has := a["filter"]; has && !packageFilterRe.MatchString(f) {
					return sandboxStep{}, badToolArg("filter may only hold letters, digits and . + _ : - (1-64)")
				}
				return script(packagesScript, f), nil
			}, buildWindows: windowsPrograms},
		{tool: workspaceTool{Name: "disk_usage", Toolkit: "os-linux", Desc: "Show disk space of the sandbox (read only): on Linux its mounts (df), on Windows its drives.", Params: empty()},
			args: map[string]bool{}, build: fixed(diskUsageScript), buildWindows: windowsFixed(windowsDiskUsageScript)},
		{tool: workspaceTool{Name: "processes", Toolkit: "os-linux", Desc: "List process ids and names visible in the sandbox (read only).", Params: empty()},
			args: map[string]bool{}, build: fixed(processesScript), buildWindows: windowsFixed(windowsProcessesScript)},
		{tool: workspaceTool{Name: "toolchains", Toolkit: "os-linux", Desc: "Show which compilers and runtimes exist in the sandbox and their versions (read only): on Linux python3, go, node, gcc, cargo, git, make; on Windows python, py, go, node, npm, gcc, cargo, rustc, git, cmake, dotnet, java.", Params: empty()},
			args: map[string]bool{}, build: fixed(toolchainsScript), buildWindows: windowsFixed(windowsToolchainsScript)},
	}
	for _, s := range specs {
		// SECURITY: fixed, read-only scripts chosen by the gateway: no approval, no caller-chosen program.
		s.tool.Kind, s.tool.Exec, s.tool.ExecFixed = toolKindSandbox, true, true
		sandboxTools[s.tool.Name] = s
		workspaceTools[s.tool.Name] = s.tool
	}
}
