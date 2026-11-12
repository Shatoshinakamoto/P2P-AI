# Notes for 2026-11-12_153239Z_compose-test_2e2d86c

## 2026-11-12 15:34 UTC

Scratch script steps (compose_e2e.sh, not in the repo): 1. git archive HEAD of P2P-AI-Gateways/Go, P2P-AI-Nodes/Go and deploy into a temp folder; go mod vendor and go mod verify for the gateway on the host (the cloud's TLS-inspecting proxy is not trusted inside docker build; TLS verification stays on). 2. docker build of deploy/Dockerfile.gateway.go, Dockerfile.node.go and Dockerfile.compose-broker from that folder (tags p2p-ai/gateway:go, p2p-ai/node:go, p2p-ai/compose-broker:dev). 3. bash scripts/volunteer_stack_e2e.sh --replace --no-build --docker-tests. The other images (sandbox, egress, web-runner, ingress, ollama-guard, mock) are the ones already on the cloud engine, unchanged by this commit.
