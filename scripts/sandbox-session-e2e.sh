#!/usr/bin/env bash
# scripts/sandbox-session-e2e.sh -- end-to-end check of process sessions (shell-session) in a real
# sandbox runner container (docs/features/sandbox-sessions.md, docs/commands/sandbox-session-e2e.md).
#
# Synopsis: scripts/sandbox-session-e2e.sh [--no-build] [--keep] [--image REF]
#   --no-build   use the image as it is (default: build deploy/Dockerfile.sandbox first)
#   --keep       leave the runner container and its socket volume for inspection
#   --image REF  the runner image (default p2p-ai/sandbox:dev)
# Needs: Docker, Go (the version in P2P-AI-Nodes/Go/go.mod or newer), openssl. No root, no network
# for the runner (it runs with --network none like in deploy/peer-node/compose.yml).
# Windows: run it with Git Bash by its full path ("C:\Program Files\Git\bin\bash.exe"), not with the
# WSL launcher C:\Windows\System32\bash.exe; Docker Desktop with Linux containers.
#
# What it does: generates a THROW-AWAY Ed25519 key for this run only (never a real gateway key),
# starts the runner with the same hardening as the peer-node compose file (no network, read-only
# root, no capabilities, non-root, no-new-privileges, tmpfs workspace, limits), builds the e2e test
# client (P2P-AI-Nodes/Go/internal/sandbox/session_e2e_test.go, -tags e2e) and runs it in a second
# locked-down container that shares only the runner's socket volume. Exit code: the client's.
#
# Security: the key and the socket live in a private mktemp folder and a dedicated tmpfs volume,
# both removed at the end unless --keep (CWE-377, CWE-459); nothing is published or mounted from
# the host except the gateway public key (read-only) and the client binary (read-only).
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"

repo="$(cd "$(dirname "$0")/.." && pwd)"
# hostpath turns a path of this shell into one Docker and Go understand. Under Git Bash (MSYS) on
# Windows, docker.exe and go.exe are Windows programs: host paths are converted with cygpath -m, and
# MSYS's own argument rewriting is turned off so container paths such as /gateway reach Docker unchanged.
hostpath() { printf '%s' "$1"; }
case "$(uname -s)" in
    MINGW* | MSYS* | CYGWIN*)
        export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*'
        hostpath() { cygpath -m "$1"; }
        ;;
esac
build=1 keep=0 image="p2p-ai/sandbox:dev"
while [ $# -gt 0 ]; do
    case "$1" in
        --no-build) build=0; shift ;;
        --keep) keep=1; shift ;;
        --image) [ $# -ge 2 ] || { echo "--image needs a value" >&2; exit 2; }; image="$2"; shift 2 ;;
        -h | --help) sed -n '2,22p' "$0"; exit 0 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done
for tool in docker go openssl od; do
    command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 2; }
done

work="$(mktemp -d)"
name="p2p-session-e2e-$$"
vol="$name-sock"
gid="gw-session-e2e"
cleanup() {
    if [ "$keep" -eq 0 ]; then
        docker rm -f "$name" >/dev/null 2>&1 || true
        docker volume rm "$vol" >/dev/null 2>&1 || true
    else
        echo "kept: container $name, volume $vol"
    fi
    rm -rf "$work"
}
trap cleanup EXIT

# SECURITY: a throw-away key pair for this run only; the runner trusts its public half.
# openssl may be a Windows program under Git Bash (one installed on PATH before Git's own), which cannot
# open /tmp/... paths, so its paths go through hostpath like Docker's and Go's (an MSYS openssl accepts
# C:/... paths too). The DER forms are written to files rather than piped, so no console layer can
# rewrite binary bytes. The key never leaves the private mktemp folder and is deleted on exit.
openssl genpkey -algorithm ed25519 -out "$(hostpath "$work/key.pem")" ||
    { echo "openssl could not make an Ed25519 key (OpenSSL 1.1.1 or newer is needed)" >&2; exit 2; }
