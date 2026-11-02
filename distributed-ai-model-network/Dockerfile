# Dockerfile -- C++ distributed runtime test image (distributed-ai-model-network).
# Purpose: build the runtime with the same CMake recipe the CI "C++20 runtime" job
#   verifies, run its CTest suite at build time, and ship a minimal non-root image
#   that runs `test_runtime` (compose profile `test`, service `p2p-runtime-tests`).
# Build context: repository root (docker-compose.yml: context ".").
# Security controls:
#   - Hardened flags come from CMakeLists.txt p2pgpu_harden(): -Wall -Wextra -Wpedantic
#     -Werror, -fstack-protector-strong, _FORTIFY_SOURCE=3 (Release), full RELRO/now
#     (STIG APSC-DV-002590 class memory protections; CWE-121/122 mitigation).
#   - zstd/lz4/libsodium are fetched by CMake from pinned URLs with SHA-256 hashes
#     (SLSA / NIST SP 800-161 supply-chain integrity); OpenSSL comes from the distro.
#   - The build fails if any CTest fails, so a broken runtime never becomes an image.
#   - Runtime stage: no compiler, non-root UID, only shared libs actually needed (CWE-250).
# TODO(security): pin ubuntu base images by digest.

# ---- Stage 1: build and test ----------------------------------------------------
# SECURITY: base image pinned by digest (tag kept for readability), so a re-pushed tag cannot change
# what is built (SLSA, CIS Docker 4.2, NIST CM-2). Dependabot proposes digest updates; trivy scans in CI.
FROM ubuntu:24.04@sha256:fe81560990fae86dc4743202b2cb4d3df98d0bcf949173cecef15ce1127ef852 AS builder

# Build toolchain only; --no-install-recommends keeps the attack surface small.
RUN apt-get update && apt-get install -y --no-install-recommends \
        g++ cmake ninja-build python3 libssl-dev ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build
COPY distributed-ai-model-network/ ./distributed-ai-model-network/

# Release build so _FORTIFY_SOURCE=3 applies; CTest gates the image.
RUN cmake -S distributed-ai-model-network -B out -G Ninja -DCMAKE_BUILD_TYPE=Release \
    && cmake --build out \
    && ctest --test-dir out --output-on-failure

# ---- Stage 2: minimal runtime ---------------------------------------------------
FROM ubuntu:24.04@sha256:fe81560990fae86dc4743202b2cb4d3df98d0bcf949173cecef15ce1127ef852 AS runtime

# Only the OpenSSL runtime is dynamic (zstd/lz4/sodium are linked statically).
RUN apt-get update && apt-get install -y --no-install-recommends \
        libssl3t64 ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /build/out/test_runtime ./test_runtime
COPY --from=builder /build/out/smoke ./smoke
COPY --from=builder /build/distributed-ai-model-network/protocol ./protocol

# SECURITY: run as an unprivileged user with no login shell (CWE-250, CIS Docker 4.1).
RUN useradd --system --no-create-home --shell /usr/sbin/nologin p2p \
    && chown -R p2p:p2p /app
USER p2p

# Self-test on demand; this image runs tests and serves no network ports.
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD ["./smoke"]

CMD ["./test_runtime"]
