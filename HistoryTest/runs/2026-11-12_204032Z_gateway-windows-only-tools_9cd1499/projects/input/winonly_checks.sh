#!/usr/bin/env bash
# winonly_checks.sh - cloud checks for the os-windows toolkit (services_status and event_log_tail, Windows-only tools
# of the Go gateway, Windows VM release) with a 3c and a 3d rule: gofmt, vet for linux,
# windows and darwin, every gateway-module test with -race, the new tests by name with -v, govulncheck, a mutation
# check in a temporary copy of the module (each rule removed in turn must make its test fail), the argv shared with
# the Windows runner test, and the node module's Windows build of that test (vet and test -c; it runs on the PC).
# Scratch harness (archived in HistoryTest). The repository is never modified: mutations happen in a mktemp copy.
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
R=/home/user/P2P-AI
export GOTOOLCHAIN=go1.27.4
fails=0
step() { echo "== $1"; shift; if "$@"; then echo "PASS"; else echo "FAIL (exit $?)"; fails=$((fails+1)); fi; }
cd "$R/P2P-AI-Gateways/Go"
go version
step "gofmt -l (must list nothing)" sh -c 'out=$(gofmt -l internal/gateway); [ -z "$out" ] || { echo "$out"; exit 1; }'
step "go vet linux" go vet ./...
step "go vet windows" env GOOS=windows go vet ./...
step "go vet darwin" env GOOS=darwin go vet ./...
step "go test -race ./... (gateway module)" go test -race -count=1 ./...
step "new tests, verbose" bash -c 'set -o pipefail; go test -race -count=1 -v -run "Windows|OSToolsStayPOSIX|OSLinux|ToolkitRegistry|ToolBundle|SandboxToolsEndToEnd" ./internal/gateway/ 2>&1 | grep -E "^(=== RUN|--- |PASS|FAIL|ok)"'
step "govulncheck ./... (gateway module)" "$S/gobin/govulncheck" ./...
# Mutation check: each rule removed in a copy must make the named test fail.
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
mutate() { # label file python-old python-new test-regex
  local label="$1" file="$2" old="$3" new="$4" re="$5"
  rm -rf "$t/m"; cp -r "$R/P2P-AI-Gateways/Go" "$t/m"
  if ! python3 -I -c 'import sys;p,o,n=sys.argv[1:];s=open(p).read();assert s.count(o)==1,"pattern count";open(p,"w").write(s.replace(o,n))' "$t/m/internal/gateway/$file" "$old" "$new"; then
    echo "FAIL mutation $label: pattern not found once"; fails=$((fails+1)); return; fi
  if (cd "$t/m" && go test -count=1 -run "$re" ./internal/gateway/ >"$t/out" 2>&1); then
    echo "FAIL mutation $label: tests still pass with the rule removed"; fails=$((fails+1))
  elif grep -aqE "^--- FAIL: ($re) " "$t/out"; then
    # Counted only when a named test failed: a mutant that does not build proves nothing.
    echo "PASS mutation $label: $(grep -aE '^--- FAIL' "$t/out" | tr '\n' ' ')"
  else
    echo "FAIL mutation $label: no named test failed (the mutant may not build):"; head -5 "$t/out" | sed 's/^/  | /'
    fails=$((fails+1))
  fi
}
mutate 'Windows-only tool reaches a Linux runner' node_workspace_sandbox.go 'case runnerFamily(p) != syncOSWindows && windowsOnlyTool(c.tool.Name):' 'case false:' 'TestWindowsOnlyToolsOnLinuxCopy'
mutate 'Windows-only tools listed on a Linux copy' node_workspace_tools.go '&& (win || !windowsOnlyTool(name))' '&& (win || true)' 'TestSandboxToolsEndToEnd'
mutate 'agent run on a Linux copy takes a Windows-only tool' agent_runs_api.go 'if !onWindows && windowsOnlyTool(t.Name) {' 'if false {' 'TestWindowsOnlyToolsOnLinuxCopy'
mutate 'bundle keeps a Windows-only tool on a Linux copy' tool_bundles.go 'case !onWindows && windowsOnlyTool(t.Name):' 'case false:' 'TestWindowsOnlyToolsOnLinuxCopy'
mutate 'services filter not checked' os_windows_tools.go 'func windowsServices(a Map) (sandboxStep, *apiErr) {
	env := Map{}
	if v, has := a["filter"]; has {
		f, _ := v.(string)
		if !packageFilterRe.MatchString(f) {' 'func windowsServices(a Map) (sandboxStep, *apiErr) {
	env := Map{}
	if v, has := a["filter"]; has {
		f, _ := v.(string)
		if false {' 'TestWindowsOnlyToolSteps'
mutate 'services filter not passed' os_windows_tools.go 'return windowsScriptStep(windowsServicesScript, env), nil' 'return windowsScriptStep(windowsServicesScript, Map{}), nil' 'TestWindowsOnlyToolSteps|TestWindowsOnlyToolsOnWindowsCopy'
mutate 'event log name not checked' os_windows_tools.go '		if !ok {
			return sandboxStep{}, badToolArg(' '		if false {
			return sandboxStep{}, badToolArg(' 'TestWindowsOnlyToolSteps'
mutate 'event count not bounded' os_windows_tools.go 'f < 1 || f > windowsEventMax' 'f < 1' 'TestWindowsOnlyToolSteps'
mutate 'event settings spliced into the script' os_windows_tools.go 'return windowsScriptStep(windowsEventLogScript, Map{' 'return windowsScriptStep(windowsEventLogScript+"; #"+log, Map{' 'TestWindowsOnlyToolSteps|TestWindowsOnlyToolsOnWindowsCopy'
mutate 'Windows copies still refuse Linux-only tools (3c)' node_workspace_sandbox.go 'case runnerFamily(p) == syncOSWindows && !windowsSandboxTool(c.tool.Name):' 'case false:' 'TestWindowsCopyOnRequest'
mutate 'Linux copy gets the Windows build (3d)' node_workspace_sandbox.go '	if runnerFamily(p) == syncOSWindows {
		// SECURITY: sandboxPeerLocked let only' '	if true {
		// SECURITY: sandboxPeerLocked let only' 'TestOSToolsStayPOSIXOnLinux'
step "Windows scripts identical in the gateway and the Windows test" python3 -I "$S/winonly/in/scripts_same.py" "$R/P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go" "$R/P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go" "$t/ps"
PS_IMAGE=mcr.microsoft.com/powershell:7.4-ubuntu-22.04@sha256:62300a213a9293916333df2b014cd3a8f22fb0b0b65f2bb446aaf436bcf8c868
chmod 755 "$t/ps"; chmod 644 "$t"/ps/*.ps1
step "PowerShell 7 parse, and the event log script's own checks (pinned container, no network, read-only)" docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges:true --read-only --tmpfs /tmp -e HOME=/tmp -v "$t/ps:/s:ro" -v "$S/winonly/in/pwsh_checks.ps1:/t/pwsh_checks.ps1:ro" "$PS_IMAGE" pwsh -NoLogo -NoProfile -NonInteractive -File /t/pwsh_checks.ps1
cd "$R/P2P-AI-Nodes/Go"
step "node gofmt -l internal/sandbox" sh -c 'out=$(gofmt -l internal/sandbox); [ -z "$out" ] || { echo "$out"; exit 1; }'
step "node go vet windows" env GOOS=windows go vet ./...
step "node test -c internal/sandbox for windows" env GOOS=windows go test -c -o "$t/sandbox.test.exe" ./internal/sandbox/
echo "RESULT: $fails failed"
[ "$fails" = 0 ]
