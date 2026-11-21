# 2026-11-21_181540Z_p2p-runner_ecf8cbd — p2p.py runner unit tests with the docker-p2p --no-pull, --e2e-check and --browser helpers

- **Date (UTC) / duration:** 2026-11-21T18:15:40Z / 0.2 s
- **Requested by / task or thread:** Check roadmap status for all three projects
- **Commit / branch / PR:** ecf8cbda683958031cc7b20e7796360d7851890b / not recorded
- **Area / components under test:** p2p-runner (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_p2p_runner.py: report/log redaction plus the new model-folder parser (traversal, symlinks, digests), the locked-down copy container and the stages' secret handling

## How it was run

python3 -I scripts/test_p2p_runner.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 55, failed 0, skipped 0 (tests); exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ecf8cbda6839` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_181540Z_p2p-runner_ecf8cbd`
