#!/usr/bin/env bash
# volunteer_stack_e2e.sh -- end-to-end test of the all-in-one volunteer stack (deploy/volunteer) with its own
# gateway and the test-only mock Ollama.
#
# Purpose: proves on a test machine that setup works from nothing and the stack does what the design promises
# (docs/features/volunteer-all-in-one.md): setup writes its files, starts gateway + node + Linux sandbox +
# web runner, every internal network has no host address and the isolation probes pass; then
# scripts/volunteer_stack_check.py runs a chat completion and code jobs through the gateway's HTTPS API;
# then a host canary shows that a host service is reachable from a plain internal network (the gap) and
# unreachable from the stack's networks (the fix). Everything is torn down at the end.
# Documentation: docs/commands/volunteer-stack-e2e.md.
#
# Synopsis: scripts/volunteer_stack_e2e.sh --replace [--no-build] [--keep] [--no-canary] [--docker-tests]
#   --replace    required: this test REPLACES deploy/volunteer/.env, secrets/, gateway/ and tls/ and stops any
#                running p2p-volunteer project. Use it on a test machine, never on a volunteer's real setup.
#   --no-build   use the images as they are (setup.sh --no-build)
#   --keep       leave the stack and its files in place for inspection
#   --no-canary  skip the host canary (it needs a Linux Docker Engine on this machine)
#   --docker-tests  also set up the compose broker (setup.sh --docker-tests) and run compose_up_test through the
#                gateway (volunteer_stack_check.py --compose); the teardown then also checks that no test
#                container, network or volume of the broker is left. Needs Docker Engine 26+.
# Needs: bash, Docker Engine or Docker Desktop with Compose v2.24+, python3. No root; the user must be
# allowed to use Docker.
#
# Trust boundaries and security: the script only talks to the local Docker engine and to 127.0.0.1. The
# admin key stays in deploy/volunteer/secrets/ and is read by volunteer_stack_check.py only, never printed
# (CWE-532). The canary listener binds only to the address of a temporary internal network's bridge, never
# to all addresses, accepts connections and sends nothing, and stops after at most 90 seconds (CWE-400).
# Generated files and every container, network and volume are removed on exit unless --keep (CWE-459).
# Output: PASS/FAIL/SKIP lines and a final "RESULT: pass" or "RESULT: fail". Exit codes: 0 pass, 1 a check
# failed, 2 usage or a missing tool.
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
vol="$repo/deploy/volunteer"
model="mock-model:1b"
build=1 keep=0 replace=0 canary=1 docker_tests=0
while [ $# -gt 0 ]; do
    case "$1" in
        --replace) replace=1; shift ;;
        --no-build) build=0; shift ;;
        --keep) keep=1; shift ;;
        --no-canary) canary=0; shift ;;
        --docker-tests) docker_tests=1; shift ;;
        -h | --help) sed -n '2,32p' "$0"; exit 0 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done
for tool in docker python3; do
    command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 2; }
done
# SECURITY: never wipe a real setup by accident: the reset must be asked for explicitly.
[ "$replace" = 1 ] || { echo "this test replaces deploy/volunteer's setup; run it on a test machine with --replace" >&2; exit 2; }

fails=0
pass() { echo "PASS $*"; }
fail() { echo "FAIL $*"; fails=$((fails + 1)); }
# Compose reads deploy/volunteer/.env (COMPOSE_FILE, COMPOSE_PROFILES, settings) from the folder it runs in.
dcv() { (cd "$vol" && docker compose "$@"); }

# remove_project: delete every container, network and volume labelled with the project, so it works with or
# without the .env of the run that made them. The IDs come from Docker itself and are word-split on purpose.
remove_project() {
    local ids
    ids="$(docker ps -aq --filter label=com.docker.compose.project=p2p-volunteer)"
    [ -z "$ids" ] || docker rm -f $ids >/dev/null
    ids="$(docker network ls -q --filter label=com.docker.compose.project=p2p-volunteer)"
    [ -z "$ids" ] || docker network rm $ids >/dev/null
    ids="$(docker volume ls -q --filter label=com.docker.compose.project=p2p-volunteer)"
    [ -z "$ids" ] || docker volume rm $ids >/dev/null
}

work="$(mktemp -d)"
control="p2p-e2e-control-$$"
listener=""
cleanup() {
    [ -n "$listener" ] && kill "$listener" 2>/dev/null || true
    docker network rm "$control" >/dev/null 2>&1 || true
    if [ "$keep" = 0 ]; then
        # No --profile flag here: it would replace COMPOSE_PROFILES from .env and leave those services up.
        dcv down -v --remove-orphans >/dev/null 2>&1 || true
        remove_project >/dev/null 2>&1 || true
        # SECURITY: the generated secrets, keys and certificates do not outlive the test (CWE-459).
        rm -rf "$vol/secrets" "$vol/tls" "$vol/gateway" "$vol/.env"
    else
        echo "kept: the p2p-volunteer stack and deploy/volunteer/{.env,secrets,gateway,tls}"
    fi
    rm -rf "$work"
}
trap cleanup EXIT

