# 2026-12-07_041341Z_node-go_4708935 — NR-15 follow-up: Go node fit card from a real nexus-fit report, plus full node suite

- **Date (UTC) / duration:** 2026-12-07T04:13:41Z / 51.5 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 470893524a4535db36dae794fd8bb2ee7f5e4cf1 (plus uncommitted changes) / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The Go node reads a nexus-fit --eta 0.2 --json report (fit_report) and maps GGUF names to served tags (fit_models) to send capabilities fit_card for the gateway's fit routing. Checks: strict, fail-closed parsing (14 hostile reports, 5 bad mappings, oversized file), only served installed tags sent, wire shape within the gateway parseFitCard limits, a real nexus-fit report parses, and the rest of the node suite still passes.

## How it was run

nexus-engine nexus-fit built with cargo build --release -p nexus-runtime --bin nexus-fit at nexus-engine HEAD, run on qwen2.5-0.5b-instruct-q4_k_m.gguf (Hugging Face Qwen/Qwen2.5-0.5B-Instruct-GGUF, sha256 74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db; weights not archived). Report kept as testdata/fit/nexus-fit-qwen2.5-0.5b.json and in artifacts. Then go vet and go test ./... for the Go node module.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 51.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test -count=1 ./... ; regenerate the report with nexus-fit --eta 0.2 --json MODEL.gguf

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/nexus-fit-qwen2.5-0.5b.json`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_041341Z_node-go_4708935`
