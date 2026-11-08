# Go gateway image selected by GATEWAY_LANG=go.
# SECURITY: build from the pinned Go toolchain, emit a static binary and run as non-root (CIS Docker 5.2, 5.5).
FROM golang:1.27-alpine@sha256:bff16a94c0b4b6d9642581e2a3aa81beb3edb940b2f5a3aac1d22c6a68cb7747 AS build
WORKDIR /src
COPY P2P-AI-Gateways/Go/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.24@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
# SECURITY: least privilege: dedicated UID; only the /data and /pub volumes are writable.
# /data (0700) holds secrets: the state file and the node command-signing seed.
# /pub (0755) holds only the public node key that nodes mount read-only. A new named volume copies
# this ownership and mode, so the container needs no CHOWN capability (CIS Docker 5.3).
RUN adduser -D -H -u 10001 p2p \
 && mkdir -p /data /pub && chown 10001:10001 /data /pub && chmod 0700 /data && chmod 0755 /pub
COPY --from=build /out/gateway /usr/local/bin/gateway
USER 10001:10001
# 8080: API (web, API clients). 8090: node attachment (GATEWAY_NODE_LISTEN), only when set.
EXPOSE 8080 8090
ENTRYPOINT ["/usr/local/bin/gateway"]
