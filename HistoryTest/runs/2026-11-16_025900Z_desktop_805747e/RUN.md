# 2026-11-16_025900Z_desktop_805747e — Gateway view: list, approve and revoke a real attached node (dk9)

- **Date (UTC) / duration:** 2026-11-16T02:59:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 805747ec / claude/project-thread-ewve7w
- **Area / components under test:** desktop (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Build the app with node approval, run a gateway-only stack and a node-only stack with a mock Ollama that joins it over the LAN, then in the window list the node, approve it (with the confirmation) and revoke it.

## How it was run

dk9-build.cmd (npm ci, check, tests, clippy -D warnings, cargo test, plain release refused, npm run release); dk9-stacks.sh (setup.sh --role gateway --public-host <LAN address> in D:\p2p-ai-ci\dk9; setup.sh --role node --mock-ollama --gateway-on-lan with the gateway's key, CA, pin and token files, project p2p-volnode, in D:\p2p-ai-ci\dk9nd); screen control: Gateway view, Refresh, Approve, OK, Revoke; dk9-down.sh.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build: every step exit 0, plain cargo build --release refused (101, intended). Stacks: gateway setup exit 0 (probes isolated, healthy); node setup exit 0 (probes isolated; gateway-relay, ollama-mock, p2p-node, sandbox running). Window: Refresh listed volunteer-node-b8b092 (claims 0 GB GPU, 8 GB RAM, 20 cores; model llama3.2:1b from the mock), state 'waiting for you', '1 node(s) attached, 1 waiting for approval.' Approve asked 'Approve volunteer-node-b8b092? It will receive your users' prompts, limited to what it claims now: ...'; after OK the state was 'approved, working' (routed). Revoke: back to 'waiting for you'. Down: both projects removed, 0 containers left. The owner's Ollama was not used (mock).

passed 5, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy dk9-src-805747ec.tar.gz (git archive of 805747ec) to D:\p2p-ai-ci; run dk9-build.cmd, then Git Bash dk9-stacks.sh, the window steps, then dk9-down.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk9-approved.jpg`: other evidence
- `artifacts/dk9-build.cmd`: other evidence
- `artifacts/dk9-down.sh`: other evidence
- `artifacts/dk9-revoked.jpg`: other evidence
- `artifacts/dk9-stacks.sh`: other evidence
- `artifacts/dk9-waiting.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk9-down.log`: log of the run
- `logs/dk9-stacks.log`: log of the run
- `logs/dk9.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_025900Z_desktop_805747e`
