# 2026-11-12_182756Z_windows-vm-compose_310b9f0 — Windows VM compose: final runner settings for part 2b

- **Date (UTC) / duration:** 2026-11-12T18:27:56Z / 37.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-compose (integration test)
- **Machine:** cloud container

## What was tested and why

The static and run checks of run 2026-11-12_181523Z_windows-vm-compose_310b9f0 on the final files and image of part 2b, with the static part now also checking that the running VM's only mounts are /storage, /keys (gateway_pub, read-only) and /gateway (the public gateway folder, read-only).

## How it was run

bash windows_runner_compose.sh (a scratch copy of deploy/volunteer, a TEST ONLY overlay without KVM, a test key and a Linux test ISO; docker compose config, create, up --wait, QEMU and passt command lines, isoinfo, probe-windows, compose-hardening-check --running, down -v).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 37.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `310b9f0c42ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/windows_runner_compose.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_182756Z_windows-vm-compose_310b9f0`
