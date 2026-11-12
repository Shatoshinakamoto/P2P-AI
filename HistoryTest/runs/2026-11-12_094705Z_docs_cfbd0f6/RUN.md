# 2026-11-12_094705Z_docs_cfbd0f6 — API docs coverage check: unit tests

- **Date (UTC) / duration:** 2026-11-12T09:47:05Z / 0.3 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** cfbd0f693e034ae7066f55fc187cddc1cf0df014 / claude/project-thread-rlz1bm
- **Area / components under test:** docs (unit test)
- **Machine:** cloud container

## What was tested and why

Unit tests of scripts/check_api_docs.py, the new check that every HTTP route in the source is named in docs/api/. Covers path normalisation, the regex expander and its form cap, template matching, the source scan (literals, regexes, sub-routes, Next.js methods, Rust test modules, client-only routes), coverage pass and fail, refusal of symlinks out of the root and oversized files, and exit codes 0, 1 and 2.

## How it was run

python3 -I scripts/test_check_api_docs.py on the cloud container. Fake repositories in temporary folders; one test also runs the real check on this checkout.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git checkout <commit>; python3 -I scripts/test_check_api_docs.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_094705Z_docs_cfbd0f6`
