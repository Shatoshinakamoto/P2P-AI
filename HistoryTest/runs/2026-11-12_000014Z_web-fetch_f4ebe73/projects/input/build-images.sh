#!/bin/sh
# Builds the five images of the web profile in the cloud container (TEST ONLY), from the repository root.
# The gateway and the Python dev image use the test-only *.cloudca variants: the same Dockerfiles, with the cloud's
# TLS authority given to the module/pip download step only, as a BuildKit secret (it is in no image layer).
set -eu
IN="$(dirname "$0")"
b() { tag="$1"; file="$2"; echo "=== build p2p-ai/$tag from $file"; docker build --progress=plain --no-cache \
  --secret id=ca,src=/root/.ccr/ca-bundle.crt -t "p2p-ai/$tag" -f "$file" . 2>&1 | tail -n 4; }
b gateway:dev "$IN/Dockerfile.gateway.cloudca"
b node:dev "$IN/Dockerfile.node.cloudca"
b node:go deploy/Dockerfile.node.go
b web:dev deploy/Dockerfile.web
b egress:dev deploy/Dockerfile.egress
for t in gateway:dev node:dev node:go web:dev egress:dev; do docker image inspect --format "p2p-ai/$t {{.Id}}" "p2p-ai/$t"; done
docker run --rm --entrypoint /bin/sh p2p-ai/gateway:dev -c 'gateway --version 2>/dev/null || true' || true
