#!/usr/bin/env bash
# routing_checks.sh - cloud checks for parts 3b and 3c of the Windows VM release (Windows probe, OS routing and Windows
# project copies in the Go gateway; one pull request): gofmt, vet for linux,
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
step "new tests, verbose" bash -c 'set -o pipefail; go test -race -count=1 -v -run "Windows|ProjectCopiesAvoid|ProjectCopyMovesOffLate" ./internal/gateway/ 2>&1 | grep -E "^(=== RUN|--- |PASS|FAIL|ok)"'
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
  elif grep -qE "^--- FAIL: ($re) " "$t/out"; then
    # Counted only when a named test failed: a mutant that does not build proves nothing.
    echo "PASS mutation $label: $(grep -E '^--- FAIL' "$t/out" | tr '\n' ' ')"
  else
    echo "FAIL mutation $label: no named test failed (the mutant may not build):"; head -5 "$t/out" | sed 's/^/  | /'
    fails=$((fails+1))
  fi
}
mutate "runs without an OS may use Windows" runs.go '&& runnerFamily(p) == "windows" {' '&& false {' 'TestWindowsRunnerRouting'
mutate "copies without os may use Windows" node_workspace.go 'if win != (osWant == syncOSWindows) {' 'if false {' 'TestWindowsCopyOnRequest|TestProjectCopiesAvoidWindowsRunners'
mutate "any PowerShell answer confirms" probe.go 'return strings.EqualFold(lines[0], "Win32NT") && claimed.Family == "windows" && windowsArch(lines[1]) == claimed.Arch' 'return true' 'TestEvaluateProbeWindows|TestWindowsRunnerProbeMismatch'
mutate "line allow-list dropped" probe.go 'if len(lines) != 2 || !probeWinWordRe.MatchString(lines[0]) || !probeWinWordRe.MatchString(lines[1]) {' 'if len(lines) < 2 {' 'TestEvaluateProbeWindows'
mutate "Windows gets the uname plan" probe.go 'windows: claimed.OS.Family == "windows"}' 'windows: false}' 'TestBuildProbePlanWindows'
mutate "tools step sent to Windows" probe.go '&& len(plan.steps) < maxSteps && !plan.windows {' '&& len(plan.steps) < maxSteps {' 'TestBuildProbePlanWindows'
mutate "a ready copy on a Windows node is reused" node_workspace.go $' &&\n\t\tprev.OS == osWant && a.peerRunsWindows(prev.PeerID) == (osWant == syncOSWindows):' ':' 'TestProjectCopyMovesOffLateWindowsRunner'
mutate "sync body allow-list dropped" node_workspace.go 'if k != "os" {' 'if k != "os" && false {' 'TestWindowsCopyOnRequest'
mutate "Windows copy on an unconfirmed runner" node_workspace.go 'if plat, wait := a.routingPlatform(p, winReq); !winReq.Meets(plat) {' 'if plat, wait := a.routingPlatform(p, winReq); false && !winReq.Meets(plat) {' 'TestWindowsCopyNeedsConfirmedRunner'
mutate "Linux-only tool runs on a Windows copy" node_workspace_sandbox.go 'case runnerFamily(p) == syncOSWindows && !windowsSandboxTool(c.tool.Name):' 'case false:' 'TestWindowsCopyOnRequest'
mutate "Linux-only tool listed on a Windows copy" node_workspace_tools.go '(runnerFamily(p) != syncOSWindows || windowsSandboxTool(name))' 'true' 'TestWindowsCopyOnRequest'
mutate "agent run takes a Linux-only tool on Windows" agent_runs_api.go 'if onWindows && t.Kind == toolKindSandbox && !windowsSandboxTool(t.Name) {' 'if false {' 'TestWindowsCopyOnRequest'
mutate "bundle keeps Linux-only tools on Windows" tool_bundles.go 'case onWindows && t.Kind == toolKindSandbox && !windowsSandboxTool(t.Name):' 'case false:' 'TestWindowsCopyOnRequest'
mutate "delta refresh forgets the copy's OS" node_workspace_delta.go 'a.startSync(updated, keyID, cp.OS)' 'a.startSync(updated, keyID, "")' 'TestWindowsCopyStaysOnWindowsAfterDelta'
step "argv shared with the Windows runner test" python3 -I "$S/routing/in/argv_same.py" "$R/P2P-AI-Gateways/Go/internal/gateway/probe.go" "$R/P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go"
cd "$R/P2P-AI-Nodes/Go"
step "node gofmt -l internal/sandbox" sh -c 'out=$(gofmt -l internal/sandbox); [ -z "$out" ] || { echo "$out"; exit 1; }'
step "node go vet windows" env GOOS=windows go vet ./...
step "node test -c internal/sandbox for windows" env GOOS=windows go test -c -o "$t/sandbox.test.exe" ./internal/sandbox/
echo "RESULT: $fails failed"
[ "$fails" = 0 ]
