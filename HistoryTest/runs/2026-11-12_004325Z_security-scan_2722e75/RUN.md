# 2026-11-12_004325Z_security-scan_2722e75 — Go 1.27.4 pin: Windows govulncheck, gateway images, image batch, trivy

- **Date (UTC) / duration:** 2026-11-12T00:43:25Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2722e7518a15567eb087fbe8bc67b993b4e1ea60 / not recorded
- **Area / components under test:** security-scan (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify PR #328: govulncheck with go1.27.4 on the Windows host, gateway images rebuilt with no cache and their binaries scanned, sandbox, dev, node.go, ingress, egress and web images built, Go version in dev-systems images, trivy on the Go-based images.

## How it was run

Windows PC, Docker Desktop, GOTOOLCHAIN=go1.27.4; trivy 0.76.1 by digest, fixable HIGH/CRITICAL only; many layers of the non-gateway images were cached.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T02:17:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

govulncheck gateway and node: no vulnerabilities; the three gateway binaries report go1.27.4 and govulncheck -mode binary finds nothing; dev-systems debian12, ubi9 and ubuntu2604 print go1.27.4; all 15 builds rc=0; trivy lists no fixable HIGH/CRITICAL for node.go, egress, web, ingress, gateway go and gateway dev.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `2722e7518a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sec/rd7-bin.log`: log of the run
- `logs/sec/rd7-clone.log`: log of the run
- `logs/sec/rd7-done.txt`: log of the run
- `logs/sec/rd7-env.log`: log of the run
- `logs/sec/rd7-genenv.log`: log of the run
- `logs/sec/rd7-gover-sandbox.dev-systems-debian12.log`: log of the run
- `logs/sec/rd7-gover-sandbox.dev-systems-ubi9.log`: log of the run
- `logs/sec/rd7-gover-sandbox.dev-systems-ubuntu2604.log`: log of the run
- `logs/sec/rd7-govuln-gw.log`: log of the run
- `logs/sec/rd7-govuln-node.log`: log of the run
- `logs/sec/rd7-gwimg-dev.log`: log of the run
- `logs/sec/rd7-gwimg-go.log`: log of the run
- `logs/sec/rd7-hash.txt`: log of the run
- `logs/sec/rd7-img-egress.log`: log of the run
- `logs/sec/rd7-img-ingress.log`: log of the run
- `logs/sec/rd7-img-node.go.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-core-debian12.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-core-ubi9.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-core-ubuntu2604.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-data-debian12.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-data-ubi9.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-data-ubuntu2604.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-systems-debian12.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-systems-ubi9.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-systems-ubuntu2604.log`: log of the run
- `logs/sec/rd7-img-sandbox.dev-web-debian12.log`: log of the run
- `logs/sec/rd7-img-sandbox.log`: log of the run
- `logs/sec/rd7-sha.txt`: log of the run
- `logs/sec/rd7-trivy-p2p-ai_gateway_dev.log`: log of the run
- `logs/sec/rd7-trivy-p2p-ai_gateway_go.log`: log of the run
- `logs/sec/rd7-trivy-rd7_egress_t.log`: log of the run
- `logs/sec/rd7-trivy-rd7_ingress_t.log`: log of the run
- `logs/sec/rd7-trivy-rd7_node.go_t.log`: log of the run
- `logs/sec/rd7-trivy-rd7_web_t.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004325Z_security-scan_2722e75`
