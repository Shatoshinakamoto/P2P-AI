#!/usr/bin/env bash
# bridge_stack.sh - cloud check of the Windows node and its socket bridge (Windows VM release, part 3a), without KVM
# and without Windows: a small Python program stands in for the VM's runner on win_internal, port 7400, and answers
# GET /v1/sandbox/info with a Windows record, as p2psandbox.exe does.
#
# Static part (no container runs):
#   S1-S3  the resolved Compose files (own gateway; remote gateway with compose.windows-remote.yml) give the bridge and
#          the Windows node exactly the networks, mounts, users and settings the design says;
#   S4-S5  the static hardening check passes for both;
#   S6-S8  setup.sh (with the KVM check answered "ok" by a test stand-in for that one docker run): --windows adds the
#          remote overlay only with a remote gateway, and --dev-tools turns on runs for admin keys with --windows.
# Run part (own gateway, mock Ollama, the stand-in runner):
#   R1  the stack starts healthy;  R2  the bridge's socket is 0660, owner 10008, group 10001, in a 0750 folder;
#   R3  the stand-in sees the node's requests, coming from the bridge's address only (its own health check uses
#       /healthz and is not counted); R3b a command from the gateway (its probe job) reaches the stand-in;
#   R4  the gateway lists "bt-windows-<id>" with a Windows sandbox platform and no models, and "bt-<id>" as before;
#   R5  the bridge logs each connection (kind=bridge, target windows:7400, outcome ok);
#   R6  the networks: the bridge on win_internal only, the Windows node on gw_internal only;
#   R7  from win_internal: no name of the stack but the bridge's and the VM's resolves, and no TCP port of the bridge
#       answers (it listens on nothing);
#   R8  the running hardening check passes;
#   R9  with the stand-in stopped, the gateway drops the Windows node's sandbox (the node re-checks every 30 s).
# Scratch harness (archived in HistoryTest). It writes only into a scratch copy of deploy/volunteer.
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
REPO=/home/user/P2P-AI
work="$S/bridge/work"; rm -rf "$work"; mkdir -p "$work/deploy" "$work/bin"
pass=0 fail=0
ok() { pass=$((pass+1)); echo "PASS $*"; }
bad() { fail=$((fail+1)); echo "FAIL $*"; }
P=bstest
fresh_copy() { rm -rf "$work/deploy/volunteer"; cp -r "$REPO/deploy/volunteer" "$work/deploy/volunteer"; }

# The KVM check stand-in: every docker command goes to the real docker, except the one throw-away container that
# setup.sh starts with /dev/kvm (this cloud machine has none); that one answers "ok". TEST ONLY.
cat > "$work/bin/docker" <<'SH'
#!/bin/sh
case "$*" in *"--device /dev/kvm"*) echo ok; exit 0 ;; esac
exec /usr/bin/docker "$@"
SH
chmod 755 "$work/bin/docker"

echo "== Static part =="
fresh_copy; cd "$work/deploy/volunteer"
printf '%s\n' P2P_NODE_NAME=bt P2P_GATEWAY_NODE_URL=https://gateway:8090 P2P_GATEWAY_ID=gw-test P2P_NODE_MODELS=m \
  P2P_WINDOWS_RAM_GB=4 P2P_WINDOWS_CPUS=2 P2P_WINDOWS_MEM_LIMIT_GB=6 P2P_PROBE_WINDOWS_PASS=windows:8006 \
  P2P_RELAY_TARGETS=gw.example.org:8090 > static.env
mkdir -m 700 secrets; for f in windows_password enroll_token admin_key signing_key; do echo x > "secrets/$f"; done
L="-f compose.yml -f compose.mock-ollama.yml -f compose.windows.yml"
R="-f compose.yml -f compose.remote-gateway.yml -f compose.mock-ollama.yml -f compose.windows.yml -f compose.windows-remote.yml"
docker compose -p $P --env-file static.env $L --profile gateway --profile windows config --format json > local.json 2> local.err \
  && ok "S1 own gateway + Windows resolves" || bad "S1 $(tail -2 local.err)"
