# Go node image selected by NODE_LANG=go (docker-compose.yml p2p-node, deploy/peer-node/compose.yml).
FROM golang:1.27-alpine@sha256:d200d2dd76b03a99b52651fd1325aff7dcd35422c35c01bac56571b0507f3deb AS build
WORKDIR /src
COPY P2P-AI-Nodes/Go/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/p2pnode ./cmd/p2pnode

FROM alpine:3.24@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
# The binary is static (CGO_ENABLED=0), so no libc compatibility packages are installed, and the
# Alpine base already ships the CA bundle (ca-certificates-bundle) the node uses for TLS.
# SECURITY: nothing is installed from the live package index, so the image is exactly the pinned
# base plus the binary (NIST CM-2, CM-7 least functionality).
RUN adduser -D -H -u 10001 p2p && mkdir -p /data && chown 10001:10001 /data && chmod 0700 /data
COPY --from=build /out/p2pnode /usr/local/bin/p2pnode
# One entrypoint for all five node images: it validates the P2P_NODE_* variables, writes the
# config and execs this image's node. `run` (the default) starts the node; any other arguments,
# for example --version, go straight to the node binary.
# SECURITY: the script is owned by root and read-only for the node user, so the node cannot
# change how it is started (CIS Docker 4.x, NIST CM-5).
COPY deploy/node-native-entrypoint.sh /app/node-native-entrypoint.sh
# Capability record v1 probe (docs/platform-roadmap.md phase 2): read-only, run by the entrypoint.
COPY deploy/probe-platform.sh /app/probe-platform.sh
ENV P2P_NODE_LANG=go
USER 10001:10001
ENTRYPOINT ["/bin/sh", "/app/node-native-entrypoint.sh"]
CMD ["run"]
