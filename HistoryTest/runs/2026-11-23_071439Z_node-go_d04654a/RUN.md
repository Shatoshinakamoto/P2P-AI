# 2026-11-23_071439Z_node-go_d04654a — PC run 2 of reach 4b + IPv6: Go and desktop tests pass; punch NAT e2e not run (Docker Desktop engine down)

- **Date (UTC) / duration:** 2026-11-23T07:14:39Z / not recorded
- **Requested by / task or thread:** roadmap rank 8 thread
- **Commit / branch / PR:** d04654aa / claude/project-thread-2jylpu
- **Area / components under test:** node-go (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-check of run 1's two fixes (no address in the TCP punch error, path=tcp logged) and first PC run of the IPv6 direct path: Go reach and p2preach tests, desktop connectivity parser tests, and all 9 punch_nat_e2e.py scenarios.

## How it was run

Windows PC, hidden cmd window (run-r8c.cmd): clone of claude/project-thread-2jylpu plus the unpushed commits up to d04654aa from a git bundle (SHA-256 9b2aae2d... matches on both sides). go vet and go test -count=1 -v ./internal/reach/ ./cmd/p2preach/; cargo test --lib connectivity with msys2 gcc on PATH; python scripts/punch_nat_e2e.py --scenario all.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go: vet clean, 62 tests passed, reach and p2preach ok. Desktop: 7 of 7 connectivity tests passed (the build works now with msys2 gcc on PATH). Punch e2e: did not run. Every scenario failed at the image build because the Docker Desktop engine pipe did not exist, so the 9 'failed' results say nothing about the code.

passed 69, failed 0, skipped 9.

## Failures and analysis

The e2e part is invalid. Docker Desktop's Linux engine was not running at 07:02Z, and a Podman Hyper-V machine from another thread's test took the Docker pipe at 07:03Z. The e2e scenarios must be re-run when Docker Desktop is up again. The Go and desktop results are valid.

## Verdict: partial

No reason recorded.

## How to reproduce

Run run-r8c.cmd on a Windows PC with Go, Docker Desktop (running), Python, Rust and msys2 gcc.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8c-bundle-sha.txt`: log of the run
- `logs/r8c-desktop.log`: log of the run
- `logs/r8c-go.log`: log of the run
- `logs/r8c-punch.log`: log of the run
- `logs/r8c-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_071439Z_node-go_d04654a`
