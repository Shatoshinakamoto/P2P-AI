#!/usr/bin/env bash
# windows_runner_compose.sh - cloud check of deploy/volunteer/compose.windows.yml for the Windows runner's settings
# (slice 2b), without KVM (TCG) and without Windows (a small Linux test ISO boots in its place).
# Static part: the resolved Compose file gives the running VM the gateway id, the key path below /keys, the gateway's
# key volume read-only and a soft dependency on the own gateway; the prepare step gets none of them; a missing
# P2P_GATEWAY_ID stops Compose; the static hardening check passes.
# Run part: the VM container starts with only SETUID/SETGID, the wrapper built the configuration CD (label P2PCONFIG)
# and removed its staging folder, QEMU got the CD read-only, passt forwards the runner's TCP 7400, the network still
# passes its isolation probe and the running hardening check passes. Scratch harness (archived in HistoryTest).
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
REPO=/home/user/P2P-AI
ISO="$S/iso/alpine-virt.iso"
# A fresh copy of deploy/volunteer (so no secret or env file is ever written into the checkout), the TEST ONLY
# overlay (no /dev/kvm in the cloud: KVM=N and no device), a test env file and a random test password.
work="$S/winrunner/vt"; rm -rf "$work"; mkdir -p "$work"; cp -r "$REPO/deploy/volunteer" "$work/volunteer"; cd "$work/volunteer"
mkdir -m 700 secrets; head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > secrets/windows_password; chmod 644 secrets/windows_password
cat > compose.windows-cloudtest.yml <<'YML'
services:
  windows:
    environment: { KVM: "N", RAM_SIZE: "4G", CPU_CORES: "1" }
    devices: !reset []
YML
printf '%s\n' P2P_NODE_NAME=t P2P_GATEWAY_NODE_URL=https://gateway.invalid:8090 P2P_GATEWAY_ID=gw-test P2P_NODE_MODELS=m \
  P2P_WINDOWS_RAM_GB=4 P2P_WINDOWS_CPUS=1 P2P_WINDOWS_MEM_LIMIT_GB=6 P2P_PROBE_WINDOWS_PASS=windows:8006 > test.env
