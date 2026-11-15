# 2026-11-15_174719Z_volunteer_879bdc1 — PR 493 after the rebase on main 83ba73f (with #495 and #496)

- **Date (UTC) / duration:** 2026-11-15T17:47:19Z / 175.5 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 879bdc14334232ea6b196e950c7b60ebb385c4b5 / 493
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Retest of PR 493 squashed and rebased on main after #495 (instant pickup in every node) and #496 (GPU speed-ups, context pool size presets). Conflicts were only the changelog, security log and generated files; both sides kept (changelog 470 headings = main + PR - base; security log 12 = 6 + 10 - 4), generated files regenerated.

## How it was run

Volunteer tests (hardware, ollama pick, options, roles, compare), guard tests, options check, compose hardening, embed wiring check, api docs check, Go node vet and tests, Go gateway vet and tests, docs bundle check, history verify.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 85, failed 0, skipped 0 (tests); exit code 0; duration 175.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `879bdc143342` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_174719Z_volunteer_879bdc1`
