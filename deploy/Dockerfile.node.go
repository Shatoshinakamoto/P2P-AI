# Go node image selected by NODE_LANG=go.
FROM golang:1.27-alpine@sha256:d200d2dd76b03a99b52651fd1325aff7dcd35422c35c01bac56571b0507f3deb AS build
WORKDIR /src
COPY P2P-AI-Nodes/Go/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/p2pnode ./cmd/p2pnode

FROM alpine:3.24@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a
# Go/Rust binaries built by the upstream toolchain may be dynamically linked; provide a glibc compatibility layer.
RUN apk add --no-cache ca-certificates gcompat libgcc
RUN adduser -D -H -u 10001 p2p && mkdir -p /data && chown 10001:10001 /data && chmod 0700 /data
COPY --from=build /out/p2pnode /usr/local/bin/p2pnode
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/p2pnode"]
CMD ["--version"]
