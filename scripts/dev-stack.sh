#!/usr/bin/env bash
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
command -v docker >/dev/null || { echo "Docker is required; install Docker Desktop or Docker Engine." >&2; exit 1; }
docker compose version >/dev/null
# load_dev_secret VAR FILE_NAME
#   Exports VAR from the environment if set; otherwise from a per-user file
#   (created once with a CSPRNG value, mode 0600) so the stack keeps working
#   across restarts.
#   SECURITY: secrets never live in the repo or compose file (CWE-798); files
#   are owner-only (umask 077 + chmod 600); values come from Python `secrets`
#   (CSPRNG, NIST SP 800-90A family), 48 hex chars (>= the gateway's 16-char minimum).
load_dev_secret() {
  local var="$1" name="$2" secret_dir secret_file
  if [[ -n "${!var:-}" ]]; then export "${var?}"; return; fi
  secret_dir="${XDG_CONFIG_HOME:-$HOME/.config}/p2p-ai"
  secret_file="$secret_dir/$name"
  umask 077
  mkdir -p "$secret_dir"
  if [[ ! -s "$secret_file" ]]; then
    python3 -c 'import secrets; print(secrets.token_hex(24))' > "$secret_file"
    chmod 600 "$secret_file"
  fi
  printf -v "$var" '%s' "$(<"$secret_file")"
  export "${var?}"
}
load_dev_secret GATEWAY_ADMIN_KEY dev-gateway-admin-key
load_dev_secret GATEWAY_ENROLL_TOKEN dev-gateway-enroll-token
load_dev_secret GATEWAY_SIGNING_KEY dev-gateway-signing-key
case "${1:-up}" in
  up)
    docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up --build --wait --remove-orphans
    docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
    ;;
  down) docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama down --remove-orphans ;;
  *) echo "Usage: scripts/dev-stack.sh [up|down]" >&2; exit 2 ;;
esac
