# Notes for 2026-12-05_143049Z_security-audit_7521cce

## 2026-12-05 14:31 UTC

The script that ran (it lived outside the checkout, so it is quoted here for reproduction): set -euo pipefail ; export GOTOOLCHAIN=auto ; root="$(pwd)" ; echo "== go client (toolchain pin)"; (cd "$root/P2P-AI-Clients/Go" && go version && go vet ./... && go test -count=1 ./...) ; echo "== gateway"; (cd "$root/P2P-AI-Gateways/Go" && go test -count=1 -run 'Autopilot|Mission|Project|CleanLog|CleanText' ./internal/gateway/) ; echo "== node"; (cd "$root/P2P-AI-Nodes/Go" && go test -count=1 -run 'Activity|FileHistory|History' ./internal/node/) ; echo "== web"; (cd "$root/P2P-AI-Web/TypeScript" && npx vitest run tests/unit/proposals-md.test.ts) ; echo "== decentralized gateway"; (cd "$root/decentralized/gateway" && npx tsc -p . && node --test dist/tests/missions.test.js) ; echo "== desktop-commander client"; python3 -m pytest -q "$root/deploy/desktop-commander/test_desktop_commander_call.py" ; echo ALL-DONE ;
