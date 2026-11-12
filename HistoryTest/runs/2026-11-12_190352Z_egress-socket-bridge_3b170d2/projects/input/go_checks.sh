#!/usr/bin/env bash
# go_checks.sh - Go checks for part 3a (socket bridge): gofmt, vet for linux, windows and darwin, every test of the Go
# node module with -race (internal/egress bridge tests and cmd/p2pegress socket tests among them), the new tests by
# name with -v, govulncheck, and p2pegress --check in mode socket (accepted and refused settings, as nobody).
# Scratch harness (archived in HistoryTest).
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
export GOTOOLCHAIN=go1.27.4
fails=0
step() { echo "== $1"; shift; if "$@"; then echo "PASS"; else echo "FAIL (exit $?)"; fails=$((fails+1)); fi; }
cd /home/user/P2P-AI/P2P-AI-Nodes/Go
go version
step "gofmt -l (must list nothing)" sh -c 'out=$(gofmt -l internal/egress cmd/p2pegress); [ -z "$out" ] || { echo "$out"; exit 1; }'
step "go vet linux" go vet ./...
step "go vet windows" env GOOS=windows go vet ./...
step "go vet darwin" env GOOS=darwin go vet ./...
step "go test -race ./... (node module)" go test -race -count=1 ./...
step "new tests, verbose" sh -c 'go test -race -count=1 -v -run "Bridge|LoadBridgeConfig|ListenSocket" ./internal/egress/ ./cmd/p2pegress/ 2>&1 | grep -E "^(=== RUN|--- |PASS|FAIL|ok)"; exit ${PIPESTATUS:-0}'
step "govulncheck ./..." "$S/gobin/govulncheck" ./...
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT; chmod 755 "$t"
CGO_ENABLED=0 go build -trimpath -o "$t/p2pegress" ./cmd/p2pegress && chmod 755 "$t/p2pegress"
as_nobody() { setpriv --reuid 65534 --regid 65534 --clear-groups env -i PATH=/usr/bin:/bin "$@"; }
expect() { local want="$1" label="$2"; shift 2; local rc=0; "$@" >"$t/out" 2>&1 || rc=$?
  if [ "$rc" = "$want" ]; then echo "PASS --check: $label (exit $rc)"; else echo "FAIL --check: $label (exit $rc, want $want)"; sed 's/^/  | /' "$t/out"; fails=$((fails+1)); fi; }
base="P2P_EGRESS_MODE=socket P2P_EGRESS_SOCKET=/run/x/sandbox.sock"
expect 0 "name target" as_nobody $base P2P_EGRESS_SOCKET_TARGET=windows:7400 "$t/p2pegress" --check
expect 0 "private IP target" as_nobody $base P2P_EGRESS_SOCKET_TARGET=[REDACTED:private-ip]:7400 "$t/p2pegress" --check
expect 2 "public IP target" as_nobody $base P2P_EGRESS_SOCKET_TARGET=1.1.1.1:7400 "$t/p2pegress" --check
expect 2 "loopback target" as_nobody $base P2P_EGRESS_SOCKET_TARGET=127.0.0.1:7400 "$t/p2pegress" --check
expect 2 "metadata target" as_nobody $base P2P_EGRESS_SOCKET_TARGET=169.254.169.254:80 "$t/p2pegress" --check
expect 2 "no target" as_nobody $base "$t/p2pegress" --check
expect 2 "two targets" as_nobody $base P2P_EGRESS_SOCKET_TARGET=windows:7400,other:7400 "$t/p2pegress" --check
expect 2 "relative socket path" as_nobody P2P_EGRESS_MODE=socket P2P_EGRESS_SOCKET=run/x.sock P2P_EGRESS_SOCKET_TARGET=windows:7400 "$t/p2pegress" --check
expect 2 "socket path with .." as_nobody P2P_EGRESS_MODE=socket P2P_EGRESS_SOCKET=/run/../etc/x.sock P2P_EGRESS_SOCKET_TARGET=windows:7400 "$t/p2pegress" --check
expect 2 "idle below 60 s" as_nobody $base P2P_EGRESS_SOCKET_TARGET=windows:7400 P2P_EGRESS_IDLE_S=5 "$t/p2pegress" --check
expect 2 "65 connections" as_nobody $base P2P_EGRESS_SOCKET_TARGET=windows:7400 P2P_EGRESS_MAX_CONNS=65 "$t/p2pegress" --check
expect 2 "refuses root" env -i PATH=/usr/bin:/bin $base P2P_EGRESS_SOCKET_TARGET=windows:7400 "$t/p2pegress" --check
expect 1 "health check without a socket" as_nobody $base P2P_EGRESS_SOCKET_TARGET=windows:7400 "$t/p2pegress" --healthcheck
expect 0 "mode docs unchanged" as_nobody P2P_EGRESS_MODE=docs "$t/p2pegress" --check
echo "RESULT: $fails failed"
[ "$fails" = 0 ]
