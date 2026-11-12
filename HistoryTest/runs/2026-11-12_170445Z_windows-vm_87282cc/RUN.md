# 2026-11-12_170445Z_windows-vm_87282cc — Windows VM container ports after the fix: no VNC, no QEMU control ports

- **Date (UTC) / duration:** 2026-11-12T17:04:45Z / 59.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 87282ccab2ea42749cbad2cf0fe677e645b56051 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

After forcing DISPLAY=disabled and running dockur with a deny-by-default environment: the run-mode VM container must listen outside loopback only on 3389 (passt into the VM) and 8006 (password-protected status page), and from another container on win_internal 5900 (VNC) and 7100-7102 (QEMU monitor, QMP, serial) must be closed even though the container's environment asks dockur to open them; 8006 must answer (probe-windows depends on it). Compare 2026-11-12_165915Z_windows-vm_c3d03b0, where 5900 answered with an RFB banner.

## How it was run

Scratch harness ports_check.sh (copied into projects/input): run mode of compose.windows.yml from this commit with a TEST ONLY overlay (KVM=N, no /dev/kvm, MONITOR/QMP/SERIAL/DISPLAY set), a small Linux ISO, image sha256:18ab1f3d9444; /proc/net/tcp in the container; Python socket connects from the ollama-guard image on the internal network.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 59.5 s.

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
- `projects/input/ports_check.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170445Z_windows-vm_87282cc`
