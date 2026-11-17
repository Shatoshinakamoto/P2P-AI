# 2026-11-17_041235Z_tandemforge-windows_c8e6cf2 — TandemForge Windows sandbox on Windows 11 after the start fixes: self-test 11/11

- **Date (UTC) / duration:** 2026-11-17T04:12:35Z / 252.0 s
- **Requested by / task or thread:** Join P2P-AI as a node thread
- **Commit / branch / PR:** c8e6cf2 / TandemForge claude/project-thread-c44h2m (c8e6cf2)
- **Area / components under test:** tandemforge-windows (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-check of the Windows host-runner adapter on the same Windows 11 PC after the fixes in TandemForge c8e6cf2: LOCALAPPDATA in the AppContainer environment, DETACHED_PROCESS instead of CREATE_NO_WINDOW, the AppContainer's own folder emptied after each job, and policy tests made Windows-aware.

## How it was run

Source tars tf-fix1.tar (fixes 1-2) and tf-fix2.tar (all fixes; identical code to c8e6cf2, which only added docs on top) copied with SHA-256 checks into D:\p2p-ai-ci\tfwin-1 and run hidden by wincheck_tf8.py and wincheck_tf9.py (artifacts/). Each run: a sandboxed python reports where TEMP/TMP/LOCALAPPDATA point and writes to TEMP; the real runner.self_test; pytest tests/test_hostrun_windows.py tests/test_hostrun_policy.py --noconftest. A last child revoked every recorded grant.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

out9 (c8e6cf2 code): self-test ok=true, 11 of 11 checks true (write/read workspace, write outside refused, protected file read and list refused, TCP refused, cmd.exe refused, runner not signalled, AppContainer, memory limit, kill on close). The sandboxed job's TEMP/TMP/LOCALAPPDATA point outside the job folder (Windows sets them to the profile's AC folder) and it could write there: 1 file left after the job, 0 after clear_container_folder. pytest: 182 passed, 5 skipped (POSIX mode-bit tests). out8 (fixes 1-2 only, old tests): self-test 11 of 11; pytest 172 passed, 11 failed (the POSIX test assumptions fixed in fix 2).

passed 182, failed not counted, skipped 5; duration 252.0 s.

## Failures and analysis

None at c8e6cf2. Not covered: a full job through a gateway on Windows (only the self-test probe ran through the trampoline and sandbox), and the frozen desktop build (fails closed by design).

## Verdict: pass

Self-test 11/11 and all Windows and policy tests pass on Windows 11; the container-folder cleanup removes what a job wrote.

## How to reproduce

As the previous run, with TandemForge at c8e6cf2 and wincheck_tf9.py.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/pass-scripts/wincheck_tf8.py`: other evidence
- `artifacts/pass-scripts/wincheck_tf9.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass-logs/out8/clean.txt`: log of the run
- `logs/pass-logs/out8/envdiag.txt`: log of the run
- `logs/pass-logs/out8/pytest.log`: log of the run
- `logs/pass-logs/out8/selftest.txt`: log of the run
- `logs/pass-logs/out8/steps.log`: log of the run
- `logs/pass-logs/out9/clean.txt`: log of the run
- `logs/pass-logs/out9/envdiag.txt`: log of the run
- `logs/pass-logs/out9/pytest.log`: log of the run
- `logs/pass-logs/out9/selftest.txt`: log of the run
- `logs/pass-logs/out9/steps.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_041235Z_tandemforge-windows_c8e6cf2`
