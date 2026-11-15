"""CPU inference benchmark: time one Ollama server on fixed, agent-sized prompts.

Purpose: the "Speed up CPU model and test runs" work (docs/features/cpu-speedups.md) measures
before it tunes. Autopilot eval rounds spend almost all their time inside Ollama, so this script
times the two parts of a call separately, on the same model the rounds use:

1. prompt evaluation (prefill, tokens/s): an agent-sized prompt (about --prompt-chars characters,
   built from a fixed text so every run sends the same bytes);
2. generation (decode, tokens/s): --gen tokens at temperature 0 with a fixed seed;
3. prefix reuse: a second call that repeats the first conversation and adds one turn, the shape of
   an agent loop. A low ``prompt_eval_count`` on that call means Ollama reused its KV cache;
4. optional parallel load (--parallel N): N different prompts at once, to read the aggregate
   generation rate when the server runs with OLLAMA_NUM_PARALLEL >= N.

It writes one JSON object per call (Ollama's own counters and durations) to --out and prints a
summary. It never prints the model's answer text.

Inputs and trust boundaries:
- ``--url``: the Ollama server. Only http on a loopback host is accepted, because this is a local
  measuring tool and nothing should be sent elsewhere (CWE-918 SSRF, CWE-319).
- ``--options``: a JSON object of Ollama request options, limited to an allow-list of tuning keys
  with bounded integer values (CWE-20). Anything else is refused.
- Server answers are untrusted: reads are size-capped (CWE-400) and only numeric fields are kept.

Security controls: loopback-only target, allow-listed options, bounded reads and timeouts, no
secrets used or stored, no model output written (NIST SI-10, SC-7; OWASP ASVS V5.1).

Exit codes: 0 every call succeeded; 1 a call failed; 2 bad arguments.

Dependencies: Python 3.9+ standard library only (no third-party package to vet, SSDF PW.4).
TEST AND DEVELOPMENT TOOL ONLY: not shipped in any image or package.
"""
import argparse
import concurrent.futures
import hashlib
import ipaddress
import json
import sys
import time
import urllib.parse
import urllib.request

# Tuning options a run may set, with their allowed integer range. num_gpu 0 forces CPU-only on a
# host that has a GPU, so a host-native server can be compared with the CPU-only Docker server.
OPTION_RANGES = {
    "num_thread": (1, 256),
    "num_ctx": (512, 131072),
    "num_batch": (1, 8192),
    "num_gpu": (0, 999),
}
MAX_BODY = 4 * 1024 * 1024  # SECURITY: cap on any answer read (CWE-400)

# A fixed, code-like text the prompt is cut from, so the token mix resembles an agent prompt
# (instructions, a tool list and Python source). Every run with the same --prompt-chars sends the
# same bytes, which keeps numbers comparable across rounds.
SEED_TEXT = '''You are a coding agent. Use the tools to read files, run the tests and fix the bug.
Tools: read_file(path) returns the file. write_file(path, content) replaces a file. run_tests()
runs the unit tests and returns the failures. search_text(pattern) finds text in the project.
Answer with one tool call at a time as JSON: {"name": "...", "arguments": {...}}.

class Store:
    """An in-memory stock list: name -> count."""
    def __init__(self):
        self.items = {}
    def add(self, name, count):
        if count < 0:
            raise ValueError("count must be >= 0")
        self.items[name] = self.items.get(name, 0) + count
    def sell(self, name, count):
        have = self.items.get(name, 0)
        if count > have:
            raise ValueError("not enough stock")
        self.items[name] = have - count
        if self.items[name] < 0:
            del self.items[name]

def report(store):
    lines = []
    for name, count in store.items.items():
        lines.append(f"{name}: {count}")
    return "\\n".join(lines)

import unittest
class T(unittest.TestCase):
    def test_sold_out_removed(self):
        s = Store(); s.add("pen", 2); s.sell("pen", 2)
        self.assertNotIn("pen", s.items)
    def test_report_sorted(self):
        s = Store(); s.add("b", 1); s.add("a", 1)
        self.assertEqual(report(s), "a: 1\\nb: 1")
'''


