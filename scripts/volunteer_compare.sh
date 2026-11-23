#!/usr/bin/env bash
# volunteer_compare.sh -- compare today's volunteer layout with the all-in-one stack on one Linux host.
#
# Purpose: the comparison runs of the all-in-one design (docs/features/volunteer-all-in-one.md): the same
# measurements, by the same code (scripts/volunteer_compare.py), for three layouts with the test-only mock Ollama:
#   A  today:      deploy/gateway (TLS, approval on) + deploy/peer-node (setup.sh, sandbox) as two projects;
#                  since 2026-11-12 the peer node also reaches its gateway only through a gateway relay
#                  (--gateway-on-lan for the same reason as B), so A gets the same relay probe as B
#   B  new node:   the same deploy/gateway + the all-in-one node in remote mode (deploy/volunteer --gateway-url),
#                  whose node reaches the gateway only through the gateway relay; --gateway-on-lan, because the
#                  test gateway listens on the Docker bridge's private address
#   C  new stack:  the all-in-one stack with its own gateway (deploy/volunteer, the default mode)
# For each layout it records: setup time, attach and ready time, sequential and concurrent chat latency and
# throughput, code-job latency, container count, memory in use, published ports, and an isolation probe on
# every network the node container joins. It writes A.json, B.json, C.json, resources.json and compare.md.
# The mock Ollama answers at once, so latency here is the plumbing (gateway, node, TLS, sockets), not a model.
# Documentation: docs/commands/volunteer-compare.md.
#
# Synopsis: scripts/volunteer_compare.sh --replace [--out DIR] [--layouts A,B,C] [--seq N] [--duration S]
#   --replace    required: replaces deploy/volunteer's setup and removes the p2p-volunteer, p2p-peer-node and
#                p2p-cmp-gw projects (test machines only)
#   --out DIR    where the reports go (default: a new temporary folder, printed at the end)
#   --layouts    which layouts, in order (default A,B,C)
#   --seq N      sequential chats per layout (default 20); --duration S concurrent seconds (default 20)
# Needs: Linux Docker Engine (the gateway of A and B is published on the default bridge's address, which
# Docker Desktop does not route to the host), Compose 2.24+, python3, openssl, and the images built (see
# docs/commands/volunteer-compare.md; it never builds).
#
# Security: secrets for the test gateway come from openssl rand into a private mktemp folder and reach the
# gateway as an env file and setup scripts as a token file, never as arguments (CWE-214); they are deleted on exit
# (CWE-459). TLS verification stays on everywhere: a test CA with strict extensions and a certificate pin
# (CWE-295). The test gateway's ports are published on the bridge address only, not on every interface. The
# reports carry statuses, counts and times only, never a key (CWE-532).
# Exit codes: 0 every layout measured, 1 a layout failed to start or measure, 2 usage or a missing tool.
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
vol="$repo/deploy/volunteer"
model="mock-model:1b"
replace=0 out="" layouts="A,B,C" seq=20 duration=20
while [ $# -gt 0 ]; do
    case "$1" in
        --replace) replace=1; shift ;;
        --out) [ $# -ge 2 ] || exit 2; out="$2"; shift 2 ;;
        --layouts) [ $# -ge 2 ] || exit 2; layouts="$2"; shift 2 ;;
        --seq) [ $# -ge 2 ] || exit 2; seq="$2"; shift 2 ;;
        --duration) [ $# -ge 2 ] || exit 2; duration="$2"; shift 2 ;;
        -h | --help) sed -n '2,31p' "$0"; exit 0 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done
[ "$replace" = 1 ] || { echo "this test replaces deploy/volunteer's setup; run it on a test machine with --replace" >&2; exit 2; }
[[ "$layouts" =~ ^[ABC](,[ABC]){0,2}$ ]] || { echo "--layouts: A, B, C, comma-separated" >&2; exit 2; }
[[ "$seq" =~ ^[0-9]{1,3}$ ]] && [[ "$duration" =~ ^[0-9]{1,3}$ ]] || { echo "--seq and --duration: 0-999" >&2; exit 2; }
for tool in docker python3 openssl; do command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 2; }; done

work="$(mktemp -d)"
chmod 711 "$work"
[ -n "$out" ] || out="$(mktemp -d)"
mkdir -p "$out"
gw_project=p2p-cmp-gw
pn_dir="$work/peer-node"
fails=0

