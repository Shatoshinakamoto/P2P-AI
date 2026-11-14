#!/bin/bash
# npm audit of the committed lockfile, the packages with install scripts, and the newest publish date in the tree.
set -euo pipefail
cd deploy/desktop-commander
echo "== npm audit --package-lock-only"
audit_json="$(npm audit --package-lock-only --json || true)"  # npm audit exits 1 while any advisory remains
printf "%s" "$audit_json" | python3 -I -c '
import json,sys;d=json.load(sys.stdin);m=d["metadata"]
print("vulnerabilities:",m["vulnerabilities"],"packages:",m["dependencies"]["total"])
for n,v in sorted(d["vulnerabilities"].items()):
    print(" ",n,v["severity"],[x.get("url") for x in v["via"] if isinstance(x,dict)] or v["via"])
'
echo "== packages with install scripts (not run: npm ci --ignore-scripts)"
python3 -I -c 'import json;d=json.load(open("package-lock.json"));print([k.split("node_modules/")[-1] for k,v in d["packages"].items() if v.get("hasInstallScript")])'
echo "== entries without an integrity hash (must be bundled inside a hashed tarball)"
python3 -I -c 'import json;d=json.load(open("package-lock.json"));print([(k.split("node_modules/")[-1],v.get("inBundle")) for k,v in d["packages"].items() if k and "integrity" not in v])'
echo "== newest publish date in the tree"
python3 -I "$1" package-lock.json 2026-10-30 | head -12
