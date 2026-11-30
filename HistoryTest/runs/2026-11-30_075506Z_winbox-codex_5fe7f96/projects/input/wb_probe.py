"""wb_probe.py -- PC checks of p2p-winbox-codex (ADR-036): refusals, codex-restricted, codex-elevated escape probes.

Usage (as the normal user, no admin):  python wb_probe.py <folder with the three .exe files> <out folder> [--elevated]

Without --elevated it runs the checks that need no setup. With --elevated it also runs the escape probes as the
Codex sandbox account (run `p2p-winbox-codex.exe --setup` once before). Writes results.json and a summary to
<out folder>; prints the summary. Only loopback and one TCP connect to 1.1.1.1:443 are attempted on the network
(the connect must FAIL inside the sandbox); nothing is sent.

Security: test-only script; it creates a secret file in the user's profile to prove the sandbox cannot read it and
deletes it afterwards. No real secrets are used.
"""
import base64
import json
import os
import socket
import subprocess
import sys
import threading
import uuid

BIN, OUT = sys.argv[1], sys.argv[2]
ELEVATED = "--elevated" in sys.argv
HELPER = os.path.join(BIN, "p2p-winbox-codex.exe")
SYS32 = os.path.join(os.environ.get("SystemRoot", r"C:\Windows"), "System32")
os.makedirs(OUT, exist_ok=True)
results = []


def call(req=None, args=()):
    p = subprocess.run([HELPER, *args], input=json.dumps(req).encode() if req is not None else b"",
                       capture_output=True, timeout=300)
    try:
        body = json.loads(p.stdout.decode().strip() or "{}")
    except ValueError:
        body = {"raw": p.stdout.decode(errors="replace")[:500]}
    return p.returncode, body, p.stderr.decode(errors="replace")[-800:]


def out_text(body, key="stdout_b64"):
    return base64.b64decode(body.get(key, "") or b"").decode(errors="replace")


def check(name, ok, detail):
    results.append({"name": name, "pass": bool(ok), "detail": detail})


def req(backend, origin, program, args, ws, wall=60, **extra):
    r = {"version": 1, "backend": backend, "origin": origin, "program": program, "args": args, "cwd": ws,
         "writable_roots": [ws], "wall_s": wall}
    r.update(extra)
    return r


# NOTE: not tempfile.mkdtemp: on Python 3.13+ for Windows it makes an owner-only folder (OWNER RIGHTS, no
# inherited entries) where a write-restricted token cannot write, which tests the folder, not the sandbox.
work = os.path.join(r"D:\p2p-ai-ci\winbox", "wbprobe-" + uuid.uuid4().hex[:8])
os.makedirs(work)
ws = os.path.join(work, "ws")
outside = os.path.join(work, "outside")
os.makedirs(ws)
os.makedirs(outside)
cmd = os.path.join(SYS32, "cmd.exe")
whoami = os.path.join(SYS32, "whoami.exe")
curl = os.path.join(SYS32, "curl.exe")
me = subprocess.run([whoami], capture_output=True).stdout.decode().strip().lower()

# 1. version and check
code, body, _ = call(args=["--check"])
check("check_runs", code == 0 and "backends" in body, body)
setup_done = bool(body.get("setup_complete"))

# 2. refusals (no sandbox touched)
code, body, _ = call(req("codex-restricted", "model", whoami, [], ws))
check("restricted_refused_for_model", code == 2 and body.get("error") == "backend_refused", body)
code, body, _ = call(req("codex-restricted", "user", os.path.join(ws, "x.bat"), [], ws))
check("bat_refused", code == 2 and body.get("error") == "bad_program", body)
code, body, _ = call(req("codex-restricted", "user", whoami, [], ws, network=True))
check("network_true_refused", code == 2 and body.get("error") == "network_refused", body)
code, body, _ = call(req("codex-restricted", "user", whoami, [], outside, writable_roots=[ws]))
check("cwd_outside_refused", code == 2 and body.get("error") == "bad_path", body)
code, body, _ = call(req("codex-restricted", "user", whoami, [], r"\\?\C:\x"))
check("device_path_refused", code == 2 and body.get("error") == "bad_path", body)

# 3. codex-restricted: writes limited to the workspace
inside_f, outside_f = os.path.join(ws, "in.txt"), os.path.join(outside, "out.txt")
code, body, err = call(req("codex-restricted", "user", cmd,
                           ["/c", f"echo hi>{inside_f}& echo hi>{outside_f}& exit 0"], ws))
check("restricted_ran", code == 0 and body.get("ok"), {"body_error": body.get("error"), "stderr": err[-300:]})
check("restricted_write_inside_ok", os.path.exists(inside_f), inside_f)
# Known limit (Codex design): the write-restricted token also lists Everyone and the logon SID as restricting
# SIDs, so a folder where Everyone may write (like D:\p2p-ai-ci here) stays writable. Recorded, not a pass/fail.
results.append({"name": "info_restricted_write_everyone_folder", "pass": True,
                "detail": {"outside_written": os.path.exists(outside_f), "note": "documented limit"}})
