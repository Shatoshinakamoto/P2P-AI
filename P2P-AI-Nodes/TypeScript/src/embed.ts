// embed.ts — the `embed` command (NODE-SPEC 3.2 "Embeddings"): embedding vectors from a model this node has loaded,
// so the gateway's OpenAI- and Ollama-style embeddings routes (and the context pool's dense retrieval) can
// use this node. Same behaviour as the Go node (embed.go) and the Python node (p2pnode/embed.py).
//
// Inputs: a verified `embed{request_id, model_digest, input[], truncate?, dimensions?, options?{context_tokens},
// origin?}`; node.ts has already applied the run_inference policy to it. The text is the client's prompt data.
// Outputs: `{dims, vectors_b64[], prompt_eval_count}`: one standard base64 string of `dims` little-endian float32
// values per input, in input order.
// Trust boundary: the backend's answer is untrusted (a shared or remote Ollama), so it is checked before it goes back.
//
// Security controls:
//   - input bounds: 1-256 non-empty strings, at most 8 MiB together; dimensions a whole number 1-65536; only a whole
//     positive context_tokens up to 2^20 is passed on (CWE-20, CWE-400);
//   - the backend's answer: exactly one vector per input, equal lengths 1-65536, finite numbers that fit a float32,
//     and at most 32 MiB of vectors in total (CWE-20, CWE-400);
//   - fixed error messages; nothing of the text or the backend's error is echoed (CWE-209, CWE-532).
// Dependencies: Node.js built-ins only (Buffer).

export const EMBED_FEATURE = "embed_v1"; // listed in capabilities `features` (NODE-SPEC 3.2)
export const EMBED_MAX_INPUTS = 256;
export const EMBED_MAX_INPUT_BYTES = 8 << 20;
export const EMBED_MAX_DIMS = 65536;
export const EMBED_MAX_OUT_BYTES = 32 << 20; // inputs x dims x 4 bytes of float32
export const EMBED_IDLE_MS = 120000; // backend idle limit of one embed request
export const EMBED_JOB_PREFIX = "embed:"; // executor job id of an embed request (never sent anywhere)
const MAX_FLOAT32 = 3.4028234663852886e38;
const ID_RE = /^[A-Za-z0-9_-]{1,64}$/;

/** A refused embed: `code` is the NODE-SPEC error code, the message is fixed text. */
export class EmbedError extends Error {
  constructor(public code: string, message: string) { super(message); }
}

/** The Ollama /api/embed fields of a checked request (the node adds the model name). */
export interface EmbedRequest { input: string[]; truncate?: boolean; dimensions?: number; options?: { num_ctx: number } }

/** The `embed` result object. */
export interface EmbedResult { dims: number; vectors_b64: string[]; prompt_eval_count: number }

const whole = (v: unknown, lo: number, hi: number): v is number =>
  typeof v === "number" && Number.isInteger(v) && v >= lo && v <= hi;

/**
 * Check an embed body. Returns the request id and the /api/embed fields.
 * @throws EmbedError invalid_argument with a fixed message.
 * SECURITY: allow-list of fields and bounds (CWE-20, CWE-400).
 */
export function parseEmbed(body: any): [string, EmbedRequest] {
  const rid = body?.request_id;
  if (typeof rid !== "string" || !ID_RE.test(rid)) throw new EmbedError("invalid_argument", "bad request_id");
  const items = body.input;
  if (!Array.isArray(items) || items.length < 1 || items.length > EMBED_MAX_INPUTS) {
    throw new EmbedError("invalid_argument", "input must hold 1 to 256 strings");
  }
  let total = 0;
  for (const s of items) {
    if (typeof s !== "string" || s === "") throw new EmbedError("invalid_argument", "input must hold 1 to 256 strings");
    total += Buffer.byteLength(s, "utf8");
    if (total > EMBED_MAX_INPUT_BYTES) throw new EmbedError("invalid_argument", "input too large");
  }
  const req: EmbedRequest = { input: [...items] };
  if (body.truncate !== undefined && body.truncate !== null) {
    if (typeof body.truncate !== "boolean") throw new EmbedError("invalid_argument", "truncate must be a boolean");
    req.truncate = body.truncate;
  }
  if (body.dimensions !== undefined && body.dimensions !== null) {
    if (!whole(body.dimensions, 1, EMBED_MAX_DIMS)) throw new EmbedError("invalid_argument", "dimensions out of range");
    req.dimensions = body.dimensions;
  }
  // The policy has already bounded context_tokens (context_too_large); only a whole positive number is passed on.
  const ctx = body.options && typeof body.options === "object" ? body.options.context_tokens : undefined;
  if (whole(ctx, 1, 1 << 20)) req.options = { num_ctx: ctx };
  return [rid, req];
}

/**
 * The common length of `want` vectors of 1-EMBED_MAX_DIMS finite numbers that fit a float32, or 0.
 * SECURITY: the backend's answer is untrusted (CWE-20).
 */
export function checkVectors(vecs: unknown, want: number): number {
  if (!Array.isArray(vecs) || vecs.length !== want || want === 0 || !Array.isArray(vecs[0])) return 0;
  const dims = vecs[0].length;
  if (dims < 1 || dims > EMBED_MAX_DIMS) return 0;
  for (const v of vecs) {
    if (!Array.isArray(v) || v.length !== dims) return 0;
    for (const f of v) if (typeof f !== "number" || !Number.isFinite(f) || Math.abs(f) > MAX_FLOAT32) return 0;
  }
  return dims;
}

/**
 * Turn the backend's /api/embed answer into the `embed` result object.
 * @throws EmbedError internal for an invalid answer, resource_exhausted when the vectors are too large.
 */
export function packEmbed(answer: any, want: number): EmbedResult {
  const vecs = answer && typeof answer === "object" ? answer.embeddings : undefined;
  const dims = checkVectors(vecs, want);
  if (!dims) throw new EmbedError("internal", "backend returned invalid embeddings");
  if (want * dims * 4 > EMBED_MAX_OUT_BYTES) throw new EmbedError("resource_exhausted", "embeddings too large");
  const buf = Buffer.alloc(4 * dims);
  const out = (vecs as number[][]).map((v) => { v.forEach((f, j) => buf.writeFloatLE(f, 4 * j)); return buf.toString("base64"); });
  const pt = answer.prompt_eval_count;
  return { dims, vectors_b64: out, prompt_eval_count: typeof pt === "number" && pt > 0 && pt < 1e9 ? Math.trunc(pt) : 0 };
}
