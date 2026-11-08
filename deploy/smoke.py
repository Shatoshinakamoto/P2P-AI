"""Smoke test for the compose stacks: gateway (built-in node attachment) + node + (mock) Ollama, stdlib only.

Env: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (required), SMOKE_MODEL (required),
SMOKE_NODE_NAME (the node's P2P_NODE_NAME; default docker-live-node, as in the root docker-compose.yml),
SMOKE_NODE_APPROVAL ("true" or "1" when the gateway runs with GATEWAY_NODE_REQUIRE_APPROVAL=true: the
smoke then checks that the new node gets no work, approves it with small hardware limits, checks that the
gateway believes only those limits, and revokes the approval at the end), SMOKE_SANDBOX ("1" when the stack
runs the sandbox runner with GATEWAY_EXEC=all: the smoke then runs jobs through POST /v1/runs and checks
the evidence, the artifact and the isolation: no network, read-only root, not root, timeouts, no leftover
processes, and inputs by reference: an uploaded file used by a run without being sent again),
SMOKE_SANDBOX_DEV_CORE ("1" with a dev-core sandbox image: also builds C and C++ with make, runs
Node.js, pytest and git in a job, and checks that runs route by the runner's toolchains),
SMOKE_WORKSPACE_TOOLS ("1" with SMOKE_SANDBOX=1 and GATEWAY_WORKSPACE_SYNC / GATEWAY_WORKSPACE_TOOLS on: copies a
project to the node and runs the sandbox workspace tools on it: the copy's files, writes that stay in the sandbox,
no network, the project's tests, argv only, editors only).
With the node routed it also checks the catalog and API routes (api_route_checks): /v1/models, /api/ps,
/api/show, /v1/completions, /v1/embeddings, /api/pull refused for a user key, and a model-limited key.
Exit 0 only if every check passes. Secrets are never printed.

Security: this is a test client. It talks only to the gateway named in SMOKE_GATEWAY, sends the admin key
only as a bearer header, and validates SMOKE_NODE_NAME before using it in a match (CWE-20).
"""
import base64
import gzip
import hashlib
import io
import json
import os
import sys
import time
import urllib.error
import urllib.request
import zipfile

G = os.environ.get("SMOKE_GATEWAY", "http://gateway:8080").rstrip("/")
ADMIN = os.environ.get("GATEWAY_ADMIN_KEY", "")
MODEL = os.environ.get("SMOKE_MODEL", "")
EXPECT_UNAVAILABLE = os.environ.get("SMOKE_EXPECT_UNAVAILABLE", "0") == "1"
EXPECT_NODE_OFFLINE = os.environ.get("SMOKE_EXPECT_NODE_OFFLINE", "0") == "1"
NODE_APPROVAL = os.environ.get("SMOKE_NODE_APPROVAL", "0").strip().lower() in ("1", "true")
SANDBOX = os.environ.get("SMOKE_SANDBOX", "0").strip().lower() in ("1", "true")
SANDBOX_DEV_CORE = os.environ.get("SMOKE_SANDBOX_DEV_CORE", "0").strip().lower() in ("1", "true")
WORKSPACE_TOOLS = os.environ.get("SMOKE_WORKSPACE_TOOLS", "0").strip().lower() in ("1", "true")
# Limits the approval mode grants. They are below what any test host reports for RAM and cores, so
# the check can see the gateway cap the claim, and RAM x 0.8 still fits a 1b model (1.6 GB estimate).
APPROVE_RAM_GB = 3
APPROVE_CPU_CORES = 1


