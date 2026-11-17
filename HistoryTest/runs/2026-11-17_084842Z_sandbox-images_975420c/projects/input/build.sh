#!/bin/bash
# Cloud build test of one sandbox image from a scratch Dockerfile copy whose RUN lines get the proxy CA as a
# BuildKit secret (no layer keeps it). TLS verification stays on. Docker Hub rate-limits this cloud, so every
# digest-pinned Docker Hub base is taken from Google's mirror of the same digest (mirror.gcr.io); the digest pin
# means the bytes are identical whichever registry serves them.
set -euo pipefail
name="$1"; dir="$(cd "$(dirname "$0")" && pwd)"
ctx=()
while read -r ref; do
  case "$ref" in
    redhat/ubi9-minimal@*) ctx+=(--build-context "$ref=docker-image://registry.access.redhat.com/ubi9-minimal@${ref#*@}") ;;
    */*) continue ;;   # another namespace: left to Docker Hub
    *) ctx+=(--build-context "$ref=docker-image://mirror.gcr.io/library/$ref") ;;
  esac
done < <(grep -oE '^FROM [^ ]+@sha256:[0-9a-f]{64}' "$dir/Dockerfile.$name" | awk '{print $2}' | sort -u)
docker build --progress=plain --network host --secret id=ca,src=/root/.ccr/ca-bundle.crt "${ctx[@]}" \
  -f "$dir/Dockerfile.$name" -t "${2:-p2p-ai/sandbox-$name:dev}" .
docker image inspect --format '{{.Id}} {{.Size}}' "${2:-p2p-ai/sandbox-$name:dev}"
