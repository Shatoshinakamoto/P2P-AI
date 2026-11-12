#!/usr/bin/env bash
# runos_checks.sh - cloud checks for the "os" field of agent runs in the Go gateway (a run that asks for Windows or
# Linux starts only on a copy of that system; Windows VM release): gofmt, vet for linux,
# windows and darwin, every gateway-module test with -race, the new tests by name with -v, govulncheck, a mutation
# check in a temporary copy of the module (each rule removed in turn must make a named test fail).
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
step "new tests, verbose" bash -c 'set -o pipefail; go test -race -count=1 -v -run "RunOSFromBody|AgentRunOS|AgentRun|Windows" ./internal/gateway/ 2>&1 | grep -E "^(=== RUN|--- |PASS|FAIL|ok)"'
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
mutate 'Windows run starts on a Linux copy' agent_runs_api.go 'case s == syncOSWindows && !onWindows:' 'case false:' 'TestRunOSFromBody|TestAgentRunOSOnCopies'
mutate 'Linux run starts on a Windows copy' agent_runs_api.go 'case s == runOSLinux && onWindows:' 'case false:' 'TestRunOSFromBody|TestAgentRunOSOnCopies'
mutate 'any os value accepted' agent_runs_api.go 'case s != runOSLinux && s != syncOSWindows:' 'case false:' 'TestRunOSFromBody|TestAgentRunOSOnCopies'
mutate 'os not checked when the run starts' agent_runs_api.go 'runOS, e := runOSFromBody(body, onWindows)' 'runOS, e := runOSFromBody(Map{}, onWindows)' 'TestAgentRunOSOnCopies'
mutate 'run view hides the os' agent_runs.go 'm["os"] = r.OS' '_ = r.OS' 'TestAgentRunOSOnCopies'
echo "RESULT: $fails failed"
[ "$fails" = 0 ]
