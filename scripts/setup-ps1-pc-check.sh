#!/usr/bin/env bash
# scripts/setup-ps1-pc-check.sh -- run docs/testing/setup-ps1-pc-check-plan.md on a Windows PC, against a TLS
# gateway started on the same PC (the "two hosts" are two Compose projects on two Docker networks).
#
# Purpose: deploy/peer-node/setup.ps1 is the only way Windows compute suppliers set up a node, and its start path
# had never run against a real TLS gateway (MASTER-TODO section 1, setup-ps1-pc-check-plan.md). This script plays
# both roles on one PC, the closest a single machine gets to stage 2 of docs/testing/two-host-tls-test-plan.md:
#   gateway host: deploy/gateway/compose.yml (TLS on both ports, approval on, GATEWAY_EXEC=all) with a throwaway CA;
#   node host:    a fresh clone of the repository, deploy\peer-node\setup.ps1 run by Windows PowerShell 5.1 and by
#                 PowerShell 7, pointing at https://host.docker.internal:<node port>. The node container reaches the
#                 gateway only through the port the gateway publishes on the host, never over a shared network.
# Then it checks the plan's pass criteria: refusals (http, wrong key, wrong pin, token on the command line, bad
# sandbox lists), a single node attaching, approval, a chat answered by the PC's own Ollama (-HostOllama, through
# ollama-guard), revocation, and with --multi-os the three-OS preset with one runner per OS.
# Since 2026-11-12 the node reaches the gateway only through the peer node's gateway relay: host.docker.internal is
# a private address, so every start passes -GatewayOnLan, and the script checks that the relay runs, that the node
# joins only internal networks, and that a private gateway address without -GatewayOnLan is refused.
#
# Synopsis: scripts/setup-ps1-pc-check.sh [--multi-os] [--model M] [--keep] [--editions "powershell pwsh"]
#   --multi-os   also run plan steps 6 to 9 (-Preset dev-all: three node + runner pairs; needs the images
#                p2p-ai/sandbox:dev-core-debian12, -ubi9 and -ubuntu2604 on this PC)
#   --model M    model the host Ollama already has (default llama3.2:1b)
#   --keep       leave both projects and the temp folder for inspection
#   --editions   PowerShell executables to run setup.ps1 with (default "powershell pwsh")
# Needs: Windows 11 with Docker Desktop, Git Bash (bash, openssl, curl), Python 3, the host Ollama with --model
#        pulled. Runs as the current user (Docker Desktop access); never as Administrator.
# Exit: 0 every check passed, 1 a check failed, 2 usage, 3 missing tool or the gateway did not start.
#
# Security:
#   - TEST ONLY. A throwaway CA, key and secrets in a mktemp -d folder (0700), deleted at exit; nothing is written into
#     the repository under test (CWE-798, CWE-552). The token reaches setup.ps1 only through -TokenFile (CWE-214).
#   - TLS verification is never turned off: setup.ps1, the node and every curl call verify against the test CA
#     (CWE-295). The gateway API is published on loopback only.
#   - SECURITY-WARNING: the gateway's node port is published on all interfaces (the shipped default of
#     deploy/gateway/compose.yml, which the node path through host.docker.internal needs) for the minutes the test
#     runs. It is TLS-only, needs the fresh enrollment token, and new nodes get no work until approved.
#   - The gateway image is built under its own tag (p2p-ai/gateway:pc-check) and the node image as
#     p2p-ai/node:pc-check, so shared images other batches use (p2p-ai/gateway:go, p2p-ai/node:go) are not re-tagged.
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
export LC_ALL=C
umask 077

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
multi=0 model="llama3.2:1b" keep=0 editions="powershell pwsh"
while [ "$#" -gt 0 ]; do
    case "$1" in
        --multi-os) multi=1; shift ;;
        --model) model="${2:?}"; shift 2 ;;
        --keep) keep=1; shift ;;
        --editions) editions="${2:?}"; shift 2 ;;
        -h | --help) sed -n '2,40p' "$0"; exit 0 ;;
        *) echo "unknown option $1" >&2; exit 2 ;;
    esac
