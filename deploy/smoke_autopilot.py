"""Real end-to-end run of the EXPERIMENTAL Autopilot and Auto Improve missions (ADR-022, slices X3/X4).

Purpose: the cloud tests replace the model, the node and the approvals with stubs. This script drives the
real thing through the public API of a running gateway: a real node with a sandbox runner, a real model, a
real agent run, and the real approval flow. It proves the loop works with real parts; it does NOT judge
model quality beyond "the model fixed a small bug within the cap".

What it does (each step prints PASS/FAIL, exit 0 only if every check passes):
  1. creates a throw-away user key, checks that both features are on;
  2. makes a tiny project with a bug (calc.py) and a failing unittest, commits it, copies it to the node;
  3. checks the baseline: the test fails in the sandbox;
  4. negative checks: Autopilot is refused without the owner's toggle and without acceptance checks;
  5. starts an Autopilot mission whose only acceptance check is `unittest`, follows it, and handles every
     change that waits for approval (a person approves it in the web app, or SMOKE_AUTO_APPROVE=1 does);
  6. checks the mission ended "completed" with a dossier, and that the check really passes now;
  7. starts an Auto Improve mission, waits for one cycle, checks that proposals were stored;
  8. checks the admin kill switch stops the running mission, then switches it back on;
  9. writes the evidence (mission, events, dossier, agent run events, proposals, final source) to
     SMOKE_OUT_DIR for the report.

Environment: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (needed to make the user key and
use the kill switch), SMOKE_MODEL (a model the node serves; a real one for a real run), SMOKE_SCOPE
("own" or "public", default "public": the compose node is not "trusted"; use "own" with an approved node),
SMOKE_REQUIRE_REAL ("1", default: fail early when the answering model is the test-only mock, which answers "hi there"),
SMOKE_AUTO_APPROVE ("1": approve every waiting change without a person; TEST HARNESS ONLY, labelled in the
log), SMOKE_AP_TIMEOUT_S (Autopilot wait, default 1800), SMOKE_MAX_CYCLES (mission cycle cap, default 6),
SMOKE_IMPROVE_TIMEOUT_S (default 900),
SMOKE_OUT_DIR (default /tmp/autopilot-e2e). The evidence is also printed at the end of the log.

Security: a test client. It talks only to SMOKE_GATEWAY, sends the admin key only as a bearer header, uses
the user key (not the admin key) for every mission call, bounds every read and wait, never prints keys, and
removes its key at the end. SMOKE_AUTO_APPROVE removes the human from the approval step: use it only on a
throw-away stack with a throw-away project, as here. It prints each approved change's tool and path.
"""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

