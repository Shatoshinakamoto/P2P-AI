# Notes for 2026-11-12_154434Z_sandbox-root-compose_10be75c

## 2026-11-12 15:45 UTC

Root docker-compose.yml with --profile sandbox (own project name, per-run secrets): gateway + sandbox healthy; the runner confines jobs with Landlock ABI 7; network_mode none; user 10002:10001; compose-hardening-check --running 14 passed, 0 failed. Static: config OK, hardening check (p2p-node+sandbox profiles) 98 passed, 0 failed.