done
[[ "$model" =~ ^[A-Za-z0-9._:/-]{1,128}$ ]] || { echo "--model: letters, digits and ._:/- only" >&2; exit 2; }
for e in $editions; do case "$e" in powershell | pwsh) ;; *) echo "--editions: powershell and/or pwsh" >&2; exit 2 ;; esac; done
for t in docker openssl curl git python; do command -v "$t" >/dev/null || { echo "missing tool: $t" >&2; exit 3; }; done
for e in $editions; do command -v "$e" >/dev/null || { echo "missing tool: $e" >&2; exit 3; }; done

work="$(mktemp -d)"
gw_project="p2p-pc-gw"
api_port=18081 node_port=18090
fails=0 passes=0
gwc=(docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env")

pass() { printf 'PASS %s\n' "$1"; passes=$((passes + 1)); }
fail() { printf 'FAIL %s\n' "$1"; fails=$((fails + 1)); }
check() { if [ "$2" = "$3" ]; then pass "$1"; else fail "$1 (got '$2', want '$3')"; fi; }
winpath() { cygpath -w "$1"; }
# Python on Windows ends printed lines with CRLF; a stray CR in an API key breaks the HTTP header (400).
pyq() { python -I "$@" | tr -d '\r'; }

pn_down() { # stop the node project of one clone
    [ -d "$1/deploy/peer-node" ] && (cd "$1/deploy/peer-node" && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
}
cleanup() {
    if [ "$keep" -eq 1 ]; then echo "kept: $work (gateway project $gw_project)"; return; fi
    for d in "$work"/node-*; do pn_down "$d"; done
    "${gwc[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT

# Git Bash turns an argument starting with one "/" into a Windows path; "//CN=" reaches openssl as "/CN=".
# ---- Test CA and gateway certificate (P-256, 1 day; SAN host.docker.internal for the node, 127.0.0.1 for the API).
mkdir -p "$work/tls"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj "//CN=p2p pc-check test CA" \
    -keyout "$work/ca.key" -out "$work/ca.pem" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "//CN=host.docker.internal" \
    -keyout "$work/tls/gateway.key" -out "$work/gw.csr" 2>/dev/null
printf 'subjectAltName=DNS:host.docker.internal,DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth\n' >"$work/ext.cnf"
openssl x509 -req -in "$work/gw.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" -CAcreateserial -days 1 \
    -extfile "$work/ext.cnf" -out "$work/tls/gateway.crt" 2>/dev/null
leaf_pin="$(openssl x509 -in "$work/tls/gateway.crt" -outform DER | openssl dgst -sha256 -r | cut -c1-64)"

# ---- Gateway "host": fresh secrets (OS CSPRNG, CWE-338), TLS, approval on, runs allowed.
python -I -c '
import secrets, sys
v = lambda: secrets.token_urlsafe(32)
open(sys.argv[1], "w", newline="\n").write("\n".join([
    "GATEWAY_ID=pc-check", "GATEWAY_ADMIN_KEY=" + v(), "GATEWAY_ENROLL_TOKEN=" + v(), "GATEWAY_SIGNING_KEY=" + v(),
    "GATEWAY_TLS_DIR=" + sys.argv[2], "GATEWAY_API_PORT=" + sys.argv[3], "GATEWAY_NODE_PORT=" + sys.argv[4],
    "GATEWAY_EXEC=all", "GATEWAY_NODE_REQUIRE_APPROVAL=true", "P2P_GATEWAY_IMAGE=p2p-ai/gateway:pc-check", ""]))
' "$work/gw.env" "$(winpath "$work/tls")" "$api_port" "$node_port"
admin="$(grep '^GATEWAY_ADMIN_KEY=' "$work/gw.env" | cut -d= -f2-)"
grep '^GATEWAY_ENROLL_TOKEN=' "$work/gw.env" | cut -d= -f2- | tr -d '\n' >"$work/token"
echo "== starting the gateway (project $gw_project, API 127.0.0.1:$api_port, node port $node_port)"
if ! "${gwc[@]}" up -d --build --wait >"$work/gw-up.log" 2>&1; then
    tail -30 "$work/gw-up.log"; "${gwc[@]}" logs --tail 40 gateway || true
    echo "the gateway did not start" >&2; exit 3
fi
pubkey="$("${gwc[@]}" exec -T gateway cat //pub/gateway_public_key_hex | tr -d '\r\n')"
api="https://127.0.0.1:$api_port"
# SECURITY-WARNING: TEST ONLY. --ssl-no-revoke: the Windows (schannel) curl asks the CA for revocation data, and a
# throwaway test CA has none. The chain and the host name are still verified against the test CA (CWE-295).
tls=(--ssl-no-revoke --cacert "$work/ca.pem")
gcurl() { curl -sS "${tls[@]}" --max-time 120 -H "Authorization: Bearer $admin" "$@"; }

# Node image built once under its own tag from the repository under test.
echo "== building the node image p2p-ai/node:pc-check"
docker build -q -t p2p-ai/node:pc-check -f "$repo/deploy/Dockerfile.node.go" "$repo" >"$work/node-build.log" 2>&1 ||
    { tail -20 "$work/node-build.log"; echo "node image build failed" >&2; exit 3; }
# The gateway relay's image. setup.ps1 -Image starts without a build and then needs p2p-ai/egress:dev here (it never
# pulls an image of that name). This re-tags the shared :dev image, so run it only when no other Docker run is active.
echo "== building the gateway relay image p2p-ai/egress:dev"
docker build -q -t p2p-ai/egress:dev -f "$repo/deploy/Dockerfile.egress" "$repo" >"$work/egress-build.log" 2>&1 ||
    { tail -20 "$work/egress-build.log"; echo "relay image build failed" >&2; exit 3; }

# ---- Pass criterion 1 and 2 of the two-host plan: TLS only on the node port.
proto="$(echo | openssl s_client -connect "127.0.0.1:$node_port" -servername host.docker.internal -CAfile "$work/ca.pem" 2>/dev/null | sed -n 's/^ *Protocol *: *//p' | head -1)"
case "$proto" in TLSv1.2 | TLSv1.3) pass "node port speaks $proto with the test certificate" ;; *) fail "node port TLS protocol '$proto'" ;; esac
if echo | openssl s_client -connect "127.0.0.1:$node_port" -tls1_1 -CAfile "$work/ca.pem" >/dev/null 2>&1; then fail "TLS 1.1 accepted"; else pass "TLS 1.1 refused"; fi
plain="$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "http://127.0.0.1:$node_port/v1/node/identity" || true)"
[ "$plain" != "200" ] && pass "plain http on the node port does not serve the API ($plain)" || fail "plain http served the API"

run_edition() { # run_edition EDITION -- the plan's steps 1 to 5 (and 6 to 9 with --multi-os) with one PowerShell
    local ps="$1" clone="$work/node-$1" pnd setup rc out peer
    git clone -q "$repo" "$clone"
    pnd="$clone/deploy/peer-node"
    setup="$(winpath "$pnd/setup.ps1")"
    # -GatewayOnLan: host.docker.internal is a private address (Docker Desktop's host address), which the relay
    # reaches only with the switch.
    local base=(-NoProfile -ExecutionPolicy Bypass -File "$setup" -GatewayUrl "https://host.docker.internal:$node_port"
        -GatewayId pc-check -PubKey "$pubkey" -TokenFile "$(winpath "$work/token")" -CaFile "$(winpath "$work/ca.pem")"
        -GatewayOnLan)
    sp() { "$ps" "$@" >"$work/last-$ps.log" 2>&1; }
    echo "== $ps: refusals (plan step 1 to 3)"
    rc=0; "$ps" -NoProfile -ExecutionPolicy Bypass -File "$setup" -GatewayUrl "http://host.docker.internal:$node_port" -GatewayId pc-check -PubKey "$pubkey" -TokenFile "$(winpath "$work/token")" -NoStart >"$work/last.log" 2>&1 || rc=$?
    check "$ps: http gateway URL refused (exit)" "$rc" 2
    rc=0; sp "${base[@]/$pubkey/$(printf 'a%.0s' {1..64})}" -NoStart || rc=$?
    check "$ps: wrong public key refused against the live gateway (exit)" "$rc" 4
    # Exit 4 also means "gateway unreachable"; the message proves the live key was read and compared.
    grep -q "does not match the one you were given" "$work/last-$ps.log" && pass "$ps: refusal names the key mismatch" ||
        fail "$ps: wrong-key refusal for another reason: $(tail -1 "$work/last-$ps.log")"
    rc=0; sp "${base[@]}" -Pin "$(printf 'b%.0s' {1..64})" -NoStart || rc=$?
    check "$ps: wrong certificate pin refused (exit)" "$rc" 4
    grep -q "does not match -Pin" "$work/last-$ps.log" && pass "$ps: refusal names the pin mismatch" ||
        fail "$ps: wrong-pin refusal for another reason: $(tail -1 "$work/last-$ps.log")"
    rc=0; sp -NoProfile -ExecutionPolicy Bypass -File "$setup" -GatewayUrl "https://host.docker.internal:$node_port" -GatewayId pc-check -PubKey "$pubkey" -Token abcdefghijklmnopqrst -NoStart || rc=$?
    check "$ps: token on the command line refused (exit)" "$rc" 1
    rc=0; sp -NoProfile -ExecutionPolicy Bypass -File "$setup" -GatewayUrl "https://192.168.65.254:$node_port" -GatewayId pc-check -PubKey "$pubkey" -TokenFile "$(winpath "$work/token")" -NoStart || rc=$?
    check "$ps: private gateway address without -GatewayOnLan refused (exit)" "$rc" 2
    rc=0; sp "${base[@]/https:\/\/host.docker.internal/https://127.0.0.1}" -NoStart || rc=$?
    check "$ps: loopback gateway address refused even with -GatewayOnLan (exit)" "$rc" 2
    for bad in "dev-core-ubi9,dev-core-ubi9" "dev-core-debian12,base" "dev-core-debian12,evil"; do
        rc=0; sp "${base[@]}" -Sandbox "$bad" -NoStart || rc=$?
        { [ "$rc" = 1 ] || [ "$rc" = 2 ]; } && pass "$ps: -Sandbox $bad refused ($rc)" || fail "$ps: -Sandbox $bad (exit $rc)"
    done
    rc=0; sp "${base[@]}" -Sandbox "dev-core-debian12,dev-core-ubi9" -SandboxImage x/y:1 -NoStart || rc=$?
    { [ "$rc" = 1 ] || [ "$rc" = 2 ]; } && pass "$ps: -SandboxImage with several OSes refused ($rc)" || fail "$ps: -SandboxImage with several OSes (exit $rc)"
    [ ! -e "$pnd/.env" ] && pass "$ps: no .env written by the refused runs" || fail "$ps: a refused run wrote .env"
    # -Lang rust with -CaFile is accepted since #450 (every node language takes the CA file). Since 2026-11-12 it is the
    # case that checks the direct layout: a node language without relay support gets compose.direct-gateway.yml and a
    # warning (accepted risk). -NoStart writes .env only; the single node start below replaces it (-Force).
    rc=0; sp "${base[@]}" -Lang rust -Sandbox dev-core-ubi9 -NoStart || rc=$?
    check "$ps: -Lang rust with -CaFile accepted (exit)" "$rc" 0
    grep -q '^COMPOSE_FILE=.*compose\.direct-gateway\.yml' "$pnd/.env" 2>/dev/null && grep -q 'cannot use the gateway relay' "$work/last-$ps.log" &&
        pass "$ps: -Lang rust gets the direct layout and the warning" || fail "$ps: -Lang rust direct layout or warning missing"

    echo "== $ps: single node start (plan step 4 and 5)"
    rc=0; sp "${base[@]}" -Name "pc-$ps" -Models "$model" -HostOllama -Image p2p-ai/node:pc-check -Force || rc=$?
    check "$ps: setup.ps1 single node (exit)" "$rc" 0
    [ "$rc" = 0 ] || tail -25 "$work/last-$ps.log"
    out="$(cd "$pnd" && docker compose ps --format '{{.Service}} {{.State}}' 2>/dev/null | sort | tr '\n' ' ')"
    case "$out" in *"p2p-node running"*) pass "$ps: p2p-node running" ;; *) fail "$ps: services: $out" ;; esac
    case "$out" in *"ollama-guard running"*) pass "$ps: ollama-guard running (host Ollama)" ;; *) fail "$ps: no ollama-guard: $out" ;; esac
    case "$out" in *"gateway-relay running"*) pass "$ps: gateway-relay running" ;; *) fail "$ps: no gateway-relay: $out" ;; esac
    # SECURITY: the Go node joins internal networks only; the relay is the one container on gateway_egress (NIST SC-7).
    out="$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$(cd "$pnd" && docker compose ps -q p2p-node)" | tr ' ' '\n' | sed '/^$/d' | sort | tr '\n' ' ')"
    check "$ps: node networks" "$out" "p2p-peer-node_backend p2p-peer-node_relay_internal "
    out="$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$(cd "$pnd" && docker compose ps -q gateway-relay)" | tr ' ' '\n' | sed '/^$/d' | sort | tr '\n' ' ')"
    check "$ps: relay networks" "$out" "p2p-peer-node_gateway_egress p2p-peer-node_relay_internal "
    grep -q '^P2P_RELAY_TARGETS=host.docker.internal:'"$node_port"'$' "$pnd/.env" && grep -q '^P2P_RELAY_ALLOW_PRIVATE=1$' "$pnd/.env" &&
        pass "$ps: .env names the relay target and allows the private address" || fail "$ps: relay lines in .env"
    out="$(cd "$pnd" && docker compose ps --format '{{range .Publishers}}{{if .PublishedPort}}{{.URL}}:{{.PublishedPort}} {{end}}{{end}}' 2>/dev/null | tr -d '\n ')"
    [ -z "$out" ] && pass "$ps: no published ports on the node host" || fail "$ps: published ports: $out"
    grep -q "$(cat "$work/token")" "$pnd/.env" && fail "$ps: token found in .env" || pass "$ps: token not in .env"
    out="$(icacls "$(winpath "$pnd/secrets")" 2>/dev/null | grep -c ':' || true)"
    # One ACE line (the folder path line carries the first rule) plus the summary line.
    [ "$out" -le 2 ] && pass "$ps: secrets folder ACL has one rule" || fail "$ps: secrets ACL lines: $out"
    peer=""
    for _ in $(seq 1 30); do
        peer="$(gcurl "$api/v1/admin/nodes/attached" | pyq -c '
