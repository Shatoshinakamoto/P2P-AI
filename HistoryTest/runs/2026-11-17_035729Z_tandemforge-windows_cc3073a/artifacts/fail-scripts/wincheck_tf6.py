"""wincheck_tf6.py - which environment variable the AppContainer start needs; one variant per child process, each with a 20 s limit.

Variants: env block as str / as wide buffer / None, for whoami.exe and python -c print(42).
Each child records GetLastError and the exit code into out6\\<variant>.txt; a final child
revokes every recorded grant (revoke_stale), so nothing is left even when a child is killed.
Test area only; no network.
"""
import os, subprocess, sys, time
root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out6"); os.makedirs(out, exist_ok=True)
vpy = os.path.join(root, "venv", "Scripts", "python.exe")
st = os.path.join(root, "st"); os.makedirs(st, exist_ok=True)
ONE = r'''
import ctypes, json, os, sys, tempfile
from tandemforge.hostrun import winsandbox as w
folder, mode, name = sys.argv[1], sys.argv[2], "python"
api = w._api(); orig = api.k32.CreateProcessW; errs = []; keep = []
def cp(*a):
    a = list(a)
    r = orig(*a); errs.append(ctypes.get_last_error())
    sys.stderr.write("createprocess ok=%s err=%s\n" % (r, errs[-1])); sys.stderr.flush()
    return r
api.k32.CreateProcessW = cp
py = os.path.realpath(getattr(sys, "_base_executable", "") or sys.executable)
sysroot = os.environ.get("SystemRoot", r"C:\Windows")
base = tempfile.mkdtemp(prefix="d6-", dir=folder); ws = os.path.join(base, "ws")
os.makedirs(os.path.join(ws, ".tmp"))
profile = w.profile_name(folder); sid = w.profile_sid(profile)
g = w.Grants(folder, sid); g.revoke_stale()
g.apply(w.plan_grants(ws, [], [os.path.dirname(os.path.abspath(w.__file__))], [py]))
env = {"SystemRoot": sysroot, "PATH": os.path.join(sysroot, "System32"), "TEMP": os.path.join(ws, ".tmp"), "TMP": os.path.join(ws, ".tmp")}
if mode in ("lad", "both"):
    env["LOCALAPPDATA"] = os.environ["LOCALAPPDATA"]
if mode in ("up", "both"):
    env["USERPROFILE"] = os.environ["USERPROFILE"]
tgt, argv = {"whoami": (os.path.join(sysroot, "System32", "whoami.exe"), ["whoami"]),
             "python": (py, [py, "-I", "-S", "-c", "import os,json;print('ENV '+json.dumps(sorted(os.environ)));print('TEMP '+os.environ.get('TEMP',''))"])}[name]
res = {}
try:
    res["rc"] = w.run_confined(profile, tgt, argv, env, ws, {"as_mb": 1024, "cpu_s": 20})
except Exception as e:
    res["error"] = type(e).__name__ + ": " + str(e)
finally:
    g.revoke_all()
res["last_error"] = errs[-1] if errs else None
print("RESULT " + json.dumps(res))
'''
CLEAN = r'''
import sys
from tandemforge.hostrun import winsandbox as w
folder = sys.argv[1]
g = w.Grants(folder, w.profile_sid(w.profile_name(folder))); g.revoke_stale(); print("revoked")
'''
for mode in ("lad", "up", "both"):
    for name in ("python",):
        k = mode + "-" + name
        try:
            r = subprocess.run([vpy, "-I", "-c", ONE, st, mode, name], capture_output=True, timeout=150, creationflags=0x08000000)
            txt = r.stdout + b"\n--stderr--\n" + r.stderr[-3000:] + (b"\nrc=%d" % r.returncode)
        except subprocess.TimeoutExpired as e:
            txt = b"TIMEOUT\n" + (e.stdout or b"") + b"\n--stderr--\n" + (e.stderr or b"")[-3000:]
        open(os.path.join(out, k + ".txt"), "wb").write(txt)
r = subprocess.run([vpy, "-I", "-c", CLEAN, st], capture_output=True, timeout=60, creationflags=0x08000000)
open(os.path.join(out, "clean.txt"), "wb").write(r.stdout + r.stderr[-2000:])
open(os.path.join(out, "done.txt"), "w").write("done\n")
