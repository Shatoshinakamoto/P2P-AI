TEST ONLY stand-in runner images used by this run (built in the cloud container on 2026-11-12, not release images).
Each puts the runner binary of p2p-ai/sandbox:dev (built from the commit under test) and deploy/probe-platform.sh on a
real distribution userland with python3 and pytest from that distribution's own archive:
  p2p-ai/test-standin-sandbox:debian12   Dockerfile.debian  (debian:12-slim, pinned by digest)
  p2p-ai/test-standin-sandbox:ubuntu2404 Dockerfile.ubuntu  (ubuntu:24.04, pinned by digest)
  p2p-ai/test-standin-sandbox:alpine322  Dockerfile.alpine  (alpine:3.22, pinned by digest)
The release dev-core images (deploy/Dockerfile.sandbox.dev-core-*) could not be built here: their pip step does not
pass the cloud container's re-signing TLS proxy. The builds used the proxy's CA for the package download only; that
certificate is not archived and is removed in the same image layer.
