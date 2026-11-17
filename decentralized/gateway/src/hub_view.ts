// File: decentralized/gateway/src/hub_view.ts
// Purpose: the Federation Hub page's link to a federation hub (the original Go gateway's `cmd/federation-hub`): a read-only
//   view of the hub's totals, its gateway clusters, its project placement summary and every member gateway (trust, link state, kind, cluster, in-flight
//   work, models, nodes per trust level, reliability), and, when the operator allows it, the hub's four cluster changes.
//   The web app draws the network map and the Clusters card from it. Settings: DGW_HUB_ADMIN_URL (the hub's admin API),
//   DGW_HUB_MONITOR_KEY_FILE (a hub key with role `monitor`: GET on /v1/admin/federation/hub, /members, /clusters,
//   /placement only), optional DGW_HUB_ADMIN_KEY_FILE (the hub's admin key, used only for the cluster calls below) and
//   DGW_HUB_CA_FILE. See docs/features/federation-design.md section 9.2 and federation-hub.md section 2.6.
// Inputs: JSON from the operator-configured hub (semi-trusted: another operator's software); cluster changes already
//   validated by the caller (an operator-gated route in dgateway.ts). Outputs: an allow-list shaped view; fixed error texts.
// Trust boundary: hub -> this gateway (server side) -> admin's browser. Hub keys never leave this process.
// Security controls:
//   - Keys are read from owner-only files, never logged or returned (CWE-522, CWE-532, CWE-732); requests carry them only
//     to the configured URL, with redirects not followed so they cannot be forwarded elsewhere (CWE-601, CWE-918).
//   - Least privilege (NIST AC-6): reads always use the monitor key; the admin key is used only for the four allow-listed
//     cluster calls (create, relabel, delete, move a member), each re-validated here before it is sent (CWE-20).
//   - Answers are capped at 2 MiB and 5 s and parsed defensively; only named fields with checked types pass, strings are cut,
//     lists capped (200 members, 200 models each, 64 clusters), so a faulty or hostile hub cannot inject fields or flood the
//     page (CWE-20, CWE-400, OWASP API3:2023). Internal fields (token ids, approver key ids, public keys) are dropped.
//   - Results are cached 15 s so page refreshes cannot be turned into a request flood against the hub (CWE-770); a cluster
//     change clears the cache so the next view shows it.
//   - Capacity is labelled self-reported, as the hub does: nothing here proves a member runs what it claims.
// Dependencies: node:http and node:https (a custom CA can be given; TLS verification is never turned off, CWE-295).
import { readFileSync, statSync } from "node:fs";
import http from "node:http";
import https from "node:https";
import { place, placeEligible, type PlaceMember } from "p2p-decentralized-protocol";
import type { HubPoolConfig } from "./hub_pool.js";
import { ConnectProxyAgent, type ConnectProxy } from "./connect_proxy.js";

/** url: hub API; keyFile: monitor key; adminKeyFile: optional hub admin key (cluster changes); caFile: optional PEM; pool: optional pool requests. */
/** proxy: DGW_HUB_PROXY (ADR-026 phase 3), a CONNECT proxy for a hub behind NAT reached through the reach sidecar. */
export interface HubConfig { url: string; keyFile: string; adminKeyFile?: string; caFile?: string; pool?: HubPoolConfig; proxy?: ConnectProxy }
export interface HubMember {
  member_id: string; label: string; status: string; trust: string; connected: boolean; last_seen: string; software: string;
  kind: string; cluster: string; gateways: number; depth: number;
  in_flight: number; entries: number; models: { name: string; nodes: Record<string, number> }[]; free_slots: number; max_concurrent: number;
  requests: number; ok: number; errors: number; reliability: number | null;
}
export interface HubCluster { name: string; label: string; members: string[]; open: boolean; created_at: number }
/** The hub's project placement summary (counts only; the hub never shows project pseudonyms). */
export interface HubPlacement {
  projects: number; gateways_total: number; power_total: number; share: number; gateways_per_project: number; sampled: boolean;
  members: { member_id: string; cluster: string; kind: string; gateways: number; slots: number; reliability: number; eligible: boolean; power: number; projects: number }[];
}
export interface HubView {
  ok: boolean; error?: string; fetched_unix: number;
  hub?: { hub_id: string; members: { pending: number; approved: number; revoked: number }; connected: number };
  members?: HubMember[];
  /** null when the hub has no cluster API yet (an older hub answers 404). */
  clusters?: HubCluster[] | null;
  /** null when the hub has no placement API yet (404). */
  placement?: HubPlacement | null;
}
/** One of the four cluster changes the site may send with the admin key. */
export type ClusterChange =
  | { action: "create"; name: string; label: string }
  | { action: "relabel"; name: string; label: string }
  | { action: "delete"; name: string }
  | { action: "move"; member_id: string; cluster: string };

