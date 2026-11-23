# 2026-11-23_051732Z_security_3a1e4e0 — PC run 2 of the rank 7 security leftovers: fixed federation trace test, tracing e2e with Jaeger, C++ node TLS tests on W

- **Date (UTC) / duration:** 2026-11-23T05:17:32Z / not recorded
- **Requested by / task or thread:** roadmap rank 7 thread
- **Commit / branch / PR:** 3a1e4e0d / claude/project-thread-2jylpu
- **Area / components under test:** security (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of what failed in run 1 (2026-11-23_050728Z_security_2f057d8): the federation and tracing Go tests (with the fixed test), scripts/tracing_e2e.py after its two Windows fixes, and the C++ test binary that run 1 built with TLS, run directly so its per-test output is kept (ctest hides it on success).

## How it was run

Windows PC, hidden cmd window (run-r7b.cmd): shallow clone of claude/project-thread-2jylpu at b5f07f52 plus the unpushed commits up to 3a1e4e0d from a git bundle (SHA-256 checked on both sides). go test -count=1 -v -run 'FederationTrace|FedInferTraceparent|StartLinked|Tracing|ParseTraceparent|FederationHub|FederationMember|FederationNested' ./internal/gateway/; python scripts/tracing_e2e.py; p2pnode_tests.exe from run 1's build (C++ sources unchanged since 2f057d80); objdump -p of p2pnode.exe for its DLL imports.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go: 28 tests passed, 0 failed, 0 skipped, including the 4 new federation trace tests. Tracing e2e: 16 of 16 checks, including the overlay's listeners (only 4318 and 16686 on all addresses, 16685 on loopback) and the TRACES_MAX_TRACES bound, two inference traces, no prompt, answer or secret in any span. C++: 158 of 158 tests, including the 8 TLS tests on Windows (trusted CA, untrusted CA rejected, hostname mismatch rejected, pin, backup pins, client certificate, missing file, config rules). p2pnode.exe imports only Windows system DLLs (ADVAPI32, bcrypt, CRYPT32, KERNEL32, msvcrt, USER32, WS2_32): OpenSSL is linked statically.

passed 202, failed 0, skipped 0.

## Failures and analysis

None recorded.

## Verdict: pass

Every re-run check passed

## How to reproduce

Run artifacts/run-r7b.cmd next to the bundle on a Windows PC after run-r7a.cmd (it reuses run 1's C++ build folder).

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/r7b-bundle-sha.txt`: other evidence
- `artifacts/r7b-sha.txt`: other evidence
- `artifacts/run-r7b.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r7b-cpp-dlls.log`: log of the run
- `logs/r7b-cpp-tests.log`: log of the run
- `logs/r7b-go-trace.log`: log of the run
- `logs/r7b-tracing-e2e.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_051732Z_security_3a1e4e0`
