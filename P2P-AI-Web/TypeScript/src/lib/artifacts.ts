// Results (run outputs and exports): list the signed-in user's gateway artifacts and stream one to the browser.
//
// Purpose: a sandbox run or an export leaves an artifact (a ZIP) in the gateway's artifact registry
// (GET /v1/artifacts, GET /v1/artifacts/{id}/download). This file lets the web app show them with a download button
// (platform roadmap section 4, "download button"). No file is stored by the web app: it only relays.
//
// Inputs: the authenticated user id and an artifact id from the URL (untrusted). Outputs: a reduced list, or the
// gateway's bytes with fixed, safe response headers.
// Trust boundary: browser -> this server -> gateway. The gateway enforces object-level authorization (a foreign or
// unknown id is a 404 there); this file decides WHICH two gateway routes are reachable and WHOSE key signs the call.
// Security controls:
//   - The user's OWN gateway key signs the call (per-user keys required); the shared service key or the admin key is
//     never used, so one user cannot list or fetch another user's artifacts (OWASP API1, CWE-639). Without per-user
//     keys the feature is refused (fail closed, CWE-636).
//   - The id must be exactly 32 lower-case hex digits before it is put into a gateway URL; nothing else from the
//     browser reaches the gateway (CWE-20, CWE-918). Redirects are refused, so the key cannot be sent elsewhere.
//   - The list is reduced to known fields of the right type and bounded to 200 rows; display names are plain text for
//     React (CWE-79). A gateway error is reduced to a fixed code and a short message (CWE-209).
//   - The download is relayed as a stream (no buffering of a whole file, CWE-400) with headers this file sets itself:
//     `application/octet-stream`, `nosniff`, `attachment` with a sanitized file name, `no-store`, and a sandboxing CSP,
//     so an artifact can never be rendered by the browser as a page (CWE-79, CWE-434, CWE-116).
// Dependencies: none beyond fetch.
import { ApiError } from "./errors";
import { config } from "./config";
import { gatewayEnabled } from "./gateway";
import { perUserKeysEnabled, userGatewayKey } from "./gateway-credentials";

export type ArtifactRow = {
  id: string;
  name: string;
  bytes: number;
  sha256: string;
  createdAt: number;
  state: string;
  source: string;
  jobId: string | null;
  expiresAt: number | null;
};

const ID_RE = /^[0-9a-f]{32}$/;
const MAX_ROWS = 200;
const HEADER_TIMEOUT_MS = 30_000;

/** True when `id` is an artifact id the gateway could have issued (32 lower-case hex digits). */
export const validArtifactId = (id: string): boolean => ID_RE.test(id);

/** Keeps a file name usable and harmless: letters, digits, dot, dash, underscore; at most 128 characters; no leading dot. */
export function safeFileName(raw: unknown, fallback: string): string {
  if (typeof raw !== "string") return fallback;
  const cleaned = raw.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._]+/, "").slice(0, 128);
  return cleaned || fallback;
}

/** Fixed code and a short, single-line message from a gateway error body; never the raw body (CWE-209). */
function reduceError(status: number, data: unknown): ApiError {
  const e = (data as { error?: { message?: unknown; code?: unknown } } | null)?.error;
  const message = typeof e?.message === "string" ? e.message.replace(/[\r\n]+/g, " ").slice(0, 200) : "Gateway refused the request";
  const code = typeof e?.code === "string" && /^[a-z_]{1,40}$/.test(e.code) ? e.code : "gateway_error";
  // A gateway 401 means this app's key is bad, not the browser's session: report it as a bad gateway.
  return new ApiError(status === 401 ? 502 : status, message, code);
}

async function gatewayFetch(userId: string, path: string): Promise<Response> {
  if (!gatewayEnabled()) throw new ApiError(503, "No gateway is configured", "gateway_disabled");
  // SECURITY: only a per-user key keeps users apart; refuse rather than fall back to a shared key (CWE-636).
  if (!perUserKeysEnabled()) throw new ApiError(503, "Results need per-user gateway keys (GATEWAY_PER_USER_KEYS)", "per_user_keys_required");
  const key = await userGatewayKey(userId);
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), HEADER_TIMEOUT_MS); // headers only; a running download is not cut short
  try {
    // SECURITY: redirect "manual": a redirect answer is not followed, so the bearer key stays on this gateway (CWE-601, CWE-522).
    return await fetch(`${config.gatewayUrl}${path}`, { method: "GET", headers: { Authorization: `Bearer ${key}` }, redirect: "manual", signal: ac.signal });
  } catch {
    throw new ApiError(502, "Gateway unreachable", "gateway_unreachable");
  } finally {
    clearTimeout(timer);
  }
}

