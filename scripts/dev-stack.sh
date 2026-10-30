#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
command -v docker >/dev/null || { echo "Docker is required; install Docker Desktop or Docker Engine." >&2; exit 1; }
docker compose version >/dev/null
if [[ -z "${POSTGRES_PASSWORD:-}" ]]; then
  secret_dir="${XDG_CONFIG_HOME:-$HOME/.config}/p2p-ai"
  secret_file="$secret_dir/dev-postgres-password"
  umask 077
  mkdir -p "$secret_dir"
  if [[ ! -s "$secret_file" ]]; then
    python3 -c 'import secrets; print(secrets.token_hex(24))' > "$secret_file"
    chmod 600 "$secret_file"
  fi
  POSTGRES_PASSWORD="$(<"$secret_file")"
  export POSTGRES_PASSWORD
fi
case "${1:-up}" in
  up)
    docker compose up --build --wait --remove-orphans
    docker compose --profile init run --rm ollama-model-init
    ;;
  down) docker compose down --remove-orphans ;;
  *) echo "Usage: scripts/dev-stack.sh [up|down]" >&2; exit 2 ;;
esac