const MAX_BYTES = 2 << 20, TIMEOUT_MS = 5000, CACHE_MS = 15_000;
export const CLUSTER_RE = /^[a-z0-9][a-z0-9-]{0,31}$/; // same rule as the hub (hubClusterRe)
export const MEMBER_RE = /^[0-9a-f]{40}$/;
const str = (v: unknown, max: number) => (typeof v === "string" ? v.replace(/[\x00-\x1f\x7f]/g, "").slice(0, max) : "");
const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) && v >= 0 ? v : 0);
const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const arr = (v: unknown, max: number): unknown[] => (Array.isArray(v) ? v.slice(0, max) : []);
const TRUST = new Set(["private", "trusted", "public"]);
const KINDS = new Set(["go", "decentralized", "hub", "unknown"]); // "hub": a child hub (nested hubs, slice 7g)

/** Shapes one /clusters answer. Names that break the hub's own rule are dropped (CWE-20). */
export function shapeClusters(v: unknown): HubCluster[] {
  return arr(obj(v).clusters, 64).map(obj).filter((c) => typeof c.name === "string" && CLUSTER_RE.test(c.name)).map((c) => ({
    name: c.name as string, label: str(c.label, 64), open: c.open === true, created_at: num(c.created_at),
    members: arr(c.members, 200).filter((m): m is string => typeof m === "string" && MEMBER_RE.test(m)),
  }));
}

/** Shapes one /placement answer: allow-listed numbers and ids only (CWE-20). */
export function shapePlacement(v: unknown): HubPlacement {
  const p = obj(v);
  return {
    projects: num(p.projects), gateways_total: num(p.gateways_total), power_total: num(p.power_total), share: num(p.share),
    gateways_per_project: num(p.gateways_per_project), sampled: p.sampled === true,
    members: arr(p.members, 200).map(obj).filter((m) => typeof m.member_id === "string" && MEMBER_RE.test(m.member_id)).map((m) => {
      const kind = str(m.kind, 16), cluster = str(m.cluster, 32);
      return { member_id: m.member_id as string, cluster: CLUSTER_RE.test(cluster) ? cluster : "", kind: KINDS.has(kind) ? kind : "unknown",
        gateways: num(m.gateways), slots: Math.min(64, num(m.slots)), reliability: Math.min(1, num(m.reliability)), eligible: m.eligible === true, power: num(m.power), projects: num(m.projects) };
    }),
  };
}

/** Shapes the hub's answers into the view. Pure, so it is unit tested. clusters: the /clusters answer, or null when absent. */
export function shapeHub(status: unknown, members: unknown, nowUnix: number, clusters: unknown = null, placement: unknown = null): HubView {
  const s = obj(status); const c = obj(s.members);
  return {
    ok: true, fetched_unix: nowUnix,
    hub: { hub_id: str(s.hub_id, 64), members: { pending: num(c.pending), approved: num(c.approved), revoked: num(c.revoked) }, connected: num(s.connected) },
    clusters: clusters === null ? null : shapeClusters(clusters),
    placement: placement === null ? null : shapePlacement(placement),
    members: arr(obj(members).members, 200).map((x) => {
      const m = obj(x); const cap = obj(m.capacity); const st = obj(m.stats);
      const requests = num(st.requests), ok = num(st.ok);
      const kind = str(m.kind, 16), cluster = str(m.cluster, 32);
      // The hub's own reliability (24 h, smoothed) wins when it sends one in [0, 1]; else ok/requests from the totals.
      const rel = typeof m.reliability === "number" && m.reliability >= 0 && m.reliability <= 1 ? m.reliability : requests > 0 ? Math.min(1, ok / requests) : null;
      return {
        member_id: str(m.member_id, 64), label: str(m.label, 64), status: str(m.status, 16), trust: str(m.trust, 16), connected: m.connected === true,
        last_seen: str(m.last_seen, 40), software: str(m.software, 64),
        kind: KINDS.has(kind) ? kind : "unknown", cluster: CLUSTER_RE.test(cluster) ? cluster : "",
        gateways: Math.max(1, Math.floor(num(m.gateways))), depth: Math.floor(num(m.depth)),
        in_flight: num(m.in_flight), entries: arr(m.entries, 10_000).length,
        models: arr(cap.models, 200).map((y) => {
          const md = obj(y); const nodes: Record<string, number> = {};
          for (const [t, n] of Object.entries(obj(md.nodes))) if (TRUST.has(t)) nodes[t] = num(n); // allow-listed keys only
          return { name: str(md.name, 200), nodes };
        }),
        free_slots: num(cap.free_slots), max_concurrent: num(cap.max_concurrent),
        requests, ok, errors: num(st.errors), reliability: rel,
      };
    }),
  };
}