G = os.environ.get("SMOKE_GATEWAY", "http://gateway:8080").rstrip("/")
ADMIN = os.environ.get("GATEWAY_ADMIN_KEY", "")
MODEL = os.environ.get("SMOKE_MODEL", "")
SCOPE = os.environ.get("SMOKE_SCOPE", "public")
REQUIRE_REAL = os.environ.get("SMOKE_REQUIRE_REAL", "1").strip().lower() in ("1", "true")
AUTO_APPROVE = os.environ.get("SMOKE_AUTO_APPROVE", "0").strip().lower() in ("1", "true")
AP_TIMEOUT = int(os.environ.get("SMOKE_AP_TIMEOUT_S", "1800"))
IMPROVE_TIMEOUT = int(os.environ.get("SMOKE_IMPROVE_TIMEOUT_S", "900"))
# The mission's own minute limit, set a few minutes below the harness wait so the gateway stops the mission
# itself with the reason "max_minutes" (the run is then recorded with a clear end) instead of the harness giving up
# on a mission that is still running. Left out when it would not fit the gateway's default 12-hour cap.
AP_MINUTES = max(1, AP_TIMEOUT // 60 - 5)
# Cycle cap of the Autopilot mission (default 6, as in eval rounds 4 to 8). The quick eval tier uses 3: a failing task
# then costs about half the PC time, and rounds 5 to 8 show that a 7B model that has not fixed a task by cycle 3 rarely
# fixes it by cycle 6 (docs/commands/smoke-autopilot.md, "Eval tiers"). Clamped to 1..20 (the gateway's default cap).
try:
    AP_CYCLES = min(20, max(1, int(os.environ.get("SMOKE_MAX_CYCLES", "6"))))
except ValueError:
    raise SystemExit("SMOKE_MAX_CYCLES must be a whole number")
OUT = os.environ.get("SMOKE_OUT_DIR", "/tmp/autopilot-e2e")
results = []
saved = []

# The task comes from the eval suite (deploy/autopilot_evals.py); SMOKE_FIXTURE picks it (default "calc", the original
# task). SMOKE_SKIP_IMPROVE=1 skips the Auto Improve part, for eval loops that only measure Autopilot.
from autopilot_evals import EVALS  # noqa: E402 (fixed test data shipped next to this script)

FIXTURE = os.environ.get("SMOKE_FIXTURE", "calc").strip()
if FIXTURE not in EVALS:  # SECURITY: allow-list of known task names (CWE-20)
    raise SystemExit("unknown SMOKE_FIXTURE " + repr(FIXTURE[:40]) + "; known: " + ", ".join(sorted(EVALS)))
TASK = EVALS[FIXTURE]
SKIP_IMPROVE = os.environ.get("SMOKE_SKIP_IMPROVE", "0").strip().lower() in ("1", "true")
# SMOKE_POOL_BUILD=1 builds the project's context pool before the mission, so Autopilot's work runs start with the
# pool's top hits (context_pool_auto.go). SMOKE_EMBED_MODEL adds embeddings to that build (hybrid keyword + meaning
# search); empty = keyword only. Off by default, so earlier rounds stay comparable (docs/features/embedding-retrieval.md).
POOL_BUILD = os.environ.get("SMOKE_POOL_BUILD", "0").strip().lower() in ("1", "true")
EMBED_MODEL = os.environ.get("SMOKE_EMBED_MODEL", "").strip()
# SECURITY: the tag goes into a JSON body only, but is still allow-listed like the gateway's own model names (CWE-20).
if EMBED_MODEL and not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}", EMBED_MODEL):
    raise SystemExit("SMOKE_EMBED_MODEL must be a model tag")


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


def save(name, data):
    """Writes one evidence file under OUT and remembers it, so main() can also print it: a one-shot
    container has no volume, so its log is the record."""
    os.makedirs(OUT, exist_ok=True)
    text = data if isinstance(data, str) else json.dumps(data, indent=2, sort_keys=True)
    with open(os.path.join(OUT, name), "w", encoding="utf-8") as f:
        f.write(text)
    saved.append((name, text))


def upload(key, name, content):
    boundary = "ap" + os.urandom(12).hex()
    body = (b"--" + boundary.encode() + b"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name.encode()
            + b"\"\r\nContent-Type: application/octet-stream\r\n\r\n" + content + b"\r\n--" + boundary.encode() + b"--\r\n")
    req = urllib.request.Request(G + "/v1/files", method="POST", data=body,
                                 headers={"Authorization": "Bearer " + key, "Content-Type": "multipart/form-data; boundary=" + boundary})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return js(r.read())
    except urllib.error.HTTPError as e:
        return js(e.read())


def tool(key, pid, name, args, wait_s=90):
    """POST a workspace tool; retries while the runner is busy."""
    end = time.time() + wait_s
    while True:
        s, raw = call("POST", f"/v1/projects/{pid}/workspace/tools/{name}", key, {"arguments": args, "timeout_ms": 120000}, timeout=150)
        if s != 409 and s != 503 or time.time() > end:
            return s, js(raw)
        time.sleep(3)


def mission(key, mid):
    return js(call("GET", f"/v1/missions/{mid}", key)[1])


def main():
    if not ADMIN or not MODEL:
        print("GATEWAY_ADMIN_KEY and SMOKE_MODEL are required")
        return 2
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "autopilot-e2e", "monthly_token_cap": 5_000_000})
    uk, kid = js(raw).get("key") or "", js(raw).get("id") or ""
    if not check("a throw-away user key", s == 201 and uk, (s, raw[:200])):
        return 1
    try:
        run(uk)
    finally:
        call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
        call("POST", "/v1/admin/experimental/enable", ADMIN)
    for name, text in saved:  # bounded: 20 KB per file
        print(f"\n===== evidence/{name} =====\n{text[:20000]}")
    print(f"\n{sum(results)}/{len(results)} checks passed; evidence in {OUT}")
    return 0 if all(results) else 1


