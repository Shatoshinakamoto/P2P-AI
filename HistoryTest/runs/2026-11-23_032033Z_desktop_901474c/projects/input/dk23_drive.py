"""dk23 driver: a real agent run that changes project files, for the desktop Files and history page.

Purpose: makes a throw-away user key and project with two files, copies it to this stack's node, starts an agent run
whose model is asked to change, create, move and delete files with the node's write tools, approves each write call
(SMOKE-style auto approval; INSECURE - DEV ONLY, throw-away stack), then makes a few direct tool calls so every kind
appears at least once. Prints the project copy id on a line "COPY prj-..." for the shell script.
Inputs: argv[1] gateway URL, argv[2] CA file, argv[3] admin key file, argv[4] model.
Security: a test client; the admin key only makes and deletes the throw-away key; no key is ever printed; TLS is
verified against the stack's own CA (CWE-295); every wait is bounded (CWE-400).
"""
import json
import ssl
import sys
import time
import urllib.error
import urllib.request

G, CA, KEYFILE, MODEL = sys.argv[1].rstrip("/"), sys.argv[2], sys.argv[3], sys.argv[4]
ADMIN = open(KEYFILE, encoding="utf-8").read().strip()
# SECURITY: verify the gateway certificate against this stack's CA, never skip verification (CWE-295).
CTX = ssl.create_default_context(cafile=CA)
results = []


def call(method, path, key=None, body=None, timeout=120):
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(G + path, method=method, headers=h,
                                 data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=CTX) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except (urllib.error.URLError, TimeoutError, OSError) as e:
        return 0, str(e).encode()


def js(raw):
    try:
        return json.loads(raw)
    except ValueError:
        return {}


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:300]) if not ok and detail else ""), flush=True)
    return bool(ok)


def upload(key, name, content):
    boundary = "dk23" + str(time.time_ns())
    body = (b"--" + boundary.encode() + b"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name.encode()
            + b"\"\r\nContent-Type: application/octet-stream\r\n\r\n" + content + b"\r\n--" + boundary.encode() + b"--\r\n")
    req = urllib.request.Request(G + "/v1/files", method="POST", data=body, headers={
        "Authorization": "Bearer " + key, "Content-Type": "multipart/form-data; boundary=" + boundary})
    try:
        with urllib.request.urlopen(req, timeout=60, context=CTX) as r:
            return js(r.read())
    except urllib.error.HTTPError as e:
        return js(e.read())


def tool(key, pid, name, args):
    for _ in range(20):
        s, raw = call("POST", f"/v1/projects/{pid}/workspace/tools/{name}", key, {"arguments": args})
        if s != 429:
            break
        time.sleep(1.5)
    return s, raw.decode("utf-8", "replace")


FILES = {
    "notes.md": "# Notes\n\nFirst line.\nSecond line.\n",
    "src/app.py": "def greet(name):\n    return 'hi ' + name\n\nprint(greet('world'))\n",
}
PROMPT = ("You are editing a small project. Do these steps with the tools, one call each: "
          "1) read_file notes.md; 2) write_file notes.md with the same text plus a new last line 'Third line.'; "
          "3) make_directory docs; 4) write_file docs/README.md with a two-line description of the project; "
          "5) write_file src/util.py with a function add(a, b) that returns a + b. Then answer done.")


def main():
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "dk23-files-history", "monthly_token_cap": [REDACTED:secret]
    d = js(raw)
    key, kid = d.get("key", ""), d.get("id", "")
    if not check("throw-away key", key, (s, raw[:200])):
        return 1
    try:
        drive(key)
    finally:
        if kid:
            call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
    print(f"\n{sum(results)}/{len(results)} checks passed", flush=True)
    return 0 if all(results) else 1


