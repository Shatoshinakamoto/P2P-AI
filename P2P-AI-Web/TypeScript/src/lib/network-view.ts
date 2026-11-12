// File: src/lib/network-view.ts
// Purpose: the decentralized gateway's operator view, brought into P2P-Web's admin area: other gateways found through
//   discovery (with measured latency and reputation), recommendations, the "attach a node" settings and the federation
//   state. It reads GET /v1/admin/overview and GET /v1/admin/recommendations from the configured gateway (GATEWAY_URL).
//   Gateways that do not have these routes (the original Go or TypeScript gateway) answer 404, and the page then says so.
// Inputs: JSON from the operator-configured gateway (trusted operator, but parsed defensively). Outputs: a reduced view.
// Trust boundary: gateway -> P2P-Web server -> admin's browser.
// Security controls:
//   - Allow-list shaping (`networkView`): only named fields with checked types pass, strings are cut to fixed lengths and
//     lists are capped, so an odd or hostile gateway cannot push unexpected data or huge pages to the browser (CWE-20,
//     CWE-400, OWASP API3:2023 excessive data exposure).
//   - Called only from an admin-only route with the gateway admin key, which stays on the server (CWE-522, NIST AC-6).
//   - No secrets pass: the overview never contains the enrollment token, and this shaping drops anything not listed.
// Dependencies: none beyond the project's gateway client.
import { gatewayAdminGet } from "./gateway";

export type PeerView = {
  gateway_id: string; region: string; enrollment: string; offers_public: boolean; models: number;
  nodes: { private: number; trusted: number; public: number }; median_ms: number | null; probe_ok: number; probe_fail: number;
  first_seen_unix: number; reliability: number | null; reliability_recent: number | null; stale: boolean; label: string;
};
export type RecView = { id: string; severity: "critical" | "warning" | "info"; title: string; why: string; steps: string[]; status: string };
export type NetworkView = {
  available: boolean;
  own?: { nodes_total: number; nodes_online: number; inflight: number };
  attach?: { gateway_id: string; gateway_public_key_hex: string; port: number; tls: boolean } | null;
  federation?: { state: string; hub_id: string | null; running: number; last_error: string | null } | null;
  peers?: { enabled: boolean; errors: number; list: PeerView[] };
  recommendations?: RecView[];
};

const str = (v: unknown, max: number) => (typeof v === "string" ? v.slice(0, max) : "");
const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : 0);
const numOrNull = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : null);
const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const arr = (v: unknown, max: number): unknown[] => (Array.isArray(v) ? v.slice(0, max) : []);

/**
 * Reputation label for another gateway, the same rule as the decentralized web app: "unreliable" when fewer than 80% of
 * the last 20 probes were answered, "new" when first seen less than a day ago, else "".
 * @param p first_seen_unix (seconds) and reliability_recent (0..1 or null). @param nowUnix current time in seconds.
 */
export function peerLabel(p: { first_seen_unix: number; reliability_recent: number | null }, nowUnix = Math.floor(Date.now() / 1000)): string {
  if (p.reliability_recent != null && p.reliability_recent < 0.8) return "unreliable";
  if (nowUnix - p.first_seen_unix < 86400) return "new";
  return "";
}

/**
 * Shapes the gateway's overview and recommendations into the view the page shows. Pure, so it is unit tested.
 * @param overview raw JSON of GET /v1/admin/overview. @param recs raw JSON of GET /v1/admin/recommendations (or null).
 * @returns only allow-listed, type-checked, length-limited fields (SECURITY: CWE-20, CWE-400).
 */
export function networkView(overview: unknown, recs: unknown, nowUnix = Math.floor(Date.now() / 1000)): NetworkView {
  const o = obj(overview); const own = obj(o.own); const at = obj(o.attach); const fed = obj(o.federation); const pe = obj(o.peers);
  const sev = (s: unknown) => (s === "critical" || s === "warning" ? s : "info") as RecView["severity"];
  return {
    available: true,
    own: { nodes_total: num(own.nodes_total), nodes_online: num(own.nodes_online), inflight: num(own.inflight) },
    attach: at.enabled === true ? { gateway_id: str(at.gateway_id, 64), gateway_public_key_hex: str(at.gateway_public_key_hex, 64), port: num(at.port), tls: at.tls === true } : null,
    federation: fed.enabled === true ? { state: str(fed.state, 20) || "starting", hub_id: str(fed.hub_id, 64) || null, running: num(fed.running), last_error: str(fed.last_error, 200) || null } : null,
    peers: {
      enabled: pe.enabled === true, errors: Object.keys(obj(pe.errors)).length,
      list: arr(pe.list, 200).map((x) => {
        const p = obj(x); const n = obj(p.nodes);
        const v = { gateway_id: str(p.gateway_id, 64), region: str(p.region, 32), enrollment: str(p.enrollment, 16), offers_public: p.offers_public === true,
          models: arr(p.models, 10_000).length, nodes: { private: num(n.private), trusted: num(n.trusted), public: num(n.public) },
          median_ms: numOrNull(p.median_ms), probe_ok: num(p.probe_ok), probe_fail: num(p.probe_fail), first_seen_unix: num(p.first_seen_unix),
          reliability: numOrNull(p.reliability), reliability_recent: numOrNull(p.reliability_recent), stale: p.stale === true, label: "" };
        v.label = peerLabel(v, nowUnix); return v;
      }),
    },
    recommendations: arr(obj(recs).data, 100).map((x) => {
      const r = obj(x);
      return { id: str(r.id, 32), severity: sev(r.severity), title: str(r.title, 200), why: str(r.why, 1000), steps: arr(r.steps, 20).map((s) => str(s, 500)), status: str(r.status, 16) };
    }),
  };
}

/**
 * Loads the network view from the gateway. A 404 on the overview means the gateway is not a decentralized gateway; the
 * result is then { available: false } instead of an error. Recommendations are optional (older gateways lack them).
 * @throws ApiError 502 when the gateway is unreachable or refuses the admin key (from gatewayAdminGet).
 */
export async function loadNetworkView(): Promise<NetworkView> {
  const overview = await gatewayAdminGet("/v1/admin/overview");
  if (overview === null) return { available: false };
  const recs = await gatewayAdminGet("/v1/admin/recommendations").catch(() => null);
  return networkView(overview, recs);
}
