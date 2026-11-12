# 2026-11-12_110847Z_volunteer-stack_10a3c1a — Volunteer setup on NTFS-like folders (unit) and the Linux stack end to end after the Git Bash fix

- **Date (UTC) / duration:** 2026-11-12T11:08:47Z / 47.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 10a3c1abe454578fc0c6f71d1d546898a84a6c58 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** cloud container

## What was tested and why

The PC run rd11 found that deploy/volunteer/setup.sh stopped at mkdir -m on NTFS under Git Bash. setup.sh now tries the mode and goes on on Windows, and still stops on Linux and macOS. This checks both branches with NTFS-like stand-ins and then runs the whole Linux stack end to end to show nothing else changed.

## How it was run

projects/input/test_setup_modes.sh extracts set_mode and make_dir from setup.sh and runs them with mkdir and chmod stand-ins that fail like Git Bash on NTFS (win=1 must succeed, win=0 must fail) and once for real (mode 700). Then scripts/volunteer_stack_e2e.sh --replace --no-build with the images built for run 2026-11-12_105803Z_volunteer-compare_b1c09bc (commit b1c09bc6; this commit changes only setup.sh, the e2e script and docs, none of which goes into an image).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 47.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `10a3c1abe454` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/test_setup_modes.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_110847Z_volunteer-stack_10a3c1a`
