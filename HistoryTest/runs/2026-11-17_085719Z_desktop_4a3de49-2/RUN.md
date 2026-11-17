# 2026-11-17_085719Z_desktop_4a3de49-2 — Real volunteer stack on the PC: Sign-ins and keys, Models and Activity in the app window (dk21)

- **Date (UTC) / duration:** 2026-11-17T08:57:19Z / not recorded
- **Requested by / task or thread:** desktop thread, Pheonix's env visibility ask
- **Commit / branch / PR:** 4a3de497 / #546, #554
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The new Node pages and the Sign-ins and keys panel against a real setup made by setup.sh from main 4a3de497 (role both, llama3.2:1b, host Ollama through ollama-guard, the website), plus the Go node's GET /activity read live.

## How it was run

dk21-run.cmd: setup.sh --role both --models llama3.2:1b --website --website-admin-email [REDACTED:email] (placeholder address), then the app build. dk21-traffic.sh: one API key, two chat requests, one for an unknown model, then the node's /activity through docker compose exec. In the app: Open the folder, read the form and Sign-ins and keys, Show and Hide the website admin password, open Models and Activity. Then docker compose down. Logs redacted (user paths, keys, LAN addresses); screenshots are crops of the app window; the password screenshot is the masked one after Hide.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Setup exited 0 with the gateway, ollama-guard, node, sandbox and website running and both isolation probes isolated. Open filled the form with the Website box ticked and [REDACTED:email] (the new read-back). Sign-ins and keys listed the website, e-mail, gateway API, id, node name and models, and the three showable secrets masked; Show revealed the password, Hide masked it again; signing and data keys showed never shown. Models showed the node Joined, 2 served models loaded and in memory with VRAM, and 54 models in Ollama with sizes, families and digests. Activity showed 4 commands (workspace_prune, two run_inference, cancel_job), all ok. /activity answered live from the container. Finding, not a failure of these pages: the second chat request got 502 after 5001 ms because the node accepted the job only after 9390 ms and the gateway then cancelled it; passed to the soak and real-model thread.

passed 5, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `4a3de497` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots/1-signins-masked.jpg`: other evidence
- `artifacts/shots/2-password-hidden-again.jpg`: other evidence
- `artifacts/shots/3-models.jpg`: other evidence
- `artifacts/shots/4-activity.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk21-down.txt`: log of the run
- `logs/dk21-logs.txt`: log of the run
- `logs/dk21-setup.txt`: log of the run
- `logs/dk21-traffic.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/dk21-build.cmd`: test project as it was given to the test
- `projects/input/dk21-down.cmd`: test project as it was given to the test
- `projects/input/dk21-run.cmd`: test project as it was given to the test
- `projects/input/dk21-traffic.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 4 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085719Z_desktop_4a3de49-2`
