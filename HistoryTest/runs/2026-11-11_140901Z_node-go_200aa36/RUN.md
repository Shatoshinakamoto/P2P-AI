# 2026-11-11_140901Z_node-go_200aa36 — Go node: full test suite with the idle eval_job worker (ADR-023 S2c)

- **Date (UTC) / duration:** 2026-11-11T14:09:01Z / 35.1 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 200aa36d5f3d40d6f332852381c5ada2027f047f / claude/project-thread-wray30
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go node test suite with the race detector, after adding the idle eval_job worker (selftrain_eval.go), the idle_work blocker and the move of the Linux power-supply test into idle_other_test.go. New tests: TestEvalJob* (body limits, preconditions, a full run, the answer cap, one at a time, preemption by a real inference job, stop on a lost idle condition, stop when the model is unloaded, the task deadline, shutdown).

## How it was run

go test ./... -race -count=1 in P2P-AI-Nodes/Go on a cloud Linux container. Mock gateway and mock Ollama of the package, loopback only, no real model. GOOS=windows go vet ./... was run separately (it compiles the test files for Windows; it does not run them).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 2 (packages); exit code 0; duration 35.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./... -race -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_140901Z_node-go_200aa36`