/**
 * Checks a cluster change before it is sent with the admin key. Pure.
 * @returns the change in the hub's request form, or an error text for the operator.
 * Security: only the four allow-listed calls, with names, labels and member ids checked like the hub does (CWE-20).
 */
export function clusterRequest(ch: ClusterChange): { method: "POST" | "PATCH" | "DELETE"; path: string; body?: Record<string, string> } | string {
  const label = (l: unknown) => typeof l === "string" && l.length <= 64 && !/[\x00-\x1f\x7f]/.test(l);
  switch (ch.action) {
    case "create": return CLUSTER_RE.test(ch.name) && label(ch.label) ? { method: "POST", path: "/v1/admin/federation/clusters", body: { name: ch.name, label: ch.label } } : "name must be 1-32 lowercase letters, digits or - (starting with a letter or digit) and the label at most 64 characters";
    case "relabel": return CLUSTER_RE.test(ch.name) && label(ch.label) ? { method: "PATCH", path: "/v1/admin/federation/clusters/" + ch.name, body: { label: ch.label } } : "label must be at most 64 characters";
    case "delete": return CLUSTER_RE.test(ch.name) ? { method: "DELETE", path: "/v1/admin/federation/clusters/" + ch.name } : "no such cluster";
    case "move": return MEMBER_RE.test(ch.member_id) && (ch.cluster === "" || CLUSTER_RE.test(ch.cluster)) ? { method: "POST", path: "/v1/admin/federation/members/cluster", body: { member_id: ch.member_id, cluster: ch.cluster } } : "member_id must be 40 hex and cluster a cluster name or empty";
  }
}

/** Reads a key file (owner-only, 16-512 printable characters). @throws Error without file content in the message. */
export function loadHubKey(file: string, setting = "DGW_HUB_MONITOR_KEY_FILE"): string {
  const st = statSync(file);
  if (!st.isFile()) throw new Error(setting + " must be a regular file");
  if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error(setting + " must not be readable by group or others (chmod 600)");
  const k = readFileSync(file, "utf8").trim();
  if (!/^[\x21-\x7e]{16,512}$/.test(k)) throw new Error(setting + " must hold one key of 16-512 printable characters");
  return k;
}

/** A hub answer that was not 2xx: status plus the hub's own short message (text only, cut). */
class HubStatus extends Error { constructor(readonly status: number, readonly hubMessage: string) { super("the hub answered " + status); } }

export class HubClient {
  private key: string;
  private adminKey?: string;
  private ca?: Buffer;
  private agent?: https.Agent;
  private cache?: { at: number; view: HubView };
  /** @throws Error when a key file is unsafe (fail closed at start-up). */
  constructor(private cfg: HubConfig, private clock: () => number = () => Date.now()) {
    this.key = loadHubKey(cfg.keyFile);
    if (cfg.adminKeyFile) this.adminKey = loadHubKey(cfg.adminKeyFile, "DGW_HUB_ADMIN_KEY_FILE");
    if (cfg.caFile) this.ca = readFileSync(cfg.caFile); // a missing CA file stops start-up (fail closed)
    // SECURITY: TLS options of each request (ca, servername) still apply inside the tunnel (CWE-295).
    if (cfg.proxy) this.agent = new ConnectProxyAgent(cfg.proxy, { keepAlive: false });
  }

  /** True when DGW_HUB_ADMIN_KEY_FILE is set, so the web admin may change clusters. */
  get canEditClusters(): boolean { return this.adminKey !== undefined; }

