#!/usr/bin/env bash
# dk22: live check of the desktop Security page's two data sources against a real volunteer stack from main 9891896a.
# Sets up role both with web tools (docs mode), runs each isolation probe exactly as the app does (isolation_check),
# sends three requests through the egress proxy (one allowed docs site, one private address, one non-docs host), then
# reads the egress log exactly as the app does (egress_log). Output files are parsed in the cloud by core security.rs.
# SECURITY: no secret is printed; only the fixed probe services and a throwaway busybox on the internal web network run.
set -uo pipefail
cd /d/p2p-ai-ci || exit 1
OUT=/d/p2p-ai-ci/logs/dk22
mkdir -p "$OUT" dk22/src
echo "== date $(date -u +%FT%TZ)"
sha256sum dk22-src-9891896a.tar.gz
tar -xzf dk22-src-9891896a.tar.gz -C dk22/src && echo extracted
cd dk22/src/deploy/volunteer || exit 1
bash setup.sh --role both --models llama3.2:1b --web docs --website --website-admin-email [REDACTED:email]
echo "setup-exit $?"
docker compose -p p2p-volunteer ps --format '{{.Service}} {{.State}} {{.Status}}'
grep -E '^(COMPOSE_PROFILES|P2P_PROBE_[A-Z]+_PASS)=' .env | sed 's/=.*PASS=.*/=<set>/' | cut -c1-200
for p in probe-backend probe-gateway probe-web; do
  docker compose -p p2p-volunteer --profile probe run --rm -T --no-deps "$p" > "$OUT/$p.out" 2> "$OUT/$p.err"
  echo "$p exit $?"
done
net=$(docker network ls --format '{{.Name}}' | grep -E '^p2p-volunteer_web_internal$')
for u in http://docs.python.org/3/ http://[REDACTED:private-ip]/ http://example.org/; do
  docker run --rm --network "$net" -e http_proxy=http://egress:3128 busybox:latest wget -q -T 10 -O /dev/null "$u"
  echo "wget $u exit $?"
done
docker compose -p p2p-volunteer logs --no-color --timestamps --tail 2000 egress > "$OUT/egress.out" 2> "$OUT/egress.err"
echo "egress-logs exit $?"
echo dk22-done
