"""wb8_net.py -- TEST ONLY: is the codex-elevated sandbox account really kept off loopback and the network?

Usage (normal user):  python -I wb8_net.py <helper.exe> <out.json>
Runs curl.exe -v inside codex-elevated against (1) a local 127.0.0.1 listener, (2) https://1.1.1.1/ (connect only),
and whoami.exe, and records exit codes and curl's error text, so a "blocked" result can be told apart from a
socket stack that failed to start. Nothing is sent beyond one TCP connect attempt each. No secrets.
"""
import base64, json, os, socket, subprocess, sys, threading, uuid

HELPER, OUT = sys.argv[1], sys.argv[2]
SYS32 = os.path.join(os.environ.get("SystemRoot", r"C:\Windows"), "System32")
ws = os.path.join(os.environ["LOCALAPPDATA"], "P2P-AI", "wb8-" + uuid.uuid4().hex[:8])
os.makedirs(ws)
res = {}

def run(program, args, env=None):
    r = {"version": 1, "backend": "codex-elevated", "origin": "model", "program": program, "args": args,
         "cwd": ws, "writable_roots": [ws], "wall_s": 30}
    if env:
        r["env"] = env
    p = subprocess.run([HELPER], input=json.dumps(r).encode(), capture_output=True, timeout=120)
    b = json.loads(p.stdout.decode() or "{}")
    dec = lambda k: base64.b64decode(b.get(k, "") or b"").decode(errors="replace")[-1500:]
    return {"helper_exit": p.returncode, "exit_code": b.get("exit_code"), "error": b.get("error"),
            "stdout": dec("stdout_b64"), "stderr": dec("stderr_b64")}

ln = socket.socket(); ln.bind(("127.0.0.1", 0)); ln.listen(4); port = ln.getsockname()[1]
hits = []
def acc():
    while True:
        try:
            c, _ = ln.accept(); hits.append(1); c.close()
        except OSError:
            return
threading.Thread(target=acc, daemon=True).start()
curl = os.path.join(SYS32, "curl.exe")
res["whoami"] = run(os.path.join(SYS32, "whoami.exe"), [])
res["loopback"] = run(curl, ["-v", "-s", "-m", "5", f"http://127.0.0.1:{port}/"])
res["loopback_listener_hits"] = len(hits)
res["outbound"] = run(curl, ["-v", "-s", "-m", "5", "-o", "NUL", "https://1.1.1.1/"])
ln.close()
json.dump(res, open(OUT, "w"), indent=1)
print(json.dumps(res, indent=1))