openssl pkey -in "$(hostpath "$work/key.pem")" -outform DER -out "$(hostpath "$work/key.der")"
openssl pkey -in "$(hostpath "$work/key.pem")" -pubout -outform DER -out "$(hostpath "$work/pub.der")"
seed="$(tail -c 32 "$work/key.der" | od -An -tx1 | tr -d ' \n')"
pub="$(tail -c 32 "$work/pub.der" | od -An -tx1 | tr -d ' \n')"
# SECURITY: fail closed if either half is not exactly 32 bytes (64 hex digits), rather than starting a
# runner with a broken trust key (CWE-20).
case "$seed$pub" in
    *[!0-9a-f]*) echo "key conversion produced unexpected output" >&2; exit 1 ;;
esac
[ "${#seed}" -eq 64 ] && [ "${#pub}" -eq 64 ] || { echo "key conversion produced the wrong length" >&2; exit 1; }
mkdir -m 0755 "$work/gateway"
printf '%s\n' "$pub" > "$work/gateway/gateway_public_key_hex"
chmod 0644 "$work/gateway/gateway_public_key_hex"

if [ "$build" -eq 1 ]; then
    echo "== building $image"
    docker build -q -f "$(hostpath "$repo/deploy/Dockerfile.sandbox")" -t "$image" "$(hostpath "$repo")" >/dev/null
fi
echo "== building the e2e client"
# GOOS=linux: the client runs in a Linux container also when this script runs on Windows or macOS.
(cd "$repo/P2P-AI-Nodes/Go" && GOOS=linux CGO_ENABLED=0 go test -c -tags e2e -o "$(hostpath "$work/session.e2e")" ./internal/sandbox/)
chmod 0755 "$work/session.e2e"

# The socket volume: a tmpfs owned by the runner's user, like sandbox_sock in the compose file.
docker volume create --driver local --opt type=tmpfs --opt device=tmpfs \
    --opt o=size=1m,uid=10002,gid=10001,mode=0770 "$vol" >/dev/null
echo "== starting the runner (no network, read-only, no capabilities, non-root)"
# tmpfs owner: Docker takes uid=/gid=; Podman refuses them and uses U (chown to the --user below), as in
# deploy/volunteer/compose.podman.yml. Either way the mounts belong to the runner's user, never root.
own="uid=10002,gid=10001"; [ "$P2P_CTR" = podman ] && own="U"
docker run -d --name "$name" --network none --cap-drop ALL --security-opt no-new-privileges:true \
    --read-only --user 10002:10001 --pids-limit 256 --memory 1g --memory-swap 1g --cpus 1 --ulimit core=0 \
    --tmpfs /work:rw,exec,nosuid,nodev,size=512m,$own,mode=0700 \
    --tmpfs /tmp:rw,nosuid,nodev,noexec,size=16m,$own,mode=0700 \
    -e P2P_SANDBOX_GATEWAY_ID="$gid" -e P2P_SANDBOX_GATEWAY_PUBKEY_FILE=/gateway/gateway_public_key_hex \
    -v "$(hostpath "$work/gateway"):/gateway:ro" -v "$vol:/run/p2p-sandbox" "$image" >/dev/null
for _ in $(seq 1 60); do
    if docker exec "$name" python3 -c "import socket; socket.socket(socket.AF_UNIX).connect('/run/p2p-sandbox/sandbox.sock')" 2>/dev/null; then
        break
    fi
    sleep 0.5
done

echo "== running the e2e client"
rc=0
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges:true --read-only \
    --user 10002:10001 --tmpfs /tmp:rw,nosuid,nodev,size=16m,$own,mode=0700 \
    -v "$vol:/run/p2p-sandbox" -v "$(hostpath "$work/session.e2e"):/e2e:ro" \
    -e P2P_SANDBOX_E2E_SOCKET=/run/p2p-sandbox/sandbox.sock -e P2P_SANDBOX_E2E_KEY="$seed" \
    -e P2P_SANDBOX_E2E_GATEWAY_ID="$gid" --entrypoint /e2e "$image" -test.run 'TestSessionE2E|TestConfineE2E' -test.v -test.count=1 || rc=$?
echo "== runner log (last 30 lines)"
docker logs --tail 30 "$name" 2>&1 | sed 's/^/    /'
if [ "$rc" -eq 0 ]; then echo "RESULT: pass"; else echo "RESULT: fail (exit $rc)"; fi
exit "$rc"
