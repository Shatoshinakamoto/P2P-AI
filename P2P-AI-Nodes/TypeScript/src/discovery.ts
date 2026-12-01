// File: src/discovery.ts
// Purpose: gateway discovery, suggest mode (NODE-SPEC 3.5, docs/features/node-discovery.md, ADR-021). Fetches signed
//   advertisements from the operator's directories, verifies them with the shared protocol code (src/protocol, a copy
//   of decentralized/protocol), filters, probes latency (timed by this node) and returns a ranked list. It never
//   connects to a gateway for work and never changes the config: discovery gives no trust.
// Trust boundaries: directory and gateway answers are untrusted input.
// Security controls: signature before time (CWE-347), strict JSON (CWE-694), https-only public hosts and the
//   address checked after DNS resolution at connect time (DNS rebinding, CWE-918), no redirects, size and time caps
//   (CWE-770), TLS verification on (CWE-295). Dependencies: node built-ins only.
import { request } from "node:https";
import { lookup } from "node:dns";
import { isIP } from "node:net";
import { randomBytes } from "node:crypto";
import { verifyAdvert, Advert } from "./protocol/advert.js";
import { verifyProbe } from "./protocol/probe.js";
import { validateEndpoint } from "./protocol/endpoint.js";

export const MAX_DIRS = 8;
const MAX_ADVERTS = 500;
const MAX_LIST_BYTES = 2 << 20;
const PROBE_MAX_BYTES = 2048;
export const SWITCH_MIN_GAIN_MS = 20;
export const SWITCH_MIN_GAIN_PCT = 0.25;
/**
 * Reputation for re-selection (docs/features/node-discovery.md, "Reputation"): the probe outcome of the last HISTORY_ROUNDS discovery rounds per gateway
 * ("1" answered, "0" probe failed), kept in this process only. A node switches only to a gateway that answered in at least the
 * last 2 rounds and failed none of the last HISTORY_ROUNDS. SECURITY: measured here, never read from an advert (CWE-345);
 * bounded to HISTORY_MAX_GATEWAYS, oldest-touched dropped first (CWE-770).
 */
export const HISTORY_ROUNDS = 4, HISTORY_MAX_GATEWAYS = 256;
export type GatewayHistory = Map<string, string>;
const defaultHistory: GatewayHistory = new Map();

/** Appends this round's outcome per gateway; gateways not seen this round are left as they are. */
export function recordRound(h: GatewayHistory, open: DiscoveryEntry[], rejected: Record<string, string>): void {
  const add = (id: string, v: string) => { const x = ((h.get(id) ?? "") + v).slice(-HISTORY_ROUNDS); h.delete(id); h.set(id, x); };
  for (const e of open) add(e.gateway_id, "1");
  for (const id of Object.keys(rejected).sort()) if (rejected[id] === "probe failed") add(id, "0");
  while (h.size > HISTORY_MAX_GATEWAYS) h.delete(h.keys().next().value as string);
}

/** True when the gateway answered in at least the last 2 recorded rounds and failed none of them. */
export const proven = (h: GatewayHistory, id: string): boolean => { const x = h.get(id) ?? ""; return x.length >= 2 && !x.includes("0"); };

/**
 * The open gateways re-selection may choose from, best first: with the current gateway still listed, it plus the proven
 * others; without it, the proven ones, or every open one when none is proven yet (a node must join somewhere). Pure.
 */
export function switchCandidates(currentId: string, open: DiscoveryEntry[], h: GatewayHistory): DiscoveryEntry[] {
  if (open.some((e) => e.gateway_id === currentId)) return open.filter((e) => e.gateway_id === currentId || proven(h, e.gateway_id));
  const ok = open.filter((e) => proven(h, e.gateway_id));
  return ok.length ? ok : open;
}

export interface DiscoveryConfig {
  discovery: string; discovery_directories: string[]; discovery_denylist: string[]; discovery_allow_regions: string[];
  discovery_require_terms: boolean; discovery_probes: number;
}
export interface DiscoveryEntry {
  gateway_id: string; api: string; attach: string; enrollment: string; region: string; terms_url: string; models: string[];
  median_ms: number; public_key: string; node_gateway_id: string; node_public_key: string;
}

/** Checks the discovery keys; returns an error text or "". */
export function validateDiscoveryConfig(c: Partial<DiscoveryConfig>): string {
  const mode = c.discovery ?? "off";
  if (mode === "off") return "";
  if (mode !== "suggest" && mode !== "auto") return "discovery must be off, suggest or auto";
  const dirs = c.discovery_directories;
  if (!Array.isArray(dirs) || dirs.length < 1 || dirs.length > MAX_DIRS) return `discovery_directories must list 1-${MAX_DIRS} https URLs`;
  if (dirs.some((d) => validateEndpoint(d) === null)) return "discovery_directories entries must be public https URLs";
  const p = c.discovery_probes ?? 5;
  if (!Number.isInteger(p) || p < 1 || p > 10) return "discovery_probes must be 1-10";
  for (const k of ["discovery_denylist", "discovery_allow_regions"] as const) {
    const v = c[k] ?? [];
    if (!Array.isArray(v) || v.some((x) => typeof x !== "string" || x === "" || x.length > 64 || /[\x00\r\n\t]/.test(x))) return `${k} entries must be short single-line text`;
  }
  if (c.discovery_require_terms !== undefined && typeof c.discovery_require_terms !== "boolean") return "discovery_require_terms must be true or false";
  return "";
}

