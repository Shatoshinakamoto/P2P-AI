# Dockerfile for P2P Network GPU - Web Frontend
# Multi-stage build for production

# Stage 1: Build
FROM node:20-alpine AS builder

WORKDIR /build

# Copy package files
COPY p2p-ai-model-network/web/package.json ./p2p-ai-model-network/web/package.json
COPY p2p-ai-model-network/web/package-lock.json* ./p2p-ai-model-network/web/package-lock.json*

# Install dependencies
WORKDIR /build/p2p-ai-model-network/web
RUN npm ci

# Copy source
COPY p2p-ai-model-network/web/ ./p2p-ai-model-network/web/

# Build
WORKDIR /build/p2p-ai-model-network/web
RUN npm run build

# Stage 2: Runtime
FROM node:20-alpine AS runtime

WORKDIR /app

# Install serve for production
RUN npm install -g serve

# Copy built assets
COPY --from=builder /build/p2p-ai-model-network/web/.next ./p2p-ai-model-network/web/.next
COPY --from=builder /build/p2p-ai-model-network/web/public ./p2p-ai-model-network/web/public
COPY --from=builder /build/p2p-ai-model-network/web/package.json ./p2p-ai-model-network/web/package.json

# Create non-root user
RUN adduser -D -s /bin/sh p2p && \
    chown -R p2p:p2p /app
USER p2p

# Expose frontend port
EXPOSE 3000

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:3000/ || exit 1

# Default command
CMD ["serve", "-s", "p2p-ai-model-network/web/.next", "-l", "3000"]
