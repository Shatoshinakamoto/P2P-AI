#!/bin/bash
# Cloud build test of one sandbox image from a scratch Dockerfile copy whose RUN lines get the proxy CA as a
# BuildKit secret (no layer keeps it). TLS verification stays on.
set -euo pipefail
name="$1"; dir="$(cd "$(dirname "$0")" && pwd)"
docker build --progress=plain --network host --secret id=ca,src=/root/.ccr/ca-bundle.crt \
  -f "$dir/Dockerfile.$name" -t "p2p-ai/sandbox-$name:dev" .
docker image inspect --format '{{.Id}} {{.Size}}' "p2p-ai/sandbox-$name:dev"
