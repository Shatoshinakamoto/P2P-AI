# 2026-11-14_191935Z_selftrain_10fdd6b — Self-training batch st5b on the Windows PC: blocked modes, real model, Docker step

- **Date (UTC) / duration:** 2026-11-14T19:19:35Z / 521.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 10fdd6ba24bb15ff83c7c74053c6603654168312 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows checks of idle evaluation jobs after the st5 fixes: a control run with the mock Ollama (Go node), the TypeScript node held by battery_unknown, the Go and Python nodes held by user_input while a helper made zero-pixel mouse input, the Go and Python nodes with the real model qwen2.5:3b on the host Ollama, and the docker-selftrain compose test.

## How it was run

D:\p2p-ai-ci\run-st5b.cmd on a fresh clone of bundle st5b-10fdd6ba.bundle: scripts/test_mock_ollama.py, then scripts/selftrain_e2e.py --node go; --node typescript --expect-blocked battery_unknown; --node go/python --expect-blocked user_input with st5-input.ps1; --node go/python --ollama-url http://127.0.0.1:11434 --model qwen2.5:3b --timeout 600; then scripts/p2p.py docker-selftrain --report --logs. Everything on 127.0.0.1, no model download.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Mock drift check 9/9. control go 17 passed, 0 failed, 1 skipped; typescript battery_unknown 7/0; go user_input 7/0; python user_input 7/0; real go 16/0/2; real python 16/0/2. Native total 70 passed, 0 failed, 5 skipped (skips: POSIX file mode on Windows, and no generation counter on a real Ollama). The Docker step did not run: p2p.py rejected --report/--logs for docker-selftrain (exit 2). Start 19:19:35Z, done 19:28:16Z.

passed 70, failed 0, skipped 5; duration 521.0 s.

## Failures and analysis

Docker step: the --report/--logs option loop in scripts/p2p.py missed the docker-selftrain parser (a harness bug, fixed in 97df769f and rerun as batch st5c). No product failure.

## Verdict: partial

No reason recorded.

## How to reproduce

Run D:\p2p-ai-ci\run-st5b.cmd from a clone of the branch at 10fdd6ba on Windows with Go, Node and Python 3.12, and Ollama serving qwen2.5:3b on 127.0.0.1:11434.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/st5b-clone.log`: log of the run
- `logs/st5b-compose-ls-after.txt`: log of the run
- `logs/st5b-compose-ls-before.txt`: log of the run
- `logs/st5b-docker-selftrain.log`: log of the run
- `logs/st5b-done.txt`: log of the run
- `logs/st5b-e2e-blocked-battery-typescript-gateway.log`: log of the run
- `logs/st5b-e2e-blocked-battery-typescript-mock-ollama.log`: log of the run
- `logs/st5b-e2e-blocked-battery-typescript-node.log`: log of the run
- `logs/st5b-e2e-blocked-battery-typescript.log`: log of the run
- `logs/st5b-e2e-blocked-input-go-gateway.log`: log of the run
- `logs/st5b-e2e-blocked-input-go-mock-ollama.log`: log of the run
- `logs/st5b-e2e-blocked-input-go-node.log`: log of the run
- `logs/st5b-e2e-blocked-input-go.log`: log of the run
- `logs/st5b-e2e-blocked-input-python-gateway.log`: log of the run
- `logs/st5b-e2e-blocked-input-python-mock-ollama.log`: log of the run
- `logs/st5b-e2e-blocked-input-python-node.log`: log of the run
- `logs/st5b-e2e-blocked-input-python.log`: log of the run
- `logs/st5b-e2e-control-go-gateway.log`: log of the run
- `logs/st5b-e2e-control-go-mock-ollama.log`: log of the run
- `logs/st5b-e2e-control-go-node.log`: log of the run
- `logs/st5b-e2e-control-go.log`: log of the run
- `logs/st5b-e2e-real-go-gateway.log`: log of the run
- `logs/st5b-e2e-real-go-node.log`: log of the run
- `logs/st5b-e2e-real-go.log`: log of the run
- `logs/st5b-e2e-real-python-gateway.log`: log of the run
- `logs/st5b-e2e-real-python-node.log`: log of the run
- `logs/st5b-e2e-real-python.log`: log of the run
- `logs/st5b-env.log`: log of the run
- `logs/st5b-hash.txt`: log of the run
- `logs/st5b-mock.log`: log of the run
- `logs/st5b-ollama-ps-after.txt`: log of the run
- `logs/st5b-sha.txt`: log of the run
- `logs/st5b-start.txt`: log of the run
- `logs/st5b-ts-ci.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 6 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_191935Z_selftrain_10fdd6b`