def call(method, path, key=None, body=None):
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(G + path, method=method, headers=h, data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def js(raw):
    try:
        return json.loads(raw)
    except ValueError:
        return {}


results = []


# SECURITY: allow-listed characters only, so the value cannot widen the name match below (CWE-20).
LIVE_NODE_NAME = os.environ.get("SMOKE_NODE_NAME", "docker-live-node")
if not LIVE_NODE_NAME or len(LIVE_NODE_NAME) > 64 or not all(
        c.isascii() and (c.isalnum() or c in "._-") for c in LIVE_NODE_NAME):
    print("SMOKE_NODE_NAME must be 1-64 characters of [A-Za-z0-9._-]", file=sys.stderr)
    sys.exit(2)


def is_live_node(node) -> bool:
    """True when a gateway node record is the P2P worker started by the compose stack.

    The gateway registers each attached node as ``<node_name>-<first 6 hex of peer id>``
    (node_attach.go, the same scheme NodeBridge used), so it never shows the bare node name.
    Matching the exact prefix plus a
    6-character hex suffix still rejects a static Ollama node or any other peer (fail closed).
    """
    name = str(node.get("name", ""))
    prefix = LIVE_NODE_NAME + "-"
    suffix = name[len(prefix):]
    return name.startswith(prefix) and len(suffix) == 6 and all(c in "0123456789abcdef" for c in suffix)


def attached_live_node(want_caps=True):
    """Wait up to 60 s for exactly one attached node from this stack; return (doc, node) or (doc, None).

    Reads GET /v1/admin/nodes/attached (admin only), which lists every node connected to the
    gateway's node port, routed or not, with the hardware it claims. want_caps waits until the
    node has sent its capabilities, because the claim is empty before that.
    """
    doc = {}
    for _ in range(60):
        s, raw = call("GET", "/v1/admin/nodes/attached", ADMIN)
        doc = js(raw)
        nodes = doc.get("nodes", []) if s == 200 else []
        if len(nodes) == 1 and is_live_node({"name": nodes[0].get("node_name", "")}) and (
                nodes[0].get("capabilities_received") or not want_caps):
            return doc, nodes[0]
        time.sleep(1)
    return doc, None


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:160]) if not ok and detail else ""), flush=True)


def check_platform(uk, body):
    """Capability record v1 (docs/platform-roadmap.md phase 2): the node image probes its
    toolchains, the gateway lists the record and routes requests that carry requirements.
    Security checks: unmet requirements are refused (503), never sent to an arbitrary peer, and an
    unknown requirements key is refused (400, strict schema, CWE-20)."""
    s, raw = call("GET", "/v1/peers/capabilities", uk)
    if s == 404:
        # Only the Go gateway has capability records so far (MASTER-TODO section 11).
        print("SKIP peer capability checks: this gateway has no /v1/peers/capabilities")
        return
    data = js(raw).get("data") or []
    plat = (data[0].get("platform") if data else None) or {}
    check("peer capability listing shows the node's platform record",
          s == 200 and len(data) == 1 and plat.get("capabilities_version") == 1
          and (plat.get("os") or {}).get("family") == "linux" and plat.get("verification") == "self_reported", raw)
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"os": "linux"}))
    check("request with met requirements is routed (200)", s == 200, (s, raw))
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"languages": ["cobol>=99"]}))
    check("request with unmet requirements is refused (503)", s == 503, (s, raw))
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"language": ["python"]}))
    check("request with an unknown requirements key is refused (400)", s == 400, (s, raw))


def upload(uk, name, content):
    """POST /v1/files (multipart, one part "file"); returns (status, record). The boundary is
    random and checked against the content, so the body cannot be cut short (CWE-20)."""
    boundary = "smoke" + os.urandom(12).hex()
    if boundary.encode() in content:
        return 0, {}
    body = (b"--" + boundary.encode() + b"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name.encode()
            + b"\"\r\nContent-Type: application/octet-stream\r\n\r\n" + content + b"\r\n--" + boundary.encode() + b"--\r\n")
    req = urllib.request.Request(G + "/v1/files", method="POST", data=body,
                                 headers={"Authorization": "Bearer " + uk, "Content-Type": "multipart/form-data; boundary=" + boundary})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, js(r.read())
    except urllib.error.HTTPError as e:
        return e.code, js(e.read())


def run_job(uk, body, wait_s=0):
    """POST /v1/runs; with wait_s, retries while no sandbox peer is advertised yet (503)."""
    for _ in range(max(1, wait_s)):
        s, raw = call("POST", "/v1/runs", uk, body)
        if s != 503 or wait_s == 0:
            break
        time.sleep(1)
    return s, js(raw), raw