echo "== versions"
docker version --format 'docker engine {{.Server.Version}}'
docker compose version --short | sed 's/^/compose /'
python3 --version
git -C "$repo" rev-parse --short HEAD 2>/dev/null | sed 's/^/commit /' || true

echo "== 1. setup (own gateway, mock Ollama, Linux base sandbox, web docs, dev tools)"
# Start from nothing: remove the containers, networks and volumes an earlier run left.
remove_project
args=(--force --mock-ollama --models "$model" --linux base --web docs --dev-tools)
[ "$build" = 1 ] || args+=(--no-build)
[ "$docker_tests" = 1 ] && args+=(--docker-tests)
if bash "$vol/setup.sh" "${args[@]}" >"$work/setup.log" 2>&1; then
    pass "setup.sh exits 0 (files written, stack healthy, internal networks without host address, probes isolated)"
else
    rc=$?
    fail "setup.sh exited $rc"
fi
# The setup log carries probe results and paths, never a secret (setup prints the admin key's path only).
sed 's/^/  | /' "$work/setup.log"
for p in probe-backend probe-gateway probe-web; do
    if grep -q "^setup: $p: isolated" "$work/setup.log"; then pass "$p reports isolated"; else fail "$p did not report isolated"; fi
done
if grep -q "^setup: internal networks have no host address" "$work/setup.log"; then
    pass "every internal network's bridge has no host address"
else
    fail "the internal-network check did not pass"
fi
for f in secrets/admin_key secrets/enroll_token secrets/signing_key tls/ca/ca.pem gateway/ca.pem .env; do
    [ -s "$vol/$f" ] && pass "setup wrote $f" || fail "setup did not write $f"
done
# SECURITY: the secrets folder is owner-only and the CA key is never inside a mounted folder (CWE-732, CWE-522).
# Git Bash on NTFS has no POSIX modes (setup.sh set_mode), so the mode check is skipped there and says so.
case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*)
        echo "SKIP secrets/ mode 700: NTFS has no POSIX modes; the folder keeps its inherited NTFS permissions" ;;
    *)
        perm="$(stat -c '%a' "$vol/secrets" 2>/dev/null || stat -f '%Lp' "$vol/secrets")"
        [ "$perm" = 700 ] && pass "secrets/ is mode 700" || fail "secrets/ is mode $perm, not 700" ;;
esac
[ ! -e "$vol/tls/server/ca.key" ] && [ ! -e "$vol/gateway/ca.key" ] && pass "the CA key is not in a mounted folder" \
    || fail "a CA key is inside a mounted folder"
# The modes as a container sees them, on every platform: Docker Desktop for Windows keeps them apart from NTFS, so a
# host-side stat cannot tell (PC run rd14, 2026-11-12). UID 10001 is the gateway's user.
# SECURITY: the gateway's user must read the server key and must not read the CA key (CWE-732, CWE-522). The probe
# container has no network, no capabilities and a read-only root; tls/server and tls/ca are mounted read-only, each
# on its own as the gateway mounts tls/server (tls/ itself stays owner-only).
tls_host="$vol/tls"
win_podman=0
case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*)
        tls_host="$(cygpath -m "$tls_host")"
        # A Windows podman machine (Hyper-V or WSL) shares the user folder into its VM over 9p/drvfs, where every
        # file shows as mode 0666 owned by nobody (PC run 2026-11-23): POSIX modes cannot be enforced, so a
        # container that mounts tls/ca could read ca.key. Docker Desktop keeps its own modes and is checked fully.
        [ "$P2P_CTR" = podman ] && win_podman=1 ;;
esac
probe_tls() {
    # $1: the shell test the probe container runs. SECURITY: no network, no capabilities, read-only root and
    # read-only mounts; the probe reads file permissions, never prints a key (CWE-532).
    MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
        --user 10001:10001 --mount "type=bind,source=$tls_host/server,target=/s,readonly" \
        --mount "type=bind,source=$tls_host/ca,target=/c,readonly" --entrypoint /bin/sh \
        p2p-ai/ingress:dev -c "$1"
}
if [ "$win_podman" = 1 ]; then
    if probe_tls 'test -r /s/tls.key && test -r /s/tls.crt'; then
        pass "the gateway's user (UID 10001) reads the server key and certificate"
    else
        fail "UID 10001 cannot read tls/server/tls.key or tls.crt"
    fi
    # SECURITY: the CA key's protection here is that no stack container mounts tls/ca (checked above: "the CA key
    # is not in a mounted folder") plus the NTFS permissions of the user folder (SECURITY-LOG 2026-11-23).
    echo "SKIP UID 10001 cannot read tls/ca/ca.key: a Windows podman machine shows shared files as mode 0666; no stack container mounts tls/ca"
elif probe_tls 'test -r /s/tls.key && test -r /s/tls.crt && ! test -r /c/ca.key'; then
    pass "the gateway's user (UID 10001) reads the server key and cannot read the CA key"
