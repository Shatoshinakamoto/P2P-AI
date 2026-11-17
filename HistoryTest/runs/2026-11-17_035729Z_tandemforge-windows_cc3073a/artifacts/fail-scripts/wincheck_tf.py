"""wincheck_tf.py - TandemForge Windows sandbox check on the PC (test area only).

Purpose: run the Windows host-runner unit tests and the built-in sandbox self-test
once, with no window and no installs: a throwaway venv in this folder reuses the
existing st1venv packages (pytest, cryptography) through a .pth file.
Writes results to <root>\\out\\: pytest.log, selftest.json, done.txt.
Security: touches only files under its own folder; no network; no secrets in output.
"""
import json, os, subprocess, sys, tarfile, time, traceback

root = os.path.dirname(os.path.abspath(__file__))
tarname = sys.argv[1]
work = os.path.join(root, "w")
out = os.path.join(root, "out")
os.makedirs(out, exist_ok=True)
NOWIN = 0x08000000  # CREATE_NO_WINDOW

def log(msg):
    with open(os.path.join(out, "steps.log"), "a", encoding="utf-8") as f:
        f.write(time.strftime("%H:%M:%S ") + msg + "\n")

try:
    log("extract " + tarname)
    os.makedirs(work, exist_ok=True)
    with tarfile.open(os.path.join(root, tarname)) as t:
        t.extractall(work, filter="data")
    venv = os.path.join(root, "venv")
    base = r"C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312\python.exe"
    if not os.path.exists(venv):
        log("venv")
        subprocess.run([base, "-m", "venv", "--without-pip", venv], check=True, creationflags=NOWIN)
    sp = os.path.join(venv, "Lib", "site-packages")
    with open(os.path.join(sp, "tfcheck.pth"), "w") as f:
        f.write(os.path.join(work, "src") + "\n" + r"D:\p2p-ai-ci\st1venv\Lib\site-packages" + "\n")
    py = os.path.join(venv, "Scripts", "python.exe")
    log("pytest")
    with open(os.path.join(out, "pytest.log"), "wb") as f:
        r = subprocess.run([py, "-m", "pytest", "-q", "-p", "no:cacheprovider",
                            "tests/test_hostrun_windows.py", "tests/test_hostrun_policy.py"],
                           cwd=work, stdout=f, stderr=subprocess.STDOUT, timeout=600, creationflags=NOWIN)
    log("pytest rc=%d" % r.returncode)
    st = os.path.join(root, "st")
    os.makedirs(st, exist_ok=True)
    code = ("import json,sys,dataclasses;from tandemforge.hostrun import runner;"
            "r=runner.self_test(sys.argv[1]);print(json.dumps(dataclasses.asdict(r)))")
    log("selftest")
    r2 = subprocess.run([py, "-I", "-c", code, st], capture_output=True, timeout=300, creationflags=NOWIN)
    with open(os.path.join(out, "selftest.json"), "wb") as f:
        f.write(r2.stdout + b"\n--stderr--\n" + r2.stderr[-4000:])
    log("selftest rc=%d" % r2.returncode)
except Exception:
    log("ERROR " + traceback.format_exc())
finally:
    with open(os.path.join(out, "done.txt"), "w") as f:
        f.write("done\n")
