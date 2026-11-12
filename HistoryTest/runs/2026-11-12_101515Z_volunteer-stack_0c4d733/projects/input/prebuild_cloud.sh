#!/usr/bin/env bash
# prebuild_cloud.sh -- build the all-in-one stack's images in the cloud test container (TEST HARNESS ONLY).
# The cloud container's outbound HTTPS goes through a TLS-inspecting proxy, so `go build` and `pip install`
# inside Docker builds fail with x509 errors. This script makes temporary copies of the two affected
# Dockerfiles whose RUN line reads the proxy's CA from a BuildKit secret (never stored in a layer), builds
# everything else unchanged, and leaves the images for `volunteer_stack_e2e.sh --no-build`.
# Usage (repo root): bash prebuild_cloud.sh CA_BUNDLE
set -euo pipefail
ca="$1"
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
sed 's#^RUN CGO_ENABLED=0 go build#RUN --mount=type=secret,id=ca,target=/run/secrets/ca SSL_CERT_FILE=/run/secrets/ca CGO_ENABLED=0 go build#' \
    deploy/Dockerfile.gateway.go > "$t/Dockerfile.gateway.go"
sed 's#^RUN pip install#RUN --mount=type=secret,id=ca,target=/run/secrets/ca PIP_CERT=/run/secrets/ca pip install#' \
    deploy/Dockerfile.node > "$t/Dockerfile.node"
echo "== the only differences from the repository's Dockerfiles"
diff deploy/Dockerfile.gateway.go "$t/Dockerfile.gateway.go" || true
diff deploy/Dockerfile.node "$t/Dockerfile.node" || true
[ "$(diff deploy/Dockerfile.gateway.go "$t/Dockerfile.gateway.go" | grep -c '^>')" = 1 ]
[ "$(diff deploy/Dockerfile.node "$t/Dockerfile.node" | grep -c '^>')" = 1 ]
echo "== build"
docker build -q --secret "id=ca,src=$ca" -f "$t/Dockerfile.gateway.go" -t p2p-ai/gateway:go .
docker build -q --secret "id=ca,src=$ca" -f "$t/Dockerfile.node" -t p2p-ai/node:dev .
docker build -q -f deploy/Dockerfile.ingress -t p2p-ai/ingress:dev .
# The remaining images build unchanged through Compose; placeholder values satisfy the required variables.
(cd deploy/volunteer && env P2P_GATEWAY_ID=build P2P_NODE_MODELS=build P2P_GATEWAY_NODE_URL=https://gateway:8090 \
    P2P_NODE_NAME=build COMPOSE_FILE=compose.yml COMPOSE_PROFILES=host-ollama,linux,web,probe \
    docker compose build --quiet ollama-guard p2p-node sandbox egress web probe-backend)
docker images --format '{{.Repository}}:{{.Tag}} {{.ID}}' | grep -E '^p2p-ai/(gateway:go|node:dev|node:go|ingress:dev|ollama-guard:dev|sandbox:dev|egress:dev|web-runner:dev) ' | sort
