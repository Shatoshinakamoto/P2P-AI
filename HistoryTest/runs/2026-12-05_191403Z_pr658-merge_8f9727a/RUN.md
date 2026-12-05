# 2026-12-05_191403Z_pr658-merge_8f9727a — PR 658 squashed onto main 8f9727a8 without the private mirror: Go node+gateway, directory, scripts, repo checks

- **Date (UTC) / duration:** 2026-12-05T19:14:03Z / 184.5 s
- **Requested by / task or thread:** Merge ready open pull requests
- **Commit / branch / PR:** 8f9727a886d5e6a2d5819d89b3d4d09efbdbb2ba (plus uncommitted changes) / PR 658
- **Area / components under test:** pr658-merge (integration test)
- **Machine:** cloud container

## What was tested and why

PR 658 (brainstorm passes 6-10) squashed onto P2P-AI main 8f9727a8 with its P2P-AI-Private/ mirror removed (maintainer's decision 2026-12-05) and its colliding ids renumbered (pages 09-14 to 15-20, ADR-046..054 to 048..056, D23..D55 to D31..D63, queue rows 11..21 to 16..26). Conflicts in 20 files resolved by keeping both sides.

## How it was run

Working tree of the staged squash (not yet committed). verify_658.sh: go vet + go test for P2P-AI-Nodes/Go and P2P-AI-Gateways/Go; npm ci + npm test for decentralized/directory; pytest for capacity_model, license_policy, nexus_profile_contract, node_entrypoint, licence mirror sync, build_docs_bundle; nexus_profile_contract check (P2P-AI side only), licence mirror check, setup_bundle check (list regenerated first: main's list was missing 23 files from other threads), DOCUMENTATION.md --check, Dockerfile pins, workflow YAML parse, entrypoint bash -n. Not run: desktop/web lint, Tauri clippy, Docker builds, the nexus-engine side of the contract.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 20, failed 0, skipped 0 (packages); exit code 0; duration 184.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

squash-merge the renumbered PR branch onto main; bash verify_658.sh

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/verify_656.sh`: test project as it was given to the test
- `projects/input/verify_658.sh`: test project as it was given to the test
- `projects/input/verify_deps.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_191403Z_pr658-merge_8f9727a`
