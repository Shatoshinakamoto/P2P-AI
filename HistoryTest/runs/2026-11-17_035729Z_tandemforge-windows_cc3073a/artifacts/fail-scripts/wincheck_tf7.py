"""wincheck_tf7.py - find which confinement setting makes a started program fail with 0xC0000142.

whoami.exe (no extra grants needed) is started through winsandbox.run_confined with LOCALAPPDATA in
the environment, with one setting switched off per variant: UI limits, CREATE_NO_WINDOW, the child
process policy, the handle list, or all four. Each variant runs in its own child with a 60 s limit
and revokes its grants; a final child revokes anything left. Test area only; no network.
"""
import os, subprocess, sys
root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out7"); os.makedirs(out, exist_ok=True)
vpy = os.path.join(root, "venv", "Scripts", "python.exe")
st = os.path.join(root, "st"); os.makedirs(st, exist_ok=True)
ONE = r'''
import ctypes, json, os, sys, tempfile
from tandemforge.hostrun import winsandbox as w
folder, variant, name = sys.argv[1], sys.argv[2], sys.argv[3]
off = set(variant.split("+"))
api = w._api(); k = api.k32
o_sij, o_upa, o_cp = k.SetInformationJobObject, k.UpdateProcThreadAttribute, k.CreateProcessW
def sij(h, cls, p, n):
    if cls == w.JobObjectBasicUIRestrictions and ("ui" in off or "all" in off):
        return 1
    return o_sij(h, cls, p, n)
def upa(lst, f, attr, v, n, a, b):
    if attr == w.PROC_THREAD_ATTRIBUTE_CHILD_PROCESS_POLICY and ("child" in off or "all" in off):
        return 1
    if attr == w.PROC_THREAD_ATTRIBUTE_HANDLE_LIST and ("hlist" in off or "all" in off):
        return 1
    return o_upa(lst, f, attr, v, n, a, b)
errs = []
def cp(*a):
    a = list(a)
    if "nowin" in off or "all" in off:
        a[5] &= ~w.CREATE_NO_WINDOW
    r = o_cp(*a); errs.append(ctypes.get_last_error()); return r
k.SetInformationJobObject, k.UpdateProcThreadAttribute, k.CreateProcessW = sij, upa, cp
py = os.path.realpath(getattr(sys, "_base_executable", "") or sys.executable)
sysroot = os.environ.get("SystemRoot", r"C:\Windows")
base = tempfile.mkdtemp(prefix="d7-", dir=folder); ws = os.path.join(base, "ws")
os.makedirs(os.path.join(ws, ".tmp"))
profile = w.profile_name(folder); sid = w.profile_sid(profile)
g = w.Grants(folder, sid); g.revoke_stale()
extra = [py] if name == "python" else []
g.apply(w.plan_grants(ws, [], [], extra))
env = {"SystemRoot": sysroot, "PATH": os.path.join(sysroot, "System32"), "TEMP": os.path.join(ws, ".tmp"),
       "TMP": os.path.join(ws, ".tmp"), "LOCALAPPDATA": os.environ["LOCALAPPDATA"]}
tgt, argv = {"whoami": (os.path.join(sysroot, "System32", "whoami.exe"), ["whoami"]),
             "python": (py, [py, "-I", "-S", "-c", "print(42)"])}[name]
res = {}
try:
    res["rc"] = w.run_confined(profile, tgt, argv, env, ws, {"as_mb": 1024, "cpu_s": 20})
    res["rc_hex"] = hex(res["rc"])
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
for variant, name in (("none", "whoami"), ("ui", "whoami"), ("nowin", "whoami"), ("child", "whoami"),
                      ("hlist", "whoami"), ("all", "whoami")):
    k = variant + "-" + name
    try:
        r = subprocess.run([vpy, "-I", "-c", ONE, st, variant, name], capture_output=True, timeout=60, creationflags=0x08000000)
        txt = r.stdout[-1500:] + b"\n--stderr--\n" + r.stderr[-1500:] + (b"\nrc=%d" % r.returncode)
    except subprocess.TimeoutExpired as e:
        txt = b"TIMEOUT\n" + (e.stdout or b"")[-1500:] + b"\n--stderr--\n" + (e.stderr or b"")[-1500:]
    open(os.path.join(out, k + ".txt"), "wb").write(txt)
r = subprocess.run([vpy, "-I", "-c", CLEAN, st], capture_output=True, timeout=120, creationflags=0x08000000)
open(os.path.join(out, "clean.txt"), "wb").write(r.stdout + r.stderr[-2000:])
open(os.path.join(out, "done.txt"), "w").write("done\n")
