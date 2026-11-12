# 2026-11-12_164037Z_windows-vm_8cc3b88 — Windows VM overlay in Docker without KVM: Microsoft-only download, isolated run

- **Date (UTC) / duration:** 2026-11-12T16:40:37Z / 71.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8cc3b88b6aba66732ccdb292f243b53466b7e518 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

compose.windows.yml on the cloud's Docker 29.9.2, where there is no KVM, so QEMU runs without acceleration (TEST ONLY overlay). Prepare step: the Microsoft-only proxy starts healthy, the prepare network reaches only that proxy, dockur's download attempts go through it, every host outside microsoft.com (dockur's third-party mirrors) is refused, and a prepare step without usable media leaves no prepared marker. Run mode: the VM container boots (a small Linux test ISO stands in for Windows) with only SETUID and SETGID effective, user-mode networking, no tap or bridge interface, becomes healthy, its network passes the isolation probe, and the running hardening check passes.

## How it was run

cloud_windows_compose.sh (in projects/input) copies deploy/volunteer from this checkout, adds compose.windows-cloudtest.yml (KVM=N, devices reset, 50 MB proxy cap), a test env and a random test password, then runs: up windows-egress; run probe-windows-prep; run windows-prepare (timeout 420 s); read the proxy log; then puts alpine-virt-3.24.4-x86_64.iso (SHA-256 157d353f8e54252cad2d9812a0d56bb7fa2231fc154a110e1d180d7480ef8b4f, from dl-cdn.alpinelinux.org) as custom.iso plus the marker into the volume, up windows --wait, reads /proc/1/status and /sys/class/net in the container, runs probe-windows and compose-hardening-check.py --running. Images p2p-ai/windows-vm:dev and p2p-ai/egress:dev built from this commit.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 71.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8cc3b88b6aba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_windows_compose.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_164037Z_windows-vm_8cc3b88`
