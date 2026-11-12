# 2026-11-12_163759Z_windows-vm_8cc3b88 — Windows VM frame: unit and static checks

- **Date (UTC) / duration:** 2026-11-12T16:37:59Z / 2.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8cc3b88b6aba66732ccdb292f243b53466b7e518 / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm (unit test)
- **Machine:** cloud container

## What was tested and why

Unit and static checks of the with-Windows release frame: p2pegress config ranges (MAX_CONN_S ceiling 14400) and the Microsoft-only allow-list, compose-hardening-check's new per-service capability, writable-root and devices allow-lists, setup.sh regex bounds and syntax, Dockerfile pins, and the static hardening check over the volunteer stack with compose.windows.yml and over the GPU and docker-tests overlays.

## How it was run

Scratch script unit.sh: go test/vet/gofmt for cmd/p2pegress and internal/egress (GOTOOLCHAIN=go1.27.4); python3 -I scripts/test_compose_hardening_check.py; scripts/test_shell_regex_bounds.py; bash -n; scripts/check-dockerfile-pins.py; scripts/compose-hardening-check.py --placeholders on four file/profile sets.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 19, failed 0, skipped 0 (tests); exit code 0; duration 2.1 s.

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
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_163759Z_windows-vm_8cc3b88`
