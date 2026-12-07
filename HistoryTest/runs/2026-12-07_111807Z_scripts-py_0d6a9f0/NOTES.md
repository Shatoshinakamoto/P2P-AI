# Notes for 2026-12-07_111807Z_scripts-py_0d6a9f0

## 2026-12-07 11:19 UTC

Verdict fail only because of test_matrix_stack_e2e.py, which needs the Docker runner image p2p-ai/sandbox:dev-core-debian12 (not in this cloud container). All other 51 script test files pass.
