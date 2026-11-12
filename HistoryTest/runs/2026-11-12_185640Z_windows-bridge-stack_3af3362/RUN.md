# 2026-11-12_185640Z_windows-bridge-stack_3af3362 — Windows node and socket bridge: Compose, setup.sh and a cloud stack with a stand-in runner (second run)

- **Date (UTC) / duration:** 2026-11-12T18:56:40Z / 53.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 3af3362454e7c23b9bc99b62f0079c78845856be (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-bridge-stack (integration test)
- **Machine:** cloud container

## What was tested and why

Part 3a of the Windows VM release: the resolved Compose files give windows-bridge and p2p-node-windows the designed networks, mounts, users and settings (own and remote gateway), both pass the static hardening check, setup.sh adds compose.windows-remote.yml only with a remote gateway and turns on runs for admin keys with --windows; then a stack with the own gateway, the mock Ollama and a Python stand-in for the VM's runner on win_internal:7400 shows the node -> Unix socket -> bridge -> windows:7400 path (info requests and the gateway's probe job), the gateway listing the Windows node with a Windows sandbox and no models, the isolation of win_internal, the running hardening check and the sandbox dropped when the runner stops. Second run after the harness fixes noted in 2026-11-12_185511Z.

## How it was run

bash bridge_stack.sh (in the input folder): docker compose config, compose-hardening-check.py, setup.sh in a scratch copy of deploy/volunteer (the one KVM check container answered by a stand-in, no KVM here), docker compose up with a TEST ONLY overlay replacing the VM by the stand-in. Images: p2p-ai/egress:dev and p2p-ai/node:go built from this tree; p2p-ai/gateway:go = an earlier image's alpine stage with the gateway binary built on the host from this tree with the Dockerfile's flags (Docker builds here cannot download Go modules through the cloud proxy).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 53.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3af3362454e7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/bridge_stack.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_185640Z_windows-bridge-stack_3af3362`
