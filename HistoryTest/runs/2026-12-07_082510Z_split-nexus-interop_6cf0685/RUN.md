# 2026-12-07_082510Z_split-nexus-interop_6cf0685 — ADR-038 E5: p2psplit helper PKI (no URI constraint) with NEXUS and C++ stages, qwen2.5 0.5B

- **Date (UTC) / duration:** 2026-12-07T08:25:10Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 6cf06858905696079e7012bd98c9c00e102d5d44 / not recorded
- **Area / components under test:** split-nexus-interop (e2e test)
- **Machine:** cloud container

## What was tested and why

The new p2psplit CA (splitlocal.IssuePKI, DNS+IP constraints only) used by every NEXUS/C++ head-tail pairing over mTLS, to prove rustls accepts it (it refused the old URI-constrained CA)

## How it was run

Built a throw-away Go test binary that writes IssuePKI output (trust domain p2p.test, peers node-a/node-b) and ran nexus-engine scripts/p2pg_stage_e2e.py (main 7846072e) with its PKI step replaced by that output; nexus-runtime release build of nexus-engine PR 465; C++ stages built against llama.cpp from llama-cpp-python 0.3.38 (not the pinned commit)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

8 of 8 runs exit 0 (raw and ChatML, all four pairings); ChatML answers identical; replayed plan refused

passed 8, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `6cf068589056` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/e2e-split.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/output/cpp-head_cpp-tail_chatml.head.log`: finished project after the run
- `projects/output/cpp-head_cpp-tail_chatml.tail.log`: finished project after the run
- `projects/output/cpp-head_cpp-tail_raw.head.log`: finished project after the run
- `projects/output/cpp-head_cpp-tail_raw.tail.log`: finished project after the run
- `projects/output/cpp-head_nexus-tail_chatml.head.log`: finished project after the run
- `projects/output/cpp-head_nexus-tail_chatml.tail.log`: finished project after the run
- `projects/output/cpp-head_nexus-tail_raw.head.log`: finished project after the run
- `projects/output/cpp-head_nexus-tail_raw.tail.log`: finished project after the run
- `projects/output/nexus-head_cpp-tail_chatml.head.log`: finished project after the run
- `projects/output/nexus-head_cpp-tail_chatml.tail.log`: finished project after the run
- `projects/output/nexus-head_cpp-tail_raw.head.log`: finished project after the run
- `projects/output/nexus-head_cpp-tail_raw.tail.log`: finished project after the run
- `projects/output/nexus-head_nexus-tail_chatml.head.log`: finished project after the run
- `projects/output/nexus-head_nexus-tail_chatml.tail.log`: finished project after the run
- `projects/output/nexus-head_nexus-tail_raw.head.log`: finished project after the run
- `projects/output/nexus-head_nexus-tail_raw.tail.log`: finished project after the run
- `projects/output/results.json`: finished project after the run
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 4 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082510Z_split-nexus-interop_6cf0685`
