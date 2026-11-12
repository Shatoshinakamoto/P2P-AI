#!/usr/bin/env bash
# run_relay_unit.sh -- unit and option checks for the gateway relay slice (TEST HARNESS ONLY).
# Usage (repo root): bash run_relay_unit.sh GOVULNCHECK
#   1. Go node module (internal/egress relay, internal/node gateway_proxy, cmd/p2pegress): vet for Linux and
#      Windows, every test with -race, govulncheck.
#   2. p2pegress --check in mode gateway: which settings start and which are refused (exit 0 / 2), run as
#      an unprivileged user (the binary refuses root).
#   3. deploy/node-native-entrypoint.sh: P2P_NODE_GATEWAY_PROXY refused for non-Go nodes, for a plain-http
#      gateway and for a malformed value (exit 2 before anything is written).
#   4. deploy/volunteer/setup.sh: the new remote-mode checks (loopback gateway, private gateway without
#      --gateway-on-lan, --gateway-on-lan without --gateway-url) stop with the documented exit codes before
#      Docker is touched.
set -euo pipefail
vuln="$1" root="$(pwd)"
export GOTOOLCHAIN=go1.27.4
fails=0
expect() {  # expect WANT_EXIT LABEL -- command...
    local want="$1" label="$2"; shift 3
    local rc=0; "$@" >"$t/out" 2>&1 || rc=$?
    if [ "$rc" = "$want" ]; then echo "PASS $label (exit $rc)"; else echo "FAIL $label (exit $rc, want $want)"; sed 's/^/  | /' "$t/out"; fails=$((fails + 1)); fi
}
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
chmod 755 "$t"

echo "== 1. Go node module: vet (linux, windows), tests with -race, govulncheck"
cd "$root/P2P-AI-Nodes/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -race -count=1
"$vuln" ./...
CGO_ENABLED=0 go build -trimpath -o "$t/p2pegress" ./cmd/p2pegress
chmod 755 "$t/p2pegress"
cd "$root"

echo "== 2. p2pegress --check, mode gateway (as nobody)"
as_nobody() { setpriv --reuid 65534 --regid 65534 --clear-groups env -i PATH=/usr/bin:/bin "$@"; }
expect 0 "public gateway name" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:8090 "$t/p2pegress" --check
expect 0 "two targets, port 443" -- as_nobody P2P_EGRESS_MODE=gateway "P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:443,gw2.example.org:8443" "$t/p2pegress" --check
expect 2 "private IP target without the switch" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=[REDACTED:private-ip]:8090 "$t/p2pegress" --check
expect 0 "private IP target with ALLOW_PRIVATE=1" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=[REDACTED:private-ip]:8090 P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=1 "$t/p2pegress" --check
expect 2 "loopback target even with ALLOW_PRIVATE=1" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=127.0.0.1:8090 P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=1 "$t/p2pegress" --check
expect 2 "metadata target even with ALLOW_PRIVATE=1" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=169.254.169.254:80 P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=1 "$t/p2pegress" --check
expect 2 "no targets" -- as_nobody P2P_EGRESS_MODE=gateway "$t/p2pegress" --check
expect 2 "target without a port" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org "$t/p2pegress" --check
expect 2 "ALLOW_PRIVATE=yes" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:8090 P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=yes "$t/p2pegress" --check
expect 2 "idle timeout out of range" -- as_nobody P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:8090 P2P_EGRESS_IDLE_S=5 "$t/p2pegress" --check
expect 0 "docs mode unchanged" -- as_nobody P2P_EGRESS_MODE=docs "$t/p2pegress" --check
expect 2 "refuses root" -- env -i PATH=/usr/bin:/bin P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:8090 "$t/p2pegress" --check

echo "== 3. node entrypoint: P2P_NODE_GATEWAY_PROXY"
printf '%064d\n' 0 | tr 0 a > "$t/pub"; printf 'tok-0123456789abcdef\n' > "$t/token"
ep() { env -i PATH=/usr/bin:/bin P2P_NODE_GATEWAY_ID=g P2P_NODE_GATEWAY_PUBKEY_FILE="$t/pub" \
    P2P_NODE_ENROLL_TOKEN_FILE="[REDACTED:secret]" P2P_NODE_OLLAMA_URL=http://ollama:11434 P2P_NODE_MODELS=m \
    P2P_NODE_PLATFORM=off "$@" sh deploy/node-native-entrypoint.sh run; }
