#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PYTHON="$(command -v python3 || command -v python)"
exec "$PYTHON" "$ROOT/scripts/e2e-matrix.py" "$@"