def run(uk):
    s, raw = call("GET", "/v1/experimental", uk)
    ov = js(raw)
    save("overview.json", ov)
    if not check("both experimental features are on (GATEWAY_AUTOPILOT, GATEWAY_AUTO_IMPROVE)",
                 s == 200 and (ov.get("autopilot") or {}).get("available") and (ov.get("auto_improve") or {}).get("available"), raw[:300]):
        return

    # ---- the node must be attached and serving the model, and the model must be a real one
    ids, end = [], time.time() + 240
    while time.time() < end:
        s, raw = call("GET", "/v1/models", uk)
        ids = [m.get("id") for m in (js(raw).get("data") or [])]
        if MODEL in ids:
            break
        time.sleep(3)
    if not check("the node is attached and serves " + MODEL, MODEL in ids, ids):
        return
    s, raw = call("POST", "/v1/chat/completions", uk, {"model": MODEL, "messages": [{"role": "user", "content": "Reply with the single word OK."}], "max_tokens": 16}, timeout=300)
    answer = (((js(raw).get("choices") or [{}])[0]).get("message") or {}).get("content", "")
    save("model-probe.json", {"status": s, "answer": answer})
    if REQUIRE_REAL and not check("the model is real, not the test-only mock", s == 200 and "hi there" not in answer.lower(), (s, answer or raw[:200])):
        return

    # ---- project with a bug, copied to the node
    s, raw = call("POST", "/v1/projects", uk, {"name": "autopilot-e2e-" + FIXTURE})
    pid = js(raw).get("id", "")
    changes = []
    for name, content in sorted(TASK["files"].items()):
        changes.append({"path": name, "file_id": upload(uk, name, content).get("id") or ""})
    s, raw = call("POST", f"/v1/projects/{pid}/workspace/commit", uk, {"base_version": 0, "changes": changes})
    check("project with a bug and a failing test", s == 200 and pid and all(c["file_id"] for c in changes), (s, raw[:300]))
    # The node may attach a little after the stack is up: ask for the copy until the gateway accepts it.
    state, last, end = {}, (0, b""), time.time() + 240
    while time.time() < end:
        last = call("POST", f"/v1/projects/{pid}/workspace/sync", uk)
        if last[0] in (200, 202):
            break
        time.sleep(5)
    save("sync-request.json", {"status": last[0], "body": last[1].decode("utf-8", "replace")[:500]})
    for _ in range(180):
        state = js(call("GET", f"/v1/projects/{pid}/workspace/sync", uk)[1])
        if state.get("state") not in ("pending", "none"):
            break
        time.sleep(2)
    check("project copied to the node", state.get("state") == "ready", (last[0], last[1][:200], state))
    s, out = tool(uk, pid, "run_tests", {"framework": "unittest"})
    st = out.get("structured") or {}
    check("baseline: the test fails in the sandbox", s == 200 and st.get("exit_code") not in (0, None), (s, st.get("stderr")))

    # ---- optional: context pool build (keyword index, plus embeddings when SMOKE_EMBED_MODEL is set)
    if POOL_BUILD:
        body = {"embeddings": True, "embed_model": EMBED_MODEL} if EMBED_MODEL else {}
        b0 = time.time()
        s, raw = call("POST", f"/v1/projects/{pid}/context/build", uk, body)
        check("context pool build accepted", s == 202, (s, raw[:200]))
        pool = {}
        for _ in range(150):  # bounded wait: 5 minutes (CWE-400)
            pool = js(call("GET", f"/v1/projects/{pid}/context", uk)[1])
            if ((pool.get("build") or {}).get("state")) not in ("running", None):
                break
            time.sleep(2)
        save("context-pool.json", pool)
        emb = pool.get("embeddings") or {}
        print(f"INFO context pool: build={(pool.get('build') or {}).get('state')} seconds={round(time.time() - b0, 1)} "
              f"chunks={(pool.get('index') or {}).get('chunks')} embedded={emb.get('chunks')} embed_model={emb.get('model')}", flush=True)
        check("context pool built", (pool.get("build") or {}).get("state") == "completed" and (pool.get("index") or {}).get("chunks", 0) > 0, pool.get("build"))
        if EMBED_MODEL:
            check("embeddings stored for the pool", (emb.get("chunks") or 0) > 0 and emb.get("model") == EMBED_MODEL, emb)

    # ---- negative checks
    goal = TASK["goal"]
    t_start = time.time()
    acc = [{"id": "unit", "kind": "tests", "framework": "unittest"}]
    s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "autopilot", "goal": goal, "model": MODEL, "acceptance": acc})
    check("Autopilot is refused until the owner switches it on", s == 403 and js(raw).get("error", {}).get("code") == "project_toggle_off", (s, raw[:200]))
    s, raw = call("PUT", f"/v1/projects/{pid}/experimental", uk, {"autopilot": True, "auto_improve": True, "resource_scope": SCOPE})
    check("owner switches both features on", s == 200 and js(raw).get("autopilot") is True and js(raw).get("auto_improve") is True, (s, raw[:200]))
    s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "autopilot", "goal": goal, "model": MODEL})
    check("a mission without acceptance checks is refused", s == 400, (s, raw[:200]))
    s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "autopilot", "goal": goal, "model": MODEL,
                                                "acceptance": [{"id": "x", "kind": "command", "argv": "rm -rf /"}]})
    check("a shell string as a check is refused", s == 400, (s, raw[:200]))

    # ---- Autopilot
    s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "autopilot", "goal": goal, "model": MODEL,
                                                "acceptance": acc, "max_cycles": AP_CYCLES,
                                                **({"max_minutes": AP_MINUTES} if AP_MINUTES <= 720 else {}),
                                                # EXPERIMENTAL Auto-approve (no web UI in the test stack); the gateway needs
                                                # GATEWAY_AUTOPILOT_AUTO_APPROVE=true. The harness approvals below stay as a fallback.
                                                **({"auto_approve": True} if AUTO_APPROVE else {})})
    mid = js(raw).get("id", "")
    if not check("Autopilot mission started", s == 202 and mid, (s, raw[:300])):
        return
    approved, end, last = [], time.time() + AP_TIMEOUT, ""
    seen = {}  # approval id -> first time the harness saw it waiting
    m = {}
    peak, drops = 0, []  # tasks_done must never go down (finished work is not lost or redone)
    while time.time() < end:
        m = mission(uk, mid)
        line = f"  state={m.get('state')} reason={m.get('reason')} cycle={m.get('cycle')} checks={m.get('checks_passed')}/{m.get('checks_total')} tasks={m.get('tasks_done')}/{m.get('tasks_total')} waiting={m.get('waiting_approval')}"
        # A finished task whose run changed no file is re-marked "noop" by design (not progress): it leaves tasks_done but
        # is not lost, so it still counts here. Only a drop beyond that is a real loss of finished work.
        # Likewise a done task that best-of-N put back after a rollback undid it (tasks_retried, gateway 2026-11-12).
        done_now = (m.get("tasks_done") or 0) + (m.get("tasks_retried") or 0) + sum(1 for t in (m.get("tasks") or []) if t.get("state") == "noop")
        if done_now < peak:
            drops.append((m.get("cycle"), peak, done_now))
        peak = max(peak, done_now)
        if line != last:
            print(line, flush=True)
            last = line
        if m.get("state") in ("completed", "stopped", "paused"):
            break
        if m.get("waiting_approval") and m.get("run_id"):
            s, raw = call("GET", f"/v1/agents/runs/{m['run_id']}/approvals", uk)
            pend = (js(raw).get("data") or [None])[0]
            if pend:
                seen.setdefault(pend.get("id"), time.time())
            if pend and AUTO_APPROVE and m.get("auto_approve") and time.time() - seen[pend.get("id")] < 90:
                # The gateway's own Auto-approve owns this mission: the harness does NOT approve, otherwise it wins the
                # race and the run never shows that the gateway approved anything (the e8 PC run had 0 auto_approved).
                # After 90 s the harness steps in as a fallback, and the auto_approved check below then fails.
                pass
            elif pend and AUTO_APPROVE:
                args = pend.get("arguments") or {}
                print(f"  AUTO-APPROVE (test harness only): {pend.get('tool')} {args.get('path', '')}", flush=True)
                s, raw = call("POST", f"/v1/agents/runs/{m['run_id']}/approvals", uk,
                              {"approval_id": pend["id"], "decision": "approve", "arguments_sha256": pend["arguments_sha256"]})
                approved.append({"tool": pend.get("tool"), "path": args.get("path"), "status": s})
            elif pend:
                print(f"  waiting for a person to approve {pend.get('tool')} in the web app (Experimental page)", flush=True)
        time.sleep(5)
    save("autopilot-mission.json", m)
    check("finished tasks are never lost: tasks_done (plus noop re-marks) never went down", not drops, drops[:5])
    save("autopilot-events.json", js(call("GET", f"/v1/missions/{mid}/events", uk)[1]))
    save("autopilot-approved.json", approved)
    check("Autopilot ended completed because the checks passed", m.get("state") == "completed" and m.get("reason") == "checks_passed", {k: m.get(k) for k in ("state", "reason", "cycle")})
    s, raw = call("GET", f"/v1/missions/{mid}/dossier", uk)
    d = (js(raw).get("dossier") or {})
    save("autopilot-dossier.json", js(raw))
    checks = d.get("checks") or []
    check("dossier: the check passed on a named source digest",
          s == 200 and checks and all(c.get("passed") for c in checks) and len(d.get("source_manifest_sha256") or "") == 64, (s, raw[:300]))
    evj = js(call("GET", f"/v1/missions/{mid}/events", uk)[1])
    check("event log: the hash chain verifies and the dossier names its head",
          evj.get("chain_ok") is True and len(evj.get("head_sha256") or "") == 64 and d.get("events_head_sha256") == evj.get("head_sha256"),
          {"chain_ok": evj.get("chain_ok"), "head": evj.get("head_sha256"), "dossier": d.get("events_head_sha256")})
    # INFO only until the PC shows what the sandbox record reports: where the checks ran and what was not tested.
    print(f"INFO environment: verified_on={d.get('verified_on')!r} not_verified_on={d.get('not_verified_on')!r}", flush=True)
    # INFO only: how often a plan was not valid JSON (cycle_failed bad_json/no_json) and how often the constrained plan
    # call (GATEWAY_AUTOPILOT_PLAN_FORMAT) had to fall back to a plain call. Types and codes only, no model text.
    mev = [(e.get("type"), e.get("text")) for e in (evj.get("data") or [])]
    print(f"INFO plans: bad_json={mev.count(('cycle_failed', 'bad_json'))} no_json={mev.count(('cycle_failed', 'no_json'))} "
          f"plan_format_fallback={sum(1 for t, _ in mev if t == 'plan_format_fallback')}", flush=True)
    # INFO only: rollback and best-of-N at work (missions_rollback.go, missions_best_of_n.go). Event types only.
    cnt = lambda name: sum(1 for t, _ in mev if t == name)
    print(f"INFO rollback: snapshot_saved={cnt('snapshot_saved')} rolled_back={cnt('rolled_back')} candidate={cnt('candidate')} "
          f"rollback_unavailable={cnt('rollback_unavailable')} snapshot_failed={cnt('snapshot_failed')} rollback_failed={cnt('rollback_failed')}", flush=True)
    check("dossier: the agent run, its tool calls and tokens are recorded", len(d.get("agent_runs") or []) >= 1 and (d.get("tool_calls") or 0) >= 1 and (d.get("tokens") or 0) > 0, d.get("tool_calls"))
    check("at least one change waited for approval and was decided", len(approved) + (m.get("auto_approved") or 0) >= 1 or not AUTO_APPROVE,
          {"harness": approved, "auto_approved": m.get("auto_approved")})
    if AUTO_APPROVE and m.get("auto_approve"):
        # Evidence that the GATEWAY approved (counter and audit events), not the harness fallback.
        evs = (js(call("GET", f"/v1/missions/{mid}/events", uk)[1]).get("data") or [])
        n_ev = sum(1 for e in evs if isinstance(e, dict) and e.get("type") == "auto_approved")
        check("gateway Auto-approve approved the changes (auto_approved counter and events)", (m.get("auto_approved") or 0) >= 1 and n_ev >= 1,
              {"auto_approved": m.get("auto_approved"), "events": n_ev, "harness": len(approved)})
    # A mission that did not finish has no dossier, so its runs come from the mission itself (their events are the
    # evidence of what the write guard and the lint gate did; rounds 3 and 4 had none for the failed tasks).
    for rid in d.get("agent_runs") or m.get("runs") or []:
        save(f"agent-run-{rid}.json", js(call("GET", f"/v1/agents/runs/{rid}", uk)[1]))
        evtxt = call("GET", f"/v1/agents/runs/{rid}/events", uk)[1].decode("utf-8", "replace")
        save(f"agent-run-{rid}-events.txt", evtxt)
        # INFO only: whether the model used text-written tool calls (fallback parser) or got finish-guard reminders.
        # Neither is required: a model with native tool calls never needs the fallback.
        print(f"INFO run {rid}: tool.text_calls={evtxt.count('tool.text_calls')} run.nudged={evtxt.count('run.nudged')} context.condensed={evtxt.count('context.condensed')} write_guard: cleaned={evtxt.count('tool.cleaned')} text_breaks_syntax={evtxt.count('text_breaks_syntax')} edit_breaks_syntax={evtxt.count('edit_breaks_syntax')} experience_hint={evtxt.count('run.experience_hint')} auto_test={evtxt.count('tool.auto_test')} context_injected={evtxt.count('context.injected')}", flush=True)
    s, out = tool(uk, pid, "run_tests", {"framework": "unittest"})
    check("independent re-run: the test passes now", s == 200 and (out.get("structured") or {}).get("exit_code") == 0, (s, (out.get("structured") or {}).get("stderr")))
    passed_now = s == 200 and (out.get("structured") or {}).get("exit_code") == 0
    for name in TASK["change"]:
        s, out = tool(uk, pid, "read_file", {"path": name})
        save("final-" + name, (out.get("structured") or {}).get("text") or json.dumps(out))
    # Eval record: one line per task, compared across models and engine versions (no secrets, no file content).
    save("eval-result.json", {"task": FIXTURE, "model": MODEL, "passed": bool(passed_now) and m.get("reason") == "checks_passed",
                              "state": m.get("state"), "reason": m.get("reason"), "cycles": m.get("cycle"),
                              "tokens": d.get("tokens"), "tool_calls": d.get("tool_calls"), "escalations": m.get("escalations"),
                              "auto_approved": m.get("auto_approved"), "seconds": int(time.time() - t_start)})
    if SKIP_IMPROVE:
        return

    # ---- Auto Improve
    s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "improve", "model": MODEL, "max_cycles": 2,
                                                "goal": "Ideas to turn this tiny calculator library into something other developers would adopt."})
    iid = js(raw).get("id", "")
    if not check("Auto Improve mission started", s == 202 and iid, (s, raw[:300])):
        return
    end = time.time() + IMPROVE_TIMEOUT
    while time.time() < end:
        m = mission(uk, iid)
        if (m.get("cycle") or 0) >= 1 or m.get("state") in ("paused", "stopped", "completed"):
            break
        time.sleep(5)
    props = js(call("GET", f"/v1/projects/{pid}/proposals", uk)[1])
    save("improve-mission.json", m)
    save("improve-events.json", js(call("GET", f"/v1/missions/{iid}/events", uk)[1]))
    save("improve-proposals.json", props)
    check("Auto Improve stored proposals from a real model", (m.get("cycle") or 0) >= 1 and len(props.get("data") or []) >= 1,
          {k: m.get(k) for k in ("state", "reason", "cycle", "failures")})

    # ---- kill switch
    if mission(uk, iid).get("state") == "running":
        call("POST", "/v1/admin/experimental/disable", ADMIN)
        m = mission(uk, iid)
        check("the admin kill switch stops the running mission", m.get("state") == "stopped" and m.get("reason") == "admin_kill", m)
        s, raw = call("POST", "/v1/missions", uk, {"project_id": pid, "kind": "improve", "model": MODEL, "goal": "while switched off"})
        check("no new mission starts while the kill switch is on", s == 403, (s, raw[:200]))
        call("POST", "/v1/admin/experimental/enable", ADMIN)
    else:
        print("INFO the Auto Improve mission was not running at the kill-switch step; see improve-events.json")
    call("PUT", f"/v1/projects/{pid}/experimental", uk, {"autopilot": False, "auto_improve": False})
    check("switching the features off leaves no mission running",
          all(mission(uk, x).get("state") != "running" for x in (mid, iid)))


if __name__ == "__main__":
    sys.exit(main())