def step(out, i=0):
    """Step i of a run's evidence, or {} when the run has fewer steps (stopped early or refused)."""
    steps = (out.get("evidence") or {}).get("steps") or []
    return steps[i] if 0 <= i < len(steps) and isinstance(steps[i], dict) else {}


def check_runs(uk):
    """Sandbox runner (docs/features/sandbox-runner.md, platform roadmap phase 3). A job with an
    input file runs through gateway -> node -> runner, and the evidence and artifact come back.
    Security checks: the job has no network, cannot write the root filesystem, does not run as
    root, is stopped at its timeout, leaves no process behind for the next job, a shell string
    instead of an argv list is refused (CWE-78), and a run whose client left is cancelled."""
    src = (b"import pathlib\npathlib.Path('out').mkdir()\npathlib.Path('out/result.txt').write_text('ok')\n"
           b"print('hello from the sandbox')\n")
    f = {"name": "job/main.py", "gzip_b64": base64.b64encode(gzip.compress(src)).decode(),
         "sha256": hashlib.sha256(src).hexdigest()}
    # The node re-sends its capabilities within 30 s of the runner coming up.
    s, out, raw = run_job(uk, {"files": [f], "steps": [{"argv": ["python3", "main.py"], "cwd": "job"}],
                               "collect": ["job/out"], "wall_s": 60}, wait_s=45)
    st = step(out)
    check("sandbox run succeeds with its output (200)", s == 200 and out.get("status") == "succeeded"
          and "hello from the sandbox" in st.get("stdout", "") and out.get("verification") == "self_reported", (s, raw[:400]))
    art = (out.get("evidence") or {}).get("artifact") or {}
    z = b""
    if art.get("download_path"):
        # Stored in the artifact registry under this key: download it the way a client would.
        ds, body = call("GET", art["download_path"], uk)
        z = body if ds == 200 else b""
    else:
        # The registry refused it (store_error) or is off: the archive came back inline.
        try:
            z = base64.b64decode(out.get("artifact_zip_b64") or "", validate=True)
        except ValueError:
            z = b""
    try:
        names = zipfile.ZipFile(io.BytesIO(z)).namelist()
    except zipfile.BadZipFile:
        names = []
    # The per-file list ({path, bytes, sha256}) is what a workspace commit can use directly; the
    # gateway checked it against the archive, and this checks it against what the job wrote.
    listed = {e.get("path"): e for e in art.get("files") or [] if isinstance(e, dict)}
    want = listed.get("job/out/result.txt") or {}
    check("sandbox artifact matches its SHA-256 and holds the collected file",
          art.get("sha256") == hashlib.sha256(z).hexdigest() and "job/out/result.txt" in names
          and want.get("bytes") == 2 and want.get("sha256") == hashlib.sha256(b"ok").hexdigest(), (art, names))
    py = lambda code: {"steps": [{"argv": ["python3", "-c", code]}], "wall_s": 30}
    s, out, raw = run_job(uk, py("import socket; socket.create_connection(('1.1.1.1', 53), timeout=3)"))
    check("sandbox job has no network", s == 200 and out.get("status") == "failed" and step(out).get("exit_code") != 0, (s, raw[:400]))
    s, out, raw = run_job(uk, py("open('/usr/local/bin/x', 'w')"))
    check("sandbox job cannot write the root filesystem", s == 200 and out.get("status") == "failed", (s, raw[:400]))
    s, out, raw = run_job(uk, py("import os; print(os.getuid(), os.getgid())"))
    check("sandbox job runs as the sandbox user, not root", s == 200 and step(out).get("stdout", "").split() == ["10002", "10001"], (s, raw[:400]))
    s, out, raw = run_job(uk, {"steps": [{"argv": ["sleep", "60"], "timeout_s": 2}], "wall_s": 20})
    check("sandbox step is stopped at its timeout", s == 200 and out.get("status") == "timed_out" and step(out).get("timed_out") is True, (s, raw[:400]))
    run_job(uk, {"steps": [{"argv": ["sh", "-c", "sleep 300 & echo started"]}], "wall_s": 20})
    # Matches the NUL-separated cmdline "sleep\0300" of the earlier job, never this check's own
    # cmdline (which holds the characters backslash, x, 0, 0, not a NUL byte).
    s, out, raw = run_job(uk, py("import os\nleft = [p for p in os.listdir('/proc') if p.isdigit()"
                                 " and b'sleep\\x00300' in open('/proc/%s/cmdline' % p, 'rb').read()]\nprint(len(left))"))
    check("no process of an earlier job is left", s == 200 and step(out).get("stdout", "").strip() == "0", (s, raw[:400]))
    # The workspace must allow exec (Docker mounts a tmpfs noexec unless told otherwise), or a job
    # could not run a program it built.
    s, out, raw = run_job(uk, {"steps": [{"argv": ["sh", "-c", "printf '#!/bin/sh\\necho exec ok\\n' > t.sh && chmod 0700 t.sh"]},
                                         {"argv": ["./t.sh"]}], "wall_s": 20})
    check("a program written by the job runs from its workspace", s == 200 and step(out, 1).get("stdout", "").strip() == "exec ok", (s, raw[:400]))
    s, _, raw = run_job(uk, {"steps": [{"argv": "rm -rf /"}]})
    check("a shell string instead of argv is refused (400)", s == 400, (s, raw[:200]))
    # Inputs by reference (sandbox-runner.md "Inputs by reference"): an uploaded file reaches the job
    # without being sent again. The node downloads it with the run's grant; the runner checks its
    # SHA-256 against the signed command. SECURITY: another key's file id is "not found" (CWE-639).
    data = b"name,value\nalpha,1\n" + os.urandom(8).hex().encode() + b"\n"
    us, rec = upload(uk, "table.csv", data)
    fid = rec.get("id") or ""
    s, out, raw = run_job(uk, {"inputs": [{"name": "in/table.csv", "file_id": fid}],
                               "steps": [{"argv": ["sha256sum", "in/table.csv"]}], "wall_s": 30})
    listed = (out.get("inputs") or [{}])[0]
    check("a run uses an uploaded file by reference (inputs, 200)",
          us == 201 and s == 200 and out.get("status") == "succeeded"
          and step(out).get("stdout", "").split()[:1] == [hashlib.sha256(data).hexdigest()]
          and listed.get("sha256") == hashlib.sha256(data).hexdigest(), (us, s, raw[:400]))
    _, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-other"})
    ok_key, ok_id = js(raw).get("key", ""), js(raw).get("id", "")
    try:
        s, _, raw = run_job(ok_key, {"inputs": [{"name": "x.csv", "file_id": fid}], "steps": [{"argv": ["true"]}]}) if ok_key else (0, {}, b"")
        check("another key cannot use that file as an input (404)", s == 404, (s, raw[:200]))
    finally:
        if ok_id:
            call("DELETE", f"/v1/admin/keys/{ok_id}", ADMIN)
    # Cancel (sandbox-runner.md "Cancel"): a client that gives up stops the job on the runner too.
    # Without the gateway's signed cancel_run the runner would stay busy for the whole 120 s and
    # every run in the next 30 s would get 503 busy. SECURITY: abandoned work does not keep a
    # volunteer's machine busy (CWE-400).
    t0 = time.monotonic()
    req = urllib.request.Request(G + "/v1/runs", method="POST",
                                 headers={"Content-Type": "application/json", "Authorization": "Bearer " + uk},
                                 data=json.dumps({"steps": [{"argv": ["sleep", "120"]}], "wall_s": 150}).encode())
    try:
        with urllib.request.urlopen(req, timeout=3) as r:
            r.read()
    except (urllib.error.URLError, OSError):
        pass  # the client leaves after 3 s, as intended
    s, out, raw = 0, {}, b""
    for _ in range(30):
        s, out, raw = run_job(uk, {"steps": [{"argv": ["true"]}], "wall_s": 10})
        if s != 503:
            break
        time.sleep(1)
    check("a run whose client left is cancelled on the runner (the next run gets it within 30 s)",
          s == 200 and out.get("status") == "succeeded" and time.monotonic() - t0 < 60, (s, raw[:300]))


