# Notes for 2026-12-07_111953Z_gateway-schedules_63bde32

## 2026-12-07 11:21 UTC

Exit code 1 comes only from scripts/check_api_docs.py (pipefail): one route missing on main before this change (/v1/member/coord, coord_federation.go, another thread's) plus node-local /v1/embeddings. Every test in this run passed (schedules, feedback, config schema) and the cron fuzz passed 137,069 execs. All 14 new routes are documented. govulncheck was not installed at that time (see the separate scan run).
