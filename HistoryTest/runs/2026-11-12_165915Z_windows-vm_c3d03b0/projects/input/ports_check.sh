#!/usr/bin/env bash
# ports_check.sh -- which TCP ports does the Windows VM container listen on, and which answer from another container
# on win_internal? Expected: only 8006 (the password-protected console page) and the ports passt forwards into the
# VM. Scratch harness (archived in HistoryTest). Cloud: no KVM, a small Linux ISO in place of Windows.
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
REPO=/home/user/P2P-AI
work="$S/winvm/vt3"; rm -rf "$work"; mkdir -p "$work"; cp -r "$REPO/deploy/volunteer" "$work/volunteer"; cd "$work/volunteer"
mkdir -m 700 secrets; head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > secrets/windows_password; chmod 644 secrets/windows_password
cat > compose.windows-cloudtest.yml <<'YML'
services:
  windows:
    environment: { KVM: "N", RAM_SIZE: "4G", CPU_CORES: "1" }
    devices: !reset []
YML
printf '%s\n' P2P_NODE_NAME=t P2P_GATEWAY_NODE_URL=https://gateway.invalid:8090 P2P_GATEWAY_ID=t P2P_NODE_MODELS=m \
  P2P_WINDOWS_RAM_GB=4 P2P_WINDOWS_CPUS=1 P2P_WINDOWS_MEM_LIMIT_GB=6 P2P_PROBE_WINDOWS_PASS=windows:8006 > test.env
IMG=p2p-ai/windows-vm:dev
dcw() { docker compose -p winports --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml "$@"; }
cleanup() { dcw --profile windows down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup
vol=winports_windows_storage
docker volume create "$vol" >/dev/null
cid=$(docker create --mount "type=volume,source=$vol,target=/storage" --entrypoint true "$IMG")
docker cp "$S/iso/alpine-virt.iso" "$cid:/storage/custom.iso" >/dev/null; docker rm "$cid" >/dev/null
docker run --rm --mount "type=volume,source=$vol,target=/storage" --entrypoint touch "$IMG" /storage/p2p-prepared
timeout 400 docker compose -p winports --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml --profile windows up -d --wait windows > up.log 2>&1 || { echo "FAIL windows not healthy"; tail -5 up.log; exit 1; }
sleep 20
echo "== listening TCP sockets inside the container (local address:port, hex from /proc/net/tcp*) =="
docker exec winports-windows-1 sh -c 'for f in /proc/net/tcp /proc/net/tcp6; do awk -v f="$f" "NR>1 && \$4==\"0A\" {print f, \$2}" "$f"; done' | while read -r f a; do
  port=$((16#${a##*:})); addr=${a%:*}; echo "$f $addr port $port"; done | sort -u
echo "== from another container on win_internal =="
docker run --rm --network winports_win_internal --cap-drop ALL --read-only --entrypoint python p2p-ai/ollama-guard:dev -c '
import socket
for p in (80, 3389, 5700, 5900, 5901, 7100, 8004, 8006, 53, 22):
    s = socket.socket(); s.settimeout(3)
    try:
        s.connect(("windows", p)); r = "OPEN"
        try:
            s.settimeout(2); b = s.recv(12); r += " banner=" + repr(b)
        except Exception: pass
    except Exception as e: r = "closed (" + type(e).__name__ + ")"
    finally: s.close()
    print("windows:%d %s" % (p, r))
'
