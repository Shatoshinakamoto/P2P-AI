# 2026-11-23_111502Z_container-engine_8450e14 — W4: volunteer stack on the rootless Hyper-V podman machine (PC, runs 3 and 4): pass

- **Date (UTC) / duration:** 2026-11-23T11:15:02Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8450e149 / #625
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

deploy/volunteer/setup.sh --engine podman --mock-ollama --force on the rootless Hyper-V podman machine p2p-hyperv (Podman 5.8.10, Fedora CoreOS kernel 7.2.11, SELinux enforcing) on the Windows 11 PC, after the two fixes from runs 1-2. Run 3 at 93ca4eee (apt-installer stage), run 4 at 8450e149 (also :z on socket volumes).

## How it was run

Owner started the machine from an admin PowerShell; D:\p2p-ai-ci\podman\run-hyperv.sh as the normal user (fresh clone under C:\Users\<user>\p2p-hv, CONTAINER_CONNECTION=p2p-hyperv). Between runs: sockprobe.sh to test the socket-volume hypothesis. After run 4: podman inspect + cgroup files for the limits.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Run 3: every image built (stage mount works under SELinux), gateway, node and mock Ollama healthy; sandbox exited: bind of /run/p2p-sandbox/sandbox.sock permission denied. Probe: the second container cannot bind in a tmpfs volume another container mounted first; with :z it can. Run 4 (z on the socket mounts): setup rc=0, all 4 services healthy, internal networks have no host address, probe-backend 26/26 isolated, probe-gateway 26/26 isolated; memory/pids/cpu limits set in each container's cgroup (sandbox 1 GiB / 256 pids / 1 CPU), read-only root, no capabilities, non-root users.

passed 1, failed 1, skipped not counted.

## Failures and analysis

Run 3 failure fixed in 8450e149. Not covered: chat completion and code jobs through the gateway (volunteer_stack_check.py), the host canary, desktop app on Podman, macOS. Machine start/stop needs an admin shell (Podman 5.8).

## Verdict: pass

Run 4 at the final commit: setup finished, all services healthy, both isolation probes isolated, limits enforced.

## How to reproduce

Check out commit `8450e149` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/hv-sockprobe.log`: log of the run
- `logs/hyperv-setup-run3-key-lines.log`: log of the run
- `logs/hyperv-setup-run4-key-lines.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_111502Z_container-engine_8450e14`
