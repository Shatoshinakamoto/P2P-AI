#!/usr/bin/env bash
# cloud_windows_compose.sh -- cloud check of deploy/volunteer/compose.windows.yml without KVM (TCG instead).
# Part A, prepare step: the Microsoft-only proxy starts, the prepare network passes its isolation probe, dockur's
# download attempts go through the proxy, every host not below microsoft.com is refused, and a prepare step that
# does not finish leaves no "prepared" marker. Part B, run mode: the VM container (a small Linux test ISO in place
# of Windows) boots with only SETUID/SETGID, user-mode networking, becomes healthy, its network passes the isolation
# probe, and the running hardening check passes. Scratch harness (archived in HistoryTest with its steps).
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
REPO=/home/user/P2P-AI
# A fresh copy of deploy/volunteer from this checkout, plus the TEST ONLY overlay (no KVM in the cloud: KVM=N and
# no /dev/kvm device; a 50 MB download cap on the proxy), a test env file and a random test password.
work="$S/winvm/vt2"; rm -rf "$work"; mkdir -p "$work"; cp -r "$REPO/deploy/volunteer" "$work/volunteer"; cd "$work/volunteer"
mkdir -m 700 secrets; head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > secrets/windows_password; chmod 644 secrets/windows_password
cat > compose.windows-cloudtest.yml <<'YML'
services:
  windows-prepare:
    environment: { KVM: "N", RAM_SIZE: "4G", CPU_CORES: "1" }
    devices: !reset []
  windows:
    environment: { KVM: "N", RAM_SIZE: "4G", CPU_CORES: "1" }
    devices: !reset []
  windows-egress:
    environment: { P2P_EGRESS_MAX_MB_PER_DAY: "50" }
YML
printf '%s\n' P2P_NODE_NAME=t P2P_GATEWAY_NODE_URL=https://gateway.invalid:8090 P2P_GATEWAY_ID=t P2P_NODE_MODELS=m \
  P2P_WINDOWS_RAM_GB=4 P2P_WINDOWS_CPUS=1 P2P_WINDOWS_MEM_LIMIT_GB=6 P2P_PROBE_WINDOWS_PASS=windows:8006 > test.env
