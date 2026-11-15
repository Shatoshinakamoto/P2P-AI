"""Replay analysis of archived Autopilot eval logs (HistoryTest PC runs, rounds 5 to 8).

Inputs: HistoryTest run folders (read only, archived logs). Output: text on stdout. No network, no model.
Part 1: per-call generated tokens of round 8 (inference.completed events) and their split by what followed.
Part 2: the stall rule replayed on the "N of M checks passed" events: for each task, the largest count of
verifications without a better failure score before the end, so a tighter limit can be judged.
"""
import glob, json, os, re, sys, collections

def events(path):
    out = []
    for line in open(path, errors="replace"):
        if line.startswith("data: {"):
            try:
                out.append(json.loads(line[6:]))
            except ValueError:
                pass
    return out

r8 = sys.argv[1]
per_call, split = [], collections.Counter()
for f in sorted(glob.glob(r8 + "/logs/**/*.log", recursive=True)):
    ev = events(f)
    for i, d in enumerate(ev):
        p = d.get("payload", {})
        if d.get("type") != "inference.completed":
            continue
        ct = p.get("completion_tokens", 0)
        per_call.append(ct)
        if p.get("tool_calls"):
            split["answer with a tool call"] += ct
        else:
            nxt = [e.get("type") for e in ev[i + 1:i + 3] if e.get("run_id") == d.get("run_id")]
            split["reply sent back by the finish guard" if "run.nudged" in nxt else "final reply"] += ct
per_call.sort()
q = lambda x: per_call[min(len(per_call) - 1, int(len(per_call) * x))]
print(f"round 8 model calls={len(per_call)} tokens={sum(per_call)} median={q(.5)} p90={q(.9)} p99={q(.99)} max={per_call[-1]}")
for k, v in split.most_common():
    print(f"  {k}: {v} tokens ({100 * v / sum(split.values()):.1f}%)")

def score(t):
    m = re.match(r"(\d+) of (\d+) checks passed", t)
    p, n = int(m[1]), int(m[2])
    return 0 if p == n else (n - p) * 1000 + (sum(int(x) for x in re.findall(r"(\d+) failed", t)) or 1)

passes, lost = 0, collections.Counter()
print("\nstall replay: task, passed, largest no-better count before the end")
for d in sys.argv[1:]:
    for f in sorted(glob.glob(d + "/logs/**/*.log", recursive=True)):
        ev = re.findall(r'"text": "(\d+ of \d+ checks passed[^"]*)",\s*"type": "checks"', open(f, errors="replace").read())
        if not ev:
            continue
        best, same, mx, ok = None, 0, 0, False
        for t in ev:
            s = score(t)
            if s == 0:
                ok = True
                break
            best, same = (s, 1) if best is None or s < best else (best, same + 1)
            mx = max(mx, same)
        print(f"  {os.path.basename(f)}: passed={ok} max_no_better={mx}")
        if ok:
            passes += 1
            for limit in (2, 3, 4, 5, 7):
                if mx >= limit:
                    lost[limit] += 1
print(f"\npassing tasks={passes}")
for limit in (2, 3, 4, 5, 7):
    print(f"  stall limit {limit} (end at {limit} verifications without a better score): {lost[limit]} passes ended early")