/** True for an address a discovery connection must never reach (IPv4 only is allowed at all; CWE-918). */
export function privateAddress(ip: string): boolean {
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(ip);
  if (!m) return true; // IPv6 and anything odd: refuse (fail closed)
  const [a, b, c] = [Number(m[1]), Number(m[2]), Number(m[3])];
  return a === 0 || a === 10 || a === 127 || (a === 100 && (b & 0xc0) === 64) || (a === 169 && b === 254) || (a === 172 && (b & 0xf0) === 16) ||
    (a === 192 && b === 0 && c === 0) || (a === 192 && b === 168) || (a === 198 && (b & 0xfe) === 18) || a >= 224;
}

export interface GetOptions {
  allowPrivate?: boolean; ca?: string | Buffer; timeoutMs?: number;
  /** Test seam only (never reachable from the config): replaces the network fetch. */
  get?: (url: string, max: number) => Promise<Buffer>;
}

/** GET with a hard size cap. Resolves the name itself and refuses a private address at connect time; no redirects. */
export function getLimited(url: string, max: number, o: GetOptions = {}): Promise<Buffer> {
  if (o.get) return o.get(url, max);
  return new Promise((resolve, reject) => {
    const req = request(url, {
      method: "GET", timeout: o.timeoutMs ?? 10000, headers: { "user-agent": "p2pnode-discovery/1", accept: "application/json" }, ca: o.ca,
      agent: false,
      // SECURITY: the check sees the address the socket will really use (CWE-918, DNS rebinding).
      lookup: (host, opts, cb) => lookup(host, { ...opts, family: 4, all: false }, (err, address, family) => {
        if (err) return (cb as any)(err);
        if (!o.allowPrivate && (isIP(address as string) !== 4 || privateAddress(address as string))) return (cb as any)(new Error("address not allowed"));
        (cb as any)(null, address, family);
      }),
    }, (res) => {
      if (res.statusCode !== 200) { res.resume(); return reject(new Error("status " + res.statusCode)); }
      const chunks: Buffer[] = []; let n = 0;
      res.on("data", (c: Buffer) => { n += c.length; if (n > max) { req.destroy(new Error("answer too large")); } else chunks.push(c); });
      res.on("end", () => resolve(Buffer.concat(chunks)));
      res.on("error", reject);
    });
    req.on("timeout", () => req.destroy(new Error("timeout")));
    req.on("error", reject);
    req.end();
  });
}

async function probeMedian(a: Advert, n: number, now: () => number, o: GetOptions): Promise<number | null> {
  const rtts: number[] = [];
  const pub = Buffer.from(a.public_key, "base64");
  for (let i = 0; i < n; i++) {
    const nonce = randomBytes(16).toString("hex");
    const t0 = process.hrtime.bigint();
    let body: Buffer;
    try { body = await getLimited(a.endpoints.probe + "?nonce=" + nonce, PROBE_MAX_BYTES, o); } catch { return null; }
    const rtt = Number(process.hrtime.bigint() - t0) / 1e6;
    let reply: unknown;
    try { reply = JSON.parse(body.toString("utf8").trim()); } catch { return null; }
    if (!verifyProbe(reply, nonce, pub, a.gateway_id, Math.floor(now() / 1000))) return null;
    rtts.push(rtt);
  }
  rtts.sort((x, y) => x - y);
  return rtts[Math.floor(rtts.length / 2)];
}

/**
 * Fetches, verifies, filters and probes; returns the ranked list (best latency first) and a reason per rejected id or
 * directory (never record text). It never connects to a gateway for work. @param now ms since epoch (injectable).
 */
