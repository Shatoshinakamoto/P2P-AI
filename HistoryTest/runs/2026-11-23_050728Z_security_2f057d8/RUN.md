# 2026-11-23_050728Z_security_2f057d8 — PC run 1 of the rank 7 security leftovers: Go gateway, web unit tests, C++ node with TLS on Windows, tracing with Jaeger

- **Date (UTC) / duration:** 2026-11-23T05:07:28Z / not recorded
- **Requested by / task or thread:** roadmap rank 7 thread
- **Commit / branch / PR:** 2f057d80 / claude/project-thread-2jylpu
- **Area / components under test:** security (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Rank 7 changes: federation trace links (Go gateway), the web app's traceparent, the bounded Jaeger config, the trivy Sigstore check in ci-install-scanners.sh and the C++ node's TLS on Windows with static MSYS2 OpenSSL. Run on the maintainer's PC only (no GitHub Actions, by the maintainer's rule).

## How it was run

Windows PC, hidden cmd window (run-r7a.cmd in artifacts): shallow clone of claude/project-thread-2jylpu at b5f07f52 plus the unpushed commits from a git bundle (SHA-256 in artifacts). 1) go test -v on the federation and tracing tests, then go test -count=1 ./... (P2P-AI-Gateways/Go). 2) npm ci, vitest run tests/unit, tsc --noEmit (P2P-AI-Web/TypeScript). 3) C++ node: cmake -G Ninja with MSYS2 gcc 16.2.0 and OpenSSL 3.6.5 (static), build, ctest. 4) python scripts/tracing_e2e.py against jaegertracing/jaeger:2.23.0 (digest pinned) with deploy/volunteer/tracing/jaeger.yaml. 5) scripts/ci-install-scanners.sh in buildpack-deps:trixie-curl (digest pinned) via r7a-scanners.sh: a normal install of gitleaks and trivy, then a copy with a wrong allowed signer that must fail. Note: the bundle on the PC was the one before commit fdc9e8ba (the network share served the older copy), so the commit under test is 2f057d80.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go: every package ok except internal/gateway, where 1 new test failed (TestFederationTraceContextOnlyToMembersThatTakeIt); all other federation and tracing tests passed (27 in the verbose group). Web: 13 files, 156 of 156 tests passed; tsc clean. C++: configure printed 'p2pnode: TLS enabled (OpenSSL 3.6.5)', build ok, ctest 1 of 1 (p2pnode_tests) passed in 70 s. Scanners: gitleaks 8.30.1 and trivy 0.76.1 installed, 'signature verified ... reusable-release.yaml@refs/tags/v0.76.1'; the wrong-signer copy exited 1 with 'no matching CertificateIdentity' and installed nothing. Tracing e2e: Jaeger started hardened, the trace bound check passed, the listener check failed, and the gateway did not start.

passed 165, failed 2, skipped 0.

## Failures and analysis

1) Go: test fault, not product: the test called parseHubCapacity with a Go-typed map (ints), while the hub always parses JSON-decoded records (float64); fixed in 9cb9da72 by decoding through JSON first. 2) tracing_e2e listener check: Docker Desktop's dual-stack kernel shows wildcard binds as ':::16686' and ':::4318' instead of 0.0.0.0; the listeners were the intended three, so the check was too strict (fixed in 3a1e4e0d). 3) tracing_e2e: the gateway failed with 'socket: The requested service provider could not be loaded or initialized' because the script started it with an environment without SystemRoot (Winsock needs it); test-harness fault, fixed in 3a1e4e0d. Both e2e fixes and the Go test fix are re-run in PC run 2.

## Verdict: fail

One Go test and the tracing e2e failed; all three causes are test-harness faults, fixed and re-run in run 2

## How to reproduce

On a Windows PC with Go 1.27, Node 24, Python 3.14, Docker Desktop and MSYS2 (mingw-w64-x86_64-gcc, cmake, ninja, openssl): run artifacts/run-r7a.cmd with the bundle next to it.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/r7a-bundle-sha.txt`: other evidence
- `artifacts/r7a-env.log`: other evidence
- `artifacts/r7a-scanners.sh`: other evidence
- `artifacts/r7a-sha.txt`: other evidence
- `artifacts/run-r7a.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r7a-cpp-build.log`: log of the run
- `logs/r7a-cpp-configure.log`: log of the run
- `logs/r7a-cpp-test.log`: log of the run
- `logs/r7a-go-all.log`: log of the run
- `logs/r7a-go-trace.log`: log of the run
- `logs/r7a-scanners.log`: log of the run
- `logs/r7a-tracing-e2e.log`: log of the run
- `logs/r7a-web-npm.log`: log of the run
- `logs/r7a-web-tsc.log`: log of the run
- `logs/r7a-web-unit.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_050728Z_security_2f057d8`