def check_probe(uk):
    """Toolchain probe (docs/features/probe-jobs.md, platform roadmap phase 4). The gateway ran
    its own fixed probe job on the runner and confirmed the runner's record. Security: runs with
    requirements are matched only against what the probe confirmed (CWE-345), and the listing
    labels it "probed", never "verified"."""
    st = {}
    for _ in range(60):
        s, raw = call("GET", "/v1/peers/capabilities", uk)
        data = js(raw).get("data") or []
        sb = (data[0].get("sandbox") if data and isinstance(data[0], dict) else None) or {}
        st = sb.get("probe") or {}
        if st.get("state") in ("passed", "partial", "failed", "off"):
            break
        time.sleep(1)
    check("gateway probe confirmed the runner's toolchains (passed, labelled probed)",
          st.get("state") == "passed" and st.get("os_confirmed") is True
          and (st.get("platform") or {}).get("verification") == "probed", st)


def check_dev_core(uk):
    """dev-core sandbox image (docs/features/dev-images.md, platform roadmap phase 4). Runs route
    by the runner's own capability record, and the toolchains it reports really work offline:
    C and C++ through make, Node.js, pytest and git, each in one job with no network."""
    need = {"languages": ["python>=3.12", "javascript>=22", "c", "c++"], "tools": ["pytest", "npm", "make"]}
    src = {
        "Makefile": b"all:\n\tgcc -O2 -Wall -Werror -o hello hello.c\n\tg++ -O2 -Wall -Werror -o hi hi.cpp\n",
        "hello.c": b'#include <stdio.h>\nint main(void) { puts("c ok"); return 0; }\n',
        "hi.cpp": b'#include <iostream>\nint main() { std::cout << "c++ ok" << std::endl; return 0; }\n',
        "app.js": b"console.log(['node', 'ok'].join(' '));\n",
        "test_x.py": b"def test_one():\n    assert 1 + 1 == 2\n",
    }
    files = [{"name": n, "gzip_b64": base64.b64encode(gzip.compress(b)).decode(),
              "sha256": hashlib.sha256(b).hexdigest()} for n, b in src.items()]
    git = ["git", "-c", "user.name=smoke", "-c", "user.email=smoke@example.invalid", "-c", "init.defaultBranch=main"]
    steps = [{"argv": ["make"]}, {"argv": ["./hello"]}, {"argv": ["./hi"]}, {"argv": ["node", "app.js"]},
             {"argv": ["python3", "-m", "pytest", "-q", "-p", "no:cacheprovider", "test_x.py"]},
             {"argv": git + ["init", "-q"]}, {"argv": git + ["add", "hello.c"]},
             {"argv": git + ["commit", "-q", "-m", "smoke"]}, {"argv": git + ["log", "--format=%s"]}]
    s, out, raw = run_job(uk, {"files": files, "steps": steps, "requirements": need, "wall_s": 120}, wait_s=45)
    outs = [step(out, i).get("stdout", "") for i in range(len(steps))]
    check("dev-core run routed by the runner's toolchains (200)", s == 200 and out.get("status") == "succeeded", (s, raw[:600]))
    check("dev-core: gcc and g++ build through make, and the programs run",
          outs[1].strip() == "c ok" and outs[2].strip() == "c++ ok", outs[:3])
    check("dev-core: Node.js runs a script", outs[3].strip() == "node ok", outs[3])
    check("dev-core: pytest runs a test file", "1 passed" in outs[4], outs[4][-300:])
    check("dev-core: git commits in the workspace", outs[8].strip() == "smoke", outs[8])
    s, _, raw = run_job(uk, {"steps": [{"argv": ["true"]}], "requirements": {"languages": ["rust"]}})
    check("dev-core: a run needing a toolchain no runner has is refused (503)", s == 503, (s, raw[:200]))


