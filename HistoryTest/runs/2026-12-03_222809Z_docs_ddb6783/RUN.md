# 2026-12-03_222809Z_docs_ddb6783 — capacity_model.py unit tests and calculations.md currency (Pass 5 brainstorm)

- **Date (UTC) / duration:** 2026-12-03T22:28:09Z / 0.1 s
- **Requested by / task or thread:** pass-5-brainstorm
- **Commit / branch / PR:** ddb67834e4204c4a2d061c15c61caea863435c3d / arena/ba6119b1-p2p-ai
- **Area / components under test:** docs (unit test)
- **Machine:** cloud container

## What was tested and why

The offline capacity model behind docs/brainstorm (KV, roofline, fit, recommend, ladder, pipeline, vote, Erlang C, Strassen, golden-section, speculative) and the check that docs/brainstorm/calculations.md is regenerated.

## How it was run

python3 -I -m unittest discover -s scripts -p test_capacity_model.py -v on Python 3.11.2, Linux sandbox; stdlib only, no network, no models.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 27, failed 0, skipped 0; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddb67834e420` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-03_222809Z_docs_ddb6783`
