# 2026-11-23_072914Z_container-engine_671afd5 — W4: volunteer setup on the rootless Hyper-V podman machine (PC, 2 runs)

- **Date (UTC) / duration:** 2026-11-23T07:29:14Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 671afd54 / #625
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

deploy/volunteer/setup.sh --engine podman --mock-ollama --force on a new rootless Hyper-V podman machine p2p-hyperv (4 CPUs, 8 GiB, 60 GiB; Podman 5.8.10, Fedora CoreOS kernel 7.2.11) on the Windows 11 Pro PC, from Git Bash, CONTAINER_CONNECTION=p2p-hyperv. Goal: the stack with its resource limits on Windows Podman (the WSL machine has no cgroup controllers).

## How it was run

Owner ran D:\p2p-ai-ci\podman-hyperv-setup.ps1 once as admin (Hyper-V Administrators + podman machine init), signed out/in, started the machine as admin. Then D:\p2p-ai-ci\podman\run-hyperv.sh (clone of branch claude/project-thread-0fo2r5 at 671afd54) as the normal user.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Machine: rootless=true, cgroup v2, systemd, controllers [cpu io memory pids]: the stack's limits can hold (setup's cgroup preflight passed). Run 1 (setup under D:): failed at the certificate step, statfs /mnt/d/... no such file (only C:\Users\<user> is shared into the VM). Run 2 (setup under C:\Users\<user>): certificates written, gateway and node images built, then the sandbox image build failed: RUN --mount bind of deploy/apt-install-pinned.sh from the build context -> Permission denied (SELinux enforcing in the VM). setup rc=4 both runs.

passed 0, failed 2, skipped not counted.

## Failures and analysis

Two blockers found. (1) drive sharing: documented (keep setup under the user folder or init with -v). (2) SELinux refuses build-context bind mounts: fixed in commit e8e3aa29 (mount from a scratch stage apt-installer); not yet re-run on the PC. Also: Podman 5.8 needs full admin for hyperv machine start/stop/inspect (Hyper-V Administrators not enough); podman info MemTotal showed 8.3 GB then 0.9 GB (Hyper-V dynamic memory); the running machine holds \\.\pipe\docker_engine so Docker Desktop cannot start.

## Verdict: fail

Setup did not finish on either run; both causes identified, one fixed after the run.

## How to reproduce

Check out commit `671afd54` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/hv-mounts.log`: log of the run
- `logs/hyperv-setup-run1.log`: log of the run
- `logs/hyperv-setup-run2-key-lines.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_072914Z_container-engine_671afd5`
