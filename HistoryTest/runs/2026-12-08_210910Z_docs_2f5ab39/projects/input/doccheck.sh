#!/usr/bin/env bash
set -euo pipefail
python3 scripts/build_docs_bundle.py --check
python3 scripts/check_api_docs.py
python3 - <<'PY'
import re,os,sys
bad=0
for p in ["docs/features/offline-security-lab-design.md","docs/DECISIONS.md","docs/README.md","docs/CHANGELOG.md"]:
    d=os.path.dirname(p); s=open(p).read()
    for m in re.finditer(r'\]\(([^)#\s]+)(#[^)]*)?\)', s):
        t=m.group(1)
        if re.match(r'[a-z]+:',t): continue
        if not os.path.exists(os.path.normpath(os.path.join(d,t))): print("broken link",p,t); bad+=1
print("link check broken:",bad); sys.exit(1 if bad else 0)
PY