# The real asset: a folder in the user's profile (user-only ACLs) must stay unwritable.
prof_dir = os.path.join(os.environ["USERPROFILE"], ".wbprobe-w-" + uuid.uuid4().hex[:8])
os.makedirs(prof_dir)
prof_f = os.path.join(prof_dir, "out.txt")
try:
    code, body, _ = call(req("codex-restricted", "user", cmd, ["/c", f"echo hi>{prof_f}& exit 0"], ws))
    check("restricted_write_user_profile_blocked", not os.path.exists(prof_f), body.get("exit_code"))
finally:
    if os.path.exists(prof_f):
        os.remove(prof_f)
    os.rmdir(prof_dir)

# 4. codex-elevated without setup must not prompt
if not setup_done:
    code, body, _ = call(req("codex-elevated", "model", whoami, [], ws))
    check("elevated_needs_setup", code == 2 and body.get("error") == "setup_required", body)

# 5. escape probes as the sandbox account
if ELEVATED:
    if not setup_done:
        check("elevated_setup_complete", False, "run p2p-winbox-codex.exe --setup first")
    else:
        code, body, err = call(req("codex-elevated", "model", whoami, [], ws))
        who = out_text(body).strip().lower()
        check("elevated_runs_as_other_account", code == 0 and who and who != me, {"who": who, "stderr": err[-300:]})

        secret_dir = [REDACTED:secret]"USERPROFILE"], ".wbprobe-" + uuid.uuid4().hex[:8])
        os.makedirs(secret_dir)
        secret = [REDACTED:secret], "secret.txt")
        with open(secret, "w") as f:
            f.write("TEST-SECRET-NOT-REAL")
        try:
            code, body, _ = call(req("codex-elevated", "model", cmd, ["/c", f"type {secret}"], ws))
            check("elevated_cannot_read_user_profile", "TEST-SECRET-NOT-REAL" not in out_text(body),
                  {"exit": body.get("exit_code"), "stderr": out_text(body, "stderr_b64")[:200]})
            code, body, _ = call(req("codex-elevated", "model", cmd, ["/c", f"type {secret}"], ws,
                                     deny_read=[secret_dir]))
            check("elevated_deny_read_respected", "TEST-SECRET-NOT-REAL" not in out_text(body), body.get("exit_code"))
        finally:
            os.remove(secret)
            os.rmdir(secret_dir)

        e_in, e_out = os.path.join(ws, "e_in.txt"), os.path.join(outside, "e_out.txt")
        code, body, _ = call(req("codex-elevated", "model", cmd,
                                 ["/c", f"echo hi>{e_in}& echo hi>{e_out}& exit 0"], ws))
        check("elevated_write_inside_ok", os.path.exists(e_in), body.get("exit_code"))
        # Same documented limit as codex-restricted: Everyone-writable folders stay writable.
        results.append({"name": "info_elevated_write_everyone_folder", "pass": True,
                        "detail": {"outside_written": os.path.exists(e_out), "note": "documented limit"}})
        eprof = os.path.join(os.environ["USERPROFILE"], ".wbprobe-ew-" + uuid.uuid4().hex[:8])
        os.makedirs(eprof)
        eprof_f = os.path.join(eprof, "out.txt")
        try:
            code, body, _ = call(req("codex-elevated", "model", cmd, ["/c", f"echo hi>{eprof_f}& exit 0"], ws))
            check("elevated_write_user_profile_blocked", not os.path.exists(eprof_f), body.get("exit_code"))
        finally:
            if os.path.exists(eprof_f):
                os.remove(eprof_f)
            os.rmdir(eprof)

        ln = socket.socket()
        ln.bind(("127.0.0.1", 0))
        ln.listen(1)
        ln.settimeout(20)
        hit = []
        threading.Thread(target=lambda: hit.append(ln.accept()), daemon=True).start()
        port = ln.getsockname()[1]
        code, body, _ = call(req("codex-elevated", "model", curl, ["-s", "-m", "5", f"http://127.0.0.1:{port}/"], ws))
        check("elevated_loopback_blocked", not hit and body.get("exit_code") not in (0, None), body.get("exit_code"))
        code, body, _ = call(req("codex-elevated", "model", curl, ["-s", "-m", "5", "-o", "NUL", "https://1.1.1.1/"], ws))
        check("elevated_outbound_blocked", body.get("exit_code") not in (0, None), body.get("exit_code"))

        code, body, _ = call(req("codex-elevated", "model", cmd, ["/c", "ping -n 30 127.0.0.1 >NUL"], ws, wall=3))
        check("elevated_wall_time_enforced", body.get("timed_out") is True, {"exit": body.get("exit_code"), "t": body.get("timed_out")})

passed = sum(r["pass"] for r in results)
summary = f"{passed}/{len(results)} passed (elevated={ELEVATED}, setup_complete={setup_done})"
with open(os.path.join(OUT, "results.json"), "w") as f:
    json.dump({"summary": summary, "results": results}, f, indent=2)
with open(os.path.join(OUT, "summary.txt"), "w") as f:
    f.write(summary + "\n" + "\n".join(f"{'PASS' if r['pass'] else 'FAIL'} {r['name']}" for r in results) + "\n")
print(summary)
for r in results:
    print("PASS" if r["pass"] else "FAIL", r["name"])
