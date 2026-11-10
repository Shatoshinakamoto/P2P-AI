// Experimental features (Auto Improve and Autopilot): a narrow, allow-listed proxy from the signed-in user to the
// P2P-AI gateway's /v1/experimental, /v1/missions and per-project toggle/proposal routes (ADR-022).
//
// Inputs: the browser's request path and body (untrusted). Outputs: the gateway's JSON answer.
// Trust boundary: browser -> this server -> gateway. The gateway enforces roles, caps and kill switches; this file only
// decides WHICH gateway routes a user may reach and WHOSE key signs the call.
// Security controls:
//   - Allow-list of method+path shapes with strict id formats; anything else is a 404 and never reaches the gateway
//     (CWE-918 SSRF, CWE-20). Admin routes (the kill switch) are not reachable from here.
//   - The user's OWN gateway key signs the call (per-user keys required); the shared service key or the admin key is
//     never used, so one user cannot see or control another user's missions (OWASP API1, CWE-639). Without per-user
//     keys the feature is refused (fail closed, CWE-636).
//   - Request body limited to 16 KiB; timeout 15 s; only the gateway's status and its error message/code are passed
//     back (fixed strings from the gateway), never raw bodies of failures (CWE-209).
// Dependencies: none beyond fetch.
import { ApiError } from "./errors";
import { config } from "./config";
import { gatewayEnabled } from "./gateway";
import { perUserKeysEnabled, userGatewayKey } from "./gateway-credentials";

const PID = "[0-9a-f]{32}";
const MSN = "msn_[0-9a-f]{16}";
const PRP = "prp_[0-9a-f]{16}";
const RUN = "run_[0-9a-f]{32}";

type Rule = { methods: string[]; re: RegExp; to: (m: RegExpMatchArray) => string };
const rules: Rule[] = [
  { methods: ["GET"], re: /^overview$/, to: () => "/v1/experimental" },
  { methods: ["GET"], re: /^projects$/, to: () => "/v1/projects" },
  { methods: ["GET", "PUT"], re: new RegExp(`^projects/(${PID})/experimental$`), to: (m) => `/v1/projects/${m[1]}/experimental` },
  { methods: ["GET"], re: new RegExp(`^projects/(${PID})/proposals$`), to: (m) => `/v1/projects/${m[1]}/proposals` },
  { methods: ["POST"], re: new RegExp(`^projects/(${PID})/proposals/(${PRP})/(accept|dismiss|snooze)$`), to: (m) => `/v1/projects/${m[1]}/proposals/${m[2]}/${m[3]}` },
  { methods: ["GET", "POST"], re: /^missions$/, to: () => "/v1/missions" },
  { methods: ["GET"], re: /^missions\/stats$/, to: () => "/v1/missions/stats" },
  { methods: ["GET"], re: new RegExp(`^missions/(${MSN})$`), to: (m) => `/v1/missions/${m[1]}` },
  { methods: ["GET"], re: new RegExp(`^missions/(${MSN})/events$`), to: (m) => `/v1/missions/${m[1]}/events` },
  { methods: ["POST"], re: new RegExp(`^missions/(${MSN})/(pause|resume|stop)$`), to: (m) => `/v1/missions/${m[1]}/${m[2]}` },
  { methods: ["GET"], re: new RegExp(`^missions/(${MSN})/dossier$`), to: (m) => `/v1/missions/${m[1]}/dossier` },
  // Autopilot: a person decides the writes of the mission's agent run (the gateway lets only the run's own key do so).
  { methods: ["GET", "POST"], re: new RegExp(`^runs/(${RUN})/approvals$`), to: (m) => `/v1/agents/runs/${m[1]}/approvals` },
];

/**
 * Maps a browser path (the segments after /api/experimental/) to a gateway path.
 * @param segments path segments from the route; @param method HTTP method.
 * @returns the gateway path, or null when the shape or method is not allowed.
 * Security: allow-list only; ids must match their exact formats (CWE-20, CWE-918).
 */
export function mapExperimental(segments: string[], method: string): string | null {
  const joined = segments.join("/");
  for (const r of rules) {
    const m = joined.match(r.re);
    if (m && r.methods.includes(method)) return r.to(m);
  }
  return null;
}

/**
 * Calls the gateway as the user.
 * @param userId authenticated user (precondition: authed() ran); @param method GET|POST|PUT; @param path from mapExperimental;
 * @param query optional `after` value for the event log (digits only); @param body parsed JSON object or undefined.
 * @throws ApiError 503 when the gateway or per-user keys are not configured; 502 when the gateway cannot be reached.
 */
export async function callExperimental(userId: string, method: string, path: string, query: string | null, body?: unknown): Promise<{ status: number; data: unknown }> {
  if (!gatewayEnabled()) throw new ApiError(503, "No gateway is configured", "gateway_disabled");
  // SECURITY: only a per-user key keeps users apart; refuse rather than fall back to a shared key (CWE-636).
  if (!perUserKeysEnabled()) throw new ApiError(503, "Experimental features need per-user gateway keys (GATEWAY_PER_USER_KEYS)", "per_user_keys_required");
  const key = await userGatewayKey(userId);
  const after = query && /^\d{1,9}$/.test(query) ? `?after=${query}` : "";
  let res: Response;
  try {
    res = await fetch(`${config.gatewayUrl}${path}${path.endsWith("/events") ? after : ""}`, {
      method,
      headers: { Authorization: `Bearer ${key}`, ...(body !== undefined ? { "Content-Type": "application/json" } : {}) },
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    throw new ApiError(502, "Gateway unreachable", "gateway_unreachable");
  }
  let data: unknown = null;
  try { data = await res.json(); } catch { /* not JSON */ }
  if (res.ok) return { status: res.status, data };
  const e = (data as { error?: { message?: unknown; code?: unknown } } | null)?.error;
  const message = typeof e?.message === "string" ? e.message.slice(0, 200) : "Gateway refused the request";
  const code = typeof e?.code === "string" && /^[a-z_]{1,40}$/.test(e.code) ? e.code : "gateway_error";
  // A gateway 401 means this app's key is bad, not the browser's session: report it as a bad gateway.
  return { status: res.status === 401 ? 502 : res.status, data: { error: { message, code } } };
}
