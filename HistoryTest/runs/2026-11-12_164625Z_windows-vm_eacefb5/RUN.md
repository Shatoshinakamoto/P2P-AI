# 2026-11-12_164625Z_windows-vm_eacefb5 — Windows VM entry wrapper: refusals, console password and the prepared marker

- **Date (UTC) / duration:** 2026-11-12T16:46:25Z / 35.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** eacefb5be0432f04c1af4bc063d55405394baea3 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (integration test)
- **Machine:** cloud container

## What was tested and why

Runs p2p-ai/windows-vm:dev (sha256:c7f2dba0bc62, built from this commit's wrapper, same SHA-256 as the file) once per case: every refused setting (mode, secret, version, sizes, user name, ports, KVM, ARGUMENTS, HOST_PORTS, COMMAND, PASS, DHCP, DEBUG, NETWORK, SAMBA, proxies in run mode, the egress proxy in prepare mode, a run without the prepared marker) must stop with its exit code and fixed message and never print the password; the good case must reach dockur's own entry. New here: PASS (a second console password) is refused.

## How it was run

Scratch harness wrapper_cases.sh (copied into projects/input): docker run --rm --network none --cap-drop ALL --cap-add SETUID --cap-add SETGID --security-opt no-new-privileges, the secret mounted read-only, KVM=N, 40 s timeout per case.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 35.5 s.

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
- `projects/input/wrapper_cases.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_164625Z_windows-vm_eacefb5`
