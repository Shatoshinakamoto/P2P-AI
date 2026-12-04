#!/usr/bin/env bash
# ADR-032 phase 3: the Compose master on loopback (fresh stack), hardening of the running containers, the published
# ports of the internet configuration, registry tests and both local-run modes.
set -euo pipefail
priv="$1"; pub="$2"
cd "$priv"
C=(docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns)
echo "== registry tests"; (cd master/registry && npm test 2>&1 | grep -E '^# (tests|pass|fail)')
echo "== fresh Compose stack"; "${C[@]}" down -v >/dev/null 2>&1 || true
"${C[@]}" up -d --build --wait 2>&1 | tail -n 3
echo "== hardening of the running containers"
for s in hub registry stuns; do
  docker inspect "p2p-master-$s-1" --format "$s user={{.Config.User}} read_only={{.HostConfig.ReadonlyRootfs}} cap_drop={{.HostConfig.CapDrop}} security_opt={{.HostConfig.SecurityOpt}} ports={{json .HostConfig.PortBindings}}"
done
echo "== ports the internet configuration publishes (no compose.local.yml; tunnel + stuns profiles)"
MASTER_STUNS_PUBLIC_HOST=stun1.example.org docker compose -f deploy/compose.yml --profile stuns --profile tunnel --profile quick-tunnel config --format json \
  | python3 -c 'import json,sys; d=json.load(sys.stdin); p={k:[(x.get("published"),x.get("protocol")) for x in v.get("ports",[])] for k,v in d["services"].items()}; print(p); assert all(not v for k,v in p.items() if k!="stuns") and p["stuns"]==[("3478","udp")], "only stuns publishes, UDP 3478"; print("ok: only stuns publishes a port (3478/udp)")'
echo "== local run against the containers"; python3 -I master/local/master_local.py --compose --p2p-ai "$pub"
echo "== local run, native"; python3 -I master/local/master_local.py --p2p-ai "$pub"
"${C[@]}" down -v >/dev/null 2>&1
