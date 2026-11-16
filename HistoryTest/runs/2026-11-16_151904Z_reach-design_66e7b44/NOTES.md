# Notes for 2026-11-16_151904Z_reach-design_66e7b44

## 2026-11-16 15:19 UTC

The script lived in a session scratch folder that is not kept. Its full text, to reproduce the run:

```bash
#!/usr/bin/env bash
# Dependency CVE lookup for the NAT traversal design (ADR-026): quic-go latest, OSV.dev, CISA KEV.
set -euo pipefail
echo "== latest quic-go on proxy.golang.org"
curl -sS --max-time 20 https://proxy.golang.org/github.com/quic-go/quic-go/@latest; echo
echo "== OSV advisories affecting v0.65.0"
curl -sS --max-time 20 -X POST https://api.osv.dev/v1/query -d '{"package":{"name":"github.com/quic-go/quic-go","ecosystem":"Go"},"version":"0.65.0"}'; echo
echo "== all OSV advisories for quic-go (id, aliases, fixed)"
curl -sS --max-time 20 -X POST https://api.osv.dev/v1/query -d '{"package":{"name":"github.com/quic-go/quic-go","ecosystem":"Go"}}' | python3 -I -c '
import json,sys
for v in json.load(sys.stdin)["vulns"]:
    fixed=[e.get("fixed") for a in v["affected"] for r in a.get("ranges",[]) for e in r["events"] if "fixed" in e]
    print(v["id"], ",".join(v.get("aliases",[])), "fixed:", ",".join(fixed))'
echo "== CISA KEV entries mentioning quic-go"
curl -sS --max-time 30 https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json | python3 -I -c '
import json,sys
d=json.load(sys.stdin); print("catalog", d["catalogVersion"], "entries", len(d["vulnerabilities"]))
hits=[v["cveID"] for v in d["vulnerabilities"] if "quic-go" in (v["product"]+" "+v["vendorProject"]).lower() or "quic" == v["product"].lower()]
print("quic-go KEV hits:", hits or "none")'
```