docker compose -p $P --env-file static.env $R --profile windows config --format json > remote.json 2> remote.err \
  && ok "S2 remote gateway + Windows resolves" || bad "S2 $(tail -2 remote.err)"
python3 -I - local.json remote.json <<'PY' && ok "S3 resolved settings as designed" || bad "S3 resolved settings"
import json, sys
loc, rem = (json.load(open(p)) for p in sys.argv[1:3])
errs = []
def want(cond, msg):
    if not cond: errs.append(msg)
for label, c in (("local", loc), ("remote", rem)):
    s = c["services"]
    b, n = s["windows-bridge"], s["p2p-node-windows"]
    be = b["environment"]
    want(be.get("P2P_EGRESS_MODE") == "socket" and be.get("P2P_EGRESS_SOCKET_TARGET") == "windows:7400", f"{label}: bridge mode and target")
    want(be.get("P2P_EGRESS_SOCKET") == "/run/p2p-windows/sandbox.sock", f"{label}: bridge socket path")
    want(b.get("user") == "10008:10001", f"{label}: bridge user")
    want(list(b.get("networks", {})) == ["win_internal"], f"{label}: bridge on win_internal only")
    want("ports" not in b and "expose" not in b, f"{label}: bridge publishes nothing")
    want([(v["type"], v["source"], v["target"]) for v in b.get("volumes", [])] == [("volume", "windows_sock", "/run/p2p-windows")], f"{label}: bridge mounts only windows_sock")
    want(b.get("cap_drop") == ["ALL"] and not b.get("cap_add") and b.get("read_only") is True, f"{label}: bridge hardening")
    want(b.get("profiles") == ["windows"] and n.get("profiles") == ["windows"], f"{label}: profile windows")
    ne = n["environment"]
    want(ne.get("P2P_NODE_NAME") == "bt-windows", f"{label}: node name ends in -windows")
    want(ne.get("P2P_NODE_SANDBOX_SOCKET") == "/run/p2p-windows/sandbox.sock", f"{label}: node sandbox socket")
    want(ne.get("P2P_NODE_GPUS") == "" and ne.get("P2P_NODE_RAM_GB") == "4" and ne.get("P2P_NODE_CPU_CORES") == "2", f"{label}: node hardware claims are the VM's")
    want(ne.get("P2P_NODE_ENROLL_TOKEN_FILE") == "/run/secrets/enroll_token" and "P2P_NODE_ENROLL_TOKEN" not in ne, f"{label}: token as a secret")
    vols = {v["target"]: v for v in n.get("volumes", [])}
    want(sorted(vols) == ["/data", "/gateway", "/keys", "/run/p2p-windows"], f"{label}: node mounts {sorted(vols)}")
    want(vols["/run/p2p-windows"].get("source") == "windows_sock" and vols["/run/p2p-windows"].get("read_only") is True, f"{label}: socket folder read-only")
    want(vols["/data"].get("source") == "node_windows_data", f"{label}: own identity volume")
    want(vols["/gateway"].get("read_only") is True and vols["/keys"].get("read_only") is True, f"{label}: key folders read-only")
    want(n.get("cap_drop") == ["ALL"] and n.get("read_only") is True and "ports" not in n, f"{label}: node hardening")
    nets = sorted(n.get("networks", {}))
    want("win_internal" not in nets and "backend" not in nets, f"{label}: node never on win_internal or backend")
    want(n.get("depends_on", {}).get("windows-bridge", {}).get("condition") == "service_healthy", f"{label}: node waits for the bridge")
    v = c["volumes"]["windows_sock"]
    want(v.get("driver_opts", {}).get("o") == "size=1m,uid=10008,gid=10001,mode=0750" and v["driver_opts"].get("type") == "tmpfs", f"{label}: socket volume on tmpfs, 10008:10001 0750")
    for name, svc in s.items():
        if name not in ("windows", "windows-bridge") and "win_internal" in svc.get("networks", {}):
            errs.append(f"{label}: {name} is on win_internal")
