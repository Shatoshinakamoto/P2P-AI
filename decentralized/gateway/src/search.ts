// File: decentralized/gateway/src/search.ts
// Purpose: the lexical retrieval used by project memory and project files (ADR-020 slice 1, TypeScript side): an
//   identifier-aware tokenizer, line-aligned chunking and Okapi BM25 ranking. No model, no network, no dependency.
// Inputs: text from project files and memory notes (untrusted). Outputs: ranked chunks with path and line range.
// Security controls: hard caps on chunk count and size so one file cannot exhaust memory (CWE-400, CWE-770); text is
//   only data here, never executed or interpreted; callers mark every hit untrusted (OWASP LLM01).

export interface Chunk { path: string; startLine: number; endLine: number; text: string; id: string }
/** chunk_id is `<file sha256>:<n>` (notes: `note-<id>:<n>`), the same shape as the Go pool's ids; snippet_line is the first line of the snippet. */
export interface Hit { chunk_id: string; path: string; start_line: number; end_line: number; score: number; snippet: string; snippet_line: number; untrusted: true }

export const CHUNK_BYTES = 4800;      // about 1,200 tokens, as in ADR-020
export const MAX_CHUNKS_PER_FILE = 2000;
export const SNIPPET_BYTES = 400;

/** Splits identifiers (camelCase, snake_case, dots, digits) and lowercases; drops 1-char and very long tokens. */
export function tokenize(s: string): string[] {
  const out: string[] = [];
  for (const word of s.split(/[^\p{L}\p{N}]+/u)) {
    if (!word) continue;
    const parts = word.replace(/([a-z\d])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").split(" ");
    if (parts.length > 1) for (const p of parts) push(out, p);
    push(out, word);
  }
  return out;
}
function push(out: string[], t: string): void { t = t.toLowerCase(); if (t.length >= 2 && t.length <= 48) out.push(t); }

/** Cuts text into line-aligned chunks of about CHUNK_BYTES; lines over 2 KiB are cut. Stops at MAX_CHUNKS_PER_FILE. */
export function chunkText(path: string, text: string, idPrefix = ""): Chunk[] {
  const chunks: Chunk[] = [];
  const lines = text.split("\n");
  let cur: string[] = []; let bytes = 0; let start = 1;
  const flush = (end: number) => { if (cur.length && chunks.length < MAX_CHUNKS_PER_FILE) chunks.push({ path, startLine: start, endLine: end, text: cur.join("\n"), id: `${idPrefix}:${chunks.length}` }); cur = []; bytes = 0; };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].length > 2048 ? lines[i].slice(0, 2048) : lines[i];
    if (bytes + line.length + 1 > CHUNK_BYTES && cur.length) { flush(i); start = i + 1; }
    cur.push(line); bytes += line.length + 1;
  }
  flush(lines.length);
  return chunks;
}

/** An in-memory BM25 index over chunks. Built once per project version and discarded when the project changes. */
export class Bm25Index {
  private tf: Map<string, number>[] = []; private len: number[] = []; private df = new Map<string, number>(); private avg = 0;
  constructor(readonly chunks: Chunk[]) {
    let total = 0;
    for (const c of chunks) {
      const m = new Map<string, number>(); const toks = tokenize(c.path + " " + c.text);
      for (const t of toks) m.set(t, (m.get(t) ?? 0) + 1);
      for (const t of m.keys()) this.df.set(t, (this.df.get(t) ?? 0) + 1);
      this.tf.push(m); this.len.push(toks.length); total += toks.length;
    }
    this.avg = chunks.length ? total / chunks.length : 0;
  }
  /** Top-k chunks (at most 3 per path), Okapi BM25 with k1 1.2 and b 0.75. Empty query or no overlap: no hits. */
  search(query: string, k: number, prefix = ""): Hit[] {
    const q = [...new Set(tokenize(query))]; const N = this.chunks.length; const scored: [number, number][] = [];
    if (!q.length || !N) return [];
    for (let i = 0; i < N; i++) {
      if (prefix && !inPrefix(this.chunks[i].path, prefix)) continue; // path_prefix: a folder or one file
      let s = 0;
      for (const t of q) {
        const f = this.tf[i].get(t); if (!f) continue;
        const n = this.df.get(t) ?? 0; const idf = Math.log(1 + (N - n + 0.5) / (n + 0.5));
        s += idf * (f * 2.2) / (f + 1.2 * (1 - 0.75 + 0.75 * this.len[i] / (this.avg || 1)));
      }
      if (s > 0) scored.push([s, i]);
    }
    scored.sort((a, b) => b[0] - a[0] || a[1] - b[1]);
    const perPath = new Map<string, number>(); const hits: Hit[] = [];
    for (const [s, i] of scored) {
      const c = this.chunks[i]; const n = perPath.get(c.path) ?? 0;
      if (n >= 3) continue; perPath.set(c.path, n + 1);
      hits.push({ chunk_id: c.id, path: c.path, start_line: c.startLine, end_line: c.endLine, score: Math.round(s * 1000) / 1000, snippet: c.text.slice(0, SNIPPET_BYTES), snippet_line: c.startLine, untrusted: true });
      if (hits.length >= k) break;
    }
    return hits;
  }
}

/** True when path is the prefix itself or lies under it as a folder ("src" matches "src/a.ts", not "src2/a.ts"). */
export function inPrefix(path: string, prefix: string): boolean { const p = prefix.replace(/\/+$/, ""); return path === p || path.startsWith(p + "/"); }
