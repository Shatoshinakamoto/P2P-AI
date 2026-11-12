# 2026-11-12_165915Z_windows-vm_c3d03b0 — Windows VM container: which ports listen and which answer on win_internal (re-run)

- **Date (UTC) / duration:** 2026-11-12T16:59:15Z / 59.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c3d03b0f204cc6a7fdaf5177f1610b412fe48f40 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-12_165904Z after fixing the harness (timeout cannot run a shell function). dockur starts QEMU with -vnc :0 (display web), so a raw VNC server may listen on all container addresses next to the password-protected console page on 8006. Lists the container's listening TCP sockets and tries common dockur ports from another container on win_internal. Expected for a safe frame: only 8006 (basic auth) and the ports passt forwards into the VM answer.

## How it was run

Scratch harness ports_check.sh (copied into projects/input): run mode of compose.windows.yml from main c3d03b0f with a TEST ONLY overlay (KVM=N, no /dev/kvm) and a small Linux ISO; /proc/net/tcp in the container; Python socket connects from the ollama-guard image on the internal network.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 59.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c3d03b0f204c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/ports_check.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_165915Z_windows-vm_c3d03b0`
