"""wincheck_tf2.py - second pass of the TandemForge Windows check (test area only).

Re-runs the unit tests with plugin autoload off (st1venv has a broken pytest_asyncio
entry point) and the sandbox self-test with the trampoline's exit code, stdout and
stderr recorded, to see why the first self-test returned no checks.
Security: touches only its own folder; no network; output holds no secrets.
"""
import dataclasses, json, os, subprocess, sys, time, traceback

root = os.path.dirname(os.path.abspath(__file__))
out = os.path.join(root, "out2")
os.makedirs(out, exist_ok=True)
NOWIN = 0x08000000
py = os.path.join(root, "venv", "Scripts", "python.exe")

def log(msg):
    with open(os.path.join(out, "steps.log"), "a", encoding="utf-8") as f:
        f.write(time.strftime("%H:%M:%S ") + msg + "\n")

DIAG = r'''
import dataclasses, json, subprocess, sys
from tandemforge.hostrun import runner
seen = []
real = subprocess.run
def spy(*a, **k):
    r = real(*a, **k)
    seen.append({"argv0": str(a[0][:6]), "rc": r.returncode,
                 "stdout": r.stdout.decode(errors="replace")[-3000:] if r.stdout else "",
                 "stderr": r.stderr.decode(errors="replace")[-6000:] if r.stderr else ""})
    return r
runner.subprocess.run = spy
rep = runner.self_test(sys.argv[1])
print(json.dumps({"report": dataclasses.asdict(rep), "calls": seen}, indent=1))
'''
try:
    env = dict(os.environ, PYTEST_DISABLE_PLUGIN_AUTOLOAD="1")
    log("pytest")
    with open(os.path.join(out, "pytest.log"), "wb") as f:
        r = subprocess.run([py, "-m", "pytest", "-q", "-p", "no:cacheprovider", "-rs",
                            "tests/test_hostrun_windows.py", "tests/test_hostrun_policy.py"],
                           cwd=os.path.join(root, "w"), stdout=f, stderr=subprocess.STDOUT,
                           timeout=600, creationflags=NOWIN, env=env)
    log("pytest rc=%d" % r.returncode)
    st = os.path.join(root, "st")
    os.makedirs(st, exist_ok=True)
    log("selftest")
    r2 = subprocess.run([py, "-I", "-c", DIAG, st], capture_output=True, timeout=300, creationflags=NOWIN)
    with open(os.path.join(out, "selftest.json"), "wb") as f:
        f.write(r2.stdout + b"\n--stderr--\n" + r2.stderr[-4000:])
    log("selftest rc=%d" % r2.returncode)
except Exception:
    log("ERROR " + traceback.format_exc())
finally:
    open(os.path.join(out, "done.txt"), "w").write("done\n")
