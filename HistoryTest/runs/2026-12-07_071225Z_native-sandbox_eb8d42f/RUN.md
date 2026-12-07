# 2026-12-07_071225Z_native-sandbox_eb8d42f — PR 667 re-check after merging main (PRs 665, 666): gateway flow+gateway, p2psandbox, desktop core+shell, release scripts

- **Date (UTC) / duration:** 2026-12-07T07:12:25Z / 265.5 s
- **Requested by / task or thread:** native sandbox thread
- **Commit / branch / PR:** eb8d42f7b0736e5145e9c476e4f55972dd468c69 / not recorded
- **Area / components under test:** native-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

PR 667 (linux.backends, installer-shipped native programs) after main moved (PRs 665 and 666 merged). Cloud evidence for the merge, per the cloud-first merge rule of 2026-12-07.

## How it was run

sh /tmp/fu-tests.sh (same command as run 2026-12-07_065304Z)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 21, failed 0, skipped 0 (tests); exit code 0; duration 265.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `eb8d42f7b073` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071225Z_native-sandbox_eb8d42f`
