#!/usr/bin/env bash
# run_browser_e2e.sh -- the web runner's browser image end to end in the cloud test container (TEST HARNESS ONLY).
# 1. builds the browser image from a scratch copy of deploy/Dockerfile.web whose npm line reads the cloud's
#    TLS-intercepting CA from a BuildKit secret (never in a layer; Dockerfile.web.cloud, one changed line),
#    and the probe images unchanged;
# 2. mode open: the probe opens http://example.com/ in the browser, clicks its link (another host: the job
#    must stop and report it), checks that https://example.com/ is refused because Chromium does not trust
#    the cloud's CA (TLS verification on), and the refusals;
# 3. mode docs: the browser cannot open a host that is not on the list (the proxy refuses the CONNECT).
# Usage (repository root): bash run_browser_e2e.sh INPUT_DIR OUTPUT_DIR
set -euo pipefail
in="$1" out="$2"
mkdir -p "$out"
echo "== the only difference from the repository's Dockerfile"
diff deploy/Dockerfile.web "$in/Dockerfile.web.cloud" || true
[ "$(diff deploy/Dockerfile.web "$in/Dockerfile.web.cloud" | grep -c '^>')" = 1 ]
docker build -q --secret id=ca,src=/root/.ccr/ca-bundle.crt -f "$in/Dockerfile.web.cloud" --target browser -t p2p-ai/web-runner:browser-dev .
docker build -q -f deploy/Dockerfile.web --target probe -t p2p-ai/web-probe:dev .
docker image inspect p2p-ai/web-runner:browser-dev --format 'browser image {{.Id}} {{.Size}} bytes'
cf=(-f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml -f "$in/cloud-ca.override.yml")
rc=0
for round in open docs; do
    echo "== mode $round"
    if [ "$round" = open ]; then
        export P2P_EGRESS_MODE=open P2P_WEB_PROBE_BROWSE_URL=http://example.com/ P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL=https://example.com/
    else
        export P2P_EGRESS_MODE=docs P2P_WEB_PROBE_BROWSE_URL=- P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL=
    fi
    set +e
    docker compose "${cf[@]}" --profile web up --no-build --abort-on-container-exit --exit-code-from web-check egress web web-check > "$out/round-$round.log" 2>&1
    r=$?
    set -e
    grep -E 'web-check-1 +\| (ok|FAIL|skip|[0-9]+ checks)' "$out/round-$round.log" | sed 's/^web-check-1 *| //' || true
    echo "-- proxy log: hosts the browser and the fetcher asked for (counts)"
    grep -E 'egress-1 +\| .*egress kind' "$out/round-$round.log" | sed -E 's/^.*egress kind=([a-z]+) host=([^ ]+) outcome=([^ ]+).*/\1 \2 \3/' | sort | uniq -c | sort -rn || true
    echo "-- web runner log lines (hosts and outcomes only)"
    grep -E 'web-1 +\| .*(browse|fetch|serving)|egress-1 +\| egress kind' "$out/round-$round.log" | sed 's/^[a-z-]*-1 *| //' | tail -40 || true
    docker compose "${cf[@]}" --profile web down -v > /dev/null 2>&1 || true
    echo "mode $round exit $r"
    [ "$r" = 0 ] || rc=1
done
exit "$rc"
