# Notes for 2026-11-30_074745Z_universal-container_2572afb

## 2026-11-30 07:48 UTC

The script that command.txt names (it lived in a temporary folder, $S is that folder's gobin with the three tools built by 'GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 GOFLAGS=-trimpath go install' at the pinned versions, plus govulncheck@latest):
```sh
#!/bin/sh
set -eu
echo "== setup and resolver tests"; python3 -m pytest -q scripts/test_volunteer_roles.py scripts/test_node_dns_opt.py
echo "== options"; python3 -I scripts/volunteer_options.py check
echo "== bundle"; python3 -I scripts/setup_bundle.py check
echo "== dockerfile pins"; python3 -I scripts/check-dockerfile-pins.py | tail -1
echo "== compose hardening"; (cd deploy/volunteer && python3 -I ../../scripts/compose-hardening-check.py -f compose.yml -f compose.universal.yml --profile universal --profile linux --placeholders | tail -1)
echo "== npm audit"; (cd deploy/universal-tools && npm audit --package-lock-only 2>&1 | tail -1)
echo "== govulncheck (binaries built with go1.27.4)"; for b in gopls gitleaks osv-scanner; do echo "-- $b"; GOTOOLCHAIN=go1.27.4 $SCRATCH/gobin/govulncheck -mode=binary $SCRATCH/gobin/$b 2>&1 | tail -4; done
```
