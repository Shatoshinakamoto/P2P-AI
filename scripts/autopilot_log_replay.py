#!/usr/bin/env python3
"""scripts/autopilot_log_replay.py -- replay analysis of archived Autopilot eval logs (TEST TOOLING).

Purpose: answer "where does the time go" and "what would a rule change have done" from logs that are
already archived, with no model and no PC time. Used for the CPU speed-up plan (2026-11-15) and to compare
quick eval rounds (for example quick round 1 against quick round 2 with GATEWAY_AUTOPILOT_TERSE).

Inputs: one or more HistoryTest run folders (or any folders) holding smoke_autopilot.py task logs (*.log
with the agent-run event stream and the mission events). Files are only read.
Output: plain text on stdout:
  1. per folder: model calls, generated tokens (median, p90, p99, max per call), seconds inside model calls,
     and the split of generated tokens into answers with a tool call, replies the finish guard sent back
     (run.nudged), and final replies;
  2. the stall rule replayed on the mission's "N of M checks passed" events: for each task the largest run of
     verifications without a better failure score before the end, and how many passing tasks each stall limit
     would have ended early. The replay has no escalation (one fixed limit).

Trust boundary and security:
  - The logs are untrusted test output. They are parsed as JSON lines and short regular expressions with no
    nested quantifiers (no ReDoS, CWE-1333); bad lines are skipped. Nothing is executed (CWE-94).
  - Only regular files under the given folders are read, with a per-file size cap (CWE-400); symlinks are
    skipped so a log folder cannot point the script elsewhere (CWE-59).
  - Output holds counts and file base names only, no log content (CWE-532).
Dependencies: Python 3 standard library only.
Docs: docs/commands/autopilot-log-replay.md
"""
import argparse
import collections
import json
import os
import re
import sys

MAX_FILE_BYTES = 64 << 20  # SECURITY: bounded read per log (CWE-400)
CHECKS_RE = re.compile(r'"text": "(\d{1,4}) of (\d{1,4}) checks passed([^"]{0,2000})",\s*"type": "checks"')
FAILED_RE = re.compile(r"(\d{1,6}) failed")


def task_logs(folder):
    """Yield paths of the regular *.log files under folder (symlinks skipped, sorted for stable output)."""
    out = []
    for root, dirs, files in os.walk(folder, followlinks=False):
        dirs.sort()
        for name in files:
            p = os.path.join(root, name)
            # SECURITY: no symlinks, regular files only, size-capped (CWE-59, CWE-400).
            if name.endswith(".log") and not os.path.islink(p) and os.path.isfile(p) and os.path.getsize(p) <= MAX_FILE_BYTES:
                out.append(p)
    return sorted(out)


def read(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read()


def events(text):
    """The agent-run events of a log: each 'data: {...}' line parsed as JSON; bad lines are skipped."""
    out = []
    for line in text.splitlines():
        if line.startswith("data: {"):
            try:
                d = json.loads(line[6:])
            except ValueError:
                continue
            if isinstance(d, dict):
                out.append(d)
    return out


def pct(sorted_vals, q):
    return sorted_vals[min(len(sorted_vals) - 1, int(len(sorted_vals) * q))] if sorted_vals else 0


def token_report(folder):
    """Print the model-call summary of one folder."""
    per_call, split, model_ms = [], collections.Counter(), 0
    for path in task_logs(folder):
        ev = events(read(path))
        started = {}
        for i, d in enumerate(ev):
            p = d.get("payload") if isinstance(d.get("payload"), dict) else {}
            key = (d.get("run_id"), p.get("step"))
            if d.get("type") == "inference.started":
                started[key] = d.get("timestamp")
            if d.get("type") != "inference.completed":
                continue
            ct = p.get("completion_tokens") if isinstance(p.get("completion_tokens"), int) else 0
            per_call.append(ct)
            t0, t1 = started.pop(key, None), d.get("timestamp")
            if isinstance(t0, int) and isinstance(t1, int) and t1 >= t0:
                model_ms += t1 - t0
            if p.get("tool_calls"):
                split["answer with a tool call"] += ct
            else:
                nxt = [e.get("type") for e in ev[i + 1:i + 3] if e.get("run_id") == d.get("run_id")]
                split["reply sent back by the finish guard" if "run.nudged" in nxt else "final reply"] += ct
    per_call.sort()
    total = sum(per_call)
    print(f"{os.path.basename(os.path.normpath(folder))}: model calls={len(per_call)} generated tokens={total} "
          f"median={pct(per_call, .5)} p90={pct(per_call, .9)} p99={pct(per_call, .99)} max={per_call[-1] if per_call else 0} "
          f"seconds in model calls={model_ms // 1000}")
    for k, v in split.most_common():
        print(f"  {k}: {v} tokens ({100 * v / max(1, total):.1f}%)")


def fail_score(passed, total, rest):
    """The replayed failure score: failing checks first, then failing tests (0 = all checks passed)."""
    if passed >= total:
        return 0
    return (total - passed) * 1000 + (sum(int(x) for x in FAILED_RE.findall(rest)) or 1)


def stall_report(folders, limits, verbose):
    """Print how many passing tasks each stall limit would have ended before they passed."""
    passes, lost = 0, collections.Counter()
    for folder in folders:
        for path in task_logs(folder):
            checks = CHECKS_RE.findall(read(path))
            if not checks:
                continue
            best, same, most, ok = None, 0, 0, False
            for p, n, rest in checks:
                s = fail_score(int(p), int(n), rest)
                if s == 0:
                    ok = True
                    break
                best, same = (s, 1) if best is None or s < best else (best, same + 1)
                most = max(most, same)
            if verbose:
                print(f"  {os.path.basename(path)}: passed={ok} most_without_better={most}")
            if ok:
                passes += 1
                for lim in limits:
                    lost[lim] += most >= lim
    print(f"stall replay: passing tasks={passes}")
    for lim in limits:
        print(f"  limit {lim} (end at {lim} verifications without a better score): {lost[lim]} passes ended early")


def main(argv=None):
    ap = argparse.ArgumentParser(description="Replay analysis of archived Autopilot eval logs (read only).")
    ap.add_argument("folders", nargs="+", help="run folders holding task logs (*.log)")
    ap.add_argument("--stall-limits", default="2,3,4,5,7", help="comma-separated limits to replay, each 2 to 50 (default 2,3,4,5,7)")
    ap.add_argument("--tokens-only", action="store_true", help="print only the model-call summary")
    ap.add_argument("--verbose", action="store_true", help="also print one line per task in the stall replay")
    a = ap.parse_args(argv)
    # SECURITY: allow-listed input format (ASVS V5.1): small whole numbers only.
    if not re.fullmatch(r"\d{1,2}(,\d{1,2}){0,9}", a.stall_limits):
        ap.error("--stall-limits must be up to 10 whole numbers separated by commas")
    limits = sorted({int(x) for x in a.stall_limits.split(",")})
    if any(x < 2 or x > 50 for x in limits):
        ap.error("--stall-limits values must be from 2 to 50")
    for f in a.folders:
        if not os.path.isdir(f) or os.path.islink(f):
            ap.error(f"not a folder: {os.path.basename(f)}")
    for f in a.folders:
        token_report(f)
    if not a.tokens_only:
        stall_report(a.folders, limits, a.verbose)
    return 0


if __name__ == "__main__":
    sys.exit(main())