export async function discover(cfg: DiscoveryConfig, now: () => number = Date.now, o: GetOptions = {}): Promise<{ gateways: DiscoveryEntry[]; rejected: Record<string, string> }> {
  const rejected: Record<string, string> = {};
  if (cfg.discovery !== "suggest" && cfg.discovery !== "auto") return { gateways: [], rejected: { discovery: "off" } };
  const best = new Map<string, Advert>();
  for (const d of cfg.discovery_directories) {
    let list: unknown;
    try { list = (JSON.parse((await getLimited(d.replace(/\/+$/, "") + "/v1/adverts", MAX_LIST_BYTES, o)).toString("utf8")) as { adverts?: unknown }).adverts; }
    catch { rejected[d] = "directory unreachable or bad answer"; continue; }
    if (!Array.isArray(list) || list.length > MAX_ADVERTS) { rejected[d] = "bad directory answer"; continue; }
    for (const text of list) {
      const r = typeof text === "string" ? verifyAdvert(text, Math.floor(now() / 1000), !!o.allowPrivate) : ({ ok: false, error: "bad_shape" } as const);
      if (!r.ok) { rejected["advert from " + d] = r.error; continue; }
      const cur = best.get(r.advert.gateway_id);
      if (!cur || r.advert.seq > cur.seq) best.set(r.advert.gateway_id, r.advert);
    }
  }
  const out: DiscoveryEntry[] = [];
  for (const [id, a] of best) {
    // ADR-039 M0: a dev-orchestrator is not a gateway; this deprecated node never joins one (ADR-034).
    if (a.role === "dev-orchestrator") rejected[id] = "dev-orchestrator (opt-in only)";
    else if (cfg.discovery_denylist.includes(id)) rejected[id] = "denylisted";
    else if (a.enrollment === "closed") rejected[id] = "enrollment closed (no token)";
    else if (cfg.discovery_allow_regions.length > 0 && !cfg.discovery_allow_regions.includes(a.summary.region)) rejected[id] = "region not allowed";
    else if (cfg.discovery_require_terms && a.terms_url === "") rejected[id] = "no terms published";
    else {
      const ms = await probeMedian(a, cfg.discovery_probes, now, o);
      if (ms === null) { rejected[id] = "probe failed"; continue; }
      out.push({ gateway_id: id, api: a.endpoints.api, attach: a.endpoints.attach, enrollment: a.enrollment, region: a.summary.region, terms_url: a.terms_url,
        models: a.summary.models, median_ms: ms, public_key: a.public_key, node_gateway_id: a.node_gateway_id, node_public_key: a.node_public_key });
    }
  }
  out.sort((x, y) => x.median_ms - y.median_ms || (x.gateway_id < y.gateway_id ? -1 : 1));
  return { gateways: out, rejected };
}

/**
 * The gateway to use from a ranked list (best first): keep the current one unless it is gone or the best one is at
 * least 20 ms and 25 % faster (hysteresis, no flapping). Pure and deterministic. @returns an entry or null.
 */
export function selectGateway(currentId: string, ranked: DiscoveryEntry[]): DiscoveryEntry | null {
  if (ranked.length === 0) return null;
  const best = ranked[0];
  const cur = ranked.find((e) => e.gateway_id === currentId);
  if (!cur) return best;
  const gain = cur.median_ms - best.median_ms;
  return best.gateway_id !== currentId && gain >= SWITCH_MIN_GAIN_MS && gain >= cur.median_ms * SWITCH_MIN_GAIN_PCT ? best : cur;
}

/**
 * Turns discovery="auto" into a connectable config: keeps only verified gateways whose enrollment is "open" (the only mode
 * that takes a node without a token), picks the lowest measured latency and fills gateway_url, gateway_id and
 * gateway_public_key_hex from that advert. Throws when none qualifies. The node never gets a token for a discovered gateway,
 * so it joins at the public trust level only.
 * SECURITY: only entries that passed every advert and probe check qualify (CWE-345); the attach URL is https by the advert
 * rules (CWE-319); fail closed.
 */
export async function resolveAuto<C extends DiscoveryConfig>(cfg: C, now: () => number = Date.now, o: GetOptions = {},
  disc: typeof discover = discover): Promise<{ cfg: C & { gateway_url: string; gateway_id: string; gateway_public_key_hex: string }; pick: DiscoveryEntry }> {
  const r = await reselectAuto(cfg, "", now, o, disc);
  return { cfg: r.cfg, pick: r.pick };
}

/**
 * resolveAuto for a node already joined to the gateway with advert id `currentId` ("" = none yet). `changed` is true only when
 * the best open gateway beats the current one by the hysteresis rule (at least 20 ms and 25 % faster) or the current one left
 * the verified open list; otherwise `pick` is the current gateway and `cfg` is the config passed in. Only a gateway that answered
 * in at least the last 2 rounds and failed none of the last 4 can be switched to (`history`, this process's store by default). Throws when discovery
 * finds nothing (a directory is down): the caller keeps its gateway.
 */
export async function reselectAuto<C extends DiscoveryConfig>(cfg: C, currentId: string, now: () => number = Date.now, o: GetOptions = {},
  disc: typeof discover = discover, history: GatewayHistory = defaultHistory): Promise<{ cfg: C & { gateway_url: string; gateway_id: string; gateway_public_key_hex: string }; pick: DiscoveryEntry; changed: boolean }> {
  if (cfg.discovery !== "auto") throw new Error("discovery is not auto");
  const { gateways, rejected } = await disc(cfg, now, o);
  const open = gateways.filter((e) => e.enrollment === "open");
  recordRound(history, open, rejected);
  const pick = selectGateway(currentId, switchCandidates(currentId, open, history));
  if (!pick) throw new Error("no open gateway found");
  if (currentId && pick.gateway_id === currentId) return { cfg: cfg as never, pick, changed: false };
  if (!/^[A-Za-z0-9._-]{1,64}$/.test(pick.node_gateway_id) || !/^[0-9a-f]{64}$/.test(pick.node_public_key)) throw new Error("advertised gateway identity is malformed");
  return { cfg: { ...cfg, gateway_url: pick.attach.replace(/\/+$/, ""), gateway_id: pick.node_gateway_id, gateway_public_key_hex: pick.node_public_key }, pick, changed: true };
}
