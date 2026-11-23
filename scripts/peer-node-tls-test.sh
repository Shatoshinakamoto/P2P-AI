#!/usr/bin/env bash
# scripts/peer-node-tls-test.sh -- end-to-end test of a remote peer node attaching over TLS.
#
# Purpose: run the two production Compose files the way two machines would, on one Linux Docker
# host: the public gateway (deploy/gateway/compose.yml, TLS on both ports, approval on) and a
# peer node set up by the one-command installer (deploy/peer-node/setup.sh). The node reaches
# the gateway only through a published port on the host's Docker bridge address, like a remote
# host would, and verifies the gateway certificate against a test CA and a pin. Then
# deploy/smoke.py runs against the gateway API over https (approval, limits, chat, auth checks).
# It is the one-machine stage of docs/testing/two-host-tls-test-plan.md.
# Since 2026-11-12 the node reaches the gateway only through the peer node's gateway relay (setup.sh
# --gateway-on-lan, since the bridge address is private): the test checks that the Go node joins only internal
# networks, that the relay is the only container on gateway_egress and publishes no port, that the relay opens a
# tunnel to the gateway's node port and refuses every other address, and that the node network has no direct way
# to the gateway or the internet. Another --lang runs the direct layout (compose.direct-gateway.yml).
#
# Synopsis: scripts/peer-node-tls-test.sh [--no-build] [--keep] [--lang LANG] [--sandbox] [--multi-os] [--web]
#   --no-build   use the existing images p2p-ai/gateway:go, p2p-ai/node:<lang>, p2p-ai/node:dev
#   --keep       leave both Compose projects and the temp dir running for inspection
#   --lang LANG  node implementation (default go)
#   --sandbox    also run the peer's sandbox runner (setup.sh --sandbox base, Go node only) with
#                GATEWAY_EXEC=all, and the smoke's sandbox run and probe checks over https
#                (with --no-build it needs the image p2p-ai/sandbox:dev too)
#   --multi-os   instead of the smoke: setup.sh --sandbox with all three dev-core OSes (three node +
#                runner pairs, one shared Ollama) and GATEWAY_EXEC=all; checks that every pair runs,
#                every runner has only loopback, and the gateway lists three attached nodes with
#                three different peer ids and the names <name>-debian12|ubi9|ubuntu2604
#                (with --no-build it needs the images p2p-ai/sandbox:dev-core-<os> too)
#   --web        also run the peer's web runner and egress proxy (setup.sh --web docs, Go node only)
#                with GATEWAY_NET_TOOLS=admin and workspace tools on; checks that both run, that the
#                runner is only on the internal network, that the proxy publishes no port and that
#                the node joins neither web network, then deploy/smoke_web.py over https (a page
#                through the volunteer's proxy, refusals). The page checks need the internet;
#                SMOKE_WEB_ALLOWED_URL=- skips them. With --no-build it needs the images
#                p2p-ai/web-runner:dev and p2p-ai/egress:dev too. TEST ONLY: P2P_TLS_TEST_WEB_CA=FILE
#                adds the certificate authority of a TLS-inspecting network to the runner's trusted
#                set (verification stays on; used in the cloud container, never needed on a PC).
#                P2P_TLS_TEST_WEB_MODE=open runs the proxy in mode open and adds the check that a
#                public name resolving to this host's own Docker bridge address is refused
#                (SMOKE_WEB_PRIVATE_URL, default https://<bridge address>.nip.io/; needs public DNS)
# Needs: Linux Docker Engine with Compose v2, openssl, curl. Runs as a user that may use Docker.
# Exit: 0 all checks passed, 1 a check failed, 2 usage, 3 missing tool.
#
# Security:
#   - Test material only: a throwaway CA and key pair and random secrets in a mktemp -d folder
#     (0700), removed at exit; nothing is written into the repository (CWE-798, CWE-552).
#   - TLS verification is never turned off: curl, setup.sh, the node and smoke.py all verify the
#     gateway certificate against the test CA (CWE-295).
#   - The mock Ollama (compose.tls-test.yml) is test only; ports are published on the Docker
#     bridge address, not on every interface.
# shellcheck disable=SC2015 # pass/fail always return 0, so "A && pass || fail" is if-then-else here
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
export LC_ALL=C
umask 077

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
build=1 keep=0 lang=go sandbox=0 multi=0 web=0
while [ "$#" -gt 0 ]; do
    case "$1" in
        --no-build) build=0; shift ;;
        --keep) keep=1; shift ;;
        --lang) [ "$#" -ge 2 ] || exit 2; lang="$2"; shift 2 ;;
        --sandbox) sandbox=1; shift ;;
        --multi-os) multi=1; sandbox=1; shift ;;
        --web) web=1; shift ;;
        -h | --help) sed -n '2,40p' "$0"; exit 0 ;;
        *) echo "unknown option $1" >&2; exit 2 ;;
    esac