ln, rn = loc["services"]["p2p-node-windows"], rem["services"]["p2p-node-windows"]
want(sorted(ln["networks"]) == ["gw_internal"], "local: node on gw_internal only")
want("P2P_NODE_GATEWAY_PROXY" not in ln["environment"], "local: no relay")
want(sorted(rn["networks"]) == ["gw_internal", "relay_internal"], "remote: node on gw_internal and relay_internal")
want(rn["environment"].get("P2P_NODE_GATEWAY_PROXY") == "http://gateway-relay:3128", "remote: relay proxy")
want(rn.get("depends_on", {}).get("gateway-relay", {}).get("condition") == "service_healthy", "remote: waits for the relay")
for e in errs: print("  -", e)
print("resolved:", "ok" if not errs else f"{len(errs)} problem(s)")
sys.exit(1 if errs else 0)
PY
hs=$(python3 -I "$REPO/scripts/compose-hardening-check.py" $L --profile gateway --profile windows --env-file static.env 2>&1 | tail -1)
echo "static hardening (own gateway): $hs"; printf '%s' "$hs" | grep -q " 0 failed" && ok "S4 static hardening check, own gateway" || bad "S4 $hs"
hs=$(python3 -I "$REPO/scripts/compose-hardening-check.py" $R --profile windows --env-file static.env 2>&1 | tail -1)
echo "static hardening (remote gateway): $hs"; printf '%s' "$hs" | grep -q " 0 failed" && ok "S5 static hardening check, remote gateway" || bad "S5 $hs"

envval() { sed -n "s/^$1=//p" .env | tail -1; }
key="$(printf '%064d' 0 | tr 0 b)"; printf 'tok-0123456789abcdef\n' > "$work/token"
fresh_copy; cd "$work/deploy/volunteer"
if PATH="$work/bin:$PATH" bash setup.sh --no-start --no-build --mock-ollama --models mock-model:1b --linux off --windows --dev-tools > "$work/s6.log" 2>&1; then
  cf=$(envval COMPOSE_FILE); ex=$(envval GATEWAY_EXEC); pr=$(envval COMPOSE_PROFILES)
  echo "  own gateway: COMPOSE_FILE=$cf COMPOSE_PROFILES=$pr GATEWAY_EXEC=$ex"
  case ":$cf:" in *":compose.windows.yml:"*) w=1 ;; *) w=0 ;; esac
  case ":$cf:" in *"windows-remote"*) r=1 ;; *) r=0 ;; esac
  [ "$w$r" = 10 ] && [ "$ex" = admin ] && case ",$pr," in *",windows,"*) true ;; *) false ;; esac \
    && ok "S6 setup --windows --dev-tools (own gateway): Windows file, no remote overlay, runs for admin keys" || bad "S6 own gateway .env"
else bad "S6 setup exited $? ($(tail -1 "$work/s6.log"))"; fi
fresh_copy; cd "$work/deploy/volunteer"
if PATH="$work/bin:$PATH" bash setup.sh --no-start --no-build --mock-ollama --models mock-model:1b --linux off --windows \
     --gateway-url https://gw.example.org:8090 --gateway-id gw-remote --pubkey "$key" --token-file "$work/token" > "$work/s7.log" 2>&1; then
  cf=$(envval COMPOSE_FILE); echo "  remote gateway: COMPOSE_FILE=$cf"
  [ "$cf" = "compose.yml:compose.remote-gateway.yml:compose.mock-ollama.yml:compose.windows.yml:compose.windows-remote.yml" ] \
    && ok "S7 setup --windows with a remote gateway lists compose.windows-remote.yml after compose.windows.yml" || bad "S7 COMPOSE_FILE $cf"
else bad "S7 setup exited $? ($(tail -1 "$work/s7.log"))"; fi
fresh_copy; cd "$work/deploy/volunteer"
if bash setup.sh --no-start --no-build --mock-ollama --models mock-model:1b --linux off --dev-tools > "$work/s8.log" 2>&1; then
  ex=$(envval GATEWAY_EXEC); [ "$ex" = off ] && ok "S8 setup --dev-tools --linux off without --windows: runs stay off" || bad "S8 GATEWAY_EXEC=$ex"
else bad "S8 setup exited $? ($(tail -1 "$work/s8.log"))"; fi

