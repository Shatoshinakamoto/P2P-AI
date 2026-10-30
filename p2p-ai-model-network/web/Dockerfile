# Web frontend/platform image. SECURITY: non-root user, minimal Alpine base, no secrets baked in.
FROM node:22-alpine AS builder
WORKDIR /build
COPY package.json package-lock.json* ./
RUN npm ci
COPY . .
RUN npm run build

FROM node:22-alpine AS runtime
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