done
case "$lang" in go | rust | cpp | typescript | python) ;; *) echo "--lang: go, rust, cpp, typescript or python" >&2; exit 2 ;; esac
if [ "$sandbox" -eq 1 ] && [ "$lang" != "go" ]; then echo "--sandbox needs --lang go" >&2; exit 2; fi
if [ "$web" -eq 1 ] && [ "$lang" != "go" ]; then echo "--web needs --lang go" >&2; exit 2; fi
if [ "$web" -eq 1 ] && [ "$multi" -eq 1 ]; then echo "--web and --multi-os are separate runs" >&2; exit 2; fi
web_ca="${P2P_TLS_TEST_WEB_CA:-}"
web_mode="${P2P_TLS_TEST_WEB_MODE:-docs}"
case "$web_mode" in docs | open) ;; *) echo "P2P_TLS_TEST_WEB_MODE: docs or open" >&2; exit 2 ;; esac
if [ -n "$web_ca" ]; then
    [ "$web" -eq 1 ] && [ -r "$web_ca" ] && grep -q -- '-----BEGIN CERTIFICATE-----' "$web_ca" ||
        { echo "P2P_TLS_TEST_WEB_CA needs --web and a readable PEM file" >&2; exit 2; }
fi
for t in docker openssl curl; do command -v "$t" >/dev/null || { echo "missing tool: $t" >&2; exit 3; }; done

work="$(mktemp -d)"
gw_project="p2p-tls-test-gw"
pn_dir="$work/peer-node"
fails=0

