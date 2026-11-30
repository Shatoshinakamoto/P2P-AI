"""job.py -- TEST HARNESS ONLY (ADR-037 P2 click-through). Sends one Windows job through the desktop app's setup:
gateway (https://127.0.0.1:8080, this stack) -> node <name>-winhost -> bridge -> p2psandbox.exe (codex-elevated).

Same steps as scripts/codex_windows_e2e.py, but against the stack the desktop app set up: wait for the winhost node,
make an API key with the setup's admin key, commit a file and a flow file asking for windows.backends
[codex-elevated], sync the Windows copy, run `type a.txt` and `whoami` through windows.exec.run_command.
Usage: python -I job.py <setup folder> <results.json>
Security: loopback only; TLS checked against the setup's own CA (tls/ca/ca.pem); the admin key and the made key are
read from the setup's secrets and never printed or written to the results (CWE-532).
"""
import json
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

setup = Path(sys.argv[1])
out_path = Path(sys.argv[2])
GW = "https://127.0.0.1:8080"
ctx = ssl.create_default_context(cafile=str(setup / "tls" / "ca" / "ca.pem"))
admin = (setup / "secrets" / "admin_key").read_text().strip()
results = []


def check(ok, name, detail=""):
    results.append({"ok": bool(ok), "name": name, "detail": detail[:400]})
    print(("PASS " if ok else "FAIL ") + name, detail[:200], flush=True)


def http(path, method="GET", key="", body=None, timeout=30, raw=None, ctype=None):
    data = json.dumps(body).encode() if body is not None else raw
    req = urllib.request.Request(GW + path, method=method, data=data if data is not None else (b"" if method == "POST" else None))
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if ctype:
        req.add_header("Content-Type", ctype)
    if key:
        req.add_header("Authorization", "Bearer " + key)
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=ctx) as r:
            b, st = r.read(1 << 20), r.status
    except urllib.error.HTTPError as e:
        b, st = e.read(1 << 20), e.code
    except (urllib.error.URLError, OSError) as e:
        return 0, {"error": str(e)[:200]}
    try:
        return st, json.loads(b)
    except ValueError:
        return st, None


def upload(key, name, data):
    bd = uuid.uuid4().hex
    raw = (f"--{bd}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{name}\"\r\n"
           "Content-Type: application/octet-stream\r\n\r\n").encode() + data + f"\r\n--{bd}--\r\n".encode()
    return http("/v1/files", "POST", key, raw=raw, ctype=f"multipart/form-data; boundary={bd}")


def wait(what, fn, t):
    end = time.monotonic() + t
    while time.monotonic() < end:
        v = fn()
        if v:
            return v
        time.sleep(3)
    return None


try:
    def winhost():
        _, b = http("/v1/admin/nodes/attached", key=admin)
        for n in (b or {}).get("nodes") or []:
            if "-winhost-" in str(n.get("node_name", "")) and n.get("capabilities_received"):
                return n
        return None
    node = wait("winhost", winhost, 300)
    check(node, "gateway: the <name>-winhost node is attached and sent capabilities")
    st, kb = http("/v1/admin/keys", "POST", admin, {"name": "p2click", "role": "admin"})
    key = (kb or {}).get("key", "")
    st, pj = http("/v1/projects", "POST", key, {"name": "WinClick"})
    pid = (pj or {}).get("id", "")
    check(key and pid, "API key and project made", str(st))
    changes = []
    for name, data in (("a.txt", b"hello from the codex copy"),
                       ("P2P-AI.md", b"---\np2p_flow: 1\nwindows:\n  backends: [codex-elevated]\n---\n")):
        s, up = upload(key, name, data)
        changes.append({"path": name, "file_id": (up or {}).get("id", "")})
    st, cm = http(f"/v1/projects/{pid}/workspace/commit", "POST", key, {"base_version": 0, "changes": changes})
    check(st in (200, 201), "files and flow file committed", str(st))
    end = time.monotonic() + 180
    while True:
        st, sy = http(f"/v1/projects/{pid}/workspace/sync", "POST", key, {"os": "windows"})
        if not (st == 503 and "still being probed" in json.dumps(sy)) or time.monotonic() > end:
            break
        time.sleep(3)
    check(st == 202 and (sy or {}).get("backend") == "codex-elevated", "Windows copy placed on codex-elevated",
          f"{st} {json.dumps(sy)}")
    ready = wait("ready", lambda: (http(f"/v1/projects/{pid}/workspace/sync?os=windows", key=key)[1] or {}).get("state") == "ready", 180)
    check(ready, "the Windows copy is ready")
    tool = f"/v1/projects/{pid}/workspace/tools/windows.exec.run_command"
    st, o = http(tool, "POST", key, {"arguments": {"argv": ["cmd.exe", "/d", "/c", "type a.txt"]}}, 180)
    check(st == 200 and "hello from the codex copy" in json.dumps(o), "run_command read a.txt inside the copy",
          f"{st} {json.dumps(o)}")
    st, o = http(tool, "POST", key, {"arguments": {"argv": ["whoami.exe"]}}, 180)
    me = subprocess.run(["whoami.exe"], capture_output=True, text=True).stdout.strip().lower()
    t = json.dumps(o).lower()
    check(st == 200 and "codexsandbox" in t and me not in t, "the job ran as the Codex sandbox account, not this user",
          f"{st} {json.dumps(o).replace(me, '<this user>')}")
except Exception as e:  # noqa: BLE001 - record any harness error as a failure
    check(False, "harness error", repr(e))
out_path.write_text(json.dumps({"results": results, "passed": sum(r["ok"] for r in results),
                                "failed": sum(not r["ok"] for r in results)}, indent=1))
print("summary", sum(r["ok"] for r in results), "passed,", sum(not r["ok"] for r in results), "failed")
