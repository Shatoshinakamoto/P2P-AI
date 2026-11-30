# 2026-11-30_075506Z_winbox-codex_5fe7f96 — PC probes of p2p-winbox-codex without elevated setup (refusals, codex-restricted writes)

- **Date (UTC) / duration:** 2026-11-30T07:55:06Z / not recorded
- **Requested by / task or thread:** thread: Add Codex Windows sandbox support
- **Commit / branch / PR:** 5fe7f965 / claude/project-thread-wzspdq
- **Area / components under test:** winbox-codex (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Checks on Pheonix's Windows PC that the helper refuses bad requests before touching the sandbox, that codex-restricted writes work inside the workspace and are blocked in a user-profile folder, and that codex-elevated answers setup_required instead of showing a UAC prompt.

## How it was run

Release build of P2P-AI-Nodes/winbox-codex at 5fe7f965 (wb1-build.cmd, cargo build --locked --release --bins; cargo test 13/13). Then wb2-probe.cmd runs wb_probe.py as the normal user against target\release, with no --setup done.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

11/11 checks passed. Info check: a folder where Everyone has write access stayed writable under codex-restricted (documented Codex limit).

passed 11, failed 0, skipped not counted.

## Failures and analysis

Two earlier runs of this probe gave 9/10 and are not kept as separate runs; both failures were test-setup faults. (1) restricted_write_inside_ok failed because Python 3.14 tempfile.mkdtemp made an owner-only workspace (OWNER RIGHTS, no inherited entries) that a write-restricted token cannot write. Fixed by creating folders with os.makedirs. (2) restricted_write_outside_blocked then failed because the outside folder was under D:\p2p-ai-ci, which grants Everyone full control, and Codex's restricted tokens list Everyone as a restricting SID. This is a real library property, so it is now an info check plus a user-profile check. It is documented in docs/features/codex-windows-sandbox.md section 6 and SECURITY-LOG, and p2psandbox gained a sibling-write start-up probe.

## Verdict: pass

All checks that do not need elevated setup pass on the target OS.

## How to reproduce

On Windows: build with wb1-build.cmd (or cargo build --locked --release --bins in P2P-AI-Nodes/winbox-codex), then python wb_probe.py <release folder> <out folder>.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/wb2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/wb1-build.cmd`: test project as it was given to the test
- `projects/input/wb2-probe.cmd`: test project as it was given to the test
- `projects/input/wb_probe.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/wb2-out/results.json`: result file
- `results/wb2-out/summary.txt`: result file
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_075506Z_winbox-codex_5fe7f96`
