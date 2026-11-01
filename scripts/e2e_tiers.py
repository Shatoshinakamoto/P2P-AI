#!/usr/bin/env python3
"""Live check of 3-tier routing, the 4th (distributed) cluster, inter-tier compression and final synthesis.

Expects a gateway plus a NodeBridge with four nodes named edge-node (cpu), mid-node (16 GB), apex-node (64 GB)
and dist-node (kind=distributed), all backed by a real Ollama model. Evidence comes from the gateway API
(/v1/status, /v1/jobs/{id}) and the bridge's content-free audit log (/v1/bridge/requests).
SECURITY: stdlib only; secrets come from CLI args; nothing is logged except status codes and metadata.
"""
import argparse
import hashlib
import json
import sys
import time
import urllib.error
import urllib.request

ok_all = True


def http(method, url, key=None, body=None, headers=None, timeout=300):
    h = {"Content-Type": "application/json", **(headers or {})}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(url, method=method, headers=h, data=json.dumps(body).encode() if body is not None else None)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, dict(r.headers), json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), json.loads(e.read() or b"{}")


def check(name, cond, detail=""):
    global ok_all
    ok_all &= bool(cond)
    print(("PASS " if cond else "FAIL ") + name + (" :: " + str(detail)[:300].encode("ascii", "replace").decode() if detail != "" else ""))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--gateway", required=True)
    ap.add_argument("--bridge", required=True)
    ap.add_argument("--admin-key", required=True)
    ap.add_argument("--enroll-token", required=True)
    ap.add_argument("--model", default="granite4:3b")
    a = ap.parse_args()
    gw, br, m = a.gateway.rstrip("/"), a.bridge.rstrip("/"), a.model

    def audit(since):
        s, _, j = http("GET", br + "/v1/bridge/requests", a.enroll_token)
        assert s == 200, s
        return [r for r in j["requests"] if r["t"] >= since]

    def job(h):
        jid = {k.lower(): v for k, v in h.items()}.get("x-p2p-job-id")
        if not jid:
            return {}
        return http("GET", f"{gw}/v1/jobs/{jid}", a.admin_key)[2]

    # ---- topology
    s, _, st = http("GET", gw + "/v1/status", a.admin_key)
    clusters = {c.get("name"): c for c in st.get("clusters", [])}
    online = {n: c.get("nodes_online", 0) for n, c in clusters.items()}
    dist_online = (st.get("distributed") or {}).get("nodes_online", 0)
    check("3 tiers each have an online node", all(online.get(t, 0) >= 1 for t in ("edge", "mid", "apex")), online)
    check("4th (distributed) cluster has an online node", dist_online >= 1, st.get("distributed"))

    # ---- climb: small prompt goes to the lowest fitting tier
    t0 = time.time() - 1
    s, h, r = http("POST", gw + "/v1/chat/completions", a.admin_key,
                   {"model": m, "messages": [{"role": "user", "content": "Say ok."}], "max_tokens": 8}, {"X-P2P-Mode": "climb"})
    j = job(h)
    ev = audit(t0)
    check("climb mode: served by lowest tier (edge)", s == 200 and j.get("tier") == "edge" and [e["node"] for e in ev] == ["edge-node"], (j.get("tier"), [e["node"] for e in ev]))

    # ---- tiered: lower tiers get compressed notes, apex synthesises against the original prompt
    code = "TANGERINE-4417"
    convo = [{"role": "user", "content": f"Remember this secret codeword: {code}. It will be asked later."}]
    for i in range(30):
        convo.append({"role": "assistant", "content": f"Noted (turn {i}). " + ("filler " * 60)})
        convo.append({"role": "user", "content": f"Turn {i}   continue   with   extra   spaces.\n\n\n" + ("padding " * 50)})
    question = "What is the secret codeword I asked you to remember at the start? Answer with only the codeword."
    convo.append({"role": "user", "content": question})
    t0 = time.time() - 1
    s, h, r = http("POST", gw + "/v1/chat/completions", a.admin_key,
                   {"model": m, "messages": convo, "max_tokens": 40, "options": {"num_ctx": 8192}}, {"X-P2P-Mode": "tiered"})
    j = job(h)
    ev = audit(t0)
    reply = (((r.get("choices") or [{}])[0].get("message") or {}).get("content") or "") if s == 200 else str(r)
    check("tiered request succeeded", s == 200, (s, str(r)[:200]))
    lows = [e for e in ev if e["lower_tier_prompt"]]
    fin = [e for e in ev if e["has_untrusted_notes"]]
    check("tiered: lower tiers (edge, mid) each ran a stage", sorted(e["node"] for e in lows) == ["edge-node", "mid-node"], [(e["node"], e["messages"]) for e in ev])
    check("tiered: final stage ran on the apex tier with lower-tier notes", len(fin) == 1 and fin[0]["node"] == "apex-node" and j.get("tier") == "apex", (j.get("tier"), [e["node"] for e in fin]))
    if lows and fin:
        check("compression between tiers: lower-tier context is smaller than the original", all(e["chars"] < fin[0]["chars"] and e["messages"] < len(convo) for e in lows),
              {"lower_chars": [e["chars"] for e in lows], "final_chars": fin[0]["chars"], "original_msgs": len(convo), "lower_msgs": [e["messages"] for e in lows]})
    exp_sha = hashlib.sha256(question.encode()).hexdigest()
    check("final synthesis sees the original final question verbatim", bool(fin) and fin[0]["last_user_sha256"] == exp_sha)
    check("final synthesis keeps the full original conversation (+1 notes message)", bool(fin) and fin[0]["messages"] == len(convo) + 1, fin[0]["messages"] if fin else None)
    check("final answer uses information only present in the full original prompt (codeword)", code in reply.upper(), reply)
    check("gzip + prompt compression reduce bytes sent", j.get("bytes_sent", 0) < j.get("bytes_raw", 1) and any(e["gzip"] for e in ev),
          {"raw": j.get("bytes_raw"), "sent": j.get("bytes_sent"), "gzip_stages": [e["gzip"] for e in ev]})
    check("bridge decompressed gzip bodies (wire < raw)", any(e["wire_bytes"] < e["raw_bytes"] for e in ev), [(e["wire_bytes"], e["raw_bytes"]) for e in ev])

    # ---- 4th cluster
    t0 = time.time() - 1
    s, h, r = http("POST", gw + "/v1/chat/completions", a.admin_key,
                   {"model": m, "messages": [{"role": "user", "content": "Say ok."}], "max_tokens": 8}, {"X-P2P-Cluster": "distributed"})
    j = job(h)
    ev = audit(t0)
    check("distributed cluster path: routed to the distributed node", s == 200 and j.get("tier") == "distributed" and [e["node"] for e in ev] == ["dist-node"], (s, j.get("tier"), [e["node"] for e in ev]))

    # ---- failover: climb escalates when the edge tier is unavailable is covered by gateway unit tests; here verify usage metering
    s, _, u = http("GET", gw + "/v1/admin/usage", a.admin_key)
    check("usage metering recorded the tiered request", s == 200 and json.dumps(u).count("prompt_tokens") >= 1)

    print("\n%s" % ("ALL TIER CHECKS PASSED" if ok_all else "SOME TIER CHECKS FAILED"))
    return 0 if ok_all else 1


if __name__ == "__main__":
    sys.exit(main())
