# Notes for 2026-11-21_181930Z_docker-p2p_feadb7c

## 2026-11-21 18:31 UTC

Cause: the run gave the web no WEB_DATA_KEY, so per-user gateway keys were off and the base stack had no completion key ('Gateway rejected the web app's credentials'). Fixed in 8c52841 (per-run data key, as the production Compose files set). e2e_check 18/18 passed.