const num = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) && v >= 0 ? v : 0);
const str = (v: unknown, max: number): string => (typeof v === "string" ? v.slice(0, max) : "");

/**
 * The signed-in user's artifacts, newest first.
 * @param userId authenticated user (precondition: authed() ran).
 * @throws ApiError 503 when the gateway or per-user keys are not configured, 502 when it cannot be reached.
 */
export async function listArtifacts(userId: string): Promise<ArtifactRow[]> {
  const res = await gatewayFetch(userId, "/v1/artifacts");
  let data: unknown = null;
  try { data = await res.json(); } catch { /* not JSON */ }
  if (!res.ok) throw reduceError(res.status, data);
  const list = (data as { data?: unknown } | null)?.data;
  if (!Array.isArray(list)) return [];
  const rows: ArtifactRow[] = [];
  for (const raw of list.slice(0, MAX_ROWS)) {
    const a = raw as Record<string, unknown> | null;
    if (!a || typeof a.id !== "string" || !ID_RE.test(a.id)) continue; // a row without a valid id cannot be downloaded
    rows.push({
      id: a.id,
      name: str(a.filename, 255) || `artifact-${a.id.slice(0, 8)}`,
      bytes: num(a.bytes),
      sha256: /^[0-9a-f]{64}$/.test(str(a.sha256, 64)) ? str(a.sha256, 64) : "",
      createdAt: num(a.created_at),
      state: /^[a-z_]{1,32}$/.test(str(a.state, 32)) ? str(a.state, 32) : "unknown",
      source: /^[a-z_]{1,32}$/.test(str(a.source, 32)) ? str(a.source, 32) : "unknown",
      jobId: /^[A-Za-z0-9_-]{1,128}$/.test(str(a.job_id, 128)) ? str(a.job_id, 128) : null,
      expiresAt: num(a.expires_at) || null,
    });
  }
  return rows.sort((x, y) => y.createdAt - x.createdAt);
}

/**
 * Streams one artifact of the signed-in user.
 * @param userId authenticated user; @param id artifact id (validated here).
 * @returns a Response whose body is the gateway's stream, with the fixed headers described in the file header.
 * @throws ApiError 400 for a bad id, 404/409 as the gateway answers (unknown or foreign id, quarantined file), 502/503 as above.
 */
export async function downloadArtifact(userId: string, id: string): Promise<Response> {
  if (!ID_RE.test(id)) throw new ApiError(400, "Invalid artifact id", "invalid_request");
  const res = await gatewayFetch(userId, `/v1/artifacts/${id}/download`);
  if (res.status !== 200 || !res.body) {
    let data: unknown = null;
    try { data = await res.json(); } catch { /* not JSON */ }
    // A redirect or any other non-200 answer is an error here, never relayed.
    throw reduceError(res.status >= 400 ? res.status : 502, data);
  }
  // The gateway sends `attachment; filename="<name>"`; only the name is used, after cleaning.
  const cd = res.headers.get("content-disposition") ?? "";
  const name = safeFileName(/filename="([^"]{1,255})"/.exec(cd)?.[1], `artifact-${id.slice(0, 8)}`);
  const headers = new Headers({
    "Content-Type": "application/octet-stream",
    "Content-Disposition": `attachment; filename="${name}"`,
    "X-Content-Type-Options": "nosniff",
    "Cache-Control": "private, no-store",
    "Referrer-Policy": "no-referrer",
    "Content-Security-Policy": "default-src 'none'; sandbox",
  });
  const len = res.headers.get("content-length");
  if (len && /^\d{1,12}$/.test(len)) headers.set("Content-Length", len);
  const sum = res.headers.get("x-content-sha256");
  if (sum && /^[0-9a-f]{64}$/.test(sum)) headers.set("X-Content-SHA256", sum);
  return new Response(res.body, { status: 200, headers });
}
