"""Round-3 diagnosis: which folder-creation calls give a folder the confined check cannot write into.

Runs four small programs as Windows mission checks through tandemforge.check_sandbox (wrap ->
run -> finish), the same path the backend uses, on a scratch project folder. Before each
finish() (which takes the grants back) it records `icacls` of the project root and of every
folder the program created. Local test tool, not part of any repo.

Usage: python acl-probe.py <scratch-root> <out-dir>
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
import time

sys.path.insert(0, r"D:\p2p-ai-ci\tf-ws\packages\python\src")
from tandemforge import check_sandbox  # noqa: E402

scratch, out = sys.argv[1], sys.argv[2]
db_dir = os.path.join(scratch, "db")
os.makedirs(db_dir, exist_ok=True)
# Scratch database path: the container profile and grant records live beside it, not in TF data.
check_sandbox.load(os.path.join(db_dir, "orchestrator.db"))
rep = check_sandbox.self_test()
py = sys.executable

ICACLS = os.path.join(os.environ.get("SystemRoot", r"C:\Windows"), "System32", "icacls.exe")


def icacls(path: str) -> str:
    r = subprocess.run([ICACLS, path], capture_output=True, text=True)
    return r.stdout + r.stderr


CASES = {
    "i_mkdir_default": "import os; os.mkdir('a'); open('a/x','w').write('1'); print('ok a')",
    "ii_mkdir_0o700": "import os; os.mkdir('b', 0o700); open('b/x','w').write('1'); print('ok b')",
    "iii_mkdtemp": "import tempfile; d=tempfile.mkdtemp(dir='.'); print('made', d); open(d+'/x','w').write('1'); print('ok', d)",
    "iv_pytest_tmp_path": None,
}

results = {"self_test_ok": rep.ok, "self_test_reason": rep.reason, "python": sys.version.split()[0], "cases": {}}
for name, code in CASES.items():
    proj = os.path.join(scratch, "proj-" + name)
    os.makedirs(proj, exist_ok=True)
    if code is None:
        with open(os.path.join(proj, "test_tmp.py"), "w", encoding="utf-8") as f:
            f.write(
                "def test_tmp_path(tmp_path):\n"
                "    p = tmp_path / 'x.txt'\n"
                "    p.write_text('1')\n"
                "    assert p.read_text() == '1'\n"
            )
        argv = [py, "-m", "pytest", "-q", "test_tmp.py"]
    else:
        argv = [py, "-c", code]
    before = set(os.listdir(proj))
    w = check_sandbox.wrap(argv, proj, proj, 120)
    if isinstance(w, str):
        results["cases"][name] = {"wrap_error": w}
        continue
    cmd, tmp = w
    t0 = time.time()
    try:
        r = subprocess.run(cmd, cwd=proj, capture_output=True, text=True, timeout=180)
        created = sorted(set(os.listdir(proj)) - before)
        acl = {"<project root>": icacls(proj)}
        for c in created:
            p = os.path.join(proj, c)
            if os.path.isdir(p):
                acl[c] = icacls(p)
        # pytest's tmp_path lives in the private temp folder (TEMP points there): list and record it.
        tmp_dirs = []
        for root, dirs, _files in os.walk(tmp):
            for d in dirs:
                full = os.path.join(root, d)
                tmp_dirs.append(os.path.relpath(full, tmp))
                if len(tmp_dirs) <= 6:
                    acl["<tmp>/" + os.path.relpath(full, tmp)] = icacls(full)
        acl["<tmp root>"] = icacls(tmp)
        results["cases"][name] = {
            "argv_tail": argv[1:],
            "exit": r.returncode,
            "seconds": round(time.time() - t0, 1),
            "stdout": r.stdout[-4000:],
            "stderr": r.stderr[-4000:],
            "created_in_project": created,
            "dirs_in_private_tmp": tmp_dirs[:20],
            "icacls": acl,
        }
    finally:
        check_sandbox.finish(tmp)
    results["cases"][name]["icacls_project_after_finish"] = icacls(proj)

check_sandbox._revoke_tools()
with open(os.path.join(out, "acl-probe.json"), "w", encoding="utf-8") as f:
    json.dump(results, f, indent=2)
print(json.dumps({k: (v.get("exit"), v.get("created_in_project")) for k, v in results["cases"].items()}))
