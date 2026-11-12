#!/usr/bin/env bash
# winenv_checks.sh - cloud checks for the Windows runner's job-environment fix (confine_windows.go ConfineExec passes
# the runner's environment to the confined command) and the new Windows tests: gofmt, the fix is in place, vet for
# windows and linux, the Windows test binary builds and holds the new tests, the sandbox package's Linux tests with
# -race, govulncheck for the node module. The Windows tests themselves run on the PC. Scratch harness (archived in
# HistoryTest); reads the repository only, builds into a mktemp folder.
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
R=/home/user/P2P-AI
export GOTOOLCHAIN=go1.27.4
fails=0
step() { echo "== $1"; shift; if "$@"; then echo "PASS"; else echo "FAIL (exit $?)"; fails=$((fails+1)); fi; }
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
cd "$R/P2P-AI-Nodes/Go"
go version
step "gofmt -l internal/sandbox (must list nothing)" sh -c 'out=$(gofmt -l internal/sandbox); [ -z "$out" ] || { echo "$out"; exit 1; }'
step "ConfineExec sets the command's environment explicitly" sh -c 'awk "/^func ConfineExec/,/^}/" internal/sandbox/confine_windows.go | grep -n "cmd.Env = os.Environ()"'
step "go vet windows" env GOOS=windows go vet ./...
step "go vet linux" go vet ./...
step "Windows test binary builds" env GOOS=windows go test -c -o "$t/sandbox.test.exe" ./internal/sandbox/
step "it holds the new and changed tests" sh -c "for n in TestJobEnvironmentIsTheRunners TestGatewayOSToolScripts TestGatewayProbeOSCommand; do grep -c \"\$n\" '$t/sandbox.test.exe' >/dev/null || { echo \"missing \$n\"; exit 1; }; done"
step "go test -race ./internal/sandbox/ (Linux)" go test -race -count=1 ./internal/sandbox/
step "scripts still identical in the gateway and the Windows test" python3 -I "$S/winos/in/scripts_same.py" "$R/P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go" "$R/P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go" "$t/ps"
step "govulncheck ./... (node module)" "$S/gobin/govulncheck" ./...
echo "RESULT: $fails failed"
[ "$fails" = 0 ]