import json, sys
d = json.load(sys.stdin)
for n in d.get("nodes", d if isinstance(d, list) else []):
    if str(n.get("node_name", n.get("name", ""))).startswith(sys.argv[1] + "-"):
        print(n.get("peer_id", "")); break
' "pc-$ps" 2>/dev/null || true)"
        [ -n "$peer" ] && break
        sleep 2
    done
    [ -n "$peer" ] && pass "$ps: gateway lists pc-$ps-<6 hex> as attached" || { fail "$ps: node did not attach"; return; }
    # A throwaway API key for the chat; deleted at the end of this edition.
    local key kid
    read -r kid key < <(gcurl -X POST "$api/v1/admin/keys" -H 'Content-Type: application/json' -d '{"name":"pc-check"}' |
        pyq -c 'import json,sys; k=json.load(sys.stdin); print(k.get("id",""), k.get("key",""))')
    chat() { curl -s -o "$work/chat.json" -w '%{http_code}' "${tls[@]}" --max-time 180 \
        -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
        -d "{\"model\":\"$model\",\"stream\":false,\"max_tokens\":16,\"messages\":[{\"role\":\"user\",\"content\":\"Reply with the single word: ready\"}]}" \
        "$api/v1/chat/completions" || true; }
    check "$ps: chat before approval refused (status)" "$(chat)" 503
    out="$(gcurl -s -o /dev/null -w '%{http_code}' -X POST "$api/v1/admin/nodes/approve" -H 'Content-Type: application/json' \
        -d "{\"peer_id\":\"$peer\",\"max_vram_gb\":20,\"max_ram_gb\":16,\"max_cpu_cores\":8}")"
    check "$ps: approve the node (status)" "$out" 200
    local st=""
    for _ in $(seq 1 10); do st="$(chat)"; [ "$st" = 200 ] && break; sleep 3; done
    check "$ps: chat after approval answered by the host Ollama (status)" "$st" 200
    python -I -c 'import json,sys; t=json.load(open(sys.argv[1]))["choices"][0]["message"]["content"]; sys.exit(0 if t.strip() else 1)' "$work/chat.json" &&
        pass "$ps: answer is not empty" || fail "$ps: empty answer"
    check "$ps: revoke the approval (status)" "$(gcurl -s -o /dev/null -w '%{http_code}' -X DELETE "$api/v1/admin/nodes/approved/$peer")" 200
    check "$ps: chat after revoke refused (status)" "$(chat)" 503
    gcurl -s -o /dev/null -X DELETE "$api/v1/admin/keys/$kid" || true

    if [ "$multi" -eq 1 ]; then
        echo "== $ps: three OSes (plan step 6 to 9)"
        pn_down "$clone"
        rc=0; sp "${base[@]}" -Name "pcm-$ps" -Models "$model" -HostOllama -Image p2p-ai/node:pc-check -Preset dev-all -Force || rc=$?
        check "$ps: setup.ps1 -Preset dev-all (exit)" "$rc" 0
        [ "$rc" = 0 ] || tail -25 "$work/last-$ps.log"
        out="$(cd "$pnd" && docker compose ps --format '{{.Service}} {{.State}}' | grep -c ' running$' || true)"
        [ "$out" -ge 8 ] && pass "$ps: $out services running (3 node + runner pairs, ollama-guard and the gateway relay)" || fail "$ps: running services: $out"
        for svc in $(cd "$pnd" && docker compose ps --format '{{.Service}}' | grep '^sandbox'); do
            out="$(cd "$pnd" && docker compose exec -T "$svc" python3 -c "import os;print(sorted(os.listdir('/sys/class/net')))" 2>&1 | tr -d '\r')"
            check "$ps: $svc has only loopback" "$out" "['lo']"
        done
        sleep 10
        out="$(gcurl "$api/v1/admin/nodes/attached" | pyq -c '
import json, sys
d = json.load(sys.stdin)
ns = [n for n in d.get("nodes", d if isinstance(d, list) else []) if str(n.get("node_name", n.get("name", ""))).startswith(sys.argv[1] + "-")]
print(len({n.get("peer_id") for n in ns}), " ".join(sorted(str(n.get("node_name", n.get("name", ""))).rsplit("-", 1)[0] for n in ns)))
' "pcm-$ps")"
        check "$ps: three attached nodes with distinct peer ids" "$out" "3 pcm-$ps-debian12 pcm-$ps-ubi9 pcm-$ps-ubuntu2604"
    fi
    pn_down "$clone"
}

for e in $editions; do run_edition "$e"; done
"${gwc[@]}" logs --no-color gateway >"$work/gateway.log" 2>&1 || true
grep -c 'hello refused' "$work/gateway.log" >/dev/null 2>&1 || true
echo "leaf certificate pin used for the wrong-pin case differs from the real one: ${leaf_pin:0:8}..."
echo "RESULT: $passes passed, $fails failed"
[ "$fails" -eq 0 ]
