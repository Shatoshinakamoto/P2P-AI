# Round 3, Part B4: pytest "Access is denied" inside the Windows check sandbox

**Verdict: the guess is confirmed.** On Python 3.14.10 (Windows 11, non-admin), a folder created inside the
AppContainer with `os.mkdir(path, 0o700)` or `tempfile.mkdtemp()` gets a *protected* owner-only DACL
(SYSTEM, Administrators, OWNER RIGHTS; no inherited entries), so it has no entry for the container's SID. The
confined process can create the folder but cannot write into it. A plain `os.mkdir(path)` inherits the project's
grant and works.

## How it was run

* `acl-probe.py` (copy in this folder; source `D:\p2p-ai-ci\click-drv\acl-probe.py`), run with the tf-ws venv
  Python 3.14.10 (base: py 3.14 under `<home>\AppData\Local\Programs\Python\Python314`), branch head 948951d.
* For each case: `tandemforge.check_sandbox.load(<scratch>\db\orchestrator.db)` (scratch database path, so the
  container profile and grant records were not TandemForge's own), `wrap(argv, proj, proj, 120)` -> run the
  trampoline command -> `icacls` of the project root and every folder the program created (while granted) ->
  `finish(tmp)` -> `icacls` of the project root again. Self-test: ok. Each case had its own fresh scratch project.
* The confined program was the venv's `python.exe` (3.14.10), i.e. exactly what a mission check runs.
* Output: `acl-probe.json` (full stdout/stderr and every icacls output), `acl-probe.log` (console + times).

## Results

| Case | Code | Exit | Result | ACL of the created folder |
|---|---|---|---|---|
| i | `os.mkdir('a'); open('a/x','w').write('1')` | 0 | **writes** | inherited: container SID `(I)(OI)(CI)(M)`, Everyone, SYSTEM, Administrators + Low integrity label `(NW)` |
| ii | `os.mkdir('b', 0o700); open('b/x','w').write('1')` | 1 | **PermissionError [Errno 13] 'b/x'** | `SYSTEM:(OI)(CI)(F)`, `Administrators:(OI)(CI)(F)`, `OWNER RIGHTS:(OI)(CI)(F)`, Low label; **no (I) entries, no container SID** |
| iii | `d=tempfile.mkdtemp(dir='.'); open(d+'/x','w')` | 1 | **PermissionError [Errno 13]** (folder `tmp…` created) | same protected owner-only DACL as ii |
| iv | pytest 9.2.0, one test using `tmp_path` (cache plugin on) | 1 | **ERROR at setup**: `PermissionError: [WinError 5] Access is denied: '<home>\AppData\Local\Packages\tandemforge.hostrun.<id>\AC\Temp\pytest-of-unknown'`; plus the same two `PytestCacheWarning: could not create cache path … [WinError 5] Access is denied: '…\pytest-cache-files-…'` as in the earlier click-through; two empty `pytest-cache-files-*` folders left in the project | `pytest-cache-files-*`: same protected owner-only DACL; `__pycache__` (plain mkdir): inherited, writable |

Control, outside the sandbox (same py 3.14, ordinary user): `os.mkdir('a')` -> inherited ACL;
`os.mkdir('b', 0o700)` and `tempfile.mkdtemp()` -> the same protected `SYSTEM / Administrators / OWNER RIGHTS` DACL.
So the DACL comes from Python, not from the sandbox; the sandbox only makes it matter, because an AppContainer
access check also needs an entry for the package SID and `OWNER RIGHTS` matches only the user.

## Extra findings

1. **`tmp_path` does not use the check's private temp folder.** `check_sandbox` sets `TEMP`/`TMP` to its private
   `tf-check-*` folder, but the confined process saw the AppContainer's own `…\Packages\<profile>\AC\Temp` (Windows
   replaces TEMP/TMP for AppContainer processes). pytest's base temp `pytest-of-<user>` is created there with mode
   0o700, so every `tmp_path` / `tmpdir` test fails at setup in the sandbox, not just the cache.
2. `pytest-of-unknown`: `getpass.getuser()` finds no user name in the cleared environment (`USERNAME` is not passed).
   Harmless, but it names the folder "unknown".
3. The private `tf-check-*` root itself is made by `tempfile.mkdtemp` (protected DACL) and works only because
   `check_sandbox` then grants the SID on it explicitly (`(OI)(CI)(R,W,D)`), consistent with the above.
4. **AppContainer profiles pile up**: 49 `TandemForge.HostRun.*` profiles exist under `<home>\AppData\Local\Packages`
   (all with empty `AC\Temp`), from earlier test runs and backends; nothing in the code deletes a profile
   (`DeleteAppContainerProfile` is not used anywhere). Only the profile this probe created was deleted (below).
5. One older `tf-check-*` folder (created 2026-11-22 00:16Z, not from this run) is still in the user's temp folder;
   left as it is.

## Fix ideas (for the PR author to choose; not tested here)

* The confined process cannot add the SID to a folder it just made, so the fix has to stop the protected DACL or
  avoid the 0o700 folders. Options: (1) a small `sitecustomize` on the confined Python's path that drops
  `mode=0o700` from `os.mkdir` on Windows inside the sandbox (only affects folders inside already-granted trees);
  (2) for pytest only: `-p no:cacheprovider` plus a `--basetemp` folder the backend creates and grants *before* the
  run. Note pytest also creates `--basetemp` itself with 0o700 when it does not exist, and may recreate it, so (2)
  needs checking; (1) also covers project code that calls `mkdtemp()` itself.
* Add a Windows test that runs a `tmp_path` test through `check_sandbox.wrap` (case iv) so this is caught.

## Cleanup (verified)

* `finish()` removed the project and temp grants for every case (`icacls_project_after_finish` in the JSON shows no
  container SID). Tool-folder grants were revoked with `_revoke_tools()`; `icacls /findsid` for the probe's SID on the
  venv, its Scripts folder and the Python 3.14 folder: "No files with a matching SID was found".
* The probe's own AppContainer profile (`TandemForge.HostRun.4a4db96ffac3fe84f7c6b77e`) was deleted with
  `DeleteAppContainerProfile` (HRESULT 0); its folder is gone.
* Scratch folder `D:\p2p-ai-ci\acl-r3` (4 projects, the outside-sandbox control, scratch db/state) deleted.
