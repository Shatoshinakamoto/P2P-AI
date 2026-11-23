"""Real run of the gateway-side toolkits against a running gateway (ADR-019 T5-T9).

Purpose: the Go tests call handlers inside one process. This script drives a REAL gateway binary or
container through its public API, so it also covers HTTP, the real file store and the real approval
route. The gateway-only toolkits need no node and no model, so the first part runs anywhere; the
second part (an agent run that uses the task board) needs a model and is skipped without SMOKE_MODEL.

Checks (each prints PASS/FAIL; exit 0 only if every check passes):
  1. a throw-away user key and a project with a Go, a Python and a TypeScript file, committed;
  2. the context pool builds; context_imports lists imports (not strings), context_symbols with
     kind import finds importers, context_tasks lists TODO/FIXME/HACK, context_outline hides both;
  3. the task board: a viewer cannot add, an owner can add/update/list, bad input is refused, text with
     control characters is cleaned;
  4. suggest_tools (needs GATEWAY_ORCHESTRATION_TOOLS=true) suggests context_symbols for a symbol task;
  5. toolkit versions in GET /v1/toolkits match the expected minimum;
  6. optional, with SMOKE_MODEL: an agent run adds a task; the call WAITS for approval (nothing on the
     board before it), then SMOKE_AUTO_APPROVE=1 (TEST HARNESS ONLY) or a person approves it.

Environment: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (required; makes and deletes
the throw-away keys), SMOKE_MODEL (optional), SMOKE_SCOPE ("public" default or "own"),
SMOKE_AUTO_APPROVE ("1" approves without a person; INSECURE - DEV ONLY, throw-away stack),
SMOKE_RUN_TIMEOUT_S (default 600), SMOKE_MODEL_WAIT_S (default 90).
Gateway settings needed: GATEWAY_CONTEXT_POOL=true, GATEWAY_WORKSPACE_TOOLS=true,
GATEWAY_WORKSPACE_SYNC=true (with the node listener), GATEWAY_AGENT_RUNS=true (part 6),
GATEWAY_ORCHESTRATION_TOOLS=true (step 4).

Security: a test client. It talks only to SMOKE_GATEWAY, sends the admin key only to make and delete keys,
uses the user keys for everything else, bounds every read and wait, never prints keys, and deletes its keys.
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

G = os.environ.get("SMOKE_GATEWAY", "http://gateway:8080").rstrip("/")
ADMIN = os.environ.get("GATEWAY_ADMIN_KEY", "")
MODEL = os.environ.get("SMOKE_MODEL", "")
SCOPE = os.environ.get("SMOKE_SCOPE", "public")
AUTO_APPROVE = os.environ.get("SMOKE_AUTO_APPROVE", "0").strip().lower() in ("1", "true")
RUN_TIMEOUT = int(os.environ.get("SMOKE_RUN_TIMEOUT_S", "600"))
MODEL_WAIT = int(os.environ.get("SMOKE_MODEL_WAIT_S", "90"))
results = []

FILES = {
    "pkg/run.go": ("package pkg\n\nimport \"fmt\"\n\nimport (\n\t\"os\"\n\tlog \"log/slog\"\n)\n\n"
                   "var s = \"not/an/import\"\n\n// TODO: rotate the signing key\nfunc Run() { fmt.Println(os.Args, log.Default()) }\n"),
    "tool.py": "import json\nfrom a.b import c\n\n# FIXME handle empty input\ndef f():\n    pass\n",
    "web/package.json": '{"dependencies":{"left-pad":"^1.3.0"},"devDependencies":{"vitest":"~1.0.0"}}\n',
    "web/app.ts": "import { x } from './x'\nconst y = require('left-pad')\n// HACK: temporary\nexport function app() {}\n",
}


def call(method, path, key=None, body=None, timeout=60):
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(G + path, method=method, headers=h, data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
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
    boundary = "tk" + os.urandom(12).hex()
    body = (b"--" + boundary.encode() + b"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name.encode()
            + b"\"\r\nContent-Type: application/octet-stream\r\n\r\n" + content + b"\r\n--" + boundary.encode() + b"--\r\n")
    req = urllib.request.Request(G + "/v1/files", method="POST", data=body,
                                 headers={"Authorization": "Bearer " + key, "Content-Type": "multipart/form-data; boundary=" + boundary})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return js(r.read())
    except urllib.error.HTTPError as e:
        return js(e.read())


def tool(key, pid, name, args):
    """POST a workspace tool; waits and retries (at most 20 times) while the per-key rate limit answers 429."""
    for _ in range(20):
        s, raw = call("POST", f"/v1/projects/{pid}/workspace/tools/{name}", key, {"arguments": args})
        if s != 429:
            break
        time.sleep(1.5)
    return s, raw.decode("utf-8", "replace"), js(raw)


def make_key(name):
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": name, "monthly_token_cap": 1_000_000})
    d = js(raw)
    return d.get("key", ""), d.get("id", "")


def main():
    if not ADMIN:
        print("GATEWAY_ADMIN_KEY is required")
        return 2
    owner, oid = make_key("toolkits-smoke-owner")
    viewer, vid = make_key("toolkits-smoke-viewer")
    if not check("throw-away keys", owner and viewer):
        return 1
    try:
        run(owner, viewer, vid)
    finally:
        for i in (oid, vid):
            if i:
                call("DELETE", f"/v1/admin/keys/{i}", ADMIN)
    print(f"\n{sum(results)}/{len(results)} checks passed")
    return 0 if all(results) else 1


def run(owner, viewer, vid):
    s, raw = call("POST", "/v1/projects", owner, {"name": "toolkits-smoke"})
    pid = js(raw).get("id", "")
    changes = [{"path": p, "file_id": upload(owner, p.split("/")[-1], c.encode()).get("id") or ""} for p, c in FILES.items()]
    s, raw = call("POST", f"/v1/projects/{pid}/workspace/commit", owner, {"base_version": 0, "changes": changes})
    if not check("project committed", s == 200 and pid and all(c["file_id"] for c in changes), (s, raw[:300])):
        return
    s, raw = call("PATCH", f"/v1/projects/{pid}", owner, {"members": {vid: "viewer"}})
    check("viewer added to the project", s == 200, (s, raw[:200]))
    s, raw = call("POST", f"/v1/projects/{pid}/context/build", owner, None)
    check("context build started", s == 202, (s, raw[:200]))
    state = {}
    for _ in range(60):
        state = (js(call("GET", f"/v1/projects/{pid}/context", owner)[1]).get("build") or {})
        if state.get("state") not in (None, "running"):
            break
        time.sleep(1)
    if not check("context build completed", state.get("state") == "completed", state):
        return

    # ---- context_imports / symbols / tasks / outline
    s, text, _ = tool(owner, pid, "context_imports", {"path": "pkg/run.go"})
    check("context_imports lists Go imports, not strings", s == 200 and all(w in text for w in ('"fmt"', '"os"', '"log/slog"')) and "not/an/import" not in text, (s, text[:300]))
    s, text, _ = tool(owner, pid, "context_imports", {"path": "tool.py"})
    check("context_imports lists Python imports", s == 200 and '"a.b"' in text and '"json"' in text, (s, text[:300]))
    s, text, _ = tool(owner, pid, "context_imports", {"path": "web/app.ts"})
    check("context_imports lists TS imports and require", s == 200 and '"./x"' in text and '"left-pad"' in text, (s, text[:300]))
    s, text, _ = tool(owner, pid, "context_symbols", {"name": "log/slog", "kind": "import"})
    check("context_symbols kind import finds the importer", s == 200 and "pkg/run.go" in text, (s, text[:300]))
    # Each answer is checked before the next call (the two calls used to share one variable, so the context_tasks
    # check read the context_deps answer and failed: PC run 2026-11-11).
    s, text, _ = tool(owner, pid, "context_tasks", {})
    check("context_tasks lists TODO, FIXME and HACK", s == 200 and all(w in text for w in ("rotate the signing key", "handle empty input", "temporary")), (s, text[:300]))
    s, text, _ = tool(owner, pid, "context_deps", {})
    check("context_deps lists package.json dependencies with their ranges", s == 200 and all(w in text for w in ("left-pad", "^1.3.0", "vitest", "(dev)")), (s, text[:300]))
    s, text, _ = tool(owner, pid, "context_outline", {"path": "pkg/run.go"})
    check("context_outline shows definitions only", s == 200 and "Run" in text and '"import"' not in text and '"todo"' not in text, (s, text[:300]))

    # ---- task board
    s, text, _ = tool(viewer, pid, "task_add", {"title": "x"})
    check("a viewer cannot add a task (403)", s == 403, (s, text[:200]))
    s, text, d = tool(owner, pid, "task_add", {"title": "Rotate\x1b[31m key", "status": "doing", "note": "after release"})
    check("owner adds a task; control characters are cleaned", s == 200 and '"id":"t1"' in text.replace(" ", "") and "\\u001b" not in text, (s, text[:300]))
    s, text, _ = tool(owner, pid, "task_update", {"id": "t1", "status": "done"})
    check("owner updates it", s == 200 and '"done"' in text, (s, text[:300]))
    s, text, _ = tool(viewer, pid, "task_list", {"status": "done"})
    check("a viewer lists it", s == 200 and "Rotate" in text, (s, text[:300]))
    bad = [("task_add", {}), ("task_add", {"title": "x", "status": "open"}), ("task_update", {"id": "../x", "status": "done"}), ("task_update", {"id": "t1"})]
    check("bad task input is refused", all(("invalid_argument" in tool(owner, pid, n, a)[1]) or tool(owner, pid, n, a)[0] >= 400 for n, a in bad))

    # ---- suggest_tools and the registry
    s, text, _ = tool(owner, pid, "suggest_tools", {"task": "find where the function Run is defined"})
    if s == 200:
        check("suggest_tools suggests context_symbols", "context_symbols" in text, text[:300])
    else:
        print("SKIP suggest_tools (GATEWAY_ORCHESTRATION_TOOLS is off)", s)
    s, raw = call("GET", "/v1/toolkits", owner)
    kits = {k["name"]: k.get("version", "") for k in js(raw).get("data", js(raw).get("toolkits", [])) if isinstance(k, dict)}
    check("toolkit versions", kits.get("context-pool", "0") >= "0.5.0" and kits.get("task-board", "") >= "0.1.0", kits)

    # ---- os-linux toolkit (needs the sandbox profile and GATEWAY_EXEC; skipped otherwise)
    os_ok = False
    # Sandbox tools run on a copy of the project that a node holds: ask for the copy (the node may attach
    # a little after the stack is up) and wait until it is ready, as smoke_autopilot.py does.
    last, end = (0, b""), time.time() + 60
    while time.time() < end:
        last = call("POST", f"/v1/projects/{pid}/workspace/sync", owner)
        if last[0] in (200, 202):
            break
        time.sleep(5)
    copy_state = {}
    if last[0] in (200, 202):
        for _ in range(90):
            copy_state = js(call("GET", f"/v1/projects/{pid}/workspace/sync", owner)[1])
            if copy_state.get("state") not in ("pending", "none"):
                break
            time.sleep(2)
        check("the project is copied to the node for the sandbox tools", copy_state.get("state") == "ready", copy_state)
    s, text, _ = tool(owner, pid, "os_info", {})
    if s == 200:
        os_ok = True
        check("os_info reports the sandbox OS", "Linux" in text and "PRETTY_NAME" in text, text[:300])
        s, text, _ = tool(owner, pid, "toolchains", {})
        check("toolchains lists python3 and git", s == 200 and "python3:" in text and "git:" in text and "python3: not installed" not in text, (s, text[:300]))
        s, text, _ = tool(owner, pid, "packages_list", {"filter": "bash"})
        check("packages_list finds bash", s == 200 and "bash" in text, (s, text[:300]))
        s, text, _ = tool(owner, pid, "packages_list", {"filter": "a;id"})
        check("packages_list refuses a hostile filter", s == 400, (s, text[:200]))
        s, text, _ = tool(owner, pid, "disk_usage", {})
        check("disk_usage and processes run", s == 200 and tool(owner, pid, "processes", {})[0] == 200, (s, text[:200]))
        # diagnostics sends its checker program as ONE argument of the sandbox step, and a real runner refuses an
        # argument over 4096 bytes. Only a real stack shows that: until 2026-11-11 every checker was refused with
        # invalid_argument here while the unit tests (which run the program with a local python3) passed.
        for checker in ("python", "json", "javascript", "shell", "c", "cpp", "go"):
            s, text, d = tool(owner, pid, "diagnostics", {"checker": checker})
            diag = (d.get("structured") or {}).get("diagnostics") or {}
            check(f"diagnostics {checker} runs in the real sandbox runner", s == 200 and isinstance(diag, dict) and "files_checked" in diag, (s, text[:300]))
            if checker == "python":
                check("diagnostics python checked tool.py and found no error", diag.get("files_checked", 0) >= 1 and diag.get("errors") == 0, diag)
        # format_check (quality 0.2.0) sends its programs the same way: each one must be accepted by the real runner.
        # A checker whose program the image lacks answers checker_missing, which still proves the step ran.
        for checker in ("go", "rust", "c", "cpp", "whitespace"):
            s, text, d = tool(owner, pid, "format_check", {"checker": checker})
            fmt = (d.get("structured") or {}).get("format") or {}
            check(f"format_check {checker} runs in the real sandbox runner", s == 200 and isinstance(fmt, dict) and "files_checked" in fmt, (s, text[:300]))
            if checker == "whitespace":
                check("format_check whitespace checked the project's files", fmt.get("files_checked", 0) >= len(FILES), fmt)
        # rerun_failures (exec-sandbox 0.4.0): a hostile name is refused before any job starts.
        s, text, _ = tool(owner, pid, "rerun_failures", {"framework": "pytest", "tests": ["--rootdir=/"]})
        check("rerun_failures refuses a name that is an option", s == 400, (s, text[:200]))
    else:
        print("SKIP os-linux tools (start the sandbox profile with GATEWAY_EXEC=all):", s, text[:160])

    # ---- agent run with a real model: the task board change waits for approval
    if not MODEL:
        print("SKIP agent run (set SMOKE_MODEL for a real run)")
        return
    # The run needs a node that serves the model; say so plainly instead of failing later with no_capacity.
    # The node reports its models some seconds after the stack is up (compose has no node health check),
    # so poll up to SMOKE_MODEL_WAIT_S (default 90) before failing.
    served = []
    end = time.time() + MODEL_WAIT
    while True:
        s, raw = call("GET", "/v1/models", owner)
        served = [m.get("id") for m in js(raw).get("data", []) if isinstance(m, dict)]
        if MODEL in served or time.time() > end:
            break
        time.sleep(3)
    if not check(f"the gateway sees the model {MODEL} (a node must reach Ollama and serve it)", MODEL in served, served[:10]):
        return
    s, raw = call("POST", "/v1/agents/runs", owner, {
        "project_id": pid, "model": MODEL, "tools": ["task_list", "task_add"], "max_steps": 6, "max_tool_calls": 6,
        "messages": [{"role": "user", "content": "Use task_add to add a task titled 'Smoke test task', then answer done."}]})
    rid = js(raw).get("id", "")
    if not check("agent run with the task board started", s == 202 and rid, (s, raw[:300])):
        return
    approved = 0
    shown_raw = False
    checked_before = False
    waiting_said = False
    end = time.time() + RUN_TIMEOUT
    run_state = {}
    while time.time() < end:
        run_state = js(call("GET", f"/v1/agents/runs/{rid}", owner)[1])
        if run_state.get("state") in ("completed", "failed", "cancelled"):
            break
        s, raw = call("GET", f"/v1/agents/runs/{rid}/approvals", owner)
        # GET .../approvals answers {"object": "list", "data": [approval, ...]} (agent_runs_approvals.go).
        data = js(raw).get("data") or []
        a = data[0] if data and isinstance(data[0], dict) else {}
        if s == 200 and data and not a.get("id") and not shown_raw:
            shown_raw = True
            print("UNEXPECTED approvals body:", raw[:400], flush=True)
        if a.get("id"):
            if not checked_before:
                checked_before = True
                on_board = "Smoke test task" in tool(owner, pid, "task_list", {})[1]
                check("nothing is on the board before the approval", not on_board)
            if AUTO_APPROVE:
                print(f"AUTO-APPROVE (TEST HARNESS ONLY): {a.get('tool')}")
                call("POST", f"/v1/agents/runs/{rid}/approvals", owner,
                     {"approval_id": a["id"], "decision": "approve", "arguments_sha256": a.get("arguments_sha256")})
                approved += 1
            else:
                if not waiting_said:
                    waiting_said = True
                    print(f"WAITING for a person to approve {a.get('tool')} in the web app (run {rid})", flush=True)
        time.sleep(3)
    ok_run = check("the run completed", run_state.get("state") == "completed", run_state.get("error") or run_state.get("state"))
    if not ok_run:
        # Evidence for a stuck run: counters (steps = model calls finished, events) and the tool policy/outcomes.
        # Compare with the gateway log lines "agent runs: <id> step N: model call started/ended".
        print("RUN STATE:", json.dumps({k: run_state.get(k) for k in ("id", "state", "error", "steps", "tool_calls", "events", "created_at", "started_at", "timeout_s")}))
        print("RUN TOOLS:", call("GET", f"/v1/agents/runs/{rid}/tools", owner)[1][:600])
        call("POST", f"/v1/agents/runs/{rid}/cancel", owner)
    if AUTO_APPROVE:
        check("the task is on the board after the approval", "Smoke test task" in tool(owner, pid, "task_list", {})[1])
    if not os_ok:
        return
    # A tool-capable model uses the OS toolkit on its own: read tools need no approval.
    s, raw = call("POST", "/v1/agents/runs", owner, {
        "project_id": pid, "model": MODEL, "tools": ["os_info", "toolchains"], "max_steps": 6, "max_tool_calls": 6,
        "messages": [{"role": "user", "content": "Call os_info, then call toolchains, then tell me the Linux distribution name and whether python3 is installed."}]})
    rid2 = js(raw).get("id", "")
    if not check("agent run with the OS toolkit started", s == 202 and rid2, (s, raw[:300])):
        return
    end = time.time() + RUN_TIMEOUT
    st2 = {}
    while time.time() < end:
        st2 = js(call("GET", f"/v1/agents/runs/{rid2}", owner)[1])
        if st2.get("state") in ("completed", "failed", "cancelled"):
            break
        time.sleep(3)
    check("the OS toolkit run completed", st2.get("state") == "completed", st2.get("error") or st2.get("state"))
    used = call("GET", f"/v1/agents/runs/{rid2}/tools", owner)[1].decode("utf-8", "replace")
    check("the model called os_info (the call was registered)", "os_info" in used, used[:300])


if __name__ == "__main__":
    sys.exit(main())
