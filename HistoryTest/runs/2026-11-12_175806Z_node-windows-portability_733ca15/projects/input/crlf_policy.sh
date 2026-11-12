#!/usr/bin/env bash
# crlf_policy.sh -- reproduce the PC's Git-for-Windows checkout (core.autocrlf: CRLF line endings) for the compose
# broker's policy copy check: copy the node module and the gateway's policy file to a scratch tree, convert both
# policy files to CRLF, and run TestPolicyMatchesGateway there (it must pass); then change one policy byte in the
# copy and check the test still fails (so the CRLF tolerance did not turn the check off). Also checks the web runner
# test skips only on Windows (vet for GOOS=windows; the skip itself runs on the PC).
set -uo pipefail
export GOTOOLCHAIN=go1.27.4
src=/home/user/P2P-AI
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/P2P-AI-Nodes" "$tmp/P2P-AI-Gateways/Go/internal/gateway"
cp -r "$src/P2P-AI-Nodes/Go" "$tmp/P2P-AI-Nodes/Go"
cp "$src/P2P-AI-Gateways/Go/internal/gateway/compose_policy.go" "$tmp/P2P-AI-Gateways/Go/internal/gateway/"
pass=0 fail=0
for f in "$tmp/P2P-AI-Nodes/Go/internal/composebroker/policy.go" "$tmp/P2P-AI-Gateways/Go/internal/gateway/compose_policy.go"; do
  sed -i 's/$/\r/' "$f"
done
grep -c $'\r$' "$tmp/P2P-AI-Nodes/Go/internal/composebroker/policy.go" | sed 's/^/CRLF lines in policy.go copy: /'
cd "$tmp/P2P-AI-Nodes/Go"
go test -count=1 -run '^TestPolicyMatchesGateway$' -v ./internal/composebroker/ >"$tmp/a.log" 2>&1
if grep -q -- '--- PASS: TestPolicyMatchesGateway' "$tmp/a.log"; then pass=$((pass+1)); echo "PASS CRLF checkout: the copies match"; else fail=$((fail+1)); echo "FAIL CRLF checkout"; cat "$tmp/a.log"; fi
# A real difference must still be found.
sed -i '0,/composebroker/s//composebroker\/\/ drift/' "$tmp/P2P-AI-Nodes/Go/internal/composebroker/policy.go"
python3 -I - "$tmp/P2P-AI-Nodes/Go/internal/composebroker/policy.go" <<'PY'
import sys
p = sys.argv[1]
b = open(p, "rb").read()
# Append a comment line (CRLF) at the end: a byte-level drift the test must report.
open(p, "wb").write(b + b"// drift\r\n")
PY
if go test -count=1 -run '^TestPolicyMatchesGateway$' ./internal/composebroker/ >"$tmp/b.log" 2>&1; then fail=$((fail+1)); echo "FAIL drift not found"; cat "$tmp/b.log"; else pass=$((pass+1)); echo "PASS a real difference is still found"; fi
cd "$src/P2P-AI-Nodes/Go"
if GOOS=windows go vet ./internal/webrunner/ ./internal/composebroker/; then pass=$((pass+1)); echo "PASS windows vet (webrunner, composebroker)"; else fail=$((fail+1)); echo "FAIL windows vet"; fi
if go test -count=1 ./internal/webrunner/ ./internal/composebroker/ 2>&1 | tail -2; then pass=$((pass+1)); echo "PASS linux tests (webrunner, composebroker)"; else fail=$((fail+1)); echo "FAIL linux tests"; fi
echo "windows portability: $pass passed, $fail failed"
[ "$fail" = 0 ]
