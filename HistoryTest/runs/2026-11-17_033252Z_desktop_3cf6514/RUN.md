# 2026-11-17_033252Z_desktop_3cf6514 — Desktop core pull_model against a live Go gateway (TLS, fake slow Ollama)

- **Date (UTC) / duration:** 2026-11-17T03:32:52Z / 30.3 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 3cf65141176f3721bb4ab729266eeb552962f4f3 / PR #512
- **Area / components under test:** desktop (integration test)
- **Machine:** cloud container

## What was tested and why

Proves the parts unit tests cannot: the per-request 62-minute timeout (a 14 s pull returns although the usual limit is 10 s), the gateway's 502 answer is read with its per-target result, and a second pull while one runs gets the plain 'another pull' message (409). Peer targets are not covered here (no attached node in the cloud); they use the same request with peer_ids.

## How it was run

projects/input/live.sh builds the gateway from this commit, makes a throwaway CA and cert, starts projects/input/fake_ollama.py on 127.0.0.1:11435 and the gateway on 127.0.0.1:18443, runs core/tests/pull_live.rs (ignored tests) and prints the gateway's pull log lines.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (packages); exit code 0; duration 30.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

mkdir work && bash projects/input/live.sh <repo> projects/input/fake_ollama.py work

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/fake_ollama.py`: test project as it was given to the test
- `projects/input/live.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_033252Z_desktop_3cf6514`
