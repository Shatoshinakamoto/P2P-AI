# 2026-11-21_165000Z_container-engine_003c9ed — Volunteer stack on Podman 5.6: rootful stops at the network check, rootless passes with isolation probes

- **Date (UTC) / duration:** 2026-11-21T16:50:00Z / 3000.0 s
- **Requested by / task or thread:** thread: Docker/Podman instead of WSL (W1/W2)
- **Commit / branch / PR:** 003c9edbea238af3de414f60f1070449415b0c13 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (e2e test)
- **Machine:** cloud container

## What was tested and why

setup.sh --engine podman --mock-ollama on a current Podman, both rootful and rootless, plus a direct test of whether a container on a Podman internal network can reach a host service.

## How it was run

Nested quay.io/podman/stable:v5.6 (privileged, test machine only) with the host's Docker Compose v2 plugin as provider, docker.io mirrored to mirror.gcr.io and the cloud proxy CA mounted (inner.sh). No systemd, so health checks were run by hand (hc-loop.sh, and a manual loop for the rootless run). Rootless run as the image's user 'podman' with pasta (rootless.sh) on a copy of the working tree.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Run 5 (before the healthcheck fix): ollama-mock unhealthy, CMD healthcheck split at spaces (SyntaxError). Run 6 (healthchecks without spaces): all 4 services healthy; the old Docker-only network check could not read Podman's network data and failed closed (exit 5). Run 7 rootful with check_networks_podman: all healthy, then refused: 'gives the host an address on rootful Podman' (exit 5, as designed). Run 9 rootless (after --userns=keep-id for gencert; the first rootless try failed with 'gencert: mkdir /certs/ca: permission denied'): all 4 services healthy, 'internal networks have no host address', probe-backend isolated 23/23, probe-gateway isolated 23/23, setup rc=0. Network test: rootful internal network reached a host listener through the gateway; rootless reached none of gateway, host address, 169.254.1.2, host.containers.internal; positive control reached.

passed 2, failed 0, skipped not counted; duration 3000.0 s.

## Failures and analysis

No product failures left. Test-machine limits: no systemd (health checks driven by hand), cgroup v1 (Podman 6.2 refuses it, so 5.6 was used), nested rlimits raised in containers.conf. Runs 5 to 7 used the working tree before commit 003c9ed; run 7 lacked only the rootless-only --userns=keep-id change, which does not touch the rootful path. Run 9 used exactly the committed setup.sh and compose files.

## Verdict: pass

No reason recorded.

## How to reproduce

See inner.sh and rootless.sh in artifacts/: podman run -d --privileged --network host -v REPO:/repo -v SCRATCH:/scratch -v /usr/libexec/docker/cli-plugins/docker-compose:/hostbin/docker-compose:ro quay.io/podman/stable:v5.6 bash /scratch/inner.sh; then as user podman: bash rootless.sh

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/hc-loop.sh`: other evidence
- `artifacts/inner.sh`: other evidence
- `artifacts/rootless.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/podman5-setup5.log`: log of the run
- `logs/podman5-setup6.log`: log of the run
- `logs/podman5-setup7-rootful.log`: log of the run
- `logs/podman5-setup9-rootless.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/network-isolation-test.md`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_165000Z_container-engine_003c9ed`
