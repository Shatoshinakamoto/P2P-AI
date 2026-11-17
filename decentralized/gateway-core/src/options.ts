// options.ts -- validation and bounds for client generation options (parity with the Go gateway's options.go).
//
// Purpose: every inference API (OpenAI chat, legacy completions, Ollama chat and generate) ends in one canonical
// options object that is forwarded to a contributor's node and on to Ollama. checkOptions validates the allow-listed
// keys and capOutput bounds the output length, so one request cannot keep a peer's GPU busy until the job timeout
// (num_predict -1 means "no limit" in Ollama).
//
// Inputs / trust boundaries: client JSON (untrusted); the cap is operator configuration (GATEWAY_MAX_OUTPUT_TOKENS).
//
// Security controls:
//   - CWE-20: allow-list of keys, strict types and ranges, null treated as absent, anything invalid answers 400.
//   - CWE-770 / NIST SC-5 / OWASP API4: output length always bounded by the operator's cap (absent, -1/-2 and larger
//     values become the cap; the client sees finish_reason "length"); num_ctx and stop lists bounded.
//
// Dependencies: none.
import { Json } from "./core.js";

/** Forwarded generation options; every other key is dropped. */
export const OPTION_KEYS = ["temperature", "num_predict", "top_p", "top_k", "seed", "stop", "num_ctx"] as const;
export const MAX_NUM_CTX = 131072; // 128k tokens, the largest window of the models this network targets
const MAX_STOPS = 16; // Ollama APIs; the OpenAI APIs keep OpenAI's own limit of 4 (checked in their parsers)
const MAX_STOP_BYTES = 200;
const MAX_SEED = 2 ** 53; // the range a JSON number holds exactly
export const DEFAULT_MAX_OUTPUT = 4096;

const isNum = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);
const numIn = (v: unknown, lo: number, hi: number): boolean => isNum(v) && v >= lo && v <= hi;
const isInt = (v: unknown): v is number => isNum(v) && Number.isInteger(v);

/**
 * Validate the canonical options in place.
 * Allowed: temperature 0..2, top_p 0..1, top_k integer 0..1000, seed integer |seed| <= 2^53, num_ctx integer
 * 1..131072, num_predict integer >= 1 or -1/-2 (Ollama's "no limit", capped later), stop a string or up to 16 strings
 * of at most 200 bytes. null values and unknown keys are removed (deny by default).
 * @returns a 400 message, or null when valid
 */
export function checkOptions(o: Json): string | null {
  for (const k of Object.keys(o)) {
    const v = o[k];
    if (v === null || v === undefined || !(OPTION_KEYS as readonly string[]).includes(k)) { delete o[k]; continue; } // SECURITY: unknown keys never reach a node
    if (k === "temperature" && !numIn(v, 0, 2)) return "temperature must be a number from 0 to 2";
    if (k === "top_p" && !numIn(v, 0, 1)) return "top_p must be a number from 0 to 1";
    if (k === "top_k" && !(isInt(v) && v >= 0 && v <= 1000)) return "top_k must be an integer from 0 to 1000";
    if (k === "seed" && !(isInt(v) && Math.abs(v) <= MAX_SEED)) return "seed must be an integer";
    if (k === "num_ctx" && !(isInt(v) && v >= 1 && v <= MAX_NUM_CTX)) return `num_ctx must be an integer from 1 to ${MAX_NUM_CTX}`;
    if (k === "num_predict" && !(isInt(v) && (v >= 1 || v === -1 || v === -2))) return "max_tokens / num_predict must be a positive integer";
    if (k === "stop") {
      const l = typeof v === "string" ? [v] : v;
      if (!Array.isArray(l) || l.length > MAX_STOPS || !l.every((x) => typeof x === "string" && Buffer.byteLength(x) <= MAX_STOP_BYTES)) return "invalid stop";
      o[k] = [...l];
    }
  }
  return null;
}

/** Set num_predict to cap when absent or "no limit" (-1, -2), and lower a larger value to cap (CWE-770). */
export function capOutput(o: Json, cap: number): void {
  if (!(cap >= 1)) cap = DEFAULT_MAX_OUTPUT; // a Config built without validation: still bounded (fail closed)
  const v = o.num_predict;
  if (!isInt(v) || v < 1 || v > cap) o.num_predict = cap;
}
