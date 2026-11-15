"""retrieval_bench.py -- keyword vs keyword+embedding retrieval on a real code tree (TEST AND DEVELOPMENT TOOL ONLY).

Purpose: the "Optimize GPU model and test runs" thread measures whether an embedding model, loaded next to the coding
model, finds the right file more often than keyword search alone, and how fast files can be indexed on this GPU
(which sizes indexing of a 100 to 500 MB codebase). It mirrors the gateway context pool's approach (BM25 fused with
cosine ranking by reciprocal rank fusion), in a standalone form; it is not the gateway code itself.

Inputs / trust boundaries: --root is a local code tree (read only, size-capped per file); --url must be an http
loopback Ollama (CWE-918, CWE-319); --queries is a local JSON list of {q, gold}. Outputs: one JSON summary to --out
and stdout; no file content is written (CWE-532). Bounded reads and timeouts (CWE-400).
Dependencies: Python 3.9+ standard library only.
"""
import argparse, ipaddress, json, math, os, re, sys, time, urllib.parse, urllib.request

EXT = (".go", ".py", ".ts", ".rs", ".sh", ".ps1", ".yml", ".yaml")
MAX_FILE = 512 * 1024          # SECURITY: per-file cap (CWE-400)
CHUNK_LINES, OVERLAP = 60, 10
TOKEN = [REDACTED:secret]"[A-Za-z_][A-Za-z0-9_]{1,40}")  # bounded, linear-time pattern (CWE-1333)


def loopback(raw):
    u = urllib.parse.urlsplit(raw)
    if u.scheme != "http" or not u.hostname or u.username or u.password:
        raise ValueError("--url must be http://<loopback>:<port>")
    if u.hostname != "localhost" and not ipaddress.ip_address(u.hostname).is_loopback:
        raise ValueError("--url must be loopback")
    return raw.rstrip("/")


def words(text):
    out = []
    for t in TOKEN.findall(text):
        # split camelCase and snake_case so "certReload" matches "reload cert"
        for p in re.split(r"_|(?<=[a-z])(?=[A-Z])", t):
            if len(p) > 1:
                out.append(p.lower())
    return out


def chunks(root, include):
    for d in include:
        for dp, _, fs in os.walk(os.path.join(root, d)):
            for f in fs:
                rel = os.path.relpath(os.path.join(dp, f), root).replace("\\", "/")
                if not f.endswith(EXT) or f.endswith("_test.go") or "/test" in rel or f.startswith("test_"):
                    continue
                p = os.path.join(dp, f)
                if os.path.getsize(p) > MAX_FILE:
                    continue
                with open(p, encoding="utf-8", errors="replace") as fh:
                    lines = fh.read().splitlines()
                step = CHUNK_LINES - OVERLAP
                for i in range(0, max(len(lines), 1), step):
                    body = "\n".join(lines[i:i + CHUNK_LINES])
                    if body.strip():
                        yield {"file": rel, "text": f"{rel}\n{body}"}


