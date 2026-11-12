#!/usr/bin/env bash
# run_dc_audit.sh -- supply-chain check of the upstream Desktop Commander MCP server 0.3.1.
# Reads only the npm registry metadata and the advisory database for a lockfile made with
# `npm install --package-lock-only --ignore-scripts`; nothing is installed and no package script runs.
# Usage: run_dc_audit.sh LOCK_DIR OUT_DIR
# SECURITY: --package-lock-only and --ignore-scripts keep third-party code from running (CWE-829, SSDF PW.4).
set -euo pipefail
lock="$1"; out="$2"
mkdir -p "$out"
npm --version
echo "== registry metadata (version, publish time, license, integrity)"
npm view @wonderwhy-er/desktop-commander@0.3.1 version license dist.integrity --json > "$out/metadata.json"
npm view @wonderwhy-er/desktop-commander time --json | python3 -I -c 'import json,sys; t=json.load(sys.stdin); print(json.dumps({k: t[k] for k in ("0.3.1", "0.3.2") if k in t}))' > "$out/publish_times.json"
cat "$out/metadata.json" "$out/publish_times.json"
echo "== packages in the lockfile"
python3 -I -c 'import json,sys; l=json.load(open(sys.argv[1])); p=[k for k in l["packages"] if k]; s=[k for k,v in l["packages"].items() if k and v.get("hasInstallScript")]; print("desktop-commander", l["packages"]["node_modules/@wonderwhy-er/desktop-commander"]["version"]); print("packages", len(p)); print("install scripts", len(s)); [print(" ", x) for x in s]' "$lock/package-lock.json" | tee "$out/lockfile_summary.txt"
echo "== npm audit (lockfile only)"
set +e
(cd "$lock" && npm audit --package-lock-only --json) > "$out/npm_audit.json"
rc=$?
set -e
python3 -I -c 'import json,sys; a=json.load(open(sys.argv[1])); print("vulnerabilities", a["metadata"]["vulnerabilities"]); [print(" ", n, v["severity"], [x["title"] if isinstance(x, dict) else x for x in v["via"]][:3]) for n, v in sorted(a["vulnerabilities"].items())]' "$out/npm_audit.json" | tee "$out/npm_audit_summary.txt"
echo "npm audit exit code $rc (non-zero means advisories were found)"
exit 0