grep -v '^P2P_GATEWAY_ID=' test.env > test-noid.env
IMG=p2p-ai/windows-vm:dev
KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
dcw() { docker compose -p wrtest --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml "$@"; }
pass=0 fail=0
ok() { pass=$((pass+1)); echo "PASS $*"; }
bad() { fail=$((fail+1)); echo "FAIL $*"; }
cleanup() { dcw --profile windows --profile windows-prepare --profile probe down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

echo "== Static part =="
if dcw --profile windows --profile windows-prepare config --format json > resolved.json 2> config.err; then ok "S1 compose config resolves"; else bad "S1 compose config: $(tail -2 config.err)"; fi
python3 -I - resolved.json <<'PY' && ok "S2 resolved settings as expected" || bad "S2 resolved settings"
import json, sys
c = json.load(open(sys.argv[1]))["services"]
w, p = c["windows"], c["windows-prepare"]
errs = []
def want(cond, msg):
    if not cond: errs.append(msg)
env = w["environment"]
want(env.get("P2P_WINDOWS_GATEWAY_ID") == "gw-test", "run: gateway id")
want(env.get("P2P_WINDOWS_GATEWAY_PUBKEY_FILE") == "/keys/gateway_public_key_hex", "run: key path")
want(env.get("USER_PORTS") == "", "run: USER_PORTS must be empty in the Compose file (the wrapper sets 7400)")
want(env.get("P2P_WINDOWS_MODE") == "run", "run: mode")
keys = [v for v in w.get("volumes", []) if v.get("target") == "/keys"]
want(len(keys) == 1 and keys[0].get("source") == "gateway_pub" and keys[0].get("read_only") is True, "run: /keys is gateway_pub read-only")
gw = [v for v in w.get("volumes", []) if v.get("target") == "/gateway"]
want(len(gw) == 1 and gw[0].get("type") == "bind" and gw[0].get("source", "").endswith("/gateway") and gw[0].get("read_only") is True, "run: /gateway is the public gateway folder, read-only")
want(sorted(v.get("target") for v in w.get("volumes", [])) == ["/gateway", "/keys", "/storage"], "run: no other mount")
dep = w.get("depends_on", {}).get("gateway", {})
want(dep.get("condition") == "service_healthy" and dep.get("required") is False, "run: soft dependency on the own gateway")
want("ports" not in w, "run: no published port")
want(w.get("cap_add") == ["SETUID", "SETGID"] and w.get("cap_drop") == ["ALL"], "run: capabilities")
want(list(w.get("networks", {})) == ["win_internal"], "run: only win_internal")
penv = p["environment"]
want("P2P_WINDOWS_GATEWAY_ID" not in penv and "P2P_WINDOWS_GATEWAY_PUBKEY_FILE" not in penv, "prepare: no gateway settings")
want(not [v for v in p.get("volumes", []) if v.get("target") == "/keys"], "prepare: no key volume")
want(penv.get("USER_PORTS") == "", "prepare: USER_PORTS empty")
for e in errs: print("  -", e)
print("resolved:", "ok" if not errs else f"{len(errs)} problem(s)")
sys.exit(1 if errs else 0)
PY
if docker compose -p wrtest --env-file test-noid.env -f compose.yml -f compose.windows.yml --profile windows config -q > noid.log 2>&1; then
  bad "S3 compose accepted a missing P2P_GATEWAY_ID"
elif grep -q "Set P2P_GATEWAY_ID in .env" noid.log; then ok "S3 a missing P2P_GATEWAY_ID stops Compose with its message"; else bad "S3 other error: $(tail -1 noid.log)"; fi
hs=$(python3 -I "$REPO/scripts/compose-hardening-check.py" -f compose.yml -f compose.windows.yml --profile windows --profile windows-prepare --env-file test.env 2>&1 | tail -1)
echo "static hardening check: $hs"
printf '%s' "$hs" | grep -q " 0 failed" && ok "S4 static hardening check" || bad "S4 static hardening check: $hs"

echo "== Run part: the VM container with a test ISO =="
dcw --profile windows create windows > create.log 2>&1 || { bad "R0 create"; tail -3 create.log; }
svol=wrtest_windows_storage kvol=wrtest_gateway_pub
docker run --rm --network none --mount "type=volume,source=$kvol,target=/keys" -e KEY="$KEY" --entrypoint sh "$IMG" \
  -c 'printf "%s\n" "$KEY" > /keys/gateway_public_key_hex'
cid=$(docker create --mount "type=volume,source=$svol,target=/storage" --entrypoint true "$IMG")
docker cp "$ISO" "$cid:/storage/custom.iso" >/dev/null; docker rm "$cid" >/dev/null
docker run --rm --network none --mount "type=volume,source=$svol,target=/storage" --entrypoint touch "$IMG" /storage/p2p-prepared
# timeout cannot run a shell function, so the Compose command is spelled out here.
if timeout 400 docker compose -p wrtest --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml \
    --profile windows up -d --wait windows > up.log 2>&1; then ok "R1 windows (run mode) healthy"; else bad "R1 windows not healthy"; tail -5 up.log; fi
docker logs wrtest-windows-1 > run.log 2>&1 || true
grep -q "Booting" run.log && ok "R2 the VM booted" || bad "R2 no boot line"
qargs=$(docker exec wrtest-windows-1 sh -c 'tr "\0" " " < /proc/$(cat /run/shm/qemu.pid)/cmdline' 2>/dev/null)
printf '%s' "$qargs" | grep -q -- "-drive file=/run/p2p-config.iso,id=p2pconfig,format=raw,readonly=on,media=cdrom" \
  && ok "R3 QEMU has the configuration CD, read-only" || bad "R3 no CD in QEMU's arguments"
pargs=$(docker exec wrtest-windows-1 sh -c 'for p in /proc/[0-9]*; do c=$(tr "\0" " " < $p/cmdline 2>/dev/null); case "$c" in passt*|*/passt\ *) echo "$c";; esac; done' 2>/dev/null | head -1)
echo "passt: $pargs"
printf '%s' "$pargs" | grep -Eq -- "-t [0-9,]*7400" && ok "R4 passt forwards TCP 7400 into the VM" || bad "R4 passt does not forward 7400"
iso=$(docker exec wrtest-windows-1 sh -c 'isoinfo -d -i /run/p2p-config.iso | grep "^Volume id"; isoinfo -J -f -i /run/p2p-config.iso | sort | tr "\n" " "; test -e /run/p2p-config && echo staging-left || echo staging-gone' 2>&1)
echo "iso: $iso"
printf '%s' "$iso" | grep -q "Volume id: P2PCONFIG" && ok "R5 CD label P2PCONFIG" || bad "R5 CD label"
printf '%s' "$iso" | grep -q "/gateway.id /gateway.pub" && ok "R6 CD holds gateway.id and gateway.pub only" || bad "R6 CD files"
printf '%s' "$iso" | grep -q "staging-gone" && ok "R7 staging folder removed" || bad "R7 staging folder left"
caps=$(docker exec wrtest-windows-1 sh -c 'grep -E "^CapEff:" /proc/1/status' 2>/dev/null)
printf '%s' "$caps" | grep -q "00000000000000c0" && ok "R8 effective capabilities are SETUID and SETGID only" || bad "R8 capabilities: $caps"
if dcw --profile probe run --rm probe-windows > probe_win.log 2>&1; then ok "R9 probe-windows isolated (only the VM container reachable)"; else bad "R9 probe-windows"; tail -8 probe_win.log; fi
hc=$(python3 -I "$REPO/scripts/compose-hardening-check.py" --running wrtest 2>&1 | tail -1)
echo "running hardening check: $hc"
printf '%s' "$hc" | grep -q " 0 failed" && ok "R10 running hardening check" || bad "R10 running hardening check: $hc"
echo "windows runner compose: $pass passed, $fail failed"
[ "$fail" = 0 ]
