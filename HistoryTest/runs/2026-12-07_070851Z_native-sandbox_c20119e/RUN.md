# 2026-12-07_070851Z_native-sandbox_c20119e — NB5 toolchain packs: Go packs package + runner wiring (as non-root), desktop core/shell/UI checks, setup bundle

- **Date (UTC) / duration:** 2026-12-07T07:08:51Z / 49.3 s
- **Requested by / task or thread:** native sandbox thread
- **Commit / branch / PR:** c20119e8ea1e40ac6899c4ba27702ee33dd9c710 / not recorded
- **Area / components under test:** native-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

ADR-057 NB5 toolchain packs: internal/packs (manifest pins, digest check, unsafe archive refusals, lock tampering), p2psandbox wiring (Linux and Windows vet), desktop builtin packs settings and the install command, UI type check.

## How it was run

sh /tmp/nb5-tests.sh (Go as user nbtest via su; cargo test core builtin; cargo check + fmt shell; npm check + test; setup_bundle check)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 49.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c20119e8ea1e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070851Z_native-sandbox_c20119e`
