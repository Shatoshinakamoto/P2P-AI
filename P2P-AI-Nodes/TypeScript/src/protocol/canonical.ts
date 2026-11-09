// File (copy of decentralized/protocol/src/, kept identical; the shared vectors test guards parity): src/protocol/canonical.ts
// Purpose: canonical JSON used as the signed byte string of advertisements and probes, so every language signs and
//   verifies identical bytes (design: docs/features/decentralized-network-design.md section 3.3, ADR-021).
// Trust boundary: input is attacker-controlled JSON (parseStrict) or a locally built value (canonicalize).
// Security controls: CWE-345 (signature over an unambiguous encoding), CWE-20 (strict parse, size and depth caps),
//   CWE-1286 (no floats, no duplicate keys, no non-string keys). Dependencies: none (node built-ins only).

/** Maximum nesting depth accepted when parsing (SECURITY: bounds recursion, CWE-674). */
export const MAX_DEPTH = 6;

export type Json = null | boolean | number | string | Json[] | { [k: string]: Json };

/**
 * Serialises a value to canonical JSON: object keys sorted by UTF-8 byte order, no whitespace, integers only.
 * @param v value built from null, boolean, safe integer, string, array or plain object.
 * @throws Error on a float, a non-safe integer, undefined, or an unsupported type.
 * SECURITY: floats are refused because their text form differs between languages (CWE-1286).
 */
export function canonicalize(v: unknown, depth = 0): string {
  if (depth > MAX_DEPTH) throw new Error("too deep");
  if (v === null) return "null";
  if (typeof v === "boolean") return v ? "true" : "false";
  if (typeof v === "number") {
    if (!Number.isSafeInteger(v)) throw new Error("only safe integers are allowed");
    return String(v);
  }
  if (typeof v === "string") return JSON.stringify(v);
  if (Array.isArray(v)) return "[" + v.map((x) => canonicalize(x, depth + 1)).join(",") + "]";
  if (typeof v === "object") {
    const o = v as Record<string, unknown>;
    const keys = Object.keys(o).sort((a, b) => Buffer.compare(Buffer.from(a), Buffer.from(b)));
    return "{" + keys.map((k) => JSON.stringify(k) + ":" + canonicalize(o[k], depth + 1)).join(",") + "}";
  }
  throw new Error("unsupported type");
}

/**
 * Parses JSON text, refusing duplicate keys, floats, oversize input and deep nesting.
 * @param text JSON text; @param maxBytes size cap in bytes (default 8192).
 * @throws Error on any violation. SECURITY: duplicate keys are a signature-confusion vector (CWE-694), so the
 *   text is scanned for them before JSON.parse (which silently keeps the last one).
 */
export function parseStrict(text: string, maxBytes = 8192): Json {
  if (Buffer.byteLength(text) > maxBytes) throw new Error("too large");
  assertNoDuplicateKeys(text);
  const v = JSON.parse(text) as Json;
  canonicalize(v); // rejects floats and excess depth
  return v;
}

/** Minimal tokenizer that tracks the key set of each object; rejects a repeated key in the same object. */
function assertNoDuplicateKeys(t: string): void {
  const stack: Array<Set<string> | null> = [];
  let i = 0;
  const readString = (): string => {
    const start = i; i++;
    while (i < t.length && t[i] !== '"') { if (t[i] === "\\") i++; i++; }
    i++;
    return JSON.parse(t.slice(start, i)) as string;
  };
  let expectKey = false;
  while (i < t.length) {
    const c = t[i];
    if (c === "{") { stack.push(new Set()); expectKey = true; i++; }
    else if (c === "[") { stack.push(null); expectKey = false; i++; }
    else if (c === "}" || c === "]") { stack.pop(); expectKey = false; i++; }
    else if (c === ",") { expectKey = stack[stack.length - 1] instanceof Set; i++; }
    else if (c === '"') {
      const s = readString();
      if (expectKey) {
        const set = stack[stack.length - 1] as Set<string>;
        if (set.has(s)) throw new Error("duplicate key");
        set.add(s); expectKey = false;
      }
    } else i++;
  }
}