def tool(uk, pid, name, args, wait_s=0):
    """POST /v1/projects/{pid}/workspace/tools/{name}; with wait_s, retries while the runner is busy
    (a probe job) or the node's capabilities have not reached the gateway yet."""
    for _ in range(max(1, wait_s)):
        s, raw = call("POST", f"/v1/projects/{pid}/workspace/tools/{name}", uk, {"arguments": args, "timeout_ms": 60000})
        if wait_s == 0 or s not in (409, 503) or js(raw).get("error", {}).get("code") not in ("busy", "tool_unavailable"):
            break
        time.sleep(1)
    return s, js(raw), raw


def check_workspace_tools(uk):
    """Sandbox workspace tools (docs/features/sandbox-workspace-tools.md, platform roadmap phase 5): a
    project is copied to the node, and commands and tests run on a snapshot of the copy in the runner.
    Security checks: the step sees the copy's files, its writes never reach the copy, it has no network,
    a shell string instead of an argv list is refused (CWE-78), and a viewer may not run code (AC-6)."""
    s, raw = call("POST", "/v1/projects", uk, {"name": "smoke-tools"})
    pid = js(raw).get("id", "")
    test_py = (b"import unittest\n\n\nclass T(unittest.TestCase):\n    def test_notes(self):\n"
               b"        self.assertEqual(open('notes.txt').read(), 'from the project\\n')\n")
    changes = []
    for name, content in (("notes.txt", b"from the project\n"), ("test_notes.py", test_py)):
        us, rec = upload(uk, name, content)
        changes.append({"path": name, "file_id": rec.get("id") or ""})
    s, raw = call("POST", f"/v1/projects/{pid}/workspace/commit", uk, {"base_version": 0, "changes": changes})
    check("workspace tools: project with two files", s == 200 and pid and all(c["file_id"] for c in changes), (s, raw[:300]))
    s, raw = call("POST", f"/v1/projects/{pid}/workspace/sync", uk)
    state = {}
    for _ in range(60):
        s, raw = call("GET", f"/v1/projects/{pid}/workspace/sync", uk)
        state = js(raw)
        if state.get("state") != "pending":
            break
        time.sleep(1)
    check("workspace tools: project copied to the node", state.get("state") == "ready", raw[:300])
    s, out, raw = tool(uk, pid, "run_command", {"argv": ["cat", "notes.txt"]}, wait_s=60)
    st = out.get("structured") or {}
    snap = st.get("workspace") or {}
    check("workspace tools: run_command reads the project copy in the sandbox",
          s == 200 and st.get("stdout") == "from the project\n" and snap.get("files") == 2
          and snap.get("matches_copy_version") is True and out.get("untrusted") is True, (s, raw[:400]))
    s, out, raw = tool(uk, pid, "run_command", {"argv": ["python3", "-c", "open('notes.txt', 'w').write('changed')"]}, wait_s=30)
    s2, out2, raw2 = tool(uk, pid, "run_command", {"argv": ["cat", "notes.txt"]}, wait_s=30)
    check("workspace tools: a step's writes stay in the sandbox, not in the copy",
          s == 200 and (out.get("structured") or {}).get("exit_code") == 0
          and (out2.get("structured") or {}).get("stdout") == "from the project\n", (s, raw[:200], raw2[:200]))
    net = "import socket; socket.create_connection(('gateway', 8080), 3)"
    s, out, raw = tool(uk, pid, "run_command", {"argv": ["python3", "-c", net]}, wait_s=30)
    check("workspace tools: no network in the step", s == 200 and out.get("is_error") is True, (s, raw[:300]))
    s, out, raw = tool(uk, pid, "run_tests", {"framework": "unittest"}, wait_s=30)
    st = out.get("structured") or {}
    check("workspace tools: run_tests runs the project's tests", s == 200 and st.get("exit_code") == 0
          and out.get("is_error") is False, (s, raw[:400]))
    s, out, raw = tool(uk, pid, "run_command", {"argv": "cat notes.txt"})
    check("workspace tools: a shell string instead of argv is a 400", s == 400, (s, raw[:200]))
    vk, vid = "", ""
    try:
        s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-viewer", "monthly_token_cap": 1000})
        vk, vid = js(raw).get("key") or "", js(raw).get("id") or ""
        call("PATCH", f"/v1/projects/{pid}", uk, {"members": {vid: "viewer"}})
        s, out, raw = tool(vk, pid, "run_tests", {"framework": "unittest"})
        check("workspace tools: a viewer may not run code (403)", s == 403, (s, raw[:200]))
    finally:
        if vid:
            call("DELETE", f"/v1/admin/keys/{vid}", ADMIN)


