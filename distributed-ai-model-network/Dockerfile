# Dockerfile for P2P Network GPU - C++ Runtime (Project A)
# Multi-stage build for production

# Stage 1: Build
FROM ubuntu:22.04 AS builder

# Install build dependencies
RUN apt-get update && apt-get install -y \
    g++ \
    make \
    cmake \
    libssl-dev \
    libsodium-dev \
    libzstd-dev \
    liblz4-dev \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build

# Copy source
COPY distributed-ai-model-network/ ./distributed-ai-model-network/

# Build with production flags
WORKDIR /build/distributed-ai-model-network
RUN make clean && \
    CXXFLAGS="-std=c++20 -O2 -Wall -Wextra -Wpedantic -Werror -fstack-protector-strong -D_FORTIFY_SOURCE=3 -fPIE -DHAVE_SODIUM -DHAVE_OPENSSL -DHAVE_ZSTD -DHAVE_LZ4 -Iruntime/include" \
    LDFLAGS="-pie -Wl,-z,relro,-z,now -lsodium -lssl -lcrypto -lzstd -llz4" \
    make all

# Stage 2: Runtime
FROM ubuntu:22.04 AS runtime

# Install runtime dependencies
RUN apt-get update && apt-get install -y \
    libssl3 \
    libsodium23 \
    libzstd1 \
    liblz4-1 \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy binaries from builder
COPY --from=builder /build/distributed-ai-model-network/build/test_runtime ./test_runtime
COPY --from=builder /build/distributed-ai-model-network/build/smoke ./smoke

# Copy protocol and docs
COPY --from=builder /build/distributed-ai-model-network/protocol ./protocol
COPY --from=builder /build/distributed-ai-model-network/docs ./docs

# Create non-root user
RUN useradd -m -s /bin/bash p2p && \
    chown -R p2p:p2p /app
USER p2p

# Expose ports (if applicable)
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD ./smoke || exit 1

# Default command
CMD ["./test_runtime"]