def loopback_url(raw: str) -> str:
    """Return ``raw`` if it is an http URL on a loopback host, else raise ValueError.

    Security: refuses any non-loopback target so the tool cannot be pointed at another host
    (CWE-918) and never sends prompts in clear text over a network (CWE-319).
    """
    u = urllib.parse.urlsplit(raw)
    if u.scheme != "http" or not u.hostname or u.username or u.password or u.query or u.fragment:
        raise ValueError("--url must be http://<loopback-host>:<port>")
    host = u.hostname
    if host != "localhost":
        try:
            if not ipaddress.ip_address(host).is_loopback:
                raise ValueError("--url must be a loopback host")
        except ValueError as exc:
            raise ValueError("--url must be a loopback host") from exc
    return raw.rstrip("/")


def parse_options(raw: str) -> dict:
    """Parse --options and check every key and value against OPTION_RANGES (CWE-20).

    Accepts a JSON object or ``key=value[,key=value]`` (the second form survives Windows
    PowerShell 5, which strips the double quotes of JSON passed to a native program).
    """
    raw = (raw or "").strip()
    if raw and not raw.startswith(("{", "[")):
        opts = {}
        for part in raw.split(","):
            key, sep, val = part.strip().partition("=")
            # SECURITY: digits only, so no float, sign or exponent tricks reach the range check.
            if not sep or not val.strip().isdigit() or len(val.strip()) > 6:
                raise ValueError("--options key=value needs an integer value")
            opts[key.strip()] = int(val.strip())
    else:
        try:
            opts = json.loads(raw or "{}")
        except json.JSONDecodeError as exc:
            raise ValueError("--options is not JSON") from exc
    if not isinstance(opts, dict):
        raise ValueError("--options must be a JSON object")
    for k, v in opts.items():
        if k not in OPTION_RANGES:
            raise ValueError(f"option {k!r} is not allowed")
        lo, hi = OPTION_RANGES[k]
        # SECURITY: integers only, inside a fixed range; bool is excluded (it is an int subclass).
        if isinstance(v, bool) or not isinstance(v, int) or not lo <= v <= hi:
            raise ValueError(f"option {k} must be an integer from {lo} to {hi}")
    return opts


# The closing request asks for a whole-file rewrite, the most common long answer in eval rounds
# (write_file with the full content), so decode is timed over hundreds of tokens, not a short reply.
TASK = ("\n\nTask: fix both bugs. Reply with the complete corrected Python source of the Store class "
        "and the report function, with a one-line docstring on every method. No explanation.")