def api_route_checks(uk):
    """Checks for the Go gateway's catalog and API routes (docs/features/gateway-api-routes.md).

    Runs with the smoke user key while the node is routed. Security: also checks that a key limited
    to another model neither lists nor calls MODEL (same 404 as an unknown model, CWE-639) and that
    a user key cannot pull (admin only, NIST AC-6). The limited key is revoked at the end.
    """
    s, raw = call("GET", "/v1/models", uk)
    ids = [m.get("id") for m in js(raw).get("data", [])]
    check("live /v1/models lists the routed model", s == 200 and MODEL in ids, (s, ids))
    s, raw = call("GET", "/api/ps", uk)
    check("/api/ps lists the routed model", s == 200 and MODEL in [m.get("name") for m in js(raw).get("models", [])], (s, raw))
    s, raw = call("POST", "/api/show", uk, {"model": MODEL})
    check("/api/show answers without the modelfile", s == 200 and "modelfile" not in js(raw), (s, raw))
    s, raw = call("POST", "/v1/completions", uk, {"model": MODEL, "prompt": "Say hello.", "max_tokens": 16})
    txt = ((js(raw).get("choices") or [{}])[0]).get("text", "")
    check("/v1/completions returns text through the node", s == 200 and bool(txt.strip()), (s, raw))
    s, raw = call("POST", "/v1/embeddings", uk, {"model": MODEL, "input": "hello"})
    # Attached nodes have no embedding command yet: a clear 503, or vectors if an HTTP node serves it.
    check("/v1/embeddings answers vectors or a clear 503 for attached-only models",
          (s == 200 and js(raw).get("data")) or (s == 503 and b"offers embeddings" in raw), (s, raw))
    s, _ = call("POST", "/api/pull", uk, {"model": MODEL, "local": True})
    check("user key cannot pull (403)", s == 403, s)
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-scoped", "models": ["not-" + MODEL]})
    sk, skid = js(raw).get("key", ""), js(raw).get("id", "")
    try:
        s1, raw1 = call("GET", "/v1/models", sk)
        s2, _ = call("POST", "/v1/chat/completions", sk,
                     {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
        check("key limited to another model neither lists nor calls it (404)",
              s1 == 200 and js(raw1).get("data") == [] and s2 == 404, (s1, s2))
    finally:
        if skid:
            call("DELETE", f"/v1/admin/keys/{skid}", ADMIN)


def main() -> int:
    if not ADMIN or not MODEL:
        print("GATEWAY_ADMIN_KEY and SMOKE_MODEL are required", file=sys.stderr)
        return 2
    s, raw = call("GET", "/health")
    check("gateway health", s == 200, raw)
    nodes = []
    online = []
    if EXPECT_NODE_OFFLINE:
        for _ in range(60):
            s, raw = call("GET", "/v1/status", ADMIN)
            nodes = js(raw).get("nodes", [])
            online = [n for n in nodes if n.get("online")]
            if not online:
                break
            time.sleep(1)
        check("no online P2P node remains after worker stop (no static fallback peer)",
              not online and all(is_live_node(n) for n in nodes), raw)
    elif EXPECT_UNAVAILABLE:
        s, raw = call("GET", "/v1/status", ADMIN)
        nodes = js(raw).get("nodes", [])
        online = [n for n in nodes if n.get("online")]
        check("only the expected P2P peer is registered during provider outage (no static Ollama peer)",
              len(nodes) <= 1 and all(is_live_node(n) for n in nodes), raw)
    else:
        doc, att = attached_live_node()
        claimed = (att or {}).get("claimed") or {}
        # The node entrypoint reports cores and RAM (cgroup limit or the node's own detection)
        # instead of the fixed 2 cores / 4 GB it used to write.
        check("attached node reports its CPU cores and RAM",
              att is not None and int(claimed.get("cpu_cores") or 0) >= 1 and float(claimed.get("ram_gb") or 0) > 0,
              doc)
        if NODE_APPROVAL:
            s, raw = call("GET", "/v1/status", ADMIN)
            check("new node awaits approval and is not routed",
                  att is not None and doc.get("approval_required") is True and att.get("approved") is False
                  and att.get("routed") is False and js(raw).get("nodes") == [], (doc, raw))
            probe = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False}
            s, _ = call("POST", "/v1/chat/completions", ADMIN, probe)
            check("unapproved node gets no work (503)", s == 503, s)
            s, raw = call("POST", "/v1/admin/nodes/approve", ADMIN,
                          {"peer_id": (att or {}).get("peer_id", ""), "max_vram_gb": 0,
                           "max_ram_gb": APPROVE_RAM_GB, "max_cpu_cores": APPROVE_CPU_CORES})
            check("admin approves the node with hardware limits", s == 200, raw)
        else:
            check("approval is off unless configured", doc.get("approval_required") is False, doc)
        for _ in range(60):
            s, raw = call("GET", "/v1/status", ADMIN)
            nodes = js(raw).get("nodes", [])
            online = [n for n in nodes if n.get("online")]
            # Exactly one node is expected: the P2P worker attached to the gateway's node port.
            # A static Ollama fallback or any extra peer is a test failure.
            if len(nodes) == 1 and len(online) == 1 and is_live_node(online[0]):
                break
            time.sleep(1)
        check("exactly one online P2P node attached to the gateway (no static Ollama node)",
              len(nodes) == 1 and len(online) == 1 and is_live_node(online[0]), raw)
        advertised_models = online[0].get("models", []) if online else []
        check("provider node advertises selected model", MODEL in advertised_models, advertised_models)
        if NODE_APPROVAL and online:
            n = online[0]
            want_ram = min(float(claimed.get("ram_gb") or 0), APPROVE_RAM_GB)
            want_cores = min(int(claimed.get("cpu_cores") or 0), APPROVE_CPU_CORES)
            check("gateway routes with the approved limits, not the claim",
                  n.get("vram_gb") == 0 and abs(float(n.get("ram_gb") or 0) - want_ram) < 0.01
                  and n.get("cpu_cores") == want_cores, (n, claimed))
    body = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False}
    s, _ = call("POST", "/v1/chat/completions", None, body)
    check("request without key rejected (401)", s == 401, s)
    s, _ = call("GET", "/v1/status", "x" * 32)
    check("wrong admin key rejected", s in (401, 403), s)
    uk = ""
    kid = ""
    try:
        s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke", "monthly_token_cap": 100000})
        k = js(raw)
        uk = k.get("key") or k.get("secret") or k.get("api_key") or ""
        kid = k.get("id") or k.get("key_id") or ""
        check("admin creates user key", s in (200, 201) and uk and kid, s)
        if uk:
            s, raw = call("POST", "/v1/chat/completions", uk, body)
            if EXPECT_UNAVAILABLE:
                check("inference fails closed while provider is unavailable (no direct Ollama fallback)",
                      500 <= s < 600, s)
            else:
                txt = ((js(raw).get("choices") or [{}])[0].get("message") or {}).get("content", "")
                check("non-empty completion routed gateway->node->ollama", s == 200 and bool(txt.strip()), (s, raw))
                if not EXPECT_NODE_OFFLINE:
                    check_platform(uk, body)
                    if SANDBOX:
                        check_runs(uk)
                        check_probe(uk)
                        if SANDBOX_DEV_CORE:
                            check_dev_core(uk)
                        if WORKSPACE_TOOLS:
                            check_workspace_tools(uk)
                api_route_checks(uk)
    finally:
        if kid:
            s, raw = call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
            check("smoke API key revoked", s == 200, s)
            s, _ = call("GET", "/v1/usage", uk)
            check("revoked smoke key rejected", s == 401, s)
    if NODE_APPROVAL and not EXPECT_UNAVAILABLE and not EXPECT_NODE_OFFLINE and online:
        _, att = attached_live_node(want_caps=False)
        pid = (att or {}).get("peer_id", "")
        s, raw = call("DELETE", f"/v1/admin/nodes/approved/{pid}", ADMIN)
        check("admin revokes the node's approval", s == 200, raw)
        left = None
        for _ in range(15):
            s, raw = call("GET", "/v1/status", ADMIN)
            left = js(raw).get("nodes")
            if left == []:
                break
            time.sleep(1)
        check("revoked node leaves routing at once", left == [], raw)
    print(f"{sum(results)}/{len(results)} checks passed")
    return 0 if all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
