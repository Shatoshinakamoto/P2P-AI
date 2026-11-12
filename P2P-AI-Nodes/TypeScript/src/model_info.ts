// model_info.ts — the `model_info` command (NODE-SPEC 3.2 "Model metadata"): an allow-listed record of a loaded model's
// metadata, so the gateway's POST /api/show can describe models that live only on contributor nodes (family, size,
// quantization, capabilities, context length). Same behaviour as the Go node (model_info.go) and the Python node
// (p2pnode/model_info.py).
//
// Inputs: a verified `model_info{request_id, model_digest, origin?}`; node.ts has already applied the run_inference
// policy to it.
// Outputs: `{details{...}, model_info{...}, capabilities[]}`.
// Trust boundary: the backend's /api/show answer is untrusted (a shared or remote Ollama). It is reduced to an
// allow-list; the modelfile, template, parameters, license and tokenizer data are never sent (they can name paths on
// this machine and are large; CWE-200, CWE-400).
//
// Security controls:
//   - request_id pattern (CWE-20); at most MODEL_INFO_MAX_RUNNING at once, a 10 s idle limit and a 4 MiB read bound on
//     the backend call (CWE-400, CWE-770);
//   - only allow-listed keys with fixed patterns, whole numbers and known capability words pass (CWE-20, CWE-116); the
//     gateway checks the same rules again;
//   - fixed error messages; nothing of the backend's error is echoed (CWE-209).
// Dependencies: none.

export const MODEL_INFO_FEATURE = "model_info_v1"; // listed in capabilities `features` (NODE-SPEC 3.2)
export const MODEL_INFO_MAX_BYTES = 4 << 20; // backend /api/show answer bound
export const MODEL_INFO_MAX_RUNNING = 2;
export const MODEL_INFO_IDLE_MS = 10000;
const MAX_ENTRIES = 16;
const MAX_FAMILIES = 8;

const ID_RE = /^[A-Za-z0-9_-]{1,64}$/;
const DETAILS: Record<string, RegExp> = {
  format: /^[a-z0-9_]{1,16}$/, family: /^[A-Za-z0-9_.-]{1,32}$/,
  parameter_size: /^[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?$/, quantization_level: /^[A-Za-z0-9_]{1,16}$/,
};
const ARCH_RE = /^[a-z0-9_-]{1,32}$/;
const KEY_RE = /^[a-z0-9_-]{1,32}\.(context_length|embedding_length|block_count|attention\.head_count|attention\.head_count_kv|feed_forward_length|vocab_size)$/;
const CAPABILITIES = new Set(["completion", "tools", "insert", "vision", "embedding", "thinking"]);

/** The `model_info` result object. */
export interface ModelInfo { details: Record<string, unknown>; model_info: Record<string, unknown>; capabilities: string[] }

/** True when body.request_id is the gateway's request id pattern. */
export const validInfoId = (body: any): boolean => typeof body?.request_id === "string" && ID_RE.test(body.request_id);

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const whole = (v: unknown): v is number => typeof v === "number" && Number.isInteger(v) && v >= 0 && v < 2 ** 53;

/**
 * Keep the allow-listed parts of a backend /api/show answer.
 * @param answer the decoded answer (any JSON value).
 * SECURITY: untrusted backend output (CWE-20, CWE-116).
 */
export function reduceModelInfo(answer: unknown): ModelInfo {
  const a = isObj(answer) ? answer : {};
  const details: Record<string, unknown> = {};
  if (isObj(a.details)) {
    const d = a.details;
    for (const [k, re] of Object.entries(DETAILS)) {
      const v = d[k];
      if (typeof v === "string" && re.test(v)) details[k] = v;
    }
    if (Array.isArray(d.families)) {
      const fams = d.families.filter((f): f is string => typeof f === "string" && DETAILS.family.test(f)).slice(0, MAX_FAMILIES);
      if (fams.length) details.families = fams;
    }
  }
  const info: Record<string, unknown> = {};
  if (isObj(a.model_info)) {
    for (const [k, v] of Object.entries(a.model_info)) {
      if (Object.keys(info).length >= MAX_ENTRIES) break;
      if (k === "general.architecture") { if (typeof v === "string" && ARCH_RE.test(v)) info[k] = v; }
      else if ((k === "general.parameter_count" || KEY_RE.test(k)) && whole(v)) info[k] = v;
    }
  }
  const caps: string[] = [];
  if (Array.isArray(a.capabilities)) {
    for (const x of a.capabilities) if (typeof x === "string" && CAPABILITIES.has(x) && !caps.includes(x)) caps.push(x);
  }
  return { details, model_info: info, capabilities: caps };
}
