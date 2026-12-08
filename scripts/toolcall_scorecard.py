#!/usr/bin/env python3
"""toolcall_scorecard.py -- measures how well an Ollama model calls the project's tools.

Purpose (docs/features/tool-capability-plan.md, section 3, item 7): "tool capable" is a label on a model, not a
measurement. This script runs a fixed set of 30 tasks (deploy/toolcall-tasks.json) against one model on one Ollama
and reports a score per kind of task:

  select   pick the right tool out of 14
  args     pick the right tool AND fill its arguments correctly
  chain    make a first call, read its (canned) result, make the right second call
  decline  answer in text when no tool fits

It measures the model as it comes: one attempt per step, temperature 0, no repair. With --assist it applies two of
the gateway's helpers for small models the same way the gateway does (agent_shortlist.go, agent_examples.go): at
most 8 tools offered per task, ranked by word match with the request, and one example call in each tool's
description. Run both to see what the helpers are worth for a model. Clean-up and refusals with hints are not
simulated, so a real agent run can still do better.

Inputs: an Ollama base URL, a model name, the task file (all chosen by the operator on the command line).
Outputs: a table on stdout, or JSON with --json. With --save-score FILE the total percent is also stored under the
model's name in FILE, the scores file the gateway's admission gate reads (GATEWAY_TOOL_SCORES_FILE,
tool_score_gate.go, tool-capability item 12): {"version": 1, "models": {NAME: PERCENT}}. Exit codes: 0 done (and score >= --min-score), 1 score below
--min-score, 2 usage or connection error.

Trust boundaries and security:
  - The model's output is untrusted. It is only parsed as JSON and compared with the expected values; it is never
    executed, written to disk, used as a path or sent anywhere (OWASP LLM01/LLM05). No tool is ever really run:
    "results" in chain tasks are canned text from the task file.
  - SECURITY: the URL must be http or https without credentials, redirects are not followed (CWE-918, SSRF by
    redirect), the model name must match a strict pattern (CWE-20), responses are size-capped and every request
    has a timeout (CWE-400). Plain http is meant for a local Ollama on loopback or the compose network.
  - The task file is repository content; it is still size-capped and shape-checked before use (CWE-20).
  - Nothing secret is read or printed: no API keys, no environment variables.
  - --save-score: the existing file is validated before it is changed (same rules as the gateway), a symlink is
    refused (CWE-59), and the new file is written to a temporary file in the same folder with mode 0600 and moved
    into place atomically (CWE-367, CWE-732), so a crash never leaves a half-written gate file.

Dependencies: Python 3.9+ standard library only (no third-party packages to audit).
"""
import argparse
import contextlib
import json
import os
import re
import statistics
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

DEFAULT_TASKS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy", "toolcall-tasks.json")
MODEL_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._/-]{0,95}(:[A-Za-z0-9._-]{1,64})?$")
MAX_TASK_FILE = 1 << 20      # 1 MiB task file
MAX_RESPONSE = 1 << 20       # 1 MiB per model answer
MAX_TASKS = 200
KINDS = ("select", "args", "chain", "decline")


