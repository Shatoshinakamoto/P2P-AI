# 2026-12-07_082640Z_node-go-answer-options_9c14b6f — Go node full suite with PRV-23b sampling pass-through and reasoning events

- **Date (UTC) / duration:** 2026-12-07T08:26:40Z / 46.8 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 9c14b6f3 / claude/project-thread-3srx2a
- **Area / components under test:** node-go-answer-options (unit test)
- **Machine:** cloud container

## What was tested and why

samplingOptions, think to Ollama, reasoning token events never mixed with answer text; regression of the whole node

## How it was run

go vet ./... && go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 8 (packages); exit code 0; duration 46.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9c14b6f3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082640Z_node-go-answer-options_9c14b6f`
