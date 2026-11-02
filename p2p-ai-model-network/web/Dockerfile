# Web frontend/platform image. SECURITY: non-root user, minimal Alpine base, no secrets baked in.
# SECURITY: base image pinned by digest (tag kept for readability), so a re-pushed tag cannot change
# what is built (SLSA, CIS Docker 4.2, NIST CM-2). Dependabot proposes digest updates; trivy scans in CI.
FROM node:26-alpine@sha256:c6ad9e9c1d80f6eb607c26b4b0a132ff7a2344fad1c78ea3baa2a7d4c8de6d94 AS builder
WORKDIR /build
COPY package.json package-lock.json* ./
RUN npm ci
COPY . .
RUN npm run build

FROM node:26-alpine@sha256:c6ad9e9c1d80f6eb607c26b4b0a132ff7a2344fad1c78ea3baa2a7d4c8de6d94 AS runtime
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 DB_PATH=/data/p2p.db NODE_NO_WARNINGS=1
WORKDIR /app
COPY --from=builder /build/.next/standalone ./
COPY --from=builder /build/.next/static ./.next/static
RUN adduser -D -s /bin/sh p2p && mkdir -p /data && chown -R p2p:p2p /app /data
USER p2p
VOLUME /data
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:3000/api/health || exit 1
CMD ["node", "server.js"]
