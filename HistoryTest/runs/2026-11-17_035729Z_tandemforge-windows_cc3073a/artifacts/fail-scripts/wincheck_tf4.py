"""wincheck_tf4.py - narrow down CreateProcessW error 203 (ERROR_ENVVAR_NOT_FOUND) in the AppContainer.

Starts whoami.exe and python -c print(42) through winsandbox.run_confined with the environment block
passed three ways: as-is (a str), as an explicit wide-char buffer, and None (inherit). Also records how
ctypes converts the str. Grants are revoked in finally. Test area only; no network.
"""
import os, subprocess, sys, time, traceback
root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out4"); os.makedirs(out, exist_ok=True)
vpy = os.path.join(root, "venv", "Scripts", "python.exe")
DIAG = r'''
import ctypes, json, os, sys, tempfile
from tandemforge.hostrun import winsandbox as w
res = {}
blk = w.env_block({"A": "1", "SystemRoot": r"C:\Windows"})
p = ctypes.c_wchar_p(blk)
res["ctypes_conv_len"] = len(ctypes.wstring_at(ctypes.cast(p, ctypes.c_void_p).value, len(blk)))
res["ctypes_conv_ok"] = ctypes.wstring_at(ctypes.cast(p, ctypes.c_void_p).value, len(blk)) == blk
api = w._api(); orig = api.k32.CreateProcessW; errs = []; mode = {"m": "str"}; keep = []
def cp(*a):
    a = list(a)
    if mode["m"] == "buffer":
        buf = ctypes.create_unicode_buffer(a[6], len(a[6]) + 1); keep.append(buf); a[6] = ctypes.cast(buf, ctypes.c_wchar_p)
    elif mode["m"] == "none":
        a[6] = None
    r = orig(*a); errs.append(ctypes.get_last_error()); return r
api.k32.CreateProcessW = cp
folder = sys.argv[1]
py = os.path.realpath(getattr(sys, "_base_executable", "") or sys.executable)
sysroot = os.environ.get("SystemRoot", r"C:\Windows")
base = tempfile.mkdtemp(prefix="diag4-", dir=folder); ws = os.path.join(base, "ws")
os.makedirs(os.path.join(ws, ".tmp"))
profile = w.profile_name(folder); sid = w.profile_sid(profile)
g = w.Grants(folder, sid); g.revoke_stale()
g.apply(w.plan_grants(ws, [], [os.path.dirname(os.path.abspath(w.__file__))], [py]))
env = {"SystemRoot": sysroot, "PATH": os.path.join(sysroot, "System32"), "TEMP": os.path.join(ws, ".tmp"), "TMP": os.path.join(ws, ".tmp")}
try:
    for m in ("str", "buffer", "none"):
        mode["m"] = m
        for name, tgt, argv in (("whoami", os.path.join(sysroot, "System32", "whoami.exe"), ["whoami"]),
                                ("python", py, [py, "-I", "-S", "-c", "print(42)"])):
            k = m + ":" + name
            try:
                res[k] = {"rc": w.run_confined(profile, tgt, argv, env, ws, {"as_mb": 1024, "cpu_s": 20})}
            except Exception as e:
                res[k] = {"error": type(e).__name__ + ": " + str(e)}
            res[k]["last_error"] = errs[-1] if errs else None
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
    r = subprocess.run([vpy, "-I", "-c", DIAG, st], capture_output=True, timeout=120, creationflags=0x08000000)
    open(os.path.join(out, "diag.txt"), "wb").write(r.stdout + b"\n--stderr--\n" + r.stderr[-4000:])
    log("diag rc=%d" % r.returncode)
except Exception:
    log("ERROR " + traceback.format_exc())
finally:
    open(os.path.join(out, "done.txt"), "w").write("done\n")
