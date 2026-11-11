# 2026-11-11_185359Z_node-entrypoint_2660b37 — Node entrypoint: P2P_NODE_WEB_SOCKET is validated, written as web_socket for the Go node, refused for other languages (1

- **Date (UTC) / duration:** 2026-11-11T18:53:59Z / 1.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** node-entrypoint (integration test)
- **Machine:** cloud container

## What was tested and why

deploy/node-native-entrypoint.sh after adding P2P_NODE_WEB_SOCKET. Checked in the Go node's pinned base image (busybox sh and musl grep, as in the real image), with a stub in place of the node binary: a valid path is written as web_socket; without the variable no key is written; web and sandbox sockets together give both keys; the Python and Rust nodes refuse the variable (exit 2) instead of ignoring it; a relative path, a path with a quote that tries to add JSON keys, a path with a space, a path with a newline and a path of 101 bytes are refused before anything is written; a path of 100 bytes is accepted; the written file parses as JSON with web_socket at the top level.

## How it was run

entrypoint-web-socket.sh (kept in projects/input with run-cases.sh and the stub) runs the entrypoint in a container with no network, UID 10001, a read-only root file system and no capabilities; the token and the key are fixed test strings, not secrets. Docker 29.9.2, cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0 (packages); exit code 0; duration 1.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

sh entrypoint-web-socket.sh <folder with run-cases.sh and stub-p2pnode.sh>   (from the repository root)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/entrypoint-web-socket.sh`: test project as it was given to the test
- `projects/input/run-cases.sh`: test project as it was given to the test
- `projects/input/stub-p2pnode.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185359Z_node-entrypoint_2660b37`