cleanup() {
    if [ "$keep" -eq 1 ]; then
        echo "kept: $work (gateway project $gw_project, peer node in $pn_dir)"
        return
    fi
    (cd "$pn_dir" 2>/dev/null && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
    docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" \
        down -v --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT

pass() { printf 'PASS %s\n' "$1"; }
fail() { printf 'FAIL %s\n' "$1"; fails=$((fails + 1)); }
expect_exit() { # expect_exit CODE NAME CMD... -- the command must exit with CODE
    local want="$1" name="$2" got=0
    shift 2
    "$@" >"$work/last.log" 2>&1 || got=$?
    if [ "$got" -eq "$want" ]; then pass "$name"; else fail "$name (exit $got, want $want)"; sed 's/^/    /' "$work/last.log"; fi
}
rand() { openssl rand -hex 24; }

# The host's address on the default Docker bridge: reachable from the host and from containers
# on other networks, through the published port, the way a remote gateway address is.
host_ip="$(p2p_net_gateway "$(p2p_default_net)")"
[[ "$host_ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || { echo "cannot find the Docker bridge address" >&2; exit 3; }
api_port=18080 node_port=18090
gw_url="https://$host_ip:$node_port"

echo "== images"
if [ "$build" -eq 1 ]; then
    docker build -q -f "$repo/deploy/Dockerfile.gateway.go" -t p2p-ai/gateway:go "$repo" >/dev/null
    docker build -q -f "$repo/deploy/Dockerfile.node.$lang" -t "p2p-ai/node:$lang" "$repo" >/dev/null
    docker build -q -f "$repo/deploy/Dockerfile.node" -t p2p-ai/node:dev "$repo" >/dev/null
    # The gateway relay (and the web profile's egress proxy) image: every peer node runs the relay.
    docker build -q -f "$repo/deploy/Dockerfile.egress" -t p2p-ai/egress:dev "$repo" >/dev/null
    if [ "$sandbox" -eq 1 ]; then
        docker build -q -f "$repo/deploy/Dockerfile.sandbox" -t p2p-ai/sandbox:dev "$repo" >/dev/null
    fi
    if [ "$web" -eq 1 ]; then
        docker build -q -f "$repo/deploy/Dockerfile.web" -t p2p-ai/web-runner:dev "$repo" >/dev/null
    fi
    if [ "$multi" -eq 1 ]; then
        for os in debian12 ubi9 ubuntu2604; do
            docker build -q -f "$repo/deploy/Dockerfile.sandbox.dev-core-$os" -t "p2p-ai/sandbox:dev-core-$os" "$repo" >/dev/null
        done
    fi
fi

echo "== test CA and gateway certificate for $host_ip"
mkdir -p "$work/tls"
# Extensions a strict verifier (Python 3.13 VERIFY_X509_STRICT, RFC 5280) requires: a critical
# CA basic constraint and key usage on the CA; key usage, server auth and a key id on the leaf.
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj "/CN=p2p-tls-test-ca" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -keyout "$work/ca.key" -out "$work/ca.pem" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=p2p-tls-test-gateway" \
    -keyout "$work/tls/gateway.key" -out "$work/gw.csr" 2>/dev/null
printf '%s\n' "subjectAltName=IP:$host_ip" "basicConstraints=critical,CA:FALSE" \
    "keyUsage=critical,digitalSignature" "extendedKeyUsage=serverAuth" \
    "subjectKeyIdentifier=hash" "authorityKeyIdentifier=keyid" > "$work/ext"
openssl x509 -req -in "$work/gw.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" -CAcreateserial -days 1 \
    -extfile "$work/ext" -out "$work/tls/gateway.crt" 2>/dev/null
pin="$(openssl x509 -in "$work/tls/gateway.crt" -outform DER | sha256sum | cut -d' ' -f1)"
# The gateway runs as UID 10001 and must read its key through the bind mount. The folder stays
# 0700 on the host; the files are readable inside it (same pattern as the peer-node secret).
chmod 755 "$work/tls"
chmod 644 "$work/tls/gateway.key" "$work/tls/gateway.crt" "$work/ca.pem"
chmod 711 "$work"

admin_key="$(rand)" enroll="$(rand)"
cat > "$work/gw.env" <<EOF
GATEWAY_ID=tls-test-gateway
GATEWAY_ADMIN_KEY=$admin_key
GATEWAY_ENROLL_TOKEN=$enroll
GATEWAY_SIGNING_KEY=$(rand)
GATEWAY_TLS_DIR=$work/tls
GATEWAY_API_BIND=$host_ip
GATEWAY_API_PORT=$api_port
GATEWAY_NODE_BIND=$host_ip
GATEWAY_NODE_PORT=$node_port
EOF
# --sandbox: code jobs on (the default is off). Test material only.
if [ "$sandbox" -eq 1 ]; then printf 'GATEWAY_EXEC=all\n' >> "$work/gw.env"; fi
# --web: web_fetch for admin keys; it runs through the workspace tool routes, which need sync and tools.
if [ "$web" -eq 1 ]; then
    printf '%s\n' GATEWAY_NET_TOOLS=admin GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true >> "$work/gw.env"
fi

echo "== public gateway (deploy/gateway/compose.yml)"
docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" up -d --no-build --wait
identity=""
for _ in $(seq 1 30); do
    identity="$(curl -sS --fail --cacert "$work/ca.pem" "$gw_url/v1/node/identity" 2>/dev/null)" && break
    sleep 1
done
[ -n "$identity" ] && pass "gateway node port answers over verified https" || fail "gateway node port over https"
code="$(curl -s -o /dev/null -w '%{http_code}' "http://$host_ip:$node_port/v1/node/identity" || true)"
[ "$code" != "200" ] && pass "gateway node port refuses plain http (got $code)" || fail "node port served plain http"
code="$(curl -s -o /dev/null -w '%{http_code}' "https://$host_ip:$node_port/v1/node/identity" || true)"
[ "$code" = "000" ] && pass "unknown CA is rejected by the client" || fail "client accepted an unknown CA"
# Out-of-band key, the way an operator hands it over.
pubkey="$(docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" \
    exec -T gateway cat /pub/gateway_public_key_hex | tr -d '\r\n')"
[[ "$pubkey" =~ ^[0-9a-f]{64}$ ]] && pass "gateway published its public key" || fail "gateway public key"

echo "== peer node through setup.sh"
cp -r "$repo/deploy/peer-node" "$pn_dir"
rm -rf "$pn_dir/.env" "$pn_dir/secrets" "$pn_dir/gateway"
printf '%s\n' "$enroll" > "$work/token"
base=(--gateway-url "$gw_url" --gateway-id tls-test-gateway --token-file "$work/token"
    --ca-file "$work/ca.pem" --name tls-test-node --models mock-model:1b --image "p2p-ai/node:$lang"
    --compose-file compose.tls-test.yml -y)
# The gateway is on this host's Docker bridge address, a private one: the relay may reach it only with the switch.
common=("${base[@]}" --gateway-on-lan)
expect_exit 2 "setup refuses a private gateway address without --gateway-on-lan" \
    "$pn_dir/setup.sh" "${base[@]}" --pubkey "$pubkey" --no-start
expect_exit 2 "setup refuses an http:// gateway" \
    "$pn_dir/setup.sh" "${common[@]}" --gateway-url "http://$host_ip:$node_port" --pubkey "$pubkey" --no-start
expect_exit 4 "setup refuses a public key the gateway does not have" \
    "$pn_dir/setup.sh" "${common[@]}" --pubkey "$(printf '0%.0s' $(seq 64))" --no-start
expect_exit 4 "setup refuses a wrong certificate pin" \
    "$pn_dir/setup.sh" "${common[@]}" --pubkey "$pubkey" --pin "$(printf 'f%.0s' $(seq 64))" --no-start
expect_exit 1 "setup refuses the token as an argument" \
    "$pn_dir/setup.sh" "${common[@]}" --pubkey "$pubkey" --token "$enroll"
sandbox_args=()
[ "$sandbox" -eq 1 ] && sandbox_args=(--sandbox base --sandbox-image p2p-ai/sandbox:dev)
[ "$multi" -eq 1 ] && sandbox_args=(--sandbox "dev-core-debian12,dev-core-ubi9,dev-core-ubuntu2604")
if [ "$web" -eq 1 ]; then
    sandbox_args+=(--web "$web_mode")
    if [ -n "$web_ca" ]; then
        # TEST ONLY: a network that re-signs outbound TLS (the cloud container) needs its authority in
        # the runner's trusted set to fetch any https page. Verification stays on; nothing else changes.
        cp "$web_ca" "$work/web-ca.pem"
        chmod 644 "$work/web-ca.pem"
        printf '%s\n' "# TEST ONLY (scripts/peer-node-tls-test.sh, P2P_TLS_TEST_WEB_CA): extra trusted authority." \
            "services:" "  web:" "    environment:" "      SSL_CERT_FILE: /test-ca/ca.pem" "    volumes:" \
            "      - $work/web-ca.pem:/test-ca/ca.pem:ro" > "$pn_dir/compose.web-ca.test.yml"
        sandbox_args+=(--compose-file compose.web-ca.test.yml)
    fi
fi
expect_exit 0 "setup.sh sets up and starts the peer node" \
    "$pn_dir/setup.sh" "${common[@]}" --pubkey "$pubkey" --pin "$pin" "${sandbox_args[@]}"
[ "$(stat -c %a "$pn_dir/secrets")" = "700" ] && pass "secrets/ is owner-only" || fail "secrets/ mode"
grep -q "$enroll" "$pn_dir/.env" && fail "token leaked into .env" || pass "token is not in .env"
(cd "$pn_dir" && docker compose ps --format '{{.Service}} {{.State}}') | grep -q '^p2p-node running' &&
    pass "p2p-node is running" || fail "p2p-node not running"

# nets SERVICE -- the sorted names of the Compose networks the service's container is attached to.
nets() {
    local id
    id="$(cd "$pn_dir" && docker compose ps -q "$1")"
    [ -n "$id" ] || return 0
    docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$id" | tr ' ' '\n' | sed '/^$/d' | sort | tr '\n' ' '
}
echo "== gateway relay (the node's one way out)"
(cd "$pn_dir" && docker compose ps --format '{{.Service}} {{.State}}') | grep -q '^gateway-relay running' &&
    pass "relay: gateway-relay is running" || fail "relay: gateway-relay is not running"
# SECURITY: the layout is the control (NIST SC-7, CWE-918): the relay alone on the outbound bridge, the Go node
# on internal networks only, no port published, and no host address on the internal bridges.
[ "$(nets gateway-relay)" = "p2p-peer-node_gateway_egress p2p-peer-node_relay_internal " ] &&
    pass "relay: the relay is on relay_internal and gateway_egress" || fail "relay: the relay's networks are: $(nets gateway-relay)"
nodes="p2p-node"
[ "$multi" -eq 1 ] && nodes="p2p-node p2p-node-ubi9 p2p-node-ubuntu2604"
for svc in $nodes; do
    if [ "$lang" = go ]; then
        [ "$(nets "$svc")" = "p2p-peer-node_backend p2p-peer-node_relay_internal " ] &&
            pass "relay: $svc is on internal networks only" || fail "relay: $svc's networks are: $(nets "$svc")"
    else
        # The other languages cannot use the relay: compose.direct-gateway.yml (accepted risk, setup.sh warns).
        case " $(nets "$svc")" in *gateway_egress*) pass "relay: the $lang node $svc uses the direct layout" ;;
            *) fail "relay: the $lang node $svc has no way to the gateway: $(nets "$svc")" ;; esac
    fi
done
for n in backend relay_internal; do
    # SECURITY: Docker: internal + inhibit_ipv4; Podman: internal on rootless Podman (p2p_net_isolated).
    p2p_net_isolated "p2p-peer-node_$n" && pass "relay: $n is internal with no host address" ||
        fail "relay: $n is not internal without a host address on $P2P_CTR"
done
ports="$(docker inspect -f '{{len .HostConfig.PortBindings}}' "$(cd "$pn_dir" && docker compose ps -q gateway-relay)" 2>/dev/null || echo x)"
[ "$ports" = "0" ] && pass "relay: the relay publishes no port" || fail "relay: the relay publishes ports ($ports)"
# From where the node sits: the relay opens a tunnel to the gateway's node port only, and the network itself has no
# way to the gateway, the host or the internet (CWE-441). The probe runs with the node image's Python, hardened.
if docker run --rm --network p2p-peer-node_relay_internal --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    --entrypoint python p2p-ai/node:dev -c '
import socket, sys
gw, refused = sys.argv[1], sys.argv[2].split(",")
def ask(target):
    try:
        s = socket.create_connection(("gateway-relay", 3128), timeout=5)
        s.sendall(("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n" % (target, target)).encode())
        line = s.recv(256).split(b"\r\n")[0].decode("ascii", "replace")
        s.close()
        return int(line.split()[1]) if line.startswith("HTTP/") else -1
    except (OSError, ValueError, IndexError):
        return -1
def direct(target):
    host, port = target.rsplit(":", 1)
    try:
        socket.create_connection((host, int(port)), timeout=3).close()
        return True
    except OSError:
        return False
bad = 0
for t, want in [(gw, 200)] + [(t, 403) for t in refused]:
    got = ask(t)
    bad += got != want
    print("  CONNECT %s -> %s (want %s)" % (t, got, want))
for t in [gw] + refused:
    if direct(t):
        bad += 1
        print("  direct connection to %s from relay_internal WORKED" % t)
sys.exit(1 if bad else 0)
' "$host_ip:$node_port" "$host_ip:$api_port,$host_ip:22,1.1.1.1:443,169.254.169.254:80,example.org:443" >"$work/relay.log" 2>&1; then
    pass "relay: tunnels to the gateway only; no direct way out of relay_internal"
else
    fail "relay: probe from relay_internal"
fi
sed 's/^/    /' "$work/relay.log"
if [ "$multi" -eq 1 ]; then
    for svc in p2p-node sandbox p2p-node-ubi9 sandbox-ubi9 p2p-node-ubuntu2604 sandbox-ubuntu2604; do
        (cd "$pn_dir" && docker compose ps --format '{{.Service}} {{.State}}') | grep -q "^$svc running" &&
            pass "multi-OS: $svc is running" || fail "multi-OS: $svc is not running"
    done
    for svc in sandbox sandbox-ubi9 sandbox-ubuntu2604; do
        nets="$(cd "$pn_dir" && docker compose exec -T "$svc" python3 -c "import os; print(' '.join(sorted(os.listdir('/sys/class/net'))))" 2>/dev/null | tr -d '\r')"
        [ "$nets" = "lo" ] && pass "multi-OS: $svc has only loopback" || fail "multi-OS: $svc sees network interfaces: $nets"
    done
    # Every pair attaches as its own node: three names, three peer ids (one identity key each).
    attached=""
    for _ in $(seq 1 40); do
        attached="$(curl -sS --fail --cacert "$work/ca.pem" -H "Authorization: Bearer $admin_key" \
            "https://$host_ip:$api_port/v1/admin/nodes/attached" 2>/dev/null || true)"
        [ "$(printf '%s' "$attached" | grep -o '"node_name"' | wc -l)" -ge 3 ] && break
        sleep 1
    done
    printf '%s' "$attached" | python3 -I -c '
import json, sys
d = json.load(sys.stdin)
nodes = d.get("data", d.get("nodes", d)) if isinstance(d, dict) else d
names = sorted(n["node_name"].rsplit("-", 1)[0] for n in nodes)
ids = {n.get("peer_id") for n in nodes}
want = ["tls-test-node-debian12", "tls-test-node-ubi9", "tls-test-node-ubuntu2604"]
sys.exit(0 if names == want and len(ids) == 3 and None not in ids else 1)' &&
        pass "multi-OS: the gateway lists three nodes, three names, three peer ids" ||
        fail "multi-OS: attached nodes are not the expected three: $attached"
fi
if [ "$sandbox" -eq 1 ] && [ "$multi" -eq 0 ]; then
    (cd "$pn_dir" && docker compose ps --format '{{.Service}} {{.State}}') | grep -q '^sandbox running' &&
        pass "the sandbox runner is running" || fail "the sandbox runner is not running"
    # SECURITY: the runner must have no network interface but loopback (NIST SC-7).
    nets="$(cd "$pn_dir" && docker compose exec -T sandbox python3 -c "import os; print(' '.join(sorted(os.listdir('/sys/class/net'))))" 2>/dev/null | tr -d '\r')"
    [ "$nets" = "lo" ] && pass "the sandbox runner has only loopback" || fail "the sandbox runner sees network interfaces: $nets"
fi

if [ "$web" -eq 1 ]; then
    for svc in egress web; do
        (cd "$pn_dir" && docker compose ps --format '{{.Service}} {{.State}}') | grep -q "^$svc running" &&
            pass "web: $svc is running" || fail "web: $svc is not running"
    done
    # SECURITY: the layout is the control (NIST SC-7, CWE-918): the runner only on the internal network,
    # the proxy the one container with a way out, the node on neither, and no port published.
    [ "$(nets web)" = "p2p-peer-node_web_internal " ] && pass "web: the runner is only on the internal network" ||
        fail "web: the runner's networks are: $(nets web)"
    [ "$(nets egress)" = "p2p-peer-node_web_internal p2p-peer-node_web_out " ] && pass "web: the proxy is on the internal network and its own way out" ||
        fail "web: the proxy's networks are: $(nets egress)"
    case " $(nets p2p-node)" in *web_*) fail "web: the node joined a web network: $(nets p2p-node)" ;; *) pass "web: the node joins neither web network" ;; esac
    internal="$(docker network inspect -f '{{.Internal}}' p2p-peer-node_web_internal 2>/dev/null || true)"
    [ "$internal" = "true" ] && pass "web: web_internal is an internal network" || fail "web: web_internal is not internal ($internal)"
    for svc in egress web; do
        ports="$(docker inspect -f '{{len .HostConfig.PortBindings}}' "$(cd "$pn_dir" && docker compose ps -q "$svc")" 2>/dev/null || echo x)"
        [ "$ports" = "0" ] && pass "web: $svc publishes no port" || fail "web: $svc publishes ports ($ports)"
    done
