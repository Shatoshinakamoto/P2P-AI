# 2026-12-07_072851Z_native-sandbox_ab1732a — NB5 toolchain packs end to end on Linux: real Node.js 26.14.0 pack installed by p2psandbox and run inside linux-native

- **Date (UTC) / duration:** 2026-12-07T07:28:51Z / 7.8 s
- **Requested by / task or thread:** native sandbox thread
- **Commit / branch / PR:** ab1732a381605d5ed76ed7d64b5f5afd429c82cd (plus uncommitted changes) / not recorded
- **Area / components under test:** native-sandbox (e2e test)
- **Machine:** cloud container

## What was tested and why

ADR-057 NB5. gateway + Go node + p2psandbox (linux-native) + p2p-nativebox on loopback, no container engine. p2psandbox --install-packs downloads the pinned Node.js pack from nodejs.org (SHA-256 checked), the runner adds it read-only, and a workspace tool runs node from the pack inside the sandbox; jobs cannot write into the packs folder. Re-run of 2026-12-07_072827Z (proxy port fixed in the wrapper).

## How it was run

/tmp/nbrun.sh python3 scripts/native_sandbox_e2e.py --helper /tmp/nbh/p2p-nativebox --packs-dir /home/[REDACTED:username]/packs (as non-root user nbtest; fresh, empty packs folder)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ab1732a38160` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_072851Z_native-sandbox_ab1732a`