def drive(key):
    s, raw = call("POST", "/v1/projects", key, {"name": "dk23-files-history"})
    pid = js(raw).get("id", "")
    changes = [{"path": p, "file_id": upload(key, p.split("/")[-1], c.encode()).get("id") or ""} for p, c in FILES.items()]
    s, raw = call("POST", f"/v1/projects/{pid}/workspace/commit", key, {"base_version": 0, "changes": changes})
    if not check("project with two files committed", s == 200 and pid and all(c["file_id"] for c in changes), (s, raw[:300])):
        return
    last, end = (0, b""), time.time() + 120
    while time.time() < end:
        last = call("POST", f"/v1/projects/{pid}/workspace/sync", key)
        if last[0] in (200, 202):
            break
        time.sleep(5)
    st = {}
    for _ in range(90):
        st = js(call("GET", f"/v1/projects/{pid}/workspace/sync", key)[1])
        if st.get("state") not in ("pending", "none", None):
            break
        time.sleep(2)
    if not check("project copied to the node", st.get("state") == "ready", st):
        return
    # The copy id the node uses; the history is kept under it.
    copy = st.get("workspace_id") or ""
    print("SYNC STATE KEYS:", sorted(st.keys()), flush=True)
    if copy:
        print("COPY " + copy, flush=True)
    served, end = [], time.time() + 120
    while time.time() < end:
        served = [m.get("id") for m in js(call("GET", "/v1/models", key)[1]).get("data", []) if isinstance(m, dict)]
        if MODEL in served:
            break
        time.sleep(3)
    if not check(f"the gateway sees {MODEL}", MODEL in served, served[:10]):
        return
    s, raw = call("POST", "/v1/agents/runs", key, {
        "project_id": pid, "model": MODEL, "max_steps": 12, "max_tool_calls": 12,
        "tools": ["read_file", "list_files", "write_file", "make_directory"],
        "messages": [{"role": "user", "content": PROMPT}]})
    rid = js(raw).get("id", "")
    if not check("agent run started", s == 202 and rid, (s, raw[:300])):
        return
    approved, run_state, end = [], {}, time.time() + 900
    while time.time() < end:
        run_state = js(call("GET", f"/v1/agents/runs/{rid}", key)[1])
        if run_state.get("state") in ("completed", "failed", "cancelled"):
            break
        data = js(call("GET", f"/v1/agents/runs/{rid}/approvals", key)[1]).get("data") or []
        for a in data:
            if isinstance(a, dict) and a.get("id") and a["id"] not in approved and a.get("state", "pending") == "pending":
                # INSECURE - DEV ONLY: approval without a person, on a throw-away stack.
                print(f"AUTO-APPROVE (TEST HARNESS ONLY): {a.get('tool')}", flush=True)
                call("POST", f"/v1/agents/runs/{rid}/approvals", key,
                     {"approval_id": a["id"], "decision": "approve", "arguments_sha256": a.get("arguments_sha256")})
                approved.append(a["id"])
        time.sleep(3)
    check("agent run completed", run_state.get("state") == "completed", run_state.get("error") or run_state.get("state"))
    print("RUN TOOLS:", call("GET", f"/v1/agents/runs/{rid}/tools", key)[1][:1500].decode("utf-8", "replace"), flush=True)
    check("the model's write calls were approved", len(approved) >= 1, approved)
    if run_state.get("state") not in ("completed", "failed", "cancelled"):
        call("POST", f"/v1/agents/runs/{rid}/cancel", key)
    # Direct calls so moved and deleted appear too (the owner's own tool calls, recorded with the same tool names).
    s, t = tool(key, pid, "move_path", {"from": "src/app.py", "to": "src/main.py"})
    check("move_path src/app.py -> src/main.py", s == 200, (s, t[:200]))
    s, t = tool(key, pid, "write_file", {"path": "scratch.txt", "text": "temporary\n"})
    check("write_file scratch.txt", s == 200, (s, t[:200]))
    s, t = tool(key, pid, "delete_path", {"path": "scratch.txt"})
    check("delete_path scratch.txt", s == 200, (s, t[:200]))
    s, t = tool(key, pid, "list_files", {"path": "."})
    print("LIST:", t[:800], flush=True)


if __name__ == "__main__":
    sys.exit(main())