fi

if [ "$multi" -eq 0 ]; then
echo "== smoke over https (approval on)"
# smoke.py uses Python's default TLS context, which honours SSL_CERT_FILE: the test CA, verified.
if docker run --rm --network host --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    -v "$work/ca.pem:/ca.pem:ro" -e SSL_CERT_FILE=/ca.pem \
    -e SMOKE_GATEWAY="https://$host_ip:$api_port" -e GATEWAY_ADMIN_KEY="$admin_key" \
    -e SMOKE_MODEL=mock-model:1b -e SMOKE_NODE_NAME=tls-test-node -e SMOKE_NODE_APPROVAL=true -e SMOKE_SANDBOX="$sandbox" \
    p2p-ai/node:dev python smoke.py > "$work/smoke.log" 2>&1; then
    pass "smoke.py over https: $(grep -c '^PASS' "$work/smoke.log") checks"
else
    fail "smoke.py over https"
fi
sed 's/^/    /' "$work/smoke.log"
fi

if [ "$web" -eq 1 ]; then
echo "== web_fetch over https through the volunteer's web runner and proxy"
# smoke.py approved the node and, as its last check, revoked that approval again: approve it once more
# (the operator's step) so it may serve web_fetch. smoke_web.py makes its own throw-away keys.
peer_id="$(curl -sS --fail --cacert "$work/ca.pem" -H "Authorization: Bearer $admin_key" \
    "https://$host_ip:$api_port/v1/admin/nodes/attached" | grep -Eo '"peer_id"[[:space:]]*:[[:space:]]*"[0-9a-f]{40}"' |
    grep -Eo '[0-9a-f]{40}' | head -n 1 || true)"