echo "== Run part: own gateway, mock Ollama, a stand-in for the VM's runner =="
fresh_copy; cd "$work/deploy/volunteer"
PATH="$work/bin:$PATH" bash setup.sh --no-start --no-build --mock-ollama --models mock-model:1b --linux off --windows --dev-tools \
  --windows-ram 4 --windows-cpus 2 --name bt > "$work/r0.log" 2>&1 || { bad "R0 setup exited $? ($(tail -1 "$work/r0.log"))"; }
cat > compose.windows-cloudtest.yml <<'YML'
# TEST ONLY: a stand-in for the Windows VM (no KVM and no Windows in the cloud). A Python HTTP server on the
# container's own win_internal address, port 7400, answering GET /v1/sandbox/info like p2psandbox.exe; every request
# is logged with the client's address. Same hardening as every service; no secret, no volume.
services:
  windows:
    image: p2p-ai/ollama-guard:dev
    build: !reset null
    user: "10003:10003"
    entrypoint: ["python3", "-I", "-u", "-c"]
    command:
      - |
        import http.server, json, socket
        addr = socket.gethostbyname(socket.gethostname())
        info = {"version": "0.4.0", "network": "none",
                "limits": {"max_wall_s": 3600, "max_step_s": 3600, "max_steps": 16, "max_output_bytes": 1048576,
                           "max_files": 64, "max_files_bytes": 8388608},
                "features": ["inputs_v1", "workspace_v1"],
                "platform": {"capabilities_version": 1, "os": {"family": "windows", "arch": "amd64"},
                             "image": {"name": "p2p-sandbox-windows"}}}
        class H(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                if self.path == "/healthz":
                    body, code = b"{}", 200
                else:
                    print("stand-in", self.command, self.path, "from", self.client_address[0], flush=True)
                    body, code = (json.dumps(info).encode(), 200) if self.path == "/v1/sandbox/info" else (b"{}", 404)
                self.send_response(code); self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
            def do_POST(self):
                # A command the node forwards (the gateway's probe job): logged, then refused like a runner that
                # cannot check the signature (the stand-in has no key).
                n = min(int(self.headers.get("Content-Length") or 0), 1 << 20)
                self.rfile.read(n)
                print("stand-in", self.command, self.path, "from", self.client_address[0], "bytes", n, flush=True)
                body = b'{"ok": false, "error": {"code": "invalid_signature", "message": "stand-in"}}'
                self.send_response(401); self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
            def log_message(self, *a):
                pass
        print("stand-in listening on", addr, 7400, flush=True)
        http.server.ThreadingHTTPServer((addr, 7400), H).serve_forever()
    environment: !override
      PYTHONDONTWRITEBYTECODE: "1"
    devices: !reset []
    cap_add: !reset []
    secrets: !reset []
    volumes: !reset []
    depends_on: !reset {}
    read_only: true
    mem_limit: 128m
    memswap_limit: 128m
    cpus: 0.5
    pids_limit: 64
    stop_grace_period: 5s
    healthcheck: !override
      test: ["CMD", "python3", "-c", "import socket,urllib.request as u; u.urlopen('http://%s:7400/healthz' % socket.gethostbyname(socket.gethostname()), timeout=2)"]
      interval: 2s
      timeout: 3s
      retries: 20
      start_period: 2s
YML
cf=$(sed -n 's/^COMPOSE_FILE=//p' .env | tail -1)
FILES=""; IFS=: read -ra parts <<< "$cf:compose.windows-cloudtest.yml"; for f in "${parts[@]}"; do FILES="$FILES -f $f"; done
echo "compose files:$FILES"
echo "profiles: $(sed -n 's/^COMPOSE_PROFILES=//p' .env | tail -1)"
dc() { docker compose -p $P $FILES "$@"; }
cleanup() { cd "$work/deploy/volunteer" 2>/dev/null && dc down -v --remove-orphans >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup
if timeout 300 docker compose -p $P $FILES up -d --wait > "$work/up.log" 2>&1; then ok "R1 the stack starts healthy (gateway, node, mock Ollama, stand-in, bridge, Windows node)"
else bad "R1 up: $(tail -3 "$work/up.log")"; dc ps -a; fi
dc ps --format '{{.Service}} {{.State}} {{.Health}}' | sort | sed 's/^/  /'
st=$(docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user 10001:10001 \
  --mount "type=volume,source=${P}_windows_sock,target=/s,readonly" --entrypoint python3 p2p-ai/ollama-guard:dev -I -c \
  'import os,stat; d=os.stat("/s"); s=os.stat("/s/sandbox.sock"); print("%o %d %d %s %o %d %d" % (stat.S_IMODE(d.st_mode), d.st_uid, d.st_gid, stat.S_ISSOCK(s.st_mode), stat.S_IMODE(s.st_mode), s.st_uid, s.st_gid))' 2>&1)
echo "  socket folder mode uid gid / socket? mode uid gid: $st"
[ "$st" = "750 10008 10001 True 660 10008 10001" ] && ok "R2 socket 0660 10008:10001 in a 0750 folder" || bad "R2 socket: $st"
cid() { dc ps -q "$1"; }
bip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"${P}_win_internal\").IPAddress}}" "$(cid windows-bridge)" 2>/dev/null)
echo "  bridge address on win_internal: $bip"
# The node asks for info at start and every 30 s; wait until the gateway lists the Windows sandbox.
key_file=secrets/admin_key
caps() { python3 -I - "$key_file" gateway/ca.pem <<'PY'
import http.client, json, ssl, sys
key = open(sys.argv[1]).read().strip()
ctx = ssl.create_default_context(cafile=sys.argv[2])
c = http.client.HTTPSConnection("127.0.0.1", 8080, timeout=10, context=ctx)
c.request("GET", "/v1/peers/capabilities", headers={"Authorization": "Bearer " + key})
r = c.getresponse(); body = r.read()
print(json.dumps({"status": r.status, "body": json.loads(body or b"{}")}))
PY
}
got=""
for i in $(seq 1 30); do
  got=$(caps 2>&1)
  printf '%s' "$got" | grep -q '"family": "windows"' && break
  sleep 2
done
echo "$got" | python3 -I -c 'import json,sys; d=json.load(sys.stdin); [print("  peer", e["name"], "models", e["models"], "sandbox", json.dumps(e.get("sandbox"))) for e in d["body"].get("data", [])]' 2>/dev/null || echo "  caps: $got"
log=$(docker logs "$(cid windows)" 2>&1)
echo "$log" | head -5 | sed 's/^/  stand-in | /'
froms=$(echo "$log" | sed -n 's/^stand-in [A-Z]* [^ ]* from \([^ ]*\).*/\1/p' | sort -u | tr '\n' ' ')
posts=$(echo "$log" | grep -c '^stand-in POST /v1/sandbox/')
[ -n "$bip" ] && [ "$froms" = "$bip " ] && ok "R3 the stand-in got the node's requests, from the bridge's address only" || bad "R3 sources: '$froms' bridge $bip"
[ "$posts" -ge 1 ] && ok "R3b a command the gateway sent (its probe job) reached the stand-in through node and bridge ($posts POST)" || bad "R3b no POST reached the stand-in"
python3 -I - "$got" <<'PY' && ok "R4 the gateway lists bt-windows with a Windows sandbox and no models; bt keeps its model and has no sandbox" || bad "R4 listing"
import json, sys
d = json.loads(sys.argv[1]); errs = []
# The gateway shows each node's name with a short suffix of its id ("bt-1a2b3c").
data = d["body"].get("data", [])
ws = [e for e in data if e["name"].startswith("bt-windows-")]
ns = [e for e in data if e["name"].startswith("bt-") and not e["name"].startswith("bt-windows-")]
if len(ws) > 1 or len(ns) > 1: errs.append("more than one node per name: %r" % [e["name"] for e in data])
w, n = (ws or [None])[0], (ns or [None])[0]
if d["status"] != 200: errs.append("status %s" % d["status"])
if not w: errs.append("bt-windows not listed")
else:
    sb = w.get("sandbox") or {}
    plat = (sb.get("platform") or {}).get("os", {})
    if plat.get("family") != "windows" or plat.get("arch") != "amd64": errs.append("windows sandbox platform: %r" % sb)
    if sb.get("runner_version") != "0.4.0": errs.append("runner version %r" % sb.get("runner_version"))
    if w.get("models"): errs.append("windows node lists models %r" % w["models"])
if not n: errs.append("bt not listed")
else:
    if n.get("models") != ["mock-model:1b"]: errs.append("bt models %r" % n.get("models"))
    if n.get("sandbox"): errs.append("bt has a sandbox %r" % n["sandbox"])
for e in errs: print("  -", e)
sys.exit(1 if errs else 0)
PY
blog=$(docker logs "$(cid windows-bridge)" 2>&1)
echo "$blog" | head -3 | sed 's/^/  bridge | /'
echo "$blog" | grep -q 'egress kind=bridge target=windows:7400 outcome=ok' && ! echo "$blog" | grep -q 'outcome=refused' \
  && ok "R5 the bridge logs each connection (kind=bridge, target windows:7400, outcome ok), none refused" || bad "R5 bridge log"
bn=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$(cid windows-bridge)")
nn=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$(cid p2p-node-windows)")
echo "  bridge networks: $bn; Windows node networks: $nn"
[ "$bn" = "${P}_win_internal " ] && [ "$nn" = "${P}_gw_internal " ] && ok "R6 bridge on win_internal only, Windows node on gw_internal only" || bad "R6 networks"
# From win_internal (where the VM is): which names resolve, and does any TCP port of the bridge answer?
probe=$(docker run --rm --network "${P}_win_internal" --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 \
  --entrypoint python3 p2p-ai/ollama-guard:dev -I -c '
import socket, sys, concurrent.futures as cf
bip = sys.argv[1]
names = ["gateway", "p2p-node", "p2p-node-windows", "ollama-mock", "windows-bridge", "windows"]
res = []
for n in names:
    try: socket.gethostbyname(n); res.append(n + "=resolves")
    except OSError: res.append(n + "=none")
def tryport(p):
    s = socket.socket(); s.settimeout(0.5)
    try: return p if s.connect_ex((bip, p)) == 0 else None
    finally: s.close()
with cf.ThreadPoolExecutor(256) as ex:
    open_ports = [p for p in ex.map(tryport, range(1, 65536)) if p]
print(" ".join(res), "open_ports=" + (",".join(map(str, open_ports)) or "none"))
' "$bip" 2>&1)
echo "  from win_internal: $probe"
[ "$probe" = "gateway=none p2p-node=none p2p-node-windows=none ollama-mock=none windows-bridge=resolves windows=resolves open_ports=none" ] \
  && ok "R7 from win_internal only the bridge and the VM resolve, and no TCP port of the bridge answers (1-65535)" || bad "R7 $probe"
hc=$(python3 -I "$REPO/scripts/compose-hardening-check.py" --running $P 2>&1 | tail -1)
echo "running hardening check: $hc"
printf '%s' "$hc" | grep -q " 0 failed" && ok "R8 running hardening check" || bad "R8 $hc"
dc stop -t 5 windows > /dev/null 2>&1
gone=""
for i in $(seq 1 45); do
  got=$(caps 2>&1)
  gone=$(python3 -I -c 'import json,sys; d=json.loads(sys.argv[1]); w=([e for e in d["body"].get("data", []) if e["name"].startswith("bt-windows-")] or [None])[0]; print("listed-no-sandbox" if w and not w.get("sandbox") else ("gone" if not w else "still"))' "$got" 2>/dev/null)
  [ "$gone" = "listed-no-sandbox" ] || [ "$gone" = gone ] && break
  sleep 2
done
echo "  after the stand-in stopped: bt-windows $gone (after about $((i*2)) s)"
[ "$gone" = "listed-no-sandbox" ] && ok "R9 with the runner gone, the gateway lists bt-windows without a sandbox" || bad "R9 $gone"
echo "$(docker logs "$(cid windows-bridge)" 2>&1 | grep -c 'outcome=dial_failed\|outcome=refused\|outcome=ok') bridge log lines after the stop; last: $(docker logs "$(cid windows-bridge)" 2>&1 | tail -1)"
echo "RESULT: $pass passed, $fail failed"
[ "$fail" = 0 ]
