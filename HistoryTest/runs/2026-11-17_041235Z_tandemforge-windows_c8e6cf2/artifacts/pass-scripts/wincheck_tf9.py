"""wincheck_tf9.py - re-check after fix 2 (DETACHED_PROCESS + LOCALAPPDATA + container folder emptied after each job) on the PC test area.

1. extract tf-fix2.tar into w2\\ (fresh folder); point the throwaway venv at it;
2. what a sandboxed python sees for TEMP/TMP/LOCALAPPDATA and whether it can write there;
3. the real sandbox self-test (runner.self_test), all 11 checks;
4. the Windows unit tests and the policy tests (repo conftest skipped: st1venv lacks pytest_asyncio).
Grants are revoked by the code under test; a final child revokes anything left. No network.
"""
import os, subprocess, sys, tarfile, time, traceback
root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out9"); os.makedirs(out, exist_ok=True)
vpy = os.path.join(root, "venv", "Scripts", "python.exe")
st = os.path.join(root, "st"); os.makedirs(st, exist_ok=True)
NOWIN = 0x08000000
def log(m):
    open(os.path.join(out, "steps.log"), "a").write(time.strftime("%H:%M:%S ") + m + "\n")
ENVDIAG = r'''
import json, os, sys, tempfile
from tandemforge.hostrun import winsandbox as w
folder = sys.argv[1]
py = os.path.realpath(getattr(sys, "_base_executable", "") or sys.executable)
sysroot = os.environ.get("SystemRoot", r"C:\Windows")
base = tempfile.mkdtemp(prefix="d9-", dir=folder); ws = os.path.join(base, "ws"); os.makedirs(os.path.join(ws, ".tmp"))
profile = w.profile_name(folder); g = w.Grants(folder, w.profile_sid(profile)); g.revoke_stale()
g.apply(w.plan_grants(ws, [], [], [py]))
code = ("import os\nfor k in ('TEMP','TMP','LOCALAPPDATA','USERPROFILE'):\n print(k, 'set' if os.environ.get(k) else 'unset', "
        "'in_ws' if os.environ.get(k,'').startswith(%r) else 'outside')\n"
        "t=os.environ.get('TEMP','')\ntry:\n open(os.path.join(t,'x.txt'),'w').write('x'); print('temp_write ok')\nexcept OSError as e: print('temp_write refused')\n") % ws
env = {"SystemRoot": sysroot, "PATH": os.path.join(sysroot, "System32"), "TEMP": os.path.join(ws, ".tmp"), "TMP": os.path.join(ws, ".tmp")}
try:
    print("rc", w.run_confined(profile, py, [py, "-I", "-S", "-c", code], env, ws, {"as_mb": 1024, "cpu_s": 20}))
    ac = w.container_folder(profile)
    def count(p):
        return sum(1 for _r, _d, fs in os.walk(p) for _f in fs)
    print("container_files_after_job", count(ac))
    print("cleared", w.clear_container_folder(profile))
    print("container_files_after_clear", count(ac))
finally:
    g.revoke_all()
'''
SELF = ("import json,sys,dataclasses;from tandemforge.hostrun import runner;"
        "print(json.dumps(dataclasses.asdict(runner.self_test(sys.argv[1]))))")
CLEAN = ("import sys;from tandemforge.hostrun import winsandbox as w;f=sys.argv[1];"
         "w.Grants(f,w.profile_sid(w.profile_name(f))).revoke_stale();print('revoked')")
try:
    work = os.path.join(root, "w3")
    log("extract")
    with tarfile.open(os.path.join(root, "tf-fix2.tar")) as t:
        t.extractall(work, filter="data")
    sp = os.path.join(root, "venv", "Lib", "site-packages", "tfcheck.pth")
    open(sp, "w").write(os.path.join(work, "src") + "\n" + r"D:\p2p-ai-ci\st1venv\Lib\site-packages" + "\n")
    for name, args, to in (("envdiag", [vpy, "-I", "-c", ENVDIAG, st], 180), ("selftest", [vpy, "-I", "-c", SELF, st], 300)):
        log(name)
        try:
            r = subprocess.run(args, capture_output=True, timeout=to, creationflags=NOWIN)
            open(os.path.join(out, name + ".txt"), "wb").write(r.stdout + b"\n--stderr--\n" + r.stderr[-3000:] + b"\nrc=%d" % r.returncode)
        except subprocess.TimeoutExpired:
            open(os.path.join(out, name + ".txt"), "w").write("TIMEOUT")
        log(name + " done")
    log("pytest")
    env = dict(os.environ, PYTEST_DISABLE_PLUGIN_AUTOLOAD="1")
    with open(os.path.join(out, "pytest.log"), "wb") as f:
        r = subprocess.run([vpy, "-m", "pytest", "-q", "--noconftest", "-p", "no:cacheprovider", "-rs",
                            "tests/test_hostrun_windows.py", "tests/test_hostrun_policy.py"],
                           cwd=work, stdout=f, stderr=subprocess.STDOUT, timeout=600, creationflags=NOWIN, env=env)
    log("pytest rc=%d" % r.returncode)
except Exception:
    log("ERROR " + traceback.format_exc())
finally:
    try:
        r = subprocess.run([vpy, "-I", "-c", CLEAN, st], capture_output=True, timeout=180, creationflags=NOWIN)
        open(os.path.join(out, "clean.txt"), "wb").write(r.stdout + r.stderr[-1000:])
    except Exception:
        log("clean failed")
    open(os.path.join(out, "done.txt"), "w").write("done\n")