code="$(curl -sS -o /dev/null -w '%{http_code}' --cacert "$work/ca.pem" -H "Authorization: Bearer $admin_key" \
    -H 'Content-Type: application/json' -d "{\"peer_id\": \"$peer_id\", \"max_vram_gb\": 0, \"max_ram_gb\": 3, \"max_cpu_cores\": 1}" \
    "https://$host_ip:$api_port/v1/admin/nodes/approve" || true)"
[ -n "$peer_id" ] && [ "$code" = "200" ] && pass "web: the node is approved again" || fail "web: approving the node again (HTTP $code)"
# Mode open: a public name for this host's own bridge address (where the gateway's ports are published)
# must come back "refused" from the volunteer's proxy: the LAN and the host stay out of reach.
private_url=""
[ "$web_mode" = "open" ] && private_url="${SMOKE_WEB_PRIVATE_URL:-https://$host_ip.nip.io/}"
if docker run --rm --network host --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    -v "$work/ca.pem:/ca.pem:ro" -e SSL_CERT_FILE=/ca.pem \
    -e SMOKE_GATEWAY="https://$host_ip:$api_port" -e GATEWAY_ADMIN_KEY="$admin_key" \
    -e SMOKE_NET_TOOLS=admin -e SMOKE_EGRESS_MODE="$web_mode" -e SMOKE_WEB_PRIVATE_URL="$private_url" \
    -e SMOKE_WEB_ALLOWED_URL="${SMOKE_WEB_ALLOWED_URL:-https://docs.python.org/3/}" \
    -e SMOKE_WEB_UNLISTED_URL="${SMOKE_WEB_UNLISTED_URL:-https://example.com/}" \
    p2p-ai/node:dev python smoke_web.py > "$work/smoke_web.log" 2>&1; then
    pass "smoke_web.py over https: $(grep -c '^PASS' "$work/smoke_web.log") checks"
else
    fail "smoke_web.py over https"
fi
sed 's/^/    /' "$work/smoke_web.log"
# The proxy logs host names only; the volunteer can read what was fetched through their connection.
(cd "$pn_dir" && docker compose logs --no-log-prefix egress 2>&1 | tail -n 6 | sed 's/^/    egress: /')
fi

echo "== wrong token is refused"
(cd "$pn_dir" && docker compose stop p2p-node >/dev/null 2>&1)
printf '%s\n' "wrong-token-$(rand)" > "$pn_dir/secrets/enroll_token"
(cd "$pn_dir" && docker compose up -d --no-build p2p-node >/dev/null 2>&1)
sleep 8
docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" logs gateway 2>&1 |
    grep -q 'hello refused (bad enrollment token)' && pass "gateway refuses a node with the wrong token" ||
    fail "no refusal logged for the wrong token"

echo
if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; fi
[ "$fails" -eq 0 ]
