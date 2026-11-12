# 2026-11-12_142744Z_decentralized-interop_c180c95 — Clusters against a real Go federation hub with a monitor key

- **Date (UTC) / duration:** 2026-11-12T14:27:44Z / 5.4 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** c180c95aa0c4b3e52e7eca0afccf8f8cebf71ad2 / not recorded
- **Area / components under test:** decentralized-interop (integration test)
- **Machine:** cloud container

## What was tested and why

Member joins the real Go hub; the site reads it with a monitor key (refused for admin changes), creates, relabels and joins a cluster through its own routes with the admin key, and sees the hub's 409 for a non-empty delete

## How it was run

node decentralized/gateway/scripts/interop-go-hub.mjs <fedhub built from cmd/federation-hub at this commit>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 5.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c180c95aa0c4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_142744Z_decentralized-interop_c180c95`
