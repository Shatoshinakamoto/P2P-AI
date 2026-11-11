# 2026-11-11_185356Z_web-fetch_2660b37 — Web runner image fails closed at start: default route, root, missing or wrong settings (16 checks)

- **Date (UTC) / duration:** 2026-11-11T18:53:56Z / 3.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (integration test)
- **Machine:** cloud container

## What was tested and why

The image p2p-ai/web:dev built from deploy/Dockerfile.web at this commit (by the Docker runs before this one). Checked: with no network the configuration is accepted and the record says internal; on an ordinary bridge network, which has a default route, the runner refuses to start (exit 2) for --check and for serving; it refuses to run as root; it refuses a missing gateway id, key file or proxy address (there is no direct mode to fall back to), a proxy address with a scheme, limits out of range (refused, never clamped), another value of P2P_WEB_ALLOW_DIRECT and a relative socket path; with P2P_WEB_ALLOW_DIRECT=1 (DEV ONLY) it starts on a bridge and reports network direct, which a node refuses; the image has no shell and its user is 10005:10001.

## How it was run

start-checks.sh (kept in projects/input with the public test key file of 64 zeros) runs docker run with --cap-drop ALL, no-new-privileges and a read-only root file system for each case and compares the exit code and the message. Docker 29.9.2, cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 3.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

docker build -f deploy/Dockerfile.web -t p2p-ai/web:dev . && sh start-checks.sh <folder with gateway_public_key_hex>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/gateway_public_key_hex`: test project as it was given to the test
- `projects/input/start-checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185356Z_web-fetch_2660b37`
