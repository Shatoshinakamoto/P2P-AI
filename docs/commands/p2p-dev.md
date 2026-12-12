# `scripts/p2p.py dev` — Windows + Linux dev stack with one project store (NX-5)

## Overview
`dev up|down|status` generates a Compose project (`p2p-ai-dev`) and runs it with the chosen engine. Linux containers only; on Windows they run in Docker Desktop (WSL2), the same plan as on Linux. Design: [brainstorm/04 NX-5](../brainstorm/04-nexus-integration-and-engine-routing.md). PRC-G-26 (build); the live Windows + Linux run is PRC-G-27.

## Synopsis
`python scripts/p2p.py dev {up|down|status} [--dry-run] [--port N] [--node-lang L] [--env-file FILE] [--purge]`

Privileges: none beyond access to the container engine (no root needed with rootless Docker/Podman).

| Option | Default | Meaning |
|---|---|---|
| `up` / `down` / `status` | required | start (build, detach, wait healthy) / stop / `compose ps` |
| `--dry-run` | off | `up` only: print the plan and the Compose document, start nothing |
| `--port N` | 8080 | loopback port of the gateway API (1024-65535) |
| `--node-lang L` | python | tools-node implementation: python, go, rust, typescript, cpp |
| `--env-file FILE` | `deploy/.env` if present | secrets for `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` (create with `python deploy/generate_env.py`) |
| `--purge` | off | `down` only: also delete volumes, **including the project store** |

Exit codes: 0 ok, 2 bad option or missing env file, otherwise the compose exit code.

## How it works
Services: `projects-init` (one-shot, sets the store to uid 10001, mode 0700), `gateway` (workspace under `/data/projects/workspaces`), `tools-node`, `ide` (shell container on the same store). One named volume `p2p-projects` is mounted read-write at `/data/projects` into exactly these services. The plan is written to an owner-only temp folder and removed afterwards.

## How it is secure
- Non-root (10001:10001), `cap_drop: ALL`, `no-new-privileges`, read-only root, never privileged, no docker socket (CM-6, AC-6, CWE-250). Exception: `projects-init` runs as root once with only CHOWN+FOWNER and `network_mode: none`.
- Only host port: gateway API on `127.0.0.1` (SC-7). Gateway uses plain HTTP: **INSECURE — DEV ONLY**.
- Secrets are never in the plan, only `${VAR:?}` references (CWE-798). Store is owner-only (CWE-276).
- Images are the repo's own builds; their Dockerfiles pin base images by digest. The plan itself pins no digests.

## Examples
```
python scripts/p2p.py dev up --dry-run
python deploy/generate_env.py && python scripts/p2p.py dev up --port 8081
python scripts/p2p.py dev status
python scripts/p2p.py dev down            # keeps the project store
```

## Limitations
NEXUS store and conversion cache are not wired yet. The tools node needs a reachable Ollama (`P2P_NODE_OLLAMA_URL`, default host Ollama). Not yet run live on Windows/Linux (PRC-G-27). Dependencies: Docker or Podman with compose; no new packages (CVE check not applicable).

## Troubleshooting
`variable is not set` : run `python deploy/generate_env.py` or pass `--env-file`. Port busy: use `--port`.

## Test evidence
Unit tests with docker faked: `python3 -I scripts/test_p2p_runner.py` (`DevStackTests`, 68 tests OK, 2026-12-12). No HistoryTest run archived yet.
