# 2026-11-12_221425Z_test-matrix_ff0c1eb — test_matrix real stack, first run: 16 of 20 (two harness faults)

- **Date (UTC) / duration:** 2026-11-12T22:14:25Z / not recorded
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ff0c1eb / claude/project-thread-zbymsc
- **Area / components under test:** test-matrix (e2e test)
- **Machine:** cloud container

## What was tested and why

First real-stack run of test_matrix: native Go gateway, three native Go nodes, three hardened runner containers (p2p-ai/sandbox:dev Debian 13, TEST ONLY stand-ins Ubuntu 24.04 and Alpine 3.22).

## How it was run

python3 -I scripts/test_matrix_stack_e2e.py --image p2p-ai/sandbox:dev --image p2p-ai/test-standin-sandbox:ubuntu2404 --image p2p-ai/test-standin-sandbox:alpine322 --keep, with an uncommitted first draft of the script (committed later as 7242993 with both fixes).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

16 of 20 checks passed. The matrix itself worked: three environments, one entry each, the ubuntu-only test failed on ubuntu only, no peer ids, untrusted and self_reported.

passed 16, failed 4, skipped not counted.

## Failures and analysis

1) debian failed with 'No module named pytest': p2p-ai/sandbox:dev is the base runner image and has no pytest (only the dev-core images do). The tool reported this correctly per environment; the harness picked the wrong image. 2) The three copy_has_changes checks failed because the harness called write_file with the argument 'content' instead of 'text': write_file returned a tool error, the copy did not change, and test_matrix rightly tested every environment. The harness only checked the HTTP status.

## Verdict: fail

Harness faults, not product faults: fixed by using a Debian image with pytest and by calling write_file with text and checking is_error.

## How to reproduce

Check out commit `ff0c1eb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/matrix-first-run.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_221425Z_test-matrix_ff0c1eb`
