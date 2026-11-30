# 2026-11-30_111852Z_winbox-codex_de98a60 — Codex Windows: loopback block after setup, native e2e 9/9, Windows unit tests

- **Date (UTC) / duration:** 2026-11-30T11:18:52Z / not recorded
- **Requested by / task or thread:** codex windows sandbox thread
- **Commit / branch / PR:** de98a60d / 638
- **Area / components under test:** winbox-codex (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

After the maintainer re-ran p2p-winbox-codex --setup (adds P2P-AI's WFP block for the sandbox account): what a codex-elevated job can reach; then the native end-to-end path gateway -> Go node (sandbox_addr) -> p2psandbox codex-elevated -> helper; and the Windows-only unit tests of the runner's helper plumbing.

## How it was run

PC, Windows 11, normal user. wb9-setup.cmd: --setup (UAC accepted by the maintainer), --check, wb8_net.py. wb6-e2e.cmd: python -I scripts/codex_windows_e2e.py --helper <exe> --keep (gateway, mock Ollama, runner on 127.0.0.1, node with sandbox_addr). go test -run 'Codex|HelperEnv|ConfineArgv' -v ./internal/sandbox on Windows.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Setup ok, --check lists codex-elevated. Network: job runs as the CodexSandboxOffline account; a 127.0.0.1 listener is NOT reached (curl 'Bad access', 0 hits); 1.1.1.1:443 blocked ('Bad access'). e2e 9/9: runner start-up proof, node attached over sandbox_addr, project committed, sync placed on codex-elevated (202), copy ready, windows.exec.run_command read a.txt, whoami ran as the sandbox account, copies name the backend, a [vm]-only flow gets no_capacity. Go Windows tests 4/4 PASS. Earlier attempts of this e2e in this session failed and led to fixes in de98a60d (setup_required: helper home; CreateProcessWithLogonW 267: USERPROFILE; argv[0] twice); the final run is on the fixed code.

passed 17, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

D:\p2p-ai-ci\winbox\wb9-setup.cmd ; wb6-e2e.cmd ; cd P2P-AI-Nodes/Go && go test -run 'Codex|HelperEnv|ConfineArgv' -v ./internal/sandbox

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/e2e.log`: log of the run
- `logs/gateway.log`: log of the run
- `logs/gotest.log`: log of the run
- `logs/node.log`: log of the run
- `logs/p2psandbox.log`: log of the run
- `logs/wb9-setup.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wb6-e2e.cmd`: test project as it was given to the test
- `projects/input/wb8_net.py`: test project as it was given to the test
- `projects/input/wb9-setup.cmd`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/wb9-net.json`: result file
- Secrets or personal details were blanked in 5 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_111852Z_winbox-codex_de98a60`
