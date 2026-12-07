#!/usr/bin/env bash
# Volunteer relays (ADR-026 option A): Go reach + p2preach, gateway relay offer/reach serve/schema, desktop core
# join + connectivity, setup.sh syntax and refusals, desktop UI smoke (78 checks). Run from the repository root.
set -euo pipefail
root="$(pwd)"
echo "== go: node reach, p2preach, reachagent"
(cd P2P-AI-Nodes/Go && go test -count=1 ./internal/reach/ ./cmd/p2preach/ ./reachagent/)
echo "== go: gateway relay offer, reach serve, settings schema"
(cd P2P-AI-Gateways/Go && go test -count=1 ./internal/gateway/ -run 'RelayOffer|ReachServe|ConfigSchema' -v 2>&1 | grep -E '^(--- |ok|FAIL|PASS)')
echo "== rust: desktop core join_file + connectivity"
(cd P2P-AI-Desktop/core && cargo test --test join_file 2>&1 | grep -E '^test |test result' && cargo test --lib connectivity 2>&1 | grep -E '^test |test result')
echo "== setup.sh: syntax and --offer-relay refusals"
bash -n deploy/volunteer/setup.sh && echo "bash -n ok"
for args in "--public-host relay.example.org --offer-relay 80" "--public-host relay.example.org --offer-relay 8090" "--offer-relay 9443 --public-host [REDACTED:private-ip]" "--offer-relay 9443"; do
  # shellcheck disable=SC2086
  if out="$(cd deploy/volunteer && ./setup.sh --role gateway --no-start --no-build --no-probe $args 2>&1)"; then
    echo "UNEXPECTED ACCEPT: $args"; exit 1
  fi
  printf 'refused as expected: %s -> %s\n' "$args" "$(printf '%s\n' "$out" | grep -m1 -- '--offer-relay' || printf '%s\n' "$out" | tail -n 1)"
done
echo "== desktop UI smoke"
(cd P2P-AI-Desktop/app && npx tsc --noEmit -p . && npm run build >/dev/null 2>&1 && SMOKE_TIMEOUT_MS=5000 NODE_PATH="$(npm root -g)" node tests/ui-smoke.mjs "$(mktemp -d)" 2>&1 | grep -E 'Connectivity|passed, ')
cd "$root"