class UsageError(Exception):
    """A problem with the command line, the task file or the connection (exit code 2)."""


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """SECURITY: a redirect could point the request at another host (CWE-918); refuse it."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def check_url(url):
    """Return the base URL without a trailing slash, or raise UsageError.

    SECURITY: only http/https, a host, and no user:password part (credentials in a URL end up in logs, CWE-532).
    """
    p = urllib.parse.urlsplit(url)
    if p.scheme not in ("http", "https") or not p.hostname or p.username or p.password or p.query or p.fragment:
        raise UsageError("the Ollama URL must look like http://host:port (http or https, no credentials)")
    return url.rstrip("/")


def load_tasks(path):
    """Read and shape-check the task file. Returns the parsed document."""
    try:
        if os.path.getsize(path) > MAX_TASK_FILE:
            raise UsageError("the task file is too large")
        with open(path, "r", encoding="utf-8") as f:
            doc = json.load(f)
    except (OSError, ValueError) as e:
        raise UsageError(f"cannot read the task file: {type(e).__name__}") from None
    tools, tasks = doc.get("tools"), doc.get("tasks")
    if not isinstance(tools, list) or not isinstance(tasks, list) or not tools or not 0 < len(tasks) <= MAX_TASKS:
        raise UsageError("the task file needs a list of tools and 1 to 200 tasks")
    names = set()
    for t in tools:
        if not isinstance(t, dict) or not isinstance(t.get("name"), str) or not isinstance(t.get("parameters"), dict):
            raise UsageError("every tool needs a name and parameters")
        names.add(t["name"])
    for t in tasks:
        ok = (isinstance(t, dict) and isinstance(t.get("id"), str) and t.get("kind") in KINDS
              and isinstance(t.get("prompt"), str) and isinstance(t.get("expect"), dict))
        if not ok:
            raise UsageError("every task needs id, kind, prompt and expect")
        want = t["expect"].get("tool")
        if t["kind"] == "decline":
            if want is not None:
                raise UsageError(f"task {t['id']}: a decline task expects no tool")
        elif want not in names:
            raise UsageError(f"task {t['id']}: unknown expected tool")
        if t["kind"] == "chain" and (not isinstance(t.get("then"), dict) or t["then"].get("tool") not in names):
            raise UsageError(f"task {t['id']}: a chain task needs then.tool")
    return doc


STOP_WORDS = {"the", "and", "for", "with", "that", "this", "from", "into", "you", "use", "all", "any", "are", "can", "not", "one", "its", "has"}
ASSIST_LIMIT = 8
EXAMPLE_NOTE = " Example arguments (use your own values): "


def words(text):
    """Lower-case words of 3 or more letters or digits without filler words, at most 64 (the gateway's suggestWords)."""
    out = []
    for w in re.split(r"[^a-z0-9]+", text.lower()):
        if len(w) >= 3 and w not in STOP_WORDS:
            out.append(w)
            if len(out) == 64:
                break
    return out


def shortlist(tools, prompt, limit=ASSIST_LIMIT):
    """The gateway's per-step shortlist for a first step: suggest_tools is always kept, then the best word matches
    (3 for a word of the tool's name, 1 for a word of its description), then the file's order; output in file order."""
    want = set(words(prompt))
    keep = {t["name"] for t in tools if t["name"] == "suggest_tools"}
    scored = []
    for pos, t in enumerate(tools):
        if t["name"] in keep:
            continue
        name_words = set(words(t["name"].replace("_", " ")))
        desc_words = set(words(t.get("description", "")))
        score = sum(3 if w in name_words else 1 if w in desc_words else 0 for w in want)
        scored.append((-score, pos, t["name"]))
    for _, _, name in sorted(scored):
        if len(keep) >= limit:
            break
        keep.add(name)
    return [t for t in tools if t["name"] in keep]


def tool_defs(tools, examples):
    """Tool definitions in the Ollama function form; with examples, each tool's example joins its description."""
    out = []
    for t in tools:
        desc = t.get("description", "")
        if examples and isinstance(t.get("example"), dict):
            desc += EXAMPLE_NOTE + json.dumps(t["example"], separators=(",", ":"))
        out.append({"type": "function", "function": {"name": t["name"], "description": desc, "parameters": t["parameters"]}})
    return out


def text_call(text, names):
    """Find a tool call a model wrote as JSON text ({"name": ..., "arguments": {...}}), as the gateway does.

    Returns (name, arguments) or None. SECURITY: bounded scan (at most 32 '{' positions of 64 KiB), JSON parsing only.
    """
    text = text[:64 << 10]
    dec = json.JSONDecoder()
    tried = 0
    for i, ch in enumerate(text):
        if ch != "{":
            continue
        tried += 1
        if tried > 32:
            break
        try:
            obj, _ = dec.raw_decode(text[i:])
        except ValueError:
            continue
        if isinstance(obj, dict) and obj.get("name") in names:
            args = obj.get("arguments", obj.get("parameters", {}))
            if isinstance(args, dict):
                return obj["name"], args
    return None


def parse_calls(message, names):
    """Return ([(name, args_or_None)], written_as_text) for one assistant message."""
    calls = []
    for c in message.get("tool_calls") or []:
        fn = c.get("function") if isinstance(c, dict) else None
        if not isinstance(fn, dict):
            continue
        args = fn.get("arguments")
        if isinstance(args, str):  # some models send the arguments as a JSON string
            try:
                args = json.loads(args)
            except ValueError:
                args = None
        calls.append((fn.get("name") if isinstance(fn.get("name"), str) else "", args if isinstance(args, dict) else None))
    if calls:
        return calls, False
    found = text_call(message.get("content") or "", names)
    return ([found], True) if found else ([], False)


def args_valid(schema, args):
    """Check arguments against the tool's schema the way the gateway does: unknown and missing fields, basic types."""
    if not isinstance(args, dict):
        return False
    props = schema.get("properties") or {}
    if schema.get("additionalProperties") is False and any(k not in props for k in args):
        return False
    if any(k not in args for k in schema.get("required") or []):
        return False
    types = {"string": str, "boolean": bool, "array": list, "object": dict}
    for k, v in args.items():
        want = (props.get(k) or {}).get("type")
        if want in ("integer", "number"):
            if isinstance(v, bool) or not isinstance(v, (int, float)) or (want == "integer" and v != int(v)):
                return False
        elif want in types and not isinstance(v, types[want]):
            return False
        enum = (props.get(k) or {}).get("enum")
        if enum and v not in enum:
            return False
    return True


def norm_path(s):
    """The gateway's lossless clean-up of a path: no leading "./", no trailing "/"."""
    while s.startswith("./"):
        s = s[2:]
    while len(s) > 1 and s.endswith("/"):
        s = s[:-1]
    return s


def args_match(checks, args):
    """Compare arguments with the task's checks: {"field": {"eq": value}} or {"field": {"contains": text}}."""
    for field, rule in (checks or {}).items():
        v = args.get(field)
        if "eq" in rule:
            if not (isinstance(v, str) and norm_path(v) == rule["eq"]) and v != rule["eq"]:
                return False
        if "contains" in rule and not (isinstance(v, str) and rule["contains"].lower() in v.lower()):
            return False
    return True


class Ollama:
    """A minimal /api/chat client (no streaming)."""

    def __init__(self, base, model, timeout, num_predict):
        self.url = check_url(base) + "/api/chat"
        self.model, self.timeout, self.num_predict = model, timeout, num_predict
        self.opener = urllib.request.build_opener(_NoRedirect)

    def chat(self, messages, tools):
        """Send one chat request; returns (assistant_message, seconds)."""
        body = json.dumps({"model": self.model, "messages": messages, "tools": tools, "stream": False,
                           # Temperature 0 and a fixed seed: the same model gives the same score twice.
                           "options": {"temperature": 0, "seed": 1, "num_predict": self.num_predict}}).encode()
        req = urllib.request.Request(self.url, data=body, headers={"Content-Type": "application/json"}, method="POST")
        started = time.monotonic()
        try:
            with self.opener.open(req, timeout=self.timeout) as r:
                raw = r.read(MAX_RESPONSE + 1)
        except urllib.error.HTTPError as e:
            raise UsageError(f"Ollama answered HTTP {e.code} (is the model pulled and tool capable?)") from None
        except (urllib.error.URLError, OSError) as e:
            raise UsageError(f"cannot reach Ollama: {type(e).__name__}") from None
        if len(raw) > MAX_RESPONSE:
            raise UsageError("the answer from Ollama is too large")
        try:
            msg = json.loads(raw).get("message")
        except (ValueError, AttributeError):
            msg = None
        if not isinstance(msg, dict):
            raise UsageError("unexpected answer from Ollama")
        return msg, time.monotonic() - started


def run_task(client, doc, task, schemas, assist=False):
    """Run one task. Returns a result dict with pass (bool), why, text_call, invalid_args, seconds, offered."""
    names = set(schemas)
    offered = shortlist(doc["tools"], task["prompt"]) if assist else doc["tools"]
    defs = tool_defs(offered, assist)
    messages = [{"role": "system", "content": doc.get("system", "")}, {"role": "user", "content": task["prompt"]}]
    out = {"id": task["id"], "kind": task["kind"], "pass": False, "why": "", "text_call": False, "invalid_args": False, "seconds": 0.0,
           "offered": len(offered)}

    def step(expect):
        """One model call checked against expect; returns (ok, why, message, call)."""
        msg, secs = client.chat(messages, defs)
        out["seconds"] += secs
        calls, textual = parse_calls(msg, names)
        out["text_call"] = out["text_call"] or textual
        want = expect.get("tool")
        if want is None:
            extra = [n for n, _ in calls if n not in (task.get("allow") or [])]
            return (not extra, "called " + ",".join(sorted(set(extra)))[:80] if extra else "", msg, None)
        if not calls:
            return False, "no tool call", msg, None
        name, args = calls[0]
        if name != want and name not in (expect.get("also") or []):
            # SECURITY: only names from the task file are echoed, never free model text.
            return False, "called " + (name if name in names else "an unknown tool"), msg, None
        if not args_valid(schemas[name], args):
            out["invalid_args"] = True
            return False, "arguments do not fit the schema", msg, None
        if not args_match(expect.get("args"), args):
            return False, "arguments are valid but not the expected values", msg, None
        return True, "", msg, (name, args)

    ok, why, msg, call = step(task["expect"])
    if ok and task["kind"] == "chain":
        # Feed the canned result back the way the gateway does (marked untrusted) and expect the next call.
        messages.append({"role": "assistant", "content": msg.get("content") or "",
                         "tool_calls": [{"function": {"name": call[0], "arguments": call[1]}}]})
        messages.append({"role": "tool", "tool_name": call[0],
                         "content": json.dumps({"tool": call[0], "is_error": False, "untrusted": True, "result": task.get("result")})})
        # As in the gateway, a tool the run has called stays offered; the expected next tool may now be outside the
        # shortlist, which is part of what --assist measures.
        ok, why, _, _ = step(task["then"])
        if not ok:
            why = "second step: " + why
    out["pass"], out["why"] = ok, why
    out["seconds"] = round(out["seconds"], 2)
    return out


def score(results):
    """Summarize results: per kind and in total, as percentages."""
    by_kind = {}
    for k in KINDS:
        rows = [r for r in results if r["kind"] == k]
        if rows:
            passed = sum(r["pass"] for r in rows)
            by_kind[k] = {"passed": passed, "of": len(rows), "percent": round(100.0 * passed / len(rows), 1)}
    passed = sum(r["pass"] for r in results)
    secs = [r["seconds"] for r in results]
    return {"passed": passed, "of": len(results), "percent": round(100.0 * passed / len(results), 1), "by_kind": by_kind,
            "text_calls": sum(r["text_call"] for r in results), "invalid_args": sum(r["invalid_args"] for r in results),
            "median_seconds": round(statistics.median(secs), 2) if secs else 0.0}


SCORES_MAX_BYTES = 1 << 20  # same cap as the gateway (maxToolScoresFileBytes)
SCORES_MAX_MODELS = 4096


def save_score(path: str, model: str, percent: float) -> None:
    """Store percent under model in the gateway scores file at path, creating it when missing.

    Raises UsageError when the existing file is not a valid scores document, is a symlink or is too large.
    SECURITY: validate-then-replace with an atomic rename; the file is never followed through a link (CWE-59).
    """
    if not MODEL_RE.match(model) or not 0 <= percent <= 100:
        raise UsageError("cannot save: bad model name or score")
    doc = {"version": 1, "models": {}}
    if os.path.lexists(path):
        if os.path.islink(path) or not os.path.isfile(path):
            raise UsageError("--save-score must name a regular file, not a link")
        if os.path.getsize(path) > SCORES_MAX_BYTES:
            raise UsageError("--save-score file is too large")
        with open(path, encoding="utf-8") as f:
            try:
                doc = json.load(f)
            except ValueError:
                raise UsageError("--save-score file is not valid JSON") from None
        if (not isinstance(doc, dict) or set(doc) != {"version", "models"} or doc["version"] != 1
                or not isinstance(doc["models"], dict)
                or not all(isinstance(k, str) and MODEL_RE.match(k) and isinstance(v, (int, float))
                           and not isinstance(v, bool) and 0 <= v <= 100 for k, v in doc["models"].items())):
            raise UsageError("--save-score file is not a valid scores document")
    doc["models"][model] = round(float(percent), 1)
    if len(doc["models"]) > SCORES_MAX_MODELS:
        raise UsageError("--save-score file would hold too many models")
    folder = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(prefix=".scores-", dir=folder)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(doc, f, indent=2, sort_keys=True)
            f.write("\n")
        os.chmod(tmp, 0o600)
        os.replace(tmp, path)
    except BaseException:
        with contextlib.suppress(OSError):
            os.unlink(tmp)
        raise


def main(argv=None):
    ap = argparse.ArgumentParser(description="Score how well an Ollama model calls the project's tools (30 fixed tasks).")
    ap.add_argument("--model", required=True, help="Ollama model tag, for example qwen2.5:3b")
    ap.add_argument("--ollama-url", default="http://127.0.0.1:11434", help="Ollama base URL (default %(default)s)")
    ap.add_argument("--tasks", default=DEFAULT_TASKS, help="task file (default deploy/toolcall-tasks.json)")
    ap.add_argument("--only", choices=KINDS, action="append", help="run only this kind of task (may be repeated)")
    ap.add_argument("--min-score", type=float, default=0.0, help="exit 1 when the total percent is below this (0-100, default 0)")
    ap.add_argument("--timeout", type=float, default=120.0, help="seconds per model call, 1-3600 (default 120)")
    ap.add_argument("--num-predict", type=int, default=256, help="most tokens per answer, 16-4096 (default 256)")
    ap.add_argument("--assist", action="store_true", help="apply the gateway's small-model helpers: at most 8 tools per task by word match, and example calls")
    ap.add_argument("--json", action="store_true", help="print the result as JSON")
    ap.add_argument("--save-score", metavar="FILE", help="also store the total percent in this gateway scores file "
                    "(GATEWAY_TOOL_SCORES_FILE); refused together with --only")
    a = ap.parse_args(argv)
    try:
        if not MODEL_RE.match(a.model):
            raise UsageError("the model name has characters that are not allowed")
        if a.save_score and a.only:
            raise UsageError("--save-score needs the whole task set (leave out --only)")
        if not 0 <= a.min_score <= 100 or not 1 <= a.timeout <= 3600 or not 16 <= a.num_predict <= 4096:
            raise UsageError("--min-score is 0-100, --timeout 1-3600, --num-predict 16-4096")
        doc = load_tasks(a.tasks)
        schemas = {t["name"]: t["parameters"] for t in doc["tools"]}
        client = Ollama(a.ollama_url, a.model, a.timeout, a.num_predict)
        tasks = [t for t in doc["tasks"] if not a.only or t["kind"] in a.only]
        results = []
        for t in tasks:
            results.append(run_task(client, doc, t, schemas, a.assist))
            if not a.json:
                r = results[-1]
                print(f"{'ok  ' if r['pass'] else 'FAIL'} {r['id']:<12} {r['seconds']:>6.1f}s  {r['why']}", flush=True)
    except UsageError as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    total = score(results)
    if a.save_score:
        try:
            save_score(a.save_score, a.model, total["percent"])
        except UsageError as e:
            print(f"error: {e}", file=sys.stderr)
            return 2
    report = {"object": "toolcall.scorecard", "version": doc.get("version"), "model": a.model, "assist": a.assist, "score": total, "tasks": results}
    if a.json:
        print(json.dumps(report, indent=2))
    else:
        print()
        for k, v in total["by_kind"].items():
            print(f"{k:<8} {v['passed']:>2}/{v['of']:<2} {v['percent']:>5.1f}%")
        print(f"mode: {'assist (8 tools per task, examples)' if a.assist else 'plain (all tools, no examples)'}, task set version {doc.get('version')}")
        print(f"{'total':<8} {total['passed']:>2}/{total['of']:<2} {total['percent']:>5.1f}%   calls written as text: {total['text_calls']}, "
              f"calls with invalid arguments: {total['invalid_args']}, median {total['median_seconds']}s per task")
    return 0 if total["percent"] >= a.min_score else 1


if __name__ == "__main__":
    sys.exit(main())
