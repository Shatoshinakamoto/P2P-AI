# 2026-11-12_170557Z_windows-vm_87282cc — Windows VM overlay in Docker without KVM after the VNC fix

- **Date (UTC) / duration:** 2026-11-12T17:05:57Z / 72.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 87282ccab2ea42749cbad2cf0fe677e645b56051 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

The full overlay test again on the commit with DISPLAY=disabled and the deny-by-default environment: prepare step (Microsoft-only proxy healthy, isolated prepare network, only *.microsoft.com let through and third-party mirrors refused, no marker after a failed prepare) and run step (healthy, passt user mode, CapEff SETUID+SETGID, no tap or bridge, probe-windows isolated, status page 401/401/200, running hardening check).

## How it was run

Scratch harness cloud_windows_compose.sh (copied into projects/input); image p2p-ai/windows-vm:dev sha256:18ab1f3d9444 built from this commit; cloud Docker without KVM (QEMU TCG), a small Linux ISO in place of Windows.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 72.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `87282ccab2ea` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_windows_compose.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170557Z_windows-vm_87282cc`
