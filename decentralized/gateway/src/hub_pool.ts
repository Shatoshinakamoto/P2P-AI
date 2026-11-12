// File: decentralized/gateway/src/hub_pool.ts
// Purpose: pool requests of the Federation Hub site (federation-design.md section 9.2 item 2, slice 7i): a project's chat on
//   this site is answered by the federation hub's pool of member gateways, as a hub user, with the header
//   X-P2P-Project = a pseudonym the site computes as HMAC-SHA256(site secret, project id). The hub uses the pseudonym only to
//   count distinct projects and place them (section 9.4); it never sees a project id, name, owner or file.
//   DGW_HUB_POOL: off (default) | fallback (only when no local node can serve the model at the required trust) | always.
// Inputs: an authenticated project chat (already checked for project access and rewritten with the project's context by
//   dgateway.ts). Outputs: an OpenAI chat completion (JSON or a short SSE stream) rebuilt from allow-listed fields.
// Trust boundary: this gateway -> hub (semi-trusted operator) -> member gateways (semi-trusted, capacity self-reported).
// Security controls:
//   - Pseudonym: HMAC-SHA256 keyed with a 256-bit secret from an owner-only file, created with a CSPRNG on first start
//     (NIST SP 800-107, SP 800-131A; CWE-330, CWE-732); not reversible without the secret, stable per project.
//   - Trust: the request's required level (key min_trust raised by X-P2P-Trust) goes to the hub as X-P2P-Trust, so the hub
//     never uses a lower level; a request that needs `private` never leaves this gateway (members are never private, AC-4).
//   - Limits: the caller's rate limit, monthly cap, model allow-list, output cap and concurrency limits apply before the call
//     (enforced in dgateway.ts); the hub's answer is size- and time-capped, then rebuilt from text content, finish reason and
//     whole-number token counts only (CWE-20, CWE-400); usage is charged to the caller's key.
//   - The hub user key is read from an owner-only file and never logged or returned (CWE-522, CWE-532).
// Dependencies: node:crypto (HMAC-SHA256, randomBytes), node:fs.
import { createHmac, randomBytes } from "node:crypto";
import { readFileSync, statSync, writeFileSync } from "node:fs";

export type PoolMode = "fallback" | "always";
/** mode; userKeyFile: hub API key with role user (its min_trust at the hub also applies); secretFile: pseudonym secret. */
export interface HubPoolConfig { mode: PoolMode; userKeyFile: string; secretFile: string }

/**
 * Reads the pseudonym secret (64 hex), or creates it owner-only on first start.
 * @throws Error when the file is readable by others or malformed (fail closed); the message never holds the secret.
 */
export function loadOrCreatePoolSecret(file: string): Buffer {
  try {
    const st = statSync(file);
    if (!st.isFile()) throw new Error("DGW_HUB_PROJECT_SECRET_FILE must be a regular file");
    if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error("DGW_HUB_PROJECT_SECRET_FILE must not be readable by group or others (chmod 600)");
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code !== "ENOENT") throw e;
    // SECURITY: 32 bytes from the CSPRNG, written exclusively (wx) and owner-only (CWE-330, CWE-732, CWE-367)
    writeFileSync(file, randomBytes(32).toString("hex") + "\n", { mode: 0o600, flag: "wx" });
  }
  const hex = readFileSync(file, "utf8").trim();
  if (!/^[0-9a-f]{64}$/.test(hex)) throw new Error("DGW_HUB_PROJECT_SECRET_FILE must hold 64 lowercase hex characters");
  return Buffer.from(hex, "hex");
}

/** The project's pseudonym for the hub: the first 32 hex of HMAC-SHA256(secret, "p2p-project-v1" 0x00 project id). */
export function projectPseudonym(secret: Buffer, projectId: string): string {
  return createHmac("sha256", secret).update("p2p-project-v1\0" + projectId, "utf8").digest("hex").slice(0, 32);
}

const MAX_TEXT = 4 << 20;
const whole = (v: unknown) => (typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= 1e9 ? v : 0);

/**
 * Rebuilds the hub's OpenAI answer from allow-listed fields. Pure, unit tested.
 * @returns text, finish reason (stop | length) and token counts, or null when the answer has no text content.
 */
export function poolAnswer(j: unknown): { text: string; finish: "stop" | "length"; prompt: number; completion: number } | null {
  const o = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
  const ch = Array.isArray(o(j).choices) ? o((o(j).choices as unknown[])[0]) : {};
  const text = o(ch.message).content;
  if (typeof text !== "string" || text.length > MAX_TEXT) return null;
  const u = o(o(j).usage);
  return { text, finish: ch.finish_reason === "length" ? "length" : "stop", prompt: whole(u.prompt_tokens), completion: whole(u.completion_tokens) };
}

/** The OpenAI JSON reply for a pool answer. */
export function completionJson(id: string, model: string, created: number, a: NonNullable<ReturnType<typeof poolAnswer>>): Record<string, unknown> {
  return { id, object: "chat.completion", created, model, choices: [{ index: 0, message: { role: "assistant", content: a.text }, finish_reason: a.finish }],
    usage: { prompt_tokens: a.prompt, completion_tokens: a.completion, total_tokens: a.prompt + a.completion } };
}

/** The same answer as a short SSE stream (one content chunk, the finish chunk, optional usage chunk, [DONE]). */
export function completionSse(id: string, model: string, created: number, a: NonNullable<ReturnType<typeof poolAnswer>>, includeUsage: boolean): string {
  const chunk = (delta: unknown, finish: string | null, usage?: unknown) => "data: " + JSON.stringify({ id, object: "chat.completion.chunk", created, model,
    choices: usage ? [] : [{ index: 0, delta, finish_reason: finish }], ...(usage ? { usage } : {}) }) + "\n\n";
  return chunk({ role: "assistant", content: a.text }, null) + chunk({}, a.finish) +
    (includeUsage ? chunk(null, null, { prompt_tokens: a.prompt, completion_tokens: a.completion, total_tokens: a.prompt + a.completion }) : "") + "data: [DONE]\n\n";
}
