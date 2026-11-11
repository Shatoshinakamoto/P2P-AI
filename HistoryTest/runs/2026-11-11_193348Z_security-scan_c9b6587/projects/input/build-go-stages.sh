#!/bin/sh
# build-go-stages.sh -- TEST ONLY, cloud container. Not part of the product.
#
# Purpose: evidence for the Go toolchain pin update (GO-2026-6859). For every Dockerfile under
# deploy/ that names the pinned golang image, this script
#   1. builds its Go stage (`--target build`) from the checkout, after emptying the build cache,
#      so no layer from an older pin can be reused (identical stages are built once),
#   2. copies the Go binaries out of that stage,
#   3. prints the Go version each binary was built with (`go version <file>`),
#   4. scans each binary with `govulncheck -mode binary`.
# It also pulls the `gotool` stage image of the dev-systems Dockerfiles and prints its Go version.
#
# The two gateway Dockerfiles download third-party Go modules while building. In this cloud
# container outbound TLS is re-terminated by the environment's own certificate authority, which
# the image does not trust, so that download fails here. SECURITY: certificate verification is
# never turned off. For those two files the script records "not built here" and compiles the same
# commands inside the same pinned image with the environment's CA bundle added to the trusted set
# (SSL_CERT_FILE), which keeps verification on. The image builds themselves are left to the PC.
#
# Usage: build-go-stages.sh <repo root> <path to govulncheck>
# Exit: 0 when every stage that can build here built, every binary reports go1.27.4 and no
#       binary has a known vulnerability; 1 otherwise.
set -u
REPO=$1
GOVULN=$2
WANT=go1.27.4
ALPINE_PIN='golang@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf'
OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT
cd "$REPO" || exit 1
fail=0
note() { printf '%s\n' "$*"; }

note "== build cache emptied =="
docker builder prune -af >/dev/null 2>&1 || true

# check_bin <label> <file>: Go version of the binary and a binary-mode vulnerability scan.
check_bin() {
  v=$(go version "$2" 2>&1 | awk '{print $2}')
  if [ "$v" = "$WANT" ]; then note "ok   $1: built with $v"; else note "FAIL $1: built with '$v', want $WANT"; fail=1; fi
  if "$GOVULN" -mode binary "$2" >"$OUT/scan.txt" 2>&1; then
    note "ok   $1: govulncheck -mode binary: $(grep -m1 -i 'no vulnerabilities' "$OUT/scan.txt" || echo 'exit 0')"
  else
    note "FAIL $1: govulncheck -mode binary found something:"; sed 's/^/     /' "$OUT/scan.txt" | head -40; fail=1
  fi
}

note "== Go stage of every Dockerfile that names the pinned image =="
for df in $(grep -l 'golang:1\.27\.4-alpine@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf' deploy/Dockerfile* | sort); do
  name=$(basename "$df" | sed 's/^Dockerfile\.//')
  tag="p2p-ai/pintest-$name:build"
  # --progress=plain keeps the output of a failing step in the log, so the reason can be read below.
  if docker build --progress=plain --target build -f "$df" -t "$tag" . >"$OUT/build.txt" 2>&1; then
    note "ok   $df: stage build built"
    cid=$(docker create "$tag" /bin/true)
    mkdir -p "$OUT/$name"
    docker cp "$cid:/out/." "$OUT/$name/" >/dev/null 2>&1
    docker rm "$cid" >/dev/null
    for b in "$OUT/$name"/*; do
      [ -f "$b" ] && check_bin "$df $(basename "$b")" "$b"
    done
  else
    case "$name" in
      gateway|gateway.go)
        if grep -q 'x509: certificate signed by unknown authority' "$OUT/build.txt"; then
          grep -m1 -o 'tls: failed to verify certificate: x509: certificate signed by unknown authority' "$OUT/build.txt" | sed 's/^/     seen in the build output: /'
          note "skip $df: not built here (module download refused: this container's TLS-intercepting authority is not trusted by the image; verification stays on)"
        else
          note "FAIL $df: stage build failed for another reason:"; tail -15 "$OUT/build.txt" | sed 's/^/     /'; fail=1
        fi ;;
      *) note "FAIL $df: stage build failed:"; tail -15 "$OUT/build.txt" | sed 's/^/     /'; fail=1 ;;
    esac
  fi
done

note "== gateway and federation hub compiled inside the pinned image (test CA added, verification on) =="
mkdir -p "$OUT/gw"
chmod 777 "$OUT/gw"
if docker run --rm \
    -v "$REPO/P2P-AI-Gateways/Go:/src:ro" \
    -v /root/.ccr/ca-bundle.crt:/test-ca/ca-bundle.crt:ro \
    -v "$OUT/gw:/out" \
    -e SSL_CERT_FILE=/test-ca/ca-bundle.crt -e GOFLAGS=-buildvcs=false \
    -w /src "$ALPINE_PIN" sh -c '
      go version &&
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway &&
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/federation-hub ./cmd/federation-hub' >"$OUT/gw.txt" 2>&1; then
  note "ok   pinned image: $(grep -m1 '^go version' "$OUT/gw.txt")"
  check_bin "gateway (commands of deploy/Dockerfile.gateway.go and Dockerfile.gateway)" "$OUT/gw/gateway"
  check_bin "federation-hub (command of deploy/Dockerfile.gateway)" "$OUT/gw/federation-hub"
else
  note "FAIL gateway compile inside the pinned image:"; tail -15 "$OUT/gw.txt" | sed 's/^/     /'; fail=1
fi

note "== gotool stage image of the dev-systems Dockerfiles =="
for ref in $(grep -ho 'golang:1\.27\.4-bookworm@sha256:[0-9a-f]*' deploy/Dockerfile* | sort -u); do
  dig=${ref#*@}
  v=$(docker run --rm "golang@$dig" go version 2>&1 | awk '{print $3}')
  if [ "$v" = "$WANT" ]; then note "ok   $ref: $v"; else note "FAIL $ref: '$v', want $WANT"; fail=1; fi
done

note "== result =="
if [ "$fail" -eq 0 ]; then note "PASS"; else note "FAIL"; fi
exit "$fail"