IMG=p2p-ai/windows-vm:dev
dcw() { docker compose -p wintest --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml "$@"; }
pass=0 fail=0
ok() { pass=$((pass+1)); echo "PASS $*"; }
bad() { fail=$((fail+1)); echo "FAIL $*"; }
cleanup() { dcw --profile windows --profile windows-prepare --profile probe --profile probe-windows-prep down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

echo "== Part A: prepare step =="
if dcw --profile windows-prepare up -d --wait windows-egress >/dev/null 2>&1; then ok "A1 windows-egress healthy"; else bad "A1 windows-egress did not start"; fi
if dcw --profile probe-windows-prep run --rm probe-windows-prep > probe_prep.log 2>&1; then ok "A2 probe-windows-prep isolated (only windows-egress reachable)"; else bad "A2 probe-windows-prep"; tail -5 probe_prep.log; fi
rc=0
timeout 420 docker compose -p wintest --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml \
  --profile windows-prepare run --rm -T windows-prepare > prepare.log 2>&1 || rc=$?
echo "prepare exit code: $rc"
if [ "$rc" != 0 ]; then ok "A3 prepare without a usable download ends with an error (exit $rc)"; else bad "A3 prepare exited 0 without Windows media"; fi
if grep -q "the prepare step did not finish" prepare.log; then ok "A4 wrapper reports the unfinished prepare step"; else bad "A4 no wrapper message"; fi
vol=wintest_windows_storage
if docker run --rm --network none --mount "type=volume,source=$vol,target=/storage,readonly" --entrypoint /bin/test "$IMG" -f /storage/p2p-prepared; then
  bad "A5 a prepared marker exists after a failed prepare"; else ok "A5 no prepared marker after a failed prepare"; fi
docker logs wintest-windows-egress-1 > egress.log 2>&1 || true
allowed_other=$(grep -E "outcome=(ok|allowed)" egress.log | grep -oE "host=[^ ]+" | grep -vE "host=([a-z0-9.-]+\.)?microsoft\.com(:[0-9]+)?$" | sort -u || true)
refused=$(grep -oE "host=[^ ]+ outcome=[a-z_]+" egress.log | grep -v "outcome=ok" | sort -u || true)
ms=$(grep -oE "host=[^ ]*microsoft\.com[^ ]* outcome=[a-z_]+" egress.log | sort -u || true)
echo "-- Microsoft hosts seen by the proxy:"; printf '%s\n' "$ms"
echo "-- refused:"; printf '%s\n' "$refused"
if [ -z "$allowed_other" ]; then ok "A6 no host outside microsoft.com was let through"; else bad "A6 let through: $allowed_other"; fi
if printf '%s' "$refused" | grep -qvE "microsoft\.com"; then ok "A7 third-party mirrors were refused by the proxy"; else bad "A7 no refused mirror in the proxy log"; fi
if [ -n "$ms" ]; then ok "A8 dockur's requests to Microsoft went through the proxy"; else bad "A8 no Microsoft request reached the proxy"; fi
dcw --profile windows-prepare rm -sf windows-egress >/dev/null 2>&1 || true

echo "== Part B: run mode with a test ISO =="
docker run --rm --mount "type=volume,source=$vol,target=/storage" --entrypoint /bin/sh "$IMG" -c 'rm -rf /storage/* /storage/.[!.]* 2>/dev/null; true'
cid=$(docker create --mount "type=volume,source=$vol,target=/storage" --entrypoint true "$IMG")
docker cp "$S/iso/alpine-virt.iso" "$cid:/storage/custom.iso" >/dev/null; docker rm "$cid" >/dev/null
docker run --rm --mount "type=volume,source=$vol,target=/storage" --entrypoint touch "$IMG" /storage/p2p-prepared
if timeout 400 docker compose -p wintest --env-file test.env -f compose.yml -f compose.windows.yml -f compose.windows-cloudtest.yml \
    --profile windows up -d --wait windows > up.log 2>&1; then ok "B1 windows (run mode) healthy"; else bad "B1 windows not healthy"; tail -5 up.log; fi
docker logs wintest-windows-1 > run.log 2>&1 || true
grep -q "Mode: User" run.log && ok "B2 user-mode networking (passt)" || bad "B2 not user mode: $(grep -o 'Mode: [A-Za-z]*' run.log | head -1)"
grep -q "Booting" run.log && ok "B3 the VM booted" || bad "B3 no boot line"
caps=$(docker exec wintest-windows-1 sh -c 'grep -E "^(CapEff|NoNewPrivs|Seccomp):" /proc/1/status' 2>/dev/null | tr '\n' ' ')
echo "process 1: $caps"
# CapEff with only SETGID (bit 6) and SETUID (bit 7): 0xc0.
printf '%s' "$caps" | grep -q "CapEff:	00000000000000c0" && ok "B4 effective capabilities are SETUID and SETGID only" || bad "B4 capabilities: $caps"
ifs=$(docker exec wintest-windows-1 sh -c 'ls /sys/class/net | tr "\n" " "' 2>/dev/null)
echo "interfaces: $ifs"
case " $ifs " in *" docker "*|*" qemu "*|*tap*) bad "B5 a tap or bridge interface exists: $ifs" ;; *) ok "B5 no tap or bridge interface ($ifs)" ;; esac
if dcw --profile probe run --rm probe-windows > probe_win.log 2>&1; then ok "B6 probe-windows isolated (only the VM container reachable)"; else bad "B6 probe-windows"; tail -8 probe_win.log; fi
# The console page (noVNC on 8006) must ask for the VM's password: 401 without or with a wrong one, 200 with it.
pw="$(cat secrets/windows_password)"
codes=$(docker run --rm --network wintest_win_internal --cap-drop ALL --read-only -e PW="$pw" --entrypoint python \
  p2p-ai/ollama-guard:dev -c '
import base64, os, urllib.request, urllib.error
def get(auth):
    req = urllib.request.Request("http://windows:8006/")
    if auth: req.add_header("Authorization", "Basic " + base64.b64encode(auth.encode()).decode())
    try: return urllib.request.urlopen(req, timeout=5).status
    except urllib.error.HTTPError as e: return e.code
    except Exception as e: return type(e).__name__
print(get(None), get("p2p:wrong-password"), get("p2p:" + os.environ["PW"]))
' 2>&1 | tail -1)
unset pw
echo "console page without, wrong, right password: $codes"
[ "$codes" = "401 401 200" ] && ok "B8 the console page needs the VM's password" || bad "B8 console page: $codes"
hc=$(python3 -I "$REPO/scripts/compose-hardening-check.py" --running wintest 2>&1 | tail -1)
echo "running hardening check: $hc"
printf '%s' "$hc" | grep -q " 0 failed" && ok "B7 running hardening check" || bad "B7 running hardening check: $hc"
echo "cloud windows compose: $pass passed, $fail failed"
[ "$fail" = 0 ]