else
    fail "file modes in tls/: UID 10001 cannot read tls/server/tls.key, or can read tls/ca/ca.key"
fi
if grep -Eq '(_KEY|_TOKEN|SECRET)=[A-Za-z0-9+/=_-]{16,}' "$vol/.env"; then
    fail ".env holds a secret value"
else
    pass ".env holds no secret value (secrets are files)"
fi

echo "== 2. API checks through the gateway (HTTPS on 127.0.0.1, verified against the stack's CA)"
check_args=(--sandbox)
[ "$docker_tests" = 1 ] && check_args+=(--compose)
if python3 "$repo/scripts/volunteer_stack_check.py" --dir "$vol" --model "$model" "${check_args[@]}"; then
    pass "volunteer_stack_check.py: every check passed"
else
    fail "volunteer_stack_check.py reported a failure"
fi

echo "== 3. host canary"
if [ "$canary" = 0 ]; then
    echo "SKIP host canary (--no-canary)"
else
    docker network create --internal "$control" >/dev/null
    gw="$(p2p_net_gateway "$control")"
    port="$(python3 -c 'import random; print(random.randint(20000, 40000))')"
    # SECURITY: the listener binds to the control bridge's own address only, never 0.0.0.0. If this machine
    # does not hold that address (Docker Desktop: the engine runs in a VM), the canary cannot run here.
    python3 - "$gw" "$port" >"$work/canary.log" 2>&1 <<'PY' &
import socket, sys, time
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind((sys.argv[1], int(sys.argv[2])))
except OSError:
    print("no-address", flush=True)
    sys.exit(0)
s.listen(8)
s.settimeout(1)
print("listening", flush=True)
end = time.monotonic() + 90
while time.monotonic() < end:
    try:
        c, _ = s.accept()
        print("accepted", flush=True)
        c.close()
    except socket.timeout:
        pass
PY
    listener=$!
    for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q . "$work/canary.log" && break; sleep 1; done
    if grep -q "^listening" "$work/canary.log"; then
        # Control: a plain internal network (no inhibit_ipv4) reaches the host listener: this is the gap.
        out="$(docker run --rm --network "$control" --entrypoint python p2p-ai/ollama-guard:dev -c "
import socket
s = socket.socket(); s.settimeout(3)
try:
    s.connect(('$gw', $port)); print('reached')
except OSError:
    print('blocked')
")"
        if [ "$out" = reached ]; then
            echo "INFO control: a container on a plain internal network reached a host service (the gap the stack closes)"
        else
            echo "INFO control: the gap did not reproduce on this engine (the next checks still apply)"
        fi
        # The stack's networks: the same host service, and the host's other bridge address, must be unreachable.
        # The engine's default network: `bridge` on Docker, `podman` on Podman.
        bridge0="$(p2p_net_gateway "$(p2p_default_net)" 2>/dev/null || true)"
        targets="$gw:$port${bridge0:+,$bridge0:22,$bridge0:$port}"
        for p in probe-backend probe-gateway probe-web; do
            if dcv --profile probe run --rm -e PROBE_MUST_FAIL="$targets" "$p" >"$work/$p.canary" 2>&1; then
                pass "$p: the host service is unreachable from the stack's network"
            else
                fail "$p: a host address answered from the stack's network"
            fi
            grep '"target"' "$work/$p.canary" | grep -F ":$port\"" | sed 's/^/  | /' || true
        done
    else
        echo "SKIP host canary: this machine does not hold the Docker bridge addresses (Docker Desktop or a remote engine)"
    fi
fi

echo "== 4. teardown"
if [ "$keep" = 0 ]; then
    dcv down -v --remove-orphans >/dev/null 2>&1 || true
    left="$(docker ps -aq --filter label=com.docker.compose.project=p2p-volunteer | wc -l | tr -d ' ')"
    nets="$(docker network ls -q --filter label=com.docker.compose.project=p2p-volunteer | wc -l | tr -d ' ')"
    [ "$left" = 0 ] && [ "$nets" = 0 ] && pass "no container or network of the stack is left" \
        || fail "$left container(s) and $nets network(s) of the stack are left"
    if [ "$docker_tests" = 1 ]; then
        # The broker removes what each test made (label io.p2p-ai.compose-test) and sweeps at its start (CWE-459).
        t_c="$(docker ps -aq --filter label=io.p2p-ai.compose-test | wc -l | tr -d ' ')"
        t_n="$(docker network ls -q --filter label=io.p2p-ai.compose-test | wc -l | tr -d ' ')"
        t_v="$(docker volume ls -q --filter label=io.p2p-ai.compose-test | wc -l | tr -d ' ')"
        [ "$t_c$t_n$t_v" = 000 ] && pass "no compose test container, network or volume is left" \
            || fail "compose test objects are left: $t_c container(s), $t_n network(s), $t_v volume(s)"
    fi
else
    echo "SKIP teardown (--keep)"
fi

echo
if [ "$fails" = 0 ]; then echo "RESULT: pass"; exit 0; fi
echo "RESULT: fail ($fails failed)"
exit 1
