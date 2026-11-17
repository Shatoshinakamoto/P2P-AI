# Notes for 2026-11-17_133005Z_docker-build_1ca136d

## 2026-11-17 13:33 UTC

Environment: Dockerfile.node.typescript runs plain npm ci without a CA hook, and the cloud proxy's chain is self-signed to npm inside the build. Not a result about the bump; the same node:22-trixie-slim digest built Dockerfile.site in run 132950Z.
