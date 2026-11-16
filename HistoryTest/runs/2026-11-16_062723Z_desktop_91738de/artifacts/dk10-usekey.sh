#!/bin/bash
# PC run dk10: prove that the key file the window wrote works, and (after Delete) that it stops working.
# Calls GET /v1/usage on 127.0.0.1 with the key from the file, over TLS to the stack's CA. Prints the HTTP status and
# the key's name and period only; the key itself is never printed (CWE-532). $1 is a label for the log.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
B=/d/p2p-ai-ci
F="$B/dk10/alice.key"
{
echo "== $1 $(date -u +%FT%TZ)"
if [ -f "$F" ]; then
  echo "file lines: $(wc -l < "$F"); comment lines: $(grep -c '^#' "$F"); key line shape: $(grep '^P2P_API_KEY=' "$F" | sed -E 's/=p2p-[A-Za-z0-9_-]{43}$/=p2p-<43 chars>/')"
  K=$(sed -n 's/^P2P_API_KEY=//p' "$F")
  code=$(curl -sS --ssl-no-revoke --cacert "$B/dk10/deploy/volunteer/tls/ca/ca.pem" -o "$B/tmpdk10/u.json" -w '%{http_code}' \
    -H "Authorization: Bearer $K" https://127.0.0.1:8080/v1/usage)
  echo "GET /v1/usage -> $code"
  python3 -c "import json,sys;d=json.load(open(sys.argv[1]));print({k:d.get(k) for k in ('name','role','monthly_cap','total_tokens','requests')})" "$B/tmpdk10/u.json" 2>/dev/null || head -c 200 "$B/tmpdk10/u.json"; echo
  rm -f "$B/tmpdk10/u.json"
else
  echo "no key file"
fi
} >> $B/logs/dk10-usekey.log 2>&1