  private call(method: string, path: string, key: string, body?: unknown, extra: Record<string, string> = {}, timeoutMs = TIMEOUT_MS): Promise<unknown> {
    const u = new URL(this.cfg.url + path);
    const lib = u.protocol === "https:" ? https : http;
    const data = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
    return new Promise((resolve, reject) => {
      // SECURITY: the key goes only to the configured origin; a redirect is an error (3xx is not followed by node:http), TLS is
      // always verified, optionally against the operator's CA file (CWE-295, CWE-522).
      const headers: Record<string, string | number> = { ...extra, Authorization: "Bearer " + key, Accept: "application/json" };
      if (data) { headers["Content-Type"] = "application/json"; headers["Content-Length"] = data.length; }
      const req = lib.request(u, { method, headers, timeout: timeoutMs, ...(this.ca ? { ca: this.ca } : {}), ...(this.agent && lib === https ? { agent: this.agent } : {}) }, (res) => {
        const st = res.statusCode ?? 0;
        if (st === 401 || st === 403) { res.resume(); reject(new Error("the hub refused the key")); return; }
        const chunks: Buffer[] = []; let n = 0;
        res.on("data", (c: Buffer) => { n += c.length; if (n > MAX_BYTES) { req.destroy(); reject(new Error("the hub's answer is too large")); return; } chunks.push(c); });
        res.on("end", () => {
          let j: unknown; try { j = JSON.parse(Buffer.concat(chunks).toString("utf8")); } catch { j = undefined; }
          if (st < 200 || st > 299) { reject(new HubStatus(st, str(obj(obj(j).error).message, 160))); return; }
          if (j === undefined) { reject(new Error("bad json")); return; }
          resolve(j);
        });
        res.on("error", reject);
      });
      req.on("timeout", () => req.destroy(new Error("timeout")));
      req.on("error", reject);
      req.end(data);
    });
  }

  /** The current view (cached 15 s). Never throws: a failure becomes {ok:false, error} with a fixed text. */
  async view(): Promise<HubView> {
    const now = this.clock();
    if (this.cache && now - this.cache.at < CACHE_MS) return this.cache.view;
    let view: HubView;
    try {
      const absent = (e: unknown) => { if (e instanceof HubStatus && e.status === 404) return null; throw e; };
      const [s, m, cl, pl] = await Promise.all([
        this.call("GET", "/v1/admin/federation/hub", this.key), this.call("GET", "/v1/admin/federation/members", this.key),
        // An older hub has no cluster API (404): the map then shows members without clusters.
        this.call("GET", "/v1/admin/federation/clusters", this.key).catch(absent),
        this.call("GET", "/v1/admin/federation/placement", this.key).catch(absent),
      ]);
      view = shapeHub(s, m, Math.floor(now / 1000), cl, pl);
    } catch (e) {
      view = { ok: false, error: fixedText(e, "the hub is unreachable or answered something unexpected"), fetched_unix: Math.floor(now / 1000) };
    }
    this.cache = { at: now, view };
    return view;
  }

  /**
   * Sends one pool request (a project chat, already rewritten with the project's context) to the hub's
   * POST /v1/chat/completions with the hub user key, X-P2P-Project, X-P2P-Trust and, when pinned, X-P2P-Project-Cluster,
   * non-streaming.
   * @returns the hub's JSON answer, or {status, error} with a fixed text (the hub's 400 text is passed on, cut). Never throws.
   * Security: only these headers and the body go out, to the configured origin only (CWE-918); the answer is size-capped
   *   (2 MiB) and time-capped (timeoutMs); the caller rebuilds the reply from allow-listed fields (CWE-20).
   */
  async poolChat(userKey: string, body: unknown, pseudonym: string, trust: string, timeoutMs: number, pin = ""): Promise<{ json: unknown } | { status: number; error: string }> {
    // X-P2P-Project-Cluster: the web admin's pin (hub narrows placement to that cluster; never X-P2P-Cluster, the Go tier switch).
    const headers: Record<string, string> = { "X-P2P-Project": pseudonym, "X-P2P-Trust": trust, ...(pin && CLUSTER_RE.test(pin) ? { "X-P2P-Project-Cluster": pin } : {}) };
    try { return { json: await this.call("POST", "/v1/chat/completions", userKey, body, headers, timeoutMs) }; }
    catch (e) {
      if (e instanceof HubStatus && e.status === 400) return { status: 400, error: e.hubMessage || "the hub refused the request" };
      if (e instanceof HubStatus && e.status === 404) return { status: 404, error: "the hub's pool does not serve this model" };
      if (e instanceof HubStatus && (e.status === 429 || e.status === 503)) return { status: 503, error: "the hub's pool has no free capacity right now" };
      if (e instanceof Error && e.message === "the hub refused the key") return { status: 502, error: "the hub refused this gateway's pool key" };
      return { status: 502, error: fixedText(e, "the hub is unreachable or answered something unexpected") };
    }
  }

