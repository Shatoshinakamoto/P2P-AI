# Dockerfile for P2P Network GPU - Go Gateway (Project B)
# Multi-stage build for production

# Stage 1: Build
FROM golang:1.22-alpine AS builder

# Install build dependencies
RUN apk add --no-cache \
    gcc \
    musl-dev \
    make \
    git

WORKDIR /build

# Copy Go module files
COPY p2p-ai-model-network/go.mod ./p2p-ai-model-network/go.mod
COPY p2p-ai-model-network/gateway/go.mod ./p2p-ai-model-network/gateway/go.mod

# Copy source
COPY p2p-ai-model-network/ ./p2p-ai-model-network/

# Build gateway
WORKDIR /build/p2p-ai-model-network/gateway
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o gateway ./cmd/gateway/

# Stage 2: Runtime
FROM alpine:3.18 AS runtime

# Install runtime dependencies
RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/p2p-ai-model-network/gateway/gateway ./gateway

# Create non-root user
RUN adduser -D -s /bin/sh p2p && \
    chown -R p2p:p2p /app
USER p2p

# Expose gateway port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/tags || exit 1

# Default command
CMD ["./gateway", "--listen", "0.0.0.0:8080", "--ollama-url", "http://ollama:11434"]