# Remove every container, network and volume of a Compose project by its label (works without its files).
remove_project() {
    local ids
    ids="$(docker ps -aq --filter "label=com.docker.compose.project=$1")"; [ -z "$ids" ] || docker rm -f $ids >/dev/null
    ids="$(docker network ls -q --filter "label=com.docker.compose.project=$1")"; [ -z "$ids" ] || docker network rm $ids >/dev/null
    ids="$(docker volume ls -q --filter "label=com.docker.compose.project=$1")"; [ -z "$ids" ] || docker volume rm $ids >/dev/null
}
# save_logs PROJECT LABEL: keep the last 2000 log lines of every container of a project in $out/logs, so a failed
# measurement can be explained afterwards (the containers are removed right after). Container logs of the gateway
# and the node hold ids, statuses and times, never a key or a prompt (CWE-532); the HistoryTest recorder blanks
# private addresses when it archives them.
save_logs() {
    local c svc
    mkdir -p "$out/logs"
    for c in $(docker ps -aq --filter "label=com.docker.compose.project=$1"); do
        svc="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}' "$c" 2>/dev/null || echo unknown)"
        [[ "$svc" =~ ^[a-z0-9_-]{1,64}$ ]] || svc=unknown
        docker logs --timestamps --tail 2000 "$c" >"$out/logs/$2-$svc.log" 2>&1 || true
    done
}
cleanup() {
    save_logs "$gw_project" shared-gateway >/dev/null 2>&1 || true
    for p in p2p-volunteer p2p-peer-node "$gw_project"; do remove_project "$p" >/dev/null 2>&1 || true; done
    # SECURITY: generated secrets and certificates do not outlive the run (CWE-459).
    rm -rf "$vol/secrets" "$vol/tls" "$vol/gateway" "$vol/.env" "$work"
}
trap cleanup EXIT
for p in p2p-volunteer p2p-peer-node "$gw_project"; do remove_project "$p"; done
rm -rf "$vol/secrets" "$vol/tls" "$vol/gateway" "$vol/.env"

echo "== versions"
docker version --format "$P2P_CTR engine {{.Server.Version}}" 2>/dev/null || docker version --format "$P2P_CTR {{.Client.Version}}"
docker compose version --short | sed 's/^/compose /'
git -C "$repo" rev-parse --short HEAD 2>/dev/null | sed 's/^/commit /' || true

# resources LAYOUT PROJECT...: container count, memory in use (MiB) and published ports of the projects.
resources() {
    local layout="$1"; shift
    local ids="" p
    for p in "$@"; do ids="$ids $(docker ps -q --filter "label=com.docker.compose.project=$p")"; done
    # shellcheck disable=SC2086
    python3 - "$layout" "$out/resources.json" $ids <<'PY'
import json, os, subprocess, sys
# SECURITY: P2P_CTR is set by container-engine.sh from an allow-list; anything else falls back to docker (CWE-78).
ctr = os.environ.get("P2P_CTR") if os.environ.get("P2P_CTR") in ("docker", "podman") else "docker"
layout, path, ids = sys.argv[1], sys.argv[2], sys.argv[3:]
def mib(s):
    s = s.strip().split("/")[0].strip()
    for unit, f in (("GiB", 1024), ("MiB", 1), ("KiB", 1 / 1024), ("B", 1 / 1048576)):
        if s.endswith(unit):
            return float(s[: -len(unit)]) * f
    return 0.0
mem, ports, names = 0.0, 0, []
if ids:
    for ln in subprocess.run([ctr, "stats", "--no-stream", "--format", "{{.Name}}\t{{.MemUsage}}"] + ids,
                             capture_output=True, text=True, check=True).stdout.splitlines():
        name, use = ln.split("\t", 1)
        names.append(name)
        mem += mib(use)
    for i in ids:
        pb = subprocess.run([ctr, "inspect", "-f", "{{json .HostConfig.PortBindings}}", i],
                            capture_output=True, text=True, check=True).stdout.strip()
        ports += len(json.loads(pb) or {})
try:
    doc = json.load(open(path))
except (OSError, ValueError):
    doc = {}
doc.setdefault(layout, {}).update({"containers": len(ids), "memory_mib": round(mem, 1), "published_ports": ports,
                                   "names": sorted(names)})
json.dump(doc, open(path, "w"), indent=1, sort_keys=True)
PY
}

