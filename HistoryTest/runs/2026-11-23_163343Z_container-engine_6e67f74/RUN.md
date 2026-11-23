# 2026-11-23_163343Z_container-engine_6e67f74 — volunteer_stack_e2e.sh on the PC's Hyper-V podman machine at main (runs 1-2) + file-mode probe

- **Date (UTC) / duration:** 2026-11-23T16:33:43Z / not recorded
- **Requested by / task or thread:** Use Docker or Podman instead of WSL thread
- **Commit / branch / PR:** 6e67f743 / main
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First full run of scripts/volunteer_stack_e2e.sh on rootless Podman with cgroup v2 (W5 follow-up): setup from nothing, probes, file and mode checks, then chat and code jobs through the gateway (volunteer_stack_check.py --sandbox). The VM was started and stopped through the new admin scheduled tasks.

## How it was run

P2P_CONTAINER_ENGINE=podman CONTAINER_CONNECTION=p2p-hyperv bash scripts/volunteer_stack_e2e.sh --replace --no-canary, in a fresh clone of main under the user folder (only C:\Users\<user> is shared into the VM). Run 1 also set MSYS_NO_PATHCONV=1 for the whole script; run 2 did not. hv-tls-modes-probe.log: a throw-away 0644 and 0600 file mounted into a UID 10001 container.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Run 1: setup and probes pass; tls mode test fails; volunteer_stack_check.py could not start (path not converted). Run 2: 28 PASS, 1 FAIL, 3 SKIP: setup rc 0, probes isolated, chat 19 ms, code job prints 42 as the sandbox user, no network. Mode probe: both files show as -rw-rw-rw- 65534:65534 in the container and UID 10001 reads both.

passed 28, failed 1, skipped 3.

## Failures and analysis

Run 1 is a harness fault: MSYS_NO_PATHCONV=1 stopped Git Bash from converting /c/... for the Windows python.exe (invalid for the API part). Runs 1-2 FAIL 'file modes in tls/': not a product fault, the Windows-to-VM share does not carry POSIX modes, so 'UID 10001 cannot read tls/ca/ca.key' cannot hold. No stack container mounts tls/ca. Fixed in the test at 579217d9 (next run).

## Verdict: fail

One check failed on both runs; everything else passed in run 2

## How to reproduce

Start the machine (admin, or schtasks /Run /TN "P2P-AI Podman VM start"), then in Git Bash under C:\Users\<you>: P2P_CONTAINER_ENGINE=podman CONTAINER_CONNECTION=p2p-hyperv bash scripts/volunteer_stack_e2e.sh --replace --no-canary

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/hv-e2e-run1-pathconv.log`: log of the run
- `logs/hv-e2e-run2.log`: log of the run
- `logs/hv-tls-modes-probe.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_163343Z_container-engine_6e67f74`
