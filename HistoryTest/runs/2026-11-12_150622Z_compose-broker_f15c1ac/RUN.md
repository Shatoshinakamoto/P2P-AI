# 2026-11-12_150622Z_compose-broker_f15c1ac — Post-merge check 2: shell regex bounds and docs after main's site-image script

- **Date (UTC) / duration:** 2026-11-12T15:06:22Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f15c1acd64baaec133ef417eafb20069bf483e89 / PR #416
- **Area / components under test:** compose-broker (unit test)
- **Machine:** cloud container

## What was tested and why

After merging main again (it added scripts/site-image-smoke.sh and the Federation Hub site image): no shell regex bound over 255 in deploy/ and scripts/, the token rule still holds, the docs bundle is current and every API route is documented. No Go code changed on main since the last check.

## How it was run

python3 scripts/test_shell_regex_bounds.py; build_docs_bundle.py --check; check_api_docs.py.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (tests); exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f15c1acd64ba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_150622Z_compose-broker_f15c1ac`