  /**
   * Sends one allow-listed cluster change with the admin key, then clears the cache.
   * @returns {ok:true} or {ok:false, status, error}: status 400 for a bad change, else the hub's 4xx, or 502 when the hub
   *   is unreachable. Never throws. Precondition: the caller has checked the operator (admin key, admin network).
   */
  async changeCluster(ch: ClusterChange): Promise<{ ok: true } | { ok: false; status: number; error: string }> {
    if (!this.adminKey) return { ok: false, status: 403, error: "cluster changes need DGW_HUB_ADMIN_KEY_FILE" };
    const r = clusterRequest(ch);
    if (typeof r === "string") return { ok: false, status: 400, error: r };
    try {
      await this.call(r.method, r.path, this.adminKey, r.body);
      this.cache = undefined;
      return { ok: true };
    } catch (e) {
      // SECURITY: the hub's own 4xx message is passed on as cut text only; anything else becomes a fixed text (CWE-209).
      if (e instanceof HubStatus && [400, 404, 409].includes(e.status)) return { ok: false, status: e.status, error: e.hubMessage || "the hub answered " + e.status };
      return { ok: false, status: 502, error: fixedText(e, "the hub is unreachable or answered something unexpected") };
    }
  }
}

/** Maps an error to one of the fixed texts (CWE-209). */
function fixedText(e: unknown, fallback: string): string {
  return e instanceof Error && /^the hub( refused the key| answered \d{3}|'s answer is too large)$/.test(e.message) ? e.message : fallback;
}

/** Largest "what if" project count: 2000 projects x 200 members = 400k hashes, well under a second (CWE-400). */
export const WHAT_IF_MAX = 2000;

/**
 * "What if" placement: how the pool would split N projects, using the TypeScript mirror of the hub's placement function
 * (federation-design.md 9.4) over the members of the view. Advice only; the hub decides. Pure, unit tested.
 * Members come from the hub's placement rows when present (the hub's own slots and reliability), else from the member list.
 * @param n whole number 1..WHAT_IF_MAX (the caller checks it). Projects are named what-if-1..what-if-N.
 */
export function whatIf(view: HubView, n: number): { projects: number; power_total: number; share: number; gateways_per_project: number; members: { member_id: string; projects: number; power: number }[] } {
  const rows: PlaceMember[] = view.placement
    ? view.placement.members.map((m) => ({ member_id: m.member_id, slots: m.slots, reliability: m.reliability, online: m.eligible, approved: true, cluster: m.cluster }))
    : (view.members ?? []).map((m) => ({ member_id: m.member_id, slots: Math.min(64, m.max_concurrent), reliability: m.reliability ?? 0.5, online: m.connected, approved: m.status === "approved", cluster: m.cluster }));
  const gw = new Map((view.members ?? []).map((m) => [m.member_id, Math.max(1, m.gateways)]));
  const e = placeEligible(rows);
  let total = 0; for (const m of e) total += m.slots * m.reliability;
  const counts = new Map<string, number>(); let gateways = 0;
  for (let i = 1; i <= n; i++) for (const id of place("what-if-" + i, rows, n)) { counts.set(id, (counts.get(id) ?? 0) + 1); gateways += gw.get(id) ?? 1; }
  const r4 = (x: number) => Math.round(x * 1e4) / 1e4;
  return { projects: n, power_total: r4(total), share: r4(total / n), gateways_per_project: r4(gateways / n),
    members: e.map((m) => ({ member_id: m.member_id, projects: counts.get(m.member_id) ?? 0, power: r4(m.slots * m.reliability) })).sort((a, b) => b.projects - a.projects || (a.member_id < b.member_id ? -1 : 1)) };
}
