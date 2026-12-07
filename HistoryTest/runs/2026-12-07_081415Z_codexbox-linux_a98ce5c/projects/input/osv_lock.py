"""Query OSV.dev for every crates.io package in a Cargo.lock (read-only, prints findings)."""
import json, sys, tomllib, urllib.request
lock = tomllib.load(open(sys.argv[1], 'rb'))
pkgs = [(p['name'], p['version']) for p in lock['package'] if p.get('source', '').startswith('registry+')]
found = {}
for i in range(0, len(pkgs), 500):
    chunk = pkgs[i:i+500]
    body = json.dumps({"queries": [{"package": {"name": n, "ecosystem": "crates.io"}, "version": v} for n, v in chunk]}).encode()
    req = urllib.request.Request("https://api.osv.dev/v1/querybatch", data=body, headers={"Content-Type": "application/json"})
    res = json.load(urllib.request.urlopen(req, timeout=60))
    for (n, v), r in zip(chunk, res['results']):
        if r.get('vulns'):
            found[f"{n} {v}"] = [x['id'] for x in r['vulns']]
print(f"{len(pkgs)} crates.io packages checked, {len(found)} with advisories")
for k, ids in sorted(found.items()):
    print(f"  {k}: {', '.join(ids)}")