def build_prompt(chars: int, salt: str) -> str:
    """Return a deterministic prompt of about ``chars`` characters plus TASK; ``salt`` makes prompts differ."""
    text = (salt + "\n" + SEED_TEXT) * (chars // len(SEED_TEXT) + 2)
    return text[:chars] + TASK


def chat(url: str, model: str, messages: list, gen: int, opts: dict, timeout: float) -> dict:
    """Send one non-streamed /api/chat call and return Ollama's numeric counters and durations.

    Temperature 0 and a fixed seed make the decode deterministic, as Autopilot tool steps are.
    Raises on HTTP errors, oversized answers or a body without the expected fields.
    """
    options = {"temperature": 0, "seed": 1, "num_predict": gen}
    options.update(opts)
    body = json.dumps({"model": model, "messages": messages, "stream": False,
                       "options": options, "keep_alive": "30m"}).encode()
    req = urllib.request.Request(url + "/api/chat", data=body,
                                 headers={"Content-Type": "application/json"}, method="POST")
    t0 = time.perf_counter()
    with urllib.request.urlopen(req, timeout=timeout) as r:  # SECURITY: loopback-only URL, timeout
        raw = r.read(MAX_BODY + 1)
    wall = time.perf_counter() - t0
    if len(raw) > MAX_BODY:
        raise ValueError("answer too large")
    ans = json.loads(raw)
    # SECURITY/privacy: keep numbers only; the answer text is never stored or printed.
    keep = ("prompt_eval_count", "prompt_eval_duration", "eval_count", "eval_duration",
            "load_duration", "total_duration")
    out = {k: int(ans.get(k) or 0) for k in keep}
    out["wall_s"] = round(wall, 3)
    reply = str(ans.get("message", {}).get("content", ""))
    return _finish(out, reply)


def _finish(out: dict, reply: str) -> dict:
    """Attach the answer's SHA-256 (to check that two servers gave identical answers) and the text for turn 2.

    Privacy: only the digest is written to the output; the text itself is dropped by record().
    """
    out["reply_sha256"] = hashlib.sha256(reply.encode("utf-8")).hexdigest()
    out["_reply"] = reply[:4000]  # used for the prefix turn only
    return out


def chat_llamacpp(url: str, model: str, messages: list, gen: int, opts: dict, timeout: float) -> dict:
    """Send one non-streamed /v1/chat/completions call to a llama.cpp server and map its timings.

    llama-server reports ``timings`` (prompt_n, prompt_ms, predicted_n, predicted_ms and, with a draft
    model, draft_n and draft_n_accepted). They are mapped onto Ollama's field names (nanoseconds) so both
    servers print and compare the same way. ``model`` is sent for the record; the server uses the model
    it was started with. Same sampling as chat(): temperature 0, seed 1.
    """
    body = json.dumps({"model": model, "messages": messages, "stream": False, "temperature": 0, "seed": 1,
                       "max_tokens": gen, "cache_prompt": True}).encode()
    req = urllib.request.Request(url + "/v1/chat/completions", data=body,
                                 headers={"Content-Type": "application/json"}, method="POST")
    t0 = time.perf_counter()
    with urllib.request.urlopen(req, timeout=timeout) as r:  # SECURITY: loopback-only URL, timeout
        raw = r.read(MAX_BODY + 1)
    wall = time.perf_counter() - t0
    if len(raw) > MAX_BODY:
        raise ValueError("answer too large")
    ans = json.loads(raw)
    t = ans.get("timings") or {}
    num = lambda k: float(t.get(k) or 0)  # noqa: E731  (numbers only, CWE-20)
    out = {"prompt_eval_count": int(num("prompt_n")), "prompt_eval_duration": int(num("prompt_ms") * 1e6),
           "eval_count": int(num("predicted_n")), "eval_duration": int(num("predicted_ms") * 1e6),
           "load_duration": 0, "total_duration": int(wall * 1e9), "wall_s": round(wall, 3)}
    if "draft_n" in t:
        out["draft_n"], out["draft_n_accepted"] = int(num("draft_n")), int(num("draft_n_accepted"))
    try:
        reply = str(ans["choices"][0]["message"].get("content") or "")
    except (KeyError, IndexError, TypeError, AttributeError):
        reply = ""
    return _finish(out, reply)


def rates(rec: dict) -> dict:
    """Add prefill/decode tokens per second (durations are nanoseconds)."""
    pe, pd = rec["prompt_eval_count"], rec["prompt_eval_duration"]
    ec, ed = rec["eval_count"], rec["eval_duration"]
    rec["prefill_tps"] = round(pe / (pd / 1e9), 2) if pd else None
    rec["decode_tps"] = round(ec / (ed / 1e9), 2) if ed else None
    return rec


def main(argv=None) -> int:
    """Parse arguments, run the calls and print the summary. See the module docstring."""
    ap = argparse.ArgumentParser(description="Time an Ollama server on agent-sized prompts.")
    ap.add_argument("--url", default="http://127.0.0.1:11434")
    ap.add_argument("--api", choices=("ollama", "llamacpp"), default="ollama",
                    help="ollama (/api/chat) or llamacpp (llama-server /v1/chat/completions, e.g. speculative decoding)")
    ap.add_argument("--model", default="qwen2.5-coder:7b")
    ap.add_argument("--label", default="run", help="name of this configuration in the output")
    ap.add_argument("--prompt-chars", type=int, default=7000, help="about 2000 tokens (default)")
    ap.add_argument("--gen", type=int, default=256, help="tokens to generate per call")
    ap.add_argument("--repeats", type=int, default=2, help="cold-prefix calls (different salt)")
    ap.add_argument("--parallel", type=int, default=0, help="also run N calls at once")
    ap.add_argument("--options", default="{}", help='JSON {"num_thread": 12} or num_thread=12,num_gpu=0')
    ap.add_argument("--timeout", type=float, default=900)
    ap.add_argument("--out", default="", help="append JSON lines here")
    a = ap.parse_args(argv)
    try:
        url = loopback_url(a.url)
        opts = parse_options(a.options)
        if not (200 <= a.prompt_chars <= 200000 and 1 <= a.gen <= 4096 and 0 <= a.parallel <= 8
                and 1 <= a.repeats <= 10):
            raise ValueError("--prompt-chars 200..200000, --gen 1..4096, --parallel 0..8, --repeats 1..10")
        if a.api == "llamacpp" and opts:
            raise ValueError("--options are Ollama request options; set llama-server flags when starting it")
    except ValueError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2
    chat_fn = chat if a.api == "ollama" else chat_llamacpp

    records = []

    def record(kind: str, rec: dict) -> None:
        rec.pop("_reply", None)
        rec = rates(rec)
        rec.update({"label": a.label, "kind": kind, "model": a.model, "options": opts})
        records.append(rec)
        print(f"{a.label:<14} {kind:<10} prompt={rec['prompt_eval_count']:>5} "
              f"prefill={rec['prefill_tps']} tok/s  gen={rec['eval_count']:>4} "
              f"decode={rec['decode_tps']} tok/s  load={rec['load_duration'] / 1e9:.1f}s "
              f"wall={rec['wall_s']}s"
              + (f" draft={rec['draft_n_accepted']}/{rec['draft_n']}" if "draft_n" in rec else ""), flush=True)

    try:
        # Warm call: loads the model with these options so later calls time inference only.
        record("warm", chat_fn(url, a.model, [{"role": "user", "content": "Reply with: ok"}], 4, opts, a.timeout))
        msgs, reply = [], ""
        for i in range(a.repeats):
            msgs = [{"role": "user", "content": build_prompt(a.prompt_chars, f"case {i}")}]
            rec = chat_fn(url, a.model, msgs, a.gen, opts, a.timeout)
            reply = rec["_reply"]  # kept before record() drops it from the record
            record("cold", rec)
        # Agent-loop turn: the same conversation plus one tool result, so the prefix can be reused.
        turn2 = msgs + [{"role": "assistant", "content": reply or "ok"},
                        {"role": "user", "content": "tests: 1 passed, 1 failed; failing: test_report_sorted"}]
        record("prefix", chat_fn(url, a.model, turn2, a.gen, opts, a.timeout))
        if a.parallel:
            t0 = time.perf_counter()
            with concurrent.futures.ThreadPoolExecutor(a.parallel) as pool:
                futs = [pool.submit(chat_fn, url, a.model,
                                    [{"role": "user", "content": build_prompt(a.prompt_chars, f"par {j}")}],
                                    a.gen, opts, a.timeout) for j in range(a.parallel)]
                par = [f.result() for f in futs]
            span = time.perf_counter() - t0
            for rec in par:
                record(f"par{a.parallel}", rec)
            total_gen = sum(r["eval_count"] for r in records[-a.parallel:])
            print(f"{a.label:<14} par{a.parallel} aggregate: {total_gen} tokens in {span:.1f}s wall "
                  f"({a.parallel} calls)", flush=True)
            records.append({"label": a.label, "kind": f"par{a.parallel}-aggregate", "wall_s": round(span, 3),
                            "calls": a.parallel, "eval_count": total_gen})
    except Exception as exc:  # SECURITY: fail closed with a short message, no traceback (CWE-209)
        print(f"error: call failed: {type(exc).__name__}: {str(exc)[:200]}", file=sys.stderr)
        rc = 1
    else:
        rc = 0
    if a.out:
        with open(a.out, "a", encoding="utf-8") as f:
            for rec in records:
                f.write(json.dumps(rec, sort_keys=True) + "\n")
    return rc


if __name__ == "__main__":
    sys.exit(main())
