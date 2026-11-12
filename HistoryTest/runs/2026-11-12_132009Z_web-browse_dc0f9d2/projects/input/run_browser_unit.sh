#!/usr/bin/env bash
# run_browser_unit.sh -- unit and option checks for the web runner's browser (web_browse) slice (TEST HARNESS ONLY).
# Usage (repo root): bash run_browser_unit.sh GOVULNCHECK
#   1. Go node module (internal/webrunner browse.go with a fake Playwright MCP, internal/node web_browse forwarding,
#      cmd/p2pweb, cmd/p2pweb-probe): vet for Linux and Windows, every test with -race, govulncheck.
#   2. p2pweb --check: P2P_WEB_BROWSER=1 refuses to start without the browser image's files, bad values are
#      refused (exit 2), as an unprivileged user (the binary refuses root).
#   3. deploy/volunteer/setup.sh: --browser needs --web; with --web it lists compose.browser.yml.
#   4. compose files: the volunteer stack and the egress test stack with the browser overlay are valid.
#   5. Dockerfile pins (check-dockerfile-pins.py).
set -euo pipefail
vuln="$1" root="$(pwd)"
export GOTOOLCHAIN=go1.27.4
fails=0
expect() {  # expect WANT_EXIT LABEL -- command...
    local want="$1" label="$2"; shift 3
    local rc=0; "$@" >"$t/out" 2>&1 || rc=$?
    if [ "$rc" = "$want" ]; then echo "PASS $label (exit $rc)"; else echo "FAIL $label (exit $rc, want $want)"; sed 's/^/  | /' "$t/out"; fails=$((fails + 1)); fi
}
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
chmod 755 "$t"

echo "== 1. Go node module: vet (linux, windows), tests with -race, govulncheck"
cd "$root/P2P-AI-Nodes/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -race -count=1
"$vuln" ./...
CGO_ENABLED=0 go build -trimpath -o "$t/p2pweb" ./cmd/p2pweb
chmod 755 "$t/p2pweb"
cd "$root"

echo "== 2. p2pweb --check with P2P_WEB_BROWSER (as nobody)"
printf '%064d\n' 0 | tr 0 a > "$t/pub"; chmod 644 "$t/pub"
as_nobody() { setpriv --reuid 65534 --regid 65534 --clear-groups env -i PATH=/usr/bin:/bin P2P_WEB_ALLOW_DIRECT=1 \
    P2P_WEB_GATEWAY_ID=gw P2P_WEB_GATEWAY_PUBKEY_FILE="$t/pub" P2P_WEB_PROXY=egress:3128 "$@"; }
expect 0 "no browser: starts (fetch only)" -- as_nobody "$t/p2pweb" --check
grep -q '"web_browse"' "$t/out" && { echo "FAIL fetch-only info lists web_browse"; fails=$((fails + 1)); } || echo "PASS fetch-only info does not list web_browse"
expect 2 "P2P_WEB_BROWSER=1 without the browser image's files" -- as_nobody P2P_WEB_BROWSER=1 "$t/p2pweb" --check
expect 2 "P2P_WEB_BROWSER=yes" -- as_nobody P2P_WEB_BROWSER=yes "$t/p2pweb" --check
expect 2 "browser timeout out of range" -- as_nobody P2P_WEB_BROWSER=1 P2P_WEB_BROWSER_TIMEOUT_S=5 "$t/p2pweb" --check
expect 2 "browser concurrency out of range" -- as_nobody P2P_WEB_BROWSER=1 P2P_WEB_BROWSER_MAX_CONCURRENT=9 "$t/p2pweb" --check

echo "== 3. volunteer setup.sh --browser (stops before Docker)"
cp -r deploy/volunteer "$t/vol"
sv() { bash "$t/vol/setup.sh" --no-start --no-build "$@"; }
expect 1 "--browser without --web refused" -- sv --browser
expect 0 "--web docs --browser writes the files" -- sv --force --mock-ollama --linux off --web docs --browser
grep -q '^COMPOSE_FILE=.*compose.browser.yml' "$t/vol/.env" && echo "PASS .env lists compose.browser.yml" \
    || { echo "FAIL .env COMPOSE_FILE"; grep '^COMPOSE_FILE' "$t/vol/.env" | sed 's/^/  | /'; fails=$((fails + 1)); }
expect 0 "--web docs without --browser" -- sv --force --mock-ollama --linux off --web docs
grep -q 'compose.browser.yml' "$t/vol/.env" && { echo "FAIL .env lists the browser overlay without --browser"; fails=$((fails + 1)); } || echo "PASS no browser overlay without --browser"
grep -q -- '--browser' <(bash "$t/vol/setup.sh" --help) && echo "PASS --help lists --browser" || { echo "FAIL --help"; fails=$((fails + 1)); }

echo "== 4. compose files are valid"
(cd "$t/vol" && sv --force --mock-ollama --linux off --web open --browser >/dev/null 2>&1 && docker compose config --quiet) \
    && echo "PASS volunteer stack with the browser overlay" || { echo "FAIL volunteer compose config"; fails=$((fails + 1)); }
(cd "$t/vol" && docker compose config 2>/dev/null | grep -A3 'target: browser' | head -3) || true
docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web config --quiet \
    && echo "PASS egress test stack with the browser overlay" || { echo "FAIL egress compose config"; fails=$((fails + 1)); }

echo "== 5. Dockerfile pins"
python3 scripts/check-dockerfile-pins.py | tail -1

if [ "$fails" = 0 ]; then echo "RESULT: pass"; else echo "RESULT: fail ($fails)"; exit 1; fi
