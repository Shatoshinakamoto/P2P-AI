# 2026-11-15_153709Z_gateway_63a20e5 — Context pool size presets (standard|large): vet, full Go suite, race on new tests, compose wiring and hardening

- **Date (UTC) / duration:** 2026-11-15T15:37:09Z / 92.4 s
- **Requested by / task or thread:** thread: Optimize GPU model and test runs
- **Commit / branch / PR:** 63a20e56439978f1182d107e2e7f99b2859ed894 / 496
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

GATEWAY_CONTEXT_POOL_SIZE adds two fixed presets for the context pool limits. standard must keep the old limits exactly; large raises them for 100 to 500 MB codebases (owner decision 2026-11-15: unified-memory profiles only). Checks that unknown values and large without the pool fail closed, that stores apply their preset's read caps, that the project file limit follows the preset, and that deploy/compose.yml passes the value through.

## How it was run

bash check2.sh <repo>: go vet ./...; go test -count=1 ./...; go test -race on the new tests (TestSizes*, TestStoreUsesItsPresetReadCaps, TestContextPoolSizePreset, TestConfigSchemaMatchesConfig); scripts/check_embed_wiring.sh (compose interpolation incl. pool size default and large, compose hardening).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 1 (packages); exit code 0; duration 92.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts/check_embed_wiring.sh; (cd P2P-AI-Gateways/Go && go vet ./... && go test ./...)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_153709Z_gateway_63a20e5`
