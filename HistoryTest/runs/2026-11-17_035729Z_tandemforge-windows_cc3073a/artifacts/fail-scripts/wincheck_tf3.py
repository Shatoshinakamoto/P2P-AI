"""wincheck_tf3.py - find why CreateProcessW fails in the AppContainer (test area only).

Sets up the same grants as the self-test, then starts two small programs with
winsandbox.run_confined in this process, recording GetLastError after CreateProcessW.
Also re-runs the unit tests without the repo conftest (st1venv lacks pytest_asyncio).
Security: only its own folder; grants are revoked in finally; no network.
"""
import ctypes, json, os, subprocess, sys, tempfile, time, traceback
root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out3"); os.makedirs(out, exist_ok=True)
NOWIN = 0x08000000
vpy = os.path.join(root, "venv", "Scripts", "python.exe")
DIAG = r'''
import ctypes, json, os, sys, tempfile
from tandemforge.hostrun import winsandbox as w
api = w._api(); orig = api.k32.CreateProcessW; errs = []
def cp(*a):
    r = orig(*a); errs.append(ctypes.get_last_error()); return r
api.k32.CreateProcessW = cp
folder = sys.argv[1]
py = os.path.realpath(getattr(sys, "_base_executable", "") or sys.executable)
sysroot = os.environ.get("SystemRoot", r"C:\Windows")
base = tempfile.mkdtemp(prefix="diag-", dir=folder); ws = os.path.join(base, "ws")
os.makedirs(os.path.join(ws, ".tmp"))
profile = w.profile_name(folder); sid = w.profile_sid(profile)
g = w.Grants(folder, sid); g.revoke_stale()
g.apply(w.plan_grants(ws, [], [os.path.dirname(os.path.abspath(w.__file__))], [py]))
env = {"SystemRoot": sysroot, "PATH": os.path.join(sysroot, "System32"), "TEMP": os.path.join(ws, ".tmp"), "TMP": os.path.join(ws, ".tmp")}
res = {"py": py}
try:
    for name, tgt, argv in (("python", py, [py, "-I", "-S", "-c", "print(42)"]),
                            ("whoami", os.path.join(sysroot, "System32", "whoami.exe"), ["whoami"])):
        try:
            res[name] = {"rc": w.run_confined(profile, tgt, argv, env, ws, {"as_mb": 1024, "cpu_s": 20})}
        except Exception as e:
            res[name] = {"error": type(e).__name__ + ": " + str(e)}
        res[name]["last_error"] = errs[-1] if errs else None
        errs.clear()
finally:
    g.revoke_all()
print(json.dumps(res))
'''
def log(m):
    open(os.path.join(out, "steps.log"), "a").write(time.strftime("%H:%M:%S ") + m + "\n")
try:
    st = os.path.join(root, "st"); os.makedirs(st, exist_ok=True)
    log("diag")
    r = subprocess.run([vpy, "-I", "-c", DIAG, st], capture_output=True, timeout=120, creationflags=NOWIN)
    open(os.path.join(out, "diag.txt"), "wb").write(r.stdout + b"\n--stderr--\n" + r.stderr[-4000:])
    log("diag rc=%d" % r.returncode)
    log("pytest")
    env = dict(os.environ, PYTEST_DISABLE_PLUGIN_AUTOLOAD="1")
    with open(os.path.join(out, "pytest.log"), "wb") as f:
        r = subprocess.run([vpy, "-m", "pytest", "-q", "--noconftest", "-p", "no:cacheprovider", "-rs",
                            "tests/test_hostrun_windows.py", "tests/test_hostrun_policy.py"],
                           cwd=os.path.join(root, "w"), stdout=f, stderr=subprocess.STDOUT, timeout=600,
                           creationflags=NOWIN, env=env)
    log("pytest rc=%d" % r.returncode)
except Exception:
    log("ERROR " + traceback.format_exc())
finally:
    open(os.path.join(out, "done.txt"), "w").write("done\n")
