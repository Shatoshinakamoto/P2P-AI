# 2026-11-11_195128Z_node-typescript_c88a7ca — TypeScript node tests after merging main (self-training together with the auto re-selection change)

- **Date (UTC) / duration:** 2026-11-11T19:51:28Z / 12.9 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** c88a7cac62db9fee5f96458171c918135b378d4b / claude/project-thread-wray30
- **Area / components under test:** node-typescript (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TypeScript node suite on the merge of main into the self-training branch. Main changed src/discovery.ts and its test (measured reputation before switching gateways) after the first run, so the suite was repeated on the merged tree.

## How it was run

npm test (tsc, then node --test) with Node.js 22.23.4 and TypeScript 5.9.3 from npm ci, Linux container, mock gateway and mock Ollama. The 4 skipped tests need a real Ollama (1) or Windows (3).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 257, failed 0, skipped 4; exit code 0; duration 12.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c88a7cac62db` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_195128Z_node-typescript_c88a7ca`
