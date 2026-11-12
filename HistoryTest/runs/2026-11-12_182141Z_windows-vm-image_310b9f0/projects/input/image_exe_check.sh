#!/usr/bin/env bash
# image_exe_check.sh - checks the Windows sandbox runner (p2psandbox.exe) that deploy/Dockerfile.windows-vm bakes
# into p2p-ai/windows-vm:dev: it is present at /oem/p2p, it is a Windows PE file, it matches a local build of the same
# source with the same flags (a reproducible build, SLSA), and the OEM folder holds the install and boot scripts.
# Run from the repository root. Reads the image only (docker create + docker cp); nothing is started or downloaded
# except the pinned Go toolchain if it is not cached.
set -euo pipefail
IMAGE="${IMAGE:-p2p-ai/windows-vm:dev}"
work="$(mktemp -d)"
cid=""
cleanup() { [ -n "$cid" ] && docker rm -f "$cid" >/dev/null 2>&1 || true; rm -rf "$work"; }
trap cleanup EXIT
fail=0; pass=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1: got '$2' want '$3'"; fail=$((fail+1)); fi; }

echo "image: $IMAGE $(docker image inspect --format '{{.Id}}' "$IMAGE")"
cid="$(docker create "$IMAGE")"
docker cp "$cid:/oem" "$work/oem"
ls -1 "$work/oem" "$work/oem/p2p"
check "exe present" "$(test -f "$work/oem/p2p/p2psandbox.exe" && echo yes || echo no)" yes
check "PE header" "$(head -c 2 "$work/oem/p2p/p2psandbox.exe")" MZ
check "setup-runner.ps1 present" "$(test -f "$work/oem/p2p/setup-runner.ps1" && echo yes || echo no)" yes
check "config.ps1 present" "$(test -f "$work/oem/p2p/config.ps1" && echo yes || echo no)" yes
check "install.bat present" "$(test -f "$work/oem/install.bat" && echo yes || echo no)" yes
check "oem scripts match the repository" \
  "$(diff -r deploy/volunteer/windows/oem "$work/oem" -x p2psandbox.exe >/dev/null && echo same || echo differ)" same

# The same build as the Dockerfile's stage: pinned toolchain, no cgo, no VCS stamp, -trimpath, stripped, empty build id.
( cd P2P-AI-Nodes/Go && GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -buildvcs=false -trimpath -ldflags="-s -w -buildid=" -o "$work/local.exe" ./cmd/p2psandbox )
img_sum="$(sha256sum "$work/oem/p2p/p2psandbox.exe" | cut -d' ' -f1)"
loc_sum="$(sha256sum "$work/local.exe" | cut -d' ' -f1)"
echo "image exe sha256: $img_sum"
echo "local exe sha256: $loc_sum"
check "image exe equals a local build (reproducible)" "$img_sum" "$loc_sum"
echo "image exe check: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
