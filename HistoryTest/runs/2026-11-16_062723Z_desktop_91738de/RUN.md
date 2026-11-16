# 2026-11-16_062723Z_desktop_91738de — Gateway view: make, use and delete an API key against a real gateway (dk10)

- **Date (UTC) / duration:** 2026-11-16T06:27:23Z / not recorded
- **Requested by / task or thread:** restructure thread: Gateway view API keys
- **Commit / branch / PR:** 91738ded / claude/project-thread-ewve7w
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Build the app with the new API keys box on Windows, run a gateway-only stack, then in the window list keys, make a user key into a file, prove the key works, delete it and prove it stops working; also that an existing file name is refused without making a key.

## How it was run

dk10-build.cmd (npm ci, check, view tests, clippy -D warnings, shell tests, plain release refused, npm run release); core cargo test on Windows (after copying tests/data/test-ca.pem, which the git archive lacked because .gitignore ignored *.pem; fixed in a6fbd528); dk10-stack.sh (setup.sh --role gateway --public-host 127.0.0.1 in D:\p2p-ai-ci\dk10); screen control: Gateway view, Refresh, Make key (alice, 5000 tokens, trusted, D:\p2p-ai-ci\dk10\alice.key); dk10-usekey.sh after-make; Delete with confirmation; dk10-usekey.sh after-delete; Make key again into the same path; dk10-down.sh. The key file was deleted afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build: npm ci, check, view tests (8 of 8), clippy, shell tests (2 of 2), release all exit 0; plain cargo build --release 101 (intended). Core on Windows 24 of 24. Gateway setup exit 0, healthy. Refresh listed root (admin, no cap) and host-check (user). Make key: row alice, user, '0 of 5000 tokens, 0 requests', trusted; message named the file and never the key. Key file: 4 lines (3 comments, P2P_API_KEY=p2p-<43 chars>). GET /v1/usage with it: 200, name alice, cap 5000. Delete asked first; after OK the row was gone and 'The key for alice is deleted.' Same request after delete: 401. Make key into the existing file: 'a file with that name exists already; choose a new name', list unchanged (no key made). Down: left 0.

passed 6, failed 0, skipped not counted.

## Failures and analysis

The first core cargo test failed to compile: tests/data/test-ca.pem was not in the archive (ignored by .gitignore *.pem). Fixed by a .gitignore exception; rerun 24 of 24.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy dk10-src-91738ded.tar.gz (git archive of 91738ded) to D:\p2p-ai-ci, run dk10-build.cmd, dk10-st.cmd, the window steps, dk10-uk.cmd after-make / after-delete, dk10-dn.cmd.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk10-build.cmd`: other evidence
- `artifacts/dk10-dn.cmd`: other evidence
- `artifacts/dk10-down.sh`: other evidence
- `artifacts/dk10-existing-file-refused.jpg`: other evidence
- `artifacts/dk10-key-deleted.jpg`: other evidence
- `artifacts/dk10-key-made.jpg`: other evidence
- `artifacts/dk10-st.cmd`: other evidence
- `artifacts/dk10-stack.sh`: other evidence
- `artifacts/dk10-uk.cmd`: other evidence
- `artifacts/dk10-usekey.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk10-core.txt`: log of the run
- `logs/dk10-down.log`: log of the run
- `logs/dk10-stack.log`: log of the run
- `logs/dk10-usekey.log`: log of the run
- `logs/dk10.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_062723Z_desktop_91738de`
