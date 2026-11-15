#!/usr/bin/env bash
# Docs checks for the restructure plan: bundle up to date, API docs check, relative links in the new pages resolve.
set -euo pipefail
python3 scripts/build_docs_bundle.py --check
python3 scripts/check_api_docs.py
python3 -I - <<'PY'
import re, os, sys
bad = 0
for p in ["README.md","docs/restructure/README.md","docs/restructure/docker-consolidation.md","docs/restructure/desktop-app.md","docs/gui-roadmap.md","docs/commands/volunteer-setup.md","docs/features/volunteer-all-in-one.md","docs/CHANGELOG.md","docs/SECURITY-LOG.md","docs/files/volunteer-options.md","docs/commands/volunteer-options.md","docs/run-without-the-app.md","deploy/volunteer/README.md","docs/configuration/volunteer-compose.md","docs/restructure/docker-consolidation.md","docs/restructure/desktop-app.md"]:
    d = os.path.dirname(p)
    for m in re.finditer(r"\]\(([^)#\s]+)(#[^)]*)?\)", open(p).read()):
        t = m.group(1)
        if t.startswith("http"): continue
        if not os.path.exists(os.path.normpath(os.path.join(d, t))):
            print("BROKEN", p, t); bad += 1
print("links checked, broken:", bad)
sys.exit(1 if bad else 0)
PY