# isolation LAYOUT CONTAINER: run the isolation probe on every network the container joins; record verdicts.
isolation() {
    local layout="$1" cid="$2" net verdict
    for net in $(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$cid"); do
        # The probe exits 1 on a finding, which is data here, so its exit code is not used (pipefail).
        docker run --rm --network "$net" -v "$vol/isolation_probe.py:/probe/isolation_probe.py:ro" \
            -e PROBE_NAME=cmp --entrypoint python p2p-ai/ollama-guard:dev /probe/isolation_probe.py \
            >"$work/probe.out" 2>/dev/null || true
        verdict="$(python3 -c 'import json,sys; s=[json.loads(l) for l in open(sys.argv[1]) if l.strip()][-1]; print(s.get("verdict"), s.get("failed"))' "$work/probe.out" 2>/dev/null || echo "error -")"
        echo "  $layout node network ${net#*_}: $verdict"
        # The failed checks are kept by name (check, target, how it failed), so a reader can tell a wanted way
        # out (the public internet a remote node needs) from an unwanted one (the host or the LAN).
        python3 - "$out/isolation.json" "$layout" "${net#*_}" "$verdict" "$work/probe.out" <<'PY'
import json, sys
path, layout, net, verdict, probe = sys.argv[1:6]
try:
    doc = json.load(open(path))
except (OSError, ValueError):
    doc = {}
v, failed = (verdict.split() + ["-"])[:2]
names = []
try:
    for line in open(probe):
        r = json.loads(line) if line.strip() else {}
        if r.get("ok") is False:
            names.append("%s %s %s" % (r.get("check"), r.get("target"), r.get("detail")))
except (OSError, ValueError):
    pass
doc.setdefault(layout, {})[net] = {"verdict": v, "failed_checks": failed, "failed": names}
json.dump(doc, open(path, "w"), indent=1, sort_keys=True)
PY
    done
}

# relay_probe LAYOUT NETWORK ALLOWED REFUSED: from where the node sits, ask the gateway relay for tunnels. The
# gateway address (ALLOWED) must open (200); every other address (REFUSED: the host's other ports, a public
# site, cloud metadata) must be refused, so the relay is no way to the host, the LAN or the internet.
# Results go to relay.json; a wrong answer counts as a failure of the layout (NIST SC-7, CWE-441).
relay_probe() {
    local layout="$1" net="$2" allowed="$3" refused="$4"
    docker run --rm --network "$net" --read-only --cap-drop ALL --security-opt no-new-privileges \
        --entrypoint python p2p-ai/ollama-guard:dev -c '
import json, socket, sys
def ask(target):
    try:
        s = socket.create_connection(("gateway-relay", 3128), timeout=5)
        s.sendall(("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n" % (target, target)).encode())
        line = s.recv(256).split(b"\r\n")[0].decode("ascii", "replace")
        s.close()
        return int(line.split()[1]) if line.startswith("HTTP/") else -1
    except (OSError, ValueError, IndexError):
        return -1
bad = 0
for want, targets in ((200, sys.argv[1]), (403, sys.argv[2])):
    for t in [x for x in targets.split(",") if x]:
        got = ask(t)
        bad += got != want
        print(json.dumps({"target": t, "want": want, "status": got, "ok": got == want}))
print(json.dumps({"verdict": "refuses_others" if bad == 0 else "WRONG", "failed": bad}))
' "$allowed" "$refused" >"$work/relay.out" 2>&1 || true
    python3 - "$out/relay.json" "$layout" "$work/relay.out" <<'PY'
import json, sys
path, layout, probe = sys.argv[1:4]
rows = []
for line in open(probe):
    try:
        rows.append(json.loads(line))
    except ValueError:
        rows.append({"error": line.strip()[:200]})
try:
    doc = json.load(open(path))
except (OSError, ValueError):
    doc = {}
doc[layout] = rows
json.dump(doc, open(path, "w"), indent=1, sort_keys=True)
for r in rows:
    if "target" in r:
        print("  %s relay CONNECT %s -> %s (want %s)" % (layout, r["target"], r["status"], r["want"]))
summary = rows[-1] if rows else {}
print("  %s relay: %s" % (layout, summary.get("verdict", "error")))
sys.exit(0 if summary.get("verdict") == "refuses_others" else 1)
PY
}

measure() {  # measure LAYOUT GATEWAY_URL CA ADMIN_KEY_FILE [extra args]
    local layout="$1" url="$2" ca="$3" keyf="$4"; shift 4
    if python3 "$repo/scripts/volunteer_compare.py" --layout "$layout" --gateway "$url" --ca "$ca" \
        --admin-key-file "$keyf" --model "$model" --seq "$seq" --duration "$duration" --runs 5 \
        --out "$out/$layout.json" "$@"; then :; else echo "FAIL layout $layout was not measured"; fails=$((fails + 1)); fi
}

# now / since T0: wall-clock seconds as a decimal, without bc (not installed everywhere).
now() { python3 -c 'import time; print(time.time())'; }
since() { python3 -c 'import sys, time; print(round(time.time() - float(sys.argv[1]), 2))' "$1"; }

setup_time() {  # setup_time LAYOUT SECONDS
    python3 - "$out/resources.json" "$1" "$2" <<'PY'
import json, sys
path, layout, secs = sys.argv[1:4]
try:
    doc = json.load(open(path))
except (OSError, ValueError):
    doc = {}
doc.setdefault(layout, {})["setup_s"] = float(secs)
json.dump(doc, open(path, "w"), indent=1, sort_keys=True)
PY
}

# ---- The separate gateway of A and B (deploy/gateway) --------------------------------------------
need_gateway=0; case "$layouts" in *A* | *B*) need_gateway=1 ;; esac
if [ "$need_gateway" = 1 ]; then
    host_ip="$(p2p_net_gateway "$(p2p_default_net)")"
    [[ "$host_ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || { echo "cannot find the Docker bridge address (Linux Docker Engine needed)" >&2; exit 2; }
    api_port=18080 node_port=18090
    mkdir -p "$work/tls"
    # Strict extensions (Python 3.13 VERIFY_X509_STRICT, RFC 5280), as scripts/peer-node-tls-test.sh makes them.
    openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj "/CN=p2p-compare-ca" \
        -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
        -keyout "$work/ca.key" -out "$work/ca.pem" 2>/dev/null
    openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=p2p-compare-gateway" \
        -keyout "$work/tls/gateway.key" -out "$work/gw.csr" 2>/dev/null
    printf '%s\n' "subjectAltName=IP:$host_ip" "basicConstraints=critical,CA:FALSE" "keyUsage=critical,digitalSignature" \
        "extendedKeyUsage=serverAuth" "subjectKeyIdentifier=hash" "authorityKeyIdentifier=keyid" > "$work/ext"
    openssl x509 -req -in "$work/gw.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" -CAcreateserial -days 1 \
        -extfile "$work/ext" -out "$work/tls/gateway.crt" 2>/dev/null
    pin="$(openssl x509 -in "$work/tls/gateway.crt" -outform DER | sha256sum | cut -d' ' -f1)"
    # The gateway (UID 10001) reads its key through the bind mount; the work folder stays private (0711).
    chmod 755 "$work/tls"; chmod 644 "$work/tls/gateway.key" "$work/tls/gateway.crt" "$work/ca.pem"
    openssl rand -hex 24 > "$work/admin_key"; openssl rand -hex 24 > "$work/token"
    cat > "$work/gw.env" <<EOF
GATEWAY_ID=cmp-gateway
GATEWAY_ADMIN_KEY=$(cat "$work/admin_key")
GATEWAY_ENROLL_TOKEN=$(cat "$work/token")
GATEWAY_SIGNING_KEY=$(openssl rand -hex 24)
GATEWAY_TLS_DIR=$work/tls
GATEWAY_API_BIND=$host_ip
GATEWAY_API_PORT=$api_port
GATEWAY_NODE_BIND=$host_ip
GATEWAY_NODE_PORT=$node_port
GATEWAY_EXEC=admin
EOF
    echo "== separate gateway (deploy/gateway, TLS, approval on)"
    docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" up -d --no-build --wait >/dev/null
    pubkey=""
    for _ in $(seq 1 30); do
        pubkey="$(docker compose -p "$gw_project" -f "$repo/deploy/gateway/compose.yml" --env-file "$work/gw.env" \
            exec -T gateway cat /pub/gateway_public_key_hex 2>/dev/null | tr -d '\r\n')" && [ -n "$pubkey" ] && break
        sleep 1
    done
    [[ "$pubkey" =~ ^[0-9a-f]{64}$ ]] || { echo "the separate gateway did not publish its key" >&2; exit 1; }
    gw_api="https://$host_ip:$api_port" gw_node="https://$host_ip:$node_port"
fi

IFS=, read -r -a order <<< "$layouts"
round=0
for layout in "${order[@]}"; do
    round=$((round + 1))
    echo "== layout $layout"
    t0="$(now)"
    case "$layout" in
        A)
            cp -r "$repo/deploy/peer-node" "$pn_dir"
            rm -rf "$pn_dir/.env" "$pn_dir/secrets" "$pn_dir/gateway"
            if "$pn_dir/setup.sh" --gateway-url "$gw_node" --gateway-id cmp-gateway --token-file "$work/token" \
                --ca-file "$work/ca.pem" --pin "$pin" --pubkey "$pubkey" --name cmp-node-a --models "$model" \
                --image p2p-ai/node:go --compose-file compose.tls-test.yml --sandbox base \
                --sandbox-image p2p-ai/sandbox:dev --no-build --gateway-on-lan -y >"$work/setup-A.log" 2>&1; then
                echo "PASS layout A set up (deploy/peer-node/setup.sh)"
            else
                echo "FAIL layout A setup"; sed 's/^/  | /' "$work/setup-A.log"; fails=$((fails + 1)); continue
            fi
            setup_time A "$(since "$t0")"
            measure A "$gw_api" "$work/ca.pem" "$work/admin_key" --approve
            resources A p2p-peer-node "$gw_project"
            isolation A "$(cd "$pn_dir" && docker compose ps -q p2p-node)"
            relay_probe A p2p-peer-node_relay_internal "$host_ip:$node_port" \
                "$host_ip:$api_port,$host_ip:22,1.1.1.1:443,169.254.169.254:80,example.org:443" \
                || { echo "FAIL layout A: the gateway relay opened a tunnel it must refuse"; fails=$((fails + 1)); }
            save_logs p2p-peer-node "A$round"
            (cd "$pn_dir" && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
            remove_project p2p-peer-node
            ;;
        B)
            if bash "$vol/setup.sh" --force --no-build --mock-ollama --models "$model" --linux base --name cmp-node-b \
                --gateway-url "$gw_node" --gateway-id cmp-gateway --pubkey "$pubkey" --token-file "$work/token" \
                --ca-file "$work/ca.pem" --pin "$pin" --gateway-on-lan >"$work/setup-B.log" 2>&1; then
                echo "PASS layout B set up (deploy/volunteer/setup.sh, remote gateway)"
            else
                echo "FAIL layout B setup"; sed 's/^/  | /' "$work/setup-B.log"; fails=$((fails + 1)); continue
            fi
            setup_time B "$(since "$t0")"
            grep -E '^setup: probe-|^setup: internal' "$work/setup-B.log" | sed 's/^/  /'
            measure B "$gw_api" "$work/ca.pem" "$work/admin_key" --approve
            resources B p2p-volunteer "$gw_project"
            isolation B "$(cd "$vol" && docker compose ps -q p2p-node)"
            relay_probe B p2p-volunteer_relay_internal "$host_ip:$node_port" \
                "$host_ip:$api_port,$host_ip:22,1.1.1.1:443,169.254.169.254:80,example.org:443" \
                || { echo "FAIL layout B: the gateway relay opened a tunnel it must refuse"; fails=$((fails + 1)); }
            save_logs p2p-volunteer "$layout$round"
            (cd "$vol" && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
            remove_project p2p-volunteer
            rm -rf "$vol/secrets" "$vol/tls" "$vol/gateway" "$vol/.env"
            ;;
        C)
            if bash "$vol/setup.sh" --force --no-build --mock-ollama --models "$model" --linux base --name cmp-node-c \
                --dev-tools >"$work/setup-C.log" 2>&1; then
                echo "PASS layout C set up (deploy/volunteer/setup.sh, own gateway)"
            else
                echo "FAIL layout C setup"; sed 's/^/  | /' "$work/setup-C.log"; fails=$((fails + 1)); continue
            fi
            setup_time C "$(since "$t0")"
            grep -E '^setup: probe-|^setup: internal' "$work/setup-C.log" | sed 's/^/  /'
            measure C "https://127.0.0.1:8080" "$vol/tls/ca/ca.pem" "$vol/secrets/admin_key"
            resources C p2p-volunteer
            isolation C "$(cd "$vol" && docker compose ps -q p2p-node)"
            save_logs p2p-volunteer "$layout$round"
            (cd "$vol" && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
            remove_project p2p-volunteer
            rm -rf "$vol/secrets" "$vol/tls" "$vol/gateway" "$vol/.env"
            ;;
    esac
done

echo "== summary"
python3 - "$out" "$seq" "$duration" <<'PY'
import json, os, sys
out, seq, dur = sys.argv[1], sys.argv[2], sys.argv[3]
def load(name):
    try:
        return json.load(open(os.path.join(out, name)))
    except (OSError, ValueError):
        return {}
res, iso, relay = load("resources.json"), load("isolation.json"), load("relay.json")
lays = [l for l in "ABC" if os.path.exists(os.path.join(out, l + ".json"))]
rep = {l: load(l + ".json") for l in lays}
def g(d, *ks):
    for k in ks:
        d = d.get(k) if isinstance(d, dict) else None
    return "-" if d is None else d
rows = [
    ("setup time (s)", lambda l: round(g(res, l, "setup_s"), 1) if g(res, l, "setup_s") != "-" else "-"),
    ("node attached after measuring started (s)", lambda l: g(rep[l], "attach_s")),
    ("model listed (s)", lambda l: g(rep[l], "ready_s")),
    ("sequential chat p50 / p95 (ms, n=%s)" % seq, lambda l: "%s / %s" % (g(rep[l], "sequential", "p50_ms"), g(rep[l], "sequential", "p95_ms"))),
    ("sequential errors", lambda l: json.dumps(g(rep[l], "sequential", "errors"))),
    ("concurrent ok requests/s (8 threads, one key each, %s s)" % dur, lambda l: g(rep[l], "concurrent", "ok_rps")),
    ("concurrent p50 / p95 (ms)", lambda l: "%s / %s" % (g(rep[l], "concurrent", "p50_ms"), g(rep[l], "concurrent", "p95_ms"))),
    ("concurrent errors", lambda l: json.dumps(g(rep[l], "concurrent", "errors"))),
    ("code job p50 / p95 (ms, n=5)", lambda l: "%s / %s" % (g(rep[l], "runs", "p50_ms"), g(rep[l], "runs", "p95_ms"))),
    ("containers", lambda l: g(res, l, "containers")),
    ("memory in use (MiB)", lambda l: g(res, l, "memory_mib")),
    ("published ports", lambda l: g(res, l, "published_ports")),
    ("node networks isolated", lambda l: ", ".join("%s %s" % (n, v["verdict"]) for n, v in sorted(g(iso, l).items())) if isinstance(g(iso, l), dict) else "-"),
    ("gateway relay (only the gateway opens)", lambda l: "%s (%d addresses tried)" % (relay[l][-1].get("verdict", "error"), len(relay[l]) - 1) if relay.get(l) else "-"),
]
names = {"A": "A: peer-node + gateway (today)", "B": "B: all-in-one node + gateway", "C": "C: all-in-one, own gateway"}
md = ["| Measure | " + " | ".join(names[l] for l in lays) + " |", "|---|" + "---|" * len(lays)]
for label, fn in rows:
    md.append("| %s | %s |" % (label, " | ".join(str(fn(l)) for l in lays)))
md.append("")
md.append("The Go node asks the gateway to hold its heartbeat until work arrives (instant pickup, NODE-SPEC 3), so a"
          " job starts within milliseconds; a node or gateway without it waits for the next heartbeat"
          " (P2P_NODE_HEARTBEAT_S, 5 s). Sequential chats start at most every 250 ms, under the per-key limit.")
md.append("")
md.append("Error labels carry the gateway's error code. rate_limit_exceeded is the per-key limit (5 a second, burst 10)"
          " or the per-IP limit (20 a second, all client threads share one address); no_capacity means the node refused"
          " for its own limits (60 jobs a minute, 2 at a time, by default). Those are the safety limits working"
          " (CWE-770), not faults; upstream_error, data_loss and 200_no_text are faults.")
md.append("")
md.append("A and B use one separate gateway (deploy/gateway, approval on); C runs its own. All use the mock Ollama, so"
          " the times are the plumbing, not a model. Containers and memory include the gateway. A and B count the shared"
          " gateway; for A and B the gateway's sandbox exec setting is admin, as with C's --dev-tools.")
open(os.path.join(out, "compare.md"), "w").write("\n".join(md) + "\n")
print("\n".join(md))
PY
echo "reports: $out"
if [ "$fails" = 0 ]; then echo "RESULT: pass"; exit 0; fi
echo "RESULT: fail ($fails failed)"
exit 1