expect 2 "proxy refused for the python node" -- ep P2P_NODE_LANG=python P2P_NODE_GATEWAY_URL=https://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=http://gateway-relay:3128
expect 2 "proxy refused with a plain-http gateway" -- ep P2P_NODE_LANG=go P2P_NODE_GATEWAY_URL=http://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=http://gateway-relay:3128
expect 2 "proxy with a password refused" -- ep P2P_NODE_LANG=go P2P_NODE_GATEWAY_URL=https://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=http://u:p@gateway-relay:3128
expect 2 "proxy without a port refused" -- ep P2P_NODE_LANG=go P2P_NODE_GATEWAY_URL=https://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=http://gateway-relay
expect 2 "https proxy refused" -- ep P2P_NODE_LANG=go P2P_NODE_GATEWAY_URL=https://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=https://gateway-relay:3128
grep -q 'supported by the Go node only' <(ep P2P_NODE_LANG=python P2P_NODE_GATEWAY_URL=https://gw.example.org:8090 P2P_NODE_GATEWAY_PROXY=http://gateway-relay:3128 2>&1 || true) \
    && echo "PASS the python refusal names the reason" || { echo "FAIL the python refusal message"; fails=$((fails + 1)); }

echo "== 4. volunteer setup.sh: remote-mode relay checks (stop before Docker)"
cp -r deploy/volunteer "$t/vol"
sv() { bash "$t/vol/setup.sh" --no-start --no-build "$@"; }
key="$(printf '%064d' 0 | tr 0 b)"
expect 2 "loopback gateway refused" -- sv --gateway-url https://127.0.0.1:8090 --pubkey "$key" --token-file "$t/token"
expect 2 "localhost gateway refused" -- sv --gateway-url https://localhost:8090 --pubkey "$key" --token-file "$t/token"
expect 2 "link-local gateway refused" -- sv --gateway-url https://169.254.10.10:8090 --pubkey "$key" --token-file "$t/token"
expect 2 "private gateway without --gateway-on-lan refused" -- sv --gateway-url https://[REDACTED:private-ip]:8090 --pubkey "$key" --token-file "$t/token"
expect 2 "CGNAT gateway without --gateway-on-lan refused" -- sv --gateway-url https://100.72.1.2:8090 --pubkey "$key" --token-file "$t/token"
expect 1 "--gateway-on-lan without --gateway-url refused" -- sv --gateway-on-lan
# Positive cases (--no-start writes the files only, in the throwaway copy): the relay lines in .env.
expect 0 "private gateway with --gateway-on-lan" -- sv --force --mock-ollama --linux off --gateway-url https://[REDACTED:private-ip]:8090 --gateway-on-lan --pubkey "$key" --token-file "$t/token"
grep -qx 'P2P_RELAY_TARGETS=[REDACTED:private-ip]:8090' "$t/vol/.env" && grep -qx 'P2P_RELAY_ALLOW_PRIVATE=1' "$t/vol/.env" \
    && grep -q 'compose.remote-gateway.yml' "$t/vol/.env" && echo "PASS .env: relay target, private switch on, overlay listed" \
    || { echo "FAIL .env relay lines"; grep -E '^(P2P_RELAY|COMPOSE_FILE)' "$t/vol/.env" | sed 's/^/  | /'; fails=$((fails + 1)); }
expect 0 "public gateway name without a port" -- sv --force --mock-ollama --linux off --gateway-url https://gw.example.org/ --pubkey "$key" --token-file "$t/token"
grep -qx 'P2P_RELAY_TARGETS=gw.example.org:443' "$t/vol/.env" && grep -qx 'P2P_RELAY_ALLOW_PRIVATE=0' "$t/vol/.env" \
    && echo "PASS .env: port 443 added, private switch off" \
    || { echo "FAIL .env relay lines"; grep -E '^P2P_RELAY' "$t/vol/.env" | sed 's/^/  | /'; fails=$((fails + 1)); }
expect 0 "own-gateway mode writes no relay lines" -- sv --force --mock-ollama --linux off
grep -q '^P2P_RELAY' "$t/vol/.env" && { echo "FAIL own-gateway .env has relay lines"; fails=$((fails + 1)); } || echo "PASS own-gateway .env has no relay lines"
grep -q -- '--gateway-on-lan' <(bash "$t/vol/setup.sh" --help) && echo "PASS --help lists --gateway-on-lan" || { echo "FAIL --help"; fails=$((fails + 1)); }

if [ "$fails" = 0 ]; then echo "RESULT: pass"; else echo "RESULT: fail ($fails)"; exit 1; fi
