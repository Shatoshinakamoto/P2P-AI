# 2026-11-12_164717Z_windows-vm_eacefb5 — Windows VM overlay in Docker without KVM: Microsoft-only download, isolated run, console password

- **Date (UTC) / duration:** 2026-11-12T16:47:17Z / 71.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** eacefb5be0432f04c1af4bc063d55405394baea3 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

Brings up deploy/volunteer/compose.windows.yml from this commit (a copy of deploy/volunteer with a test overlay: KVM=N, no /dev/kvm, a 50 MB download cap). Prepare step: windows-egress healthy, probe-windows-prep isolated, prepare without usable media ends with an error and leaves no marker, the proxy lets only *.microsoft.com through and refuses third-party mirrors. Run step (a small ISO stands in for Windows): the VM container is healthy, uses passt user mode, has CapEff SETUID+SETGID only, no tap or bridge, probe-windows isolated, the running hardening check passes, and new here B8: the console page on 8006 answers 401 without or with a wrong password and 200 with the VM's password.

## How it was run

Scratch harness cloud_windows_compose.sh (copied into projects/input); image p2p-ai/windows-vm:dev sha256:c7f2dba0bc62 built from this commit; cloud Docker without KVM (QEMU TCG).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 71.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `eacefb5be043` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_windows_compose.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_164717Z_windows-vm_eacefb5`
