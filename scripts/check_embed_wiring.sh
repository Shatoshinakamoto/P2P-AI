#!/usr/bin/env bash
# check_embed_wiring.sh -- TEST ONLY. Run from the repo root; needs docker compose and python3. Exit 0 = all checks ran.
# Cloud checks for the P2P_EMBED_MODEL wiring: compose interpolation with and without it, hardening, harness compile.
# Also checks GATEWAY_CONTEXT_POOL_SIZE: "standard" by default, "large" passed through when set (unified profiles).
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
cp -r deploy "$T/"; (cd "$T/deploy" && python3 generate_env.py >/dev/null)
cfg() { (cd "$T/deploy" && P2P_MODEL=qwen2.5-coder:7b GATEWAY_CONTEXT_POOL=true P2P_EMBED_MODEL="$1" docker compose -f compose.yml --env-file .env --profile autopilot config 2>&1); }
out="$(cfg embeddinggemma:latest)"
grep -q 'P2P_NODE_MODELS: qwen2.5-coder:7b,embeddinggemma:latest' <<<"$out" && echo "PASS node serves coder+embed"
grep -q 'GATEWAY_CONTEXT_POOL_EMBED_MODEL: embeddinggemma:latest' <<<"$out" && echo "PASS gateway embed model set"
grep -q 'SMOKE_EMBED_MODEL: embeddinggemma:latest' <<<"$out" && echo "PASS harness embed model set"
out="$(cfg "")"
grep -q 'P2P_NODE_MODELS: qwen2.5-coder:7b$' <<<"$out" && echo "PASS default: coder only"
grep -q 'GATEWAY_CONTEXT_POOL_EMBED_MODEL: ""' <<<"$out" && echo "PASS default: no embed model"
grep -q 'GATEWAY_CONTEXT_POOL_SIZE: standard' <<<"$out" && echo "PASS default: pool size standard" || echo "FAIL default pool size"
out="$(cd "$T/deploy" && GATEWAY_CONTEXT_POOL=true GATEWAY_CONTEXT_POOL_SIZE=large docker compose -f compose.yml --env-file .env --profile autopilot config 2>&1)"
grep -q 'GATEWAY_CONTEXT_POOL_SIZE: large' <<<"$out" && echo "PASS pool size large passed through" || echo "FAIL pool size large"
python3 -m py_compile deploy/smoke_autopilot.py && echo "PASS smoke_autopilot.py compiles"
python3 -I scripts/compose-hardening-check.py --placeholders -f deploy/compose.yml --profile test --profile sandbox --profile autopilot | tail -1
