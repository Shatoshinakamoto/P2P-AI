# Go gateway image selected by GATEWAY_LANG=go.
# SECURITY: build from the pinned Go toolchain, emit a static binary and run as non-root (CIS Docker 5.2, 5.5).
FROM golang:1.27-alpine@sha256:bff16a94c0b4b6d9642581e2a3aa81beb3edb940b2f5a3aac1d22c6a68cb7747 AS build
WORKDIR /src
COPY P2P-AI-Gateways/Go/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.24@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
# SECURITY: least privilege: dedicated UID and only /data is writable.
RUN adduser -D -H -u 10001 p2p && mkdir -p /data && chown 10001:10001 /data && chmod 0700 /data
COPY --from=build /out/gateway /usr/local/bin/gateway
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]
