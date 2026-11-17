# 2026-11-17_035729Z_tandemforge-windows_cc3073a — TandemForge Windows sandbox on Windows 11: first run (probe cannot start)

- **Date (UTC) / duration:** 2026-11-17T03:57:29Z / 960.0 s
- **Requested by / task or thread:** Join P2P-AI as a node thread
- **Commit / branch / PR:** cc3073a / TandemForge main cc3073a
- **Area / components under test:** tandemforge-windows (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of TandemForge's Windows host-runner adapter (hostrun/winsandbox.py) on a real Windows 11 PC, approved by the owner: the Windows and policy unit tests and the built-in 11-check sandbox self-test (runner.self_test). Then six diagnostic runs to find why the sandboxed probe could not start.

## How it was run

TandemForge packages/python at cc3073a copied as a tar (SHA-256 checked) into the PC test area D:\p2p-ai-ci\tfwin-1 (owner-approved folder). A throwaway venv there reused an existing venv's pytest and cryptography through a .pth file; nothing was installed. Every script ran hidden (wscript run-hidden.vbs, CREATE_NO_WINDOW). Scripts wincheck_tf.py to wincheck_tf7.py are in artifacts/; each diagnostic revoked its ACL grants in finally, and a last child ran revoke_stale.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Self-test: ok=false, all 11 checks false; the trampoline exited 127 ('the command could not be started'). Diagnostics: CreateProcessW failed with error 203 (ERROR_ENVVAR_NOT_FOUND) for any custom environment block; with LOCALAPPDATA added it started, but the program exited 0xC0000142 (DLL init failed). Switching off CREATE_NO_WINDOW or the child-process policy each made whoami run; UI limits and the handle list made no difference. Unit tests: test_hostrun_windows.py all passed; 11 failures in test_hostrun_policy.py, all from POSIX assumptions in the tests (mode-bit executables, HOME instead of USERPROFILE).

passed 172, failed 11, skipped not counted; duration 960.0 s.

## Failures and analysis

Product faults, both in winsandbox.run_confined: (1) the environment block lacked LOCALAPPDATA, which CreateProcessW needs for an AppContainer; (2) CREATE_NO_WINDOW makes Windows create a hidden console, i.e. a conhost.exe child, which PROCESS_CREATION_CHILD_PROCESS_RESTRICTED refuses. Test faults: policy tests assumed POSIX. Setup notes: the repo conftest needs pytest_asyncio (absent in the reused venv), so later runs used --noconftest; the first diagnostics used too short timeouts because icacls on the Python folder tree takes about 20 s.

## Verdict: fail

The sandbox could not start any program on Windows 11 at this commit; fail closed held (no host-os offered).

## How to reproduce

On Windows 11 with Python 3.12: extract TandemForge packages/python at cc3073a, put src on the path of a venv with pytest and cryptography, run wincheck_tf.py tf-<sha>.tar from the extracted folder's parent.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/fail-scripts/wincheck_tf.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf2.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf3.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf4.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf5.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf6.py`: other evidence
- `artifacts/fail-scripts/wincheck_tf7.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/fail-logs/out/pytest.log`: log of the run
- `logs/fail-logs/out/selftest.json`: log of the run
- `logs/fail-logs/out/steps.log`: log of the run
- `logs/fail-logs/out2/pytest.log`: log of the run
- `logs/fail-logs/out2/selftest.json`: log of the run
- `logs/fail-logs/out2/steps.log`: log of the run
- `logs/fail-logs/out3/diag.txt`: log of the run
- `logs/fail-logs/out3/pytest.log`: log of the run
- `logs/fail-logs/out3/steps.log`: log of the run
- `logs/fail-logs/out4/steps.log`: log of the run
- `logs/fail-logs/out5/buffer-python.txt`: log of the run
- `logs/fail-logs/out5/buffer-whoami.txt`: log of the run
- `logs/fail-logs/out5/clean.txt`: log of the run
- `logs/fail-logs/out5/none-python.txt`: log of the run
- `logs/fail-logs/out5/none-whoami.txt`: log of the run
- `logs/fail-logs/out5/str-python.txt`: log of the run
- `logs/fail-logs/out5/str-whoami.txt`: log of the run
- `logs/fail-logs/out6/both-python.txt`: log of the run
- `logs/fail-logs/out6/clean.txt`: log of the run
- `logs/fail-logs/out6/lad-python.txt`: log of the run
- `logs/fail-logs/out6/up-python.txt`: log of the run
- `logs/fail-logs/out7/all-whoami.txt`: log of the run
- `logs/fail-logs/out7/child-whoami.txt`: log of the run
- `logs/fail-logs/out7/clean.txt`: log of the run
- `logs/fail-logs/out7/hlist-whoami.txt`: log of the run
- `logs/fail-logs/out7/none-whoami.txt`: log of the run
- `logs/fail-logs/out7/nowin-whoami.txt`: log of the run
- `logs/fail-logs/out7/ui-whoami.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_035729Z_tandemforge-windows_cc3073a`