def embed(url, model, texts, timeout=300):
    body = json.dumps({"model": model, "input": texts, "truncate": True}).encode()
    req = urllib.request.Request(url + "/api/embed", body, {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        data = json.loads(r.read(64 * 1024 * 1024))
    return data["embeddings"], data.get("prompt_eval_count", 0)


def norm(v):
    s = math.sqrt(sum(x * x for x in v)) or 1.0
    return [x / s for x in v]


class BM25:
    def __init__(self, docs, k1=1.2, b=0.75):
        self.tf = [{} for _ in docs]; self.len = []; df = {}
        for i, d in enumerate(docs):
            ws = words(d); self.len.append(len(ws))
            for w in ws:
                self.tf[i][w] = self.tf[i].get(w, 0) + 1
            for w in self.tf[i]:
                df[w] = df.get(w, 0) + 1
        n = len(docs); self.avg = sum(self.len) / max(n, 1); self.k1, self.b = k1, b
        self.idf = {w: math.log(1 + (n - c + 0.5) / (c + 0.5)) for w, c in df.items()}

    def rank(self, q):
        qs = set(words(q)); sc = []
        for i, tf in enumerate(self.tf):
            s = 0.0
            for w in qs:
                f = tf.get(w)
                if f:
                    s += self.idf[w] * f * (self.k1 + 1) / (f + self.k1 * (1 - self.b + self.b * self.len[i] / self.avg))
            sc.append(s)
        return sorted(range(len(sc)), key=lambda i: -sc[i])


def files_of(order, docs, k):
    seen = []
    for i in order:
        f = docs[i]["file"]
        if f not in seen:
            seen.append(f)
        if len(seen) == k:
            break
    return seen


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", required=True); ap.add_argument("--url", default="http://127.0.0.1:11600")
    ap.add_argument("--model", default="embeddinggemma-2:latest"); ap.add_argument("--queries", required=True)
    ap.add_argument("--include", default="P2P-AI-Gateways,deploy,scripts"); ap.add_argument("--batch", type=int, default=32)
    ap.add_argument("--max-chunks", type=int, default=0, help="0 = all (throughput-only runs use a cap)")
    ap.add_argument("--out", default="")
    a = ap.parse_args()
    url = loopback(a.url)
    docs = list(chunks(a.root, [d for d in a.include.split(",") if d]))
    if a.max_chunks:
        docs = docs[:a.max_chunks]
    nbytes = sum(len(d["text"].encode()) for d in docs)
    qs = json.load(open(a.queries, encoding="utf-8"))
    res = {"model": a.model, "chunks": len(docs), "bytes": nbytes, "include": a.include}
    t0 = time.time(); vecs = []; toks = 0
    for i in range(0, len(docs), a.batch):
        e, n = embed(url, a.model, [d["text"] for d in docs[i:i + a.batch]]); vecs += [norm(v) for v in e]; toks += n
    res["embed_s"] = round(time.time() - t0, 1); res["embed_tokens"] = toks
    res["chunks_per_s"] = round(len(docs) / max(res["embed_s"], 0.001), 1)
    res["mb_per_min"] = round(nbytes / 1e6 / max(res["embed_s"], 0.001) * 60, 2)
    if a.max_chunks:
        print(json.dumps(res)); return 0
    bm = BM25([d["text"] for d in docs]); out = []
    for k in ("bm25", "dense", "hybrid"):
        res[k] = {"hit1": 0, "hit5": 0}
    qt = 0.0
    for item in qs:
        s = time.time()
        qv = norm(embed(url, a.model, [item["q"]])[0][0])
        dense = sorted(range(len(docs)), key=lambda i: -sum(x * y for x, y in zip(qv, vecs[i])))
        lex = bm.rank(item["q"])
        rr = {}
        for order in (lex[:200], dense[:200]):            # reciprocal rank fusion, k=60
            for r, i in enumerate(order):
                rr[i] = rr.get(i, 0) + 1 / (60 + r)
        hyb = sorted(rr, key=lambda i: -rr[i])
        qt += time.time() - s
        row = {"q": item["q"][:60]}
        for k, order in (("bm25", lex), ("dense", dense), ("hybrid", hyb)):
            top = files_of(order, docs, 5)
            res[k]["hit1"] += int(top[:1] == [item["gold"]]); res[k]["hit5"] += int(item["gold"] in top)
            row[k] = top.index(item["gold"]) + 1 if item["gold"] in top else 0
        out.append(row)
    res["queries"] = len(qs); res["query_ms_avg"] = round(qt / len(qs) * 1000, 1); res["per_query"] = out
    s = json.dumps(res, indent=1); print(s)
    if a.out:
        open(a.out, "w", encoding="utf-8").write(s)
    return 0


if __name__ == "__main__":
    sys.exit(main())
