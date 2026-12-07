# 2026-12-07_042011Z_gateway_fa54edc — NR-11: is bucket-level Merkle anti-entropy worth it for member to hub/master inventories?

- **Date (UTC) / duration:** 2026-12-07T04:20:11Z / 0.1 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** fa54edc4d485c046c92ba57fded95a9376fa6424 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (eval test)
- **Machine:** cloud container

## What was tested and why

Decide with numbers whether the federation inventory link (member to hub or master) should move from root-only digests (full resend on change) to the 256-bucket exchange. Compares bytes of a full capacity record at 10/50/100/256 models (the cap), raw and gzip, against the 256-bucket table in hex plus one changed entry.

## How it was run

inventory_bytes.py builds capacity records shaped like fedMember.capacity() (name, one sha256 digest, node counts per trust level) with random digests, and a 256-entry hex hash table. Sizes only, no network.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I inventory_bytes.py (in projects/input)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/inventory_bytes.py`: test project as it was given to the test
- `projects/input/m.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_042011Z_gateway_fa54edc`
