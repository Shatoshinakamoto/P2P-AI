# 2026-11-23_033802Z_tandemforge-accounts-e2e_2afa99f — TandemForge P2P-AI account sign-in through the real UI, account service and Go gateway

- **Date (UTC) / duration:** 2026-11-23T03:38:02Z / 4.1 s
- **Requested by / task or thread:** Finish TandemForge and IDE thread
- **Commit / branch / PR:** 2afa99f / TandemForge claude/project-thread-w0i40c (test harness at c78b9fd5)
- **Area / components under test:** tandemforge-accounts-e2e (e2e test)
- **Machine:** cloud container

## What was tested and why

TandemForge's sign-in with a P2P-AI account (ADR-030 A3) end to end: real p2p-accounts and Go gateway (accounts on, home pinned), TandemForge backend with its built UI, Chromium playing the person: sign in through the link fallback, one-time password change (short one refused), link a connection, Test lists models with the account token, a wrong gateway id refused, unlink, sign out.

## How it was run

node scripts/tandemforge_accounts_e2e.mjs --bin-dir <p2p-accounts and gateway built from P2P-AI main 901474c0> --tf <TandemForge 2afa99f with apps/desktop/dist from npx vite build> --python <TandemForge venv>. All on 127.0.0.1 with plain http (INSECURE - DEV ONLY). The script is new in this P2P-AI change (uncommitted at run time; a copy is saved as an artifact).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2afa99f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/tandemforge_accounts_e2e.mjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_033802Z_tandemforge-accounts-e2e_2afa99f`
