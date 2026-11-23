# 2026-11-23_082354Z_split-sessions_4e1fb82 — Gateway-path split session e2e with the default resident head (lazy load), 0.5B on CPU

- **Date (UTC) / duration:** 2026-11-23T08:23:54Z / not recorded
- **Requested by / task or thread:** resident split head follow-up
- **Commit / branch / PR:** 4e1fb826 / claude/project-thread-6ls8ie
- **Area / components under test:** split-sessions (e2e test)
- **Machine:** cloud container

## What was tested and why

The S5 gateway path with p2pshard's new default (resident head, layers loaded with the first plan), including the forged-plan refusal through a resident head.

## How it was run

Cloud Linux CPU, split 12:24, same binaries as the helper run.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

11 of 11. Tail load 2.0 s, first answer 2.3 s (includes the head's load), second answer 0.3 s. A forged plan is refused by the head with exit code 2 logged, and the head keeps serving.

passed 11, failed 0, skipped not counted.

## Failures and analysis

The first attempt failed 'the tail served two sessions' (10/11): a resident head returns its answer before the tail logs the closed session, so the check read the log too early. Test timing only; the check now waits up to 15 s for the line (in this commit). Its log is kept in this record's logs as attempt1.

## Verdict: pass

All checks passed on the corrected script.

## How to reproduce

docs/commands/split-session-e2e.md

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sess-out3.log`: log of the run
- `logs/sess-out3/gateway.log`: log of the run
- `logs/sess-out3/p2pshard.log`: log of the run
- `logs/sess-out3/results.json`: log of the run
- `logs/sess-out3/tail.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_082354Z_split-sessions_4e1fb82`
