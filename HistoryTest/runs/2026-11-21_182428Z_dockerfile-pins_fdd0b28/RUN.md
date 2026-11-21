# 2026-11-21_182428Z_dockerfile-pins_fdd0b28 — PC build of the pinned netem and punch-test images

- **Date (UTC) / duration:** 2026-11-21T18:24:28Z / 0.0 s
- **Requested by / task or thread:** Housekeeper
- **Commit / branch / PR:** fdd0b28bbe1984506ab24615eb498bb40543d483 (plus uncommitted changes) / claude/project-thread-0kt5oi
- **Area / components under test:** dockerfile-pins (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Every pinned Alpine 3.24 version resolves and tc works in the new Alpine netem image.

## How it was run

docker build -q -t <tag> - (Dockerfile on stdin, as load-soak.sh does); docker run tc -V; then docker rmi. Run on the PC through the remote exec tool; output copied into results.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fdd0b28bbe19` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_182428Z_dockerfile-pins_fdd0b28`
