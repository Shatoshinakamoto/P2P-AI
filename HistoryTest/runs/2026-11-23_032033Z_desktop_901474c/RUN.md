# 2026-11-23_032033Z_desktop_901474c — Files and history: real agent run on the PC, node history read the way the app reads it

- **Date (UTC) / duration:** 2026-11-23T03:20:33Z / 0.1 s
- **Requested by / task or thread:** desktop admin port thread: Files and history PC check
- **Commit / branch / PR:** 901474c0 / not recorded
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The desktop Files and history page (core file_history.rs) had only hand-written unit data. This checks it on a real stack: a real model changes project files through the node's write tools, the Go node records them (NODE-SPEC 9.2), and the app's parsers read the node's real /changes answers.

## How it was run

PC, Docker Desktop, main 901474c0 (source tarball without HistoryTest/docs/branding). setup.sh --role both --ollama host --models qwen2.5-coder:7b --dev-tools. dk23_drive.py: throw-away key, project with notes.md and src/app.py, committed and copied to the node, agent run (qwen2.5-coder:7b; tools read_file, list_files, write_file, make_directory) asked to edit notes.md, make docs/, write docs/README.md and src/util.py; each write call auto-approved (INSECURE - DEV ONLY, throw-away stack). Then direct calls move_path src/app.py->src/main.py, write_file scratch.txt, delete_path scratch.txt. Then the app's exact commands: docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - http://127.0.0.1:8081/changes and ...?workspace=<id>&limit=500, plus a bad id. Stack taken down at the end. The captured answers were parsed in the cloud by the ignored test core/tests/file_history_live.rs (this run's command).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Driver 10/10 checks passed: copy ready, the model made 6 calls (1 read, 5 writes; 5 approved, the 6th write ended in a tool error the model caused, recorded nowhere since nothing changed). The node answered 8 history entries newest first: synced (version 1, 2 files), changed notes.md 34->36 bytes +1 -2, mkdir docs, created docs/README.md +2, created src/util.py +2, moved src/app.py->src/main.py, created and deleted scratch.txt. The bad id answered HTTP 400. file_history_live: 1 passed (every kind read, no 'other', newest first, lines counted, every tool entry names its tool).

passed 11, failed 0, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None. Note: the driver's final list_files with path '.' was refused as an invalid path (a driver argument mistake, not part of the check). The model rewrote notes.md slightly differently from the asked text (+1 -2), which the history reports truthfully.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Stage dk23.sh, dk23.cmd, dk23_drive.py and a source tarball in D:\p2p-ai-ci, run dk23.cmd, then P2P_LIVE_FILES_DIR=<folder with copies.json and changes.json> cargo test --test file_history_live -- --ignored --nocapture in P2P-AI-Desktop/core.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bad.out`: log of the run
- `logs/dk23.txt`: log of the run
- `logs/drive.out`: log of the run
- `logs/gateway.log`: log of the run
- `logs/node.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/changes.json`: test project as it was given to the test
- `projects/input/copies.json`: test project as it was given to the test
- `projects/input/dk23.cmd`: test project as it was given to the test
- `projects/input/dk23.sh`: test project as it was given to the test
- `projects/input/dk23_drive.py`: test project as it was given to the test
- `projects/input/file_history_live.rs`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_032033Z_desktop_901474c`
