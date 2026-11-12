// File: decentralized/gateway/src/hub_view.ts
// Purpose: read-only view of a federation hub (the original Go gateway's `cmd/federation-hub`) for the Federation Hub page
//   of the web app: the hub's totals and every member gateway with its trust, link state, in-flight work, models, nodes per
//   trust level and answer statistics. The web app draws the network map from it. Settings: DGW_HUB_ADMIN_URL (the hub's
//   admin API) and DGW_HUB_MONITOR_KEY_FILE (a hub key allowed to read GET /v1/admin/federation/hub and /members).
// Inputs: JSON from the operator-configured hub (semi-trusted: another operator's software). Outputs: an allow-list shaped view.
// Trust boundary: hub -> this gateway (server side) -> admin's browser. The hub key never leaves this process.
// Security controls:
//   - The key is read from an owner-only file, never logged or returned (CWE-522, CWE-532, CWE-732); requests carry it only
//     to the configured URL, with redirects not followed so it cannot be forwarded elsewhere (CWE-601, CWE-918).
//   - Answers are capped at 2 MiB and 5 s and parsed defensively; only named fields with checked types pass, strings are cut,
//     lists capped (200 members, 200 models each), so a faulty or hostile hub cannot inject fields or flood the page
//     (CWE-20, CWE-400, OWASP API3:2023). Internal fields (token ids, approver key ids, public keys) are dropped.
//   - Results are cached 15 s so page refreshes cannot be turned into a request flood against the hub (CWE-770).
//   - Capacity is labelled self-reported, as the hub does: nothing here proves a member runs what it claims.
// Dependencies: node:http and node:https (a custom CA can be given; TLS verification is never turned off, CWE-295).
import { readFileSync, statSync } from "node:fs";
import http from "node:http";
import https from "node:https";

/** url: hub admin API; keyFile: hub key; caFile: optional PEM to trust for a hub with a private certificate. */
export interface HubConfig { url: string; keyFile: string; caFile?: string }
export interface HubMember {
  member_id: string; label: string; status: string; trust: string; connected: boolean; last_seen: string; software: string;
  in_flight: number; entries: number; models: { name: string; nodes: Record<string, number> }[]; free_slots: number; max_concurrent: number;
  requests: number; ok: number; errors: number; reliability: number | null;
}
export interface HubView {
  ok: boolean; error?: string; fetched_unix: number;
  hub?: { hub_id: string; members: { pending: number; approved: number; revoked: number }; connected: number };
  members?: HubMember[];
}

const MAX_BYTES = 2 << 20, TIMEOUT_MS = 5000, CACHE_MS = 15_000;
const str = (v: unknown, max: number) => (typeof v === "string" ? v.replace(/[\x00-\x1f\x7f]/g, "").slice(0, max) : "");
const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) && v >= 0 ? v : 0);
const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const arr = (v: unknown, max: number): unknown[] => (Array.isArray(v) ? v.slice(0, max) : []);
const TRUST = new Set(["private", "trusted", "public"]);

/** Shapes the hub's two answers into the view. Pure, so it is unit tested. */
export function shapeHub(status: unknown, members: unknown, nowUnix: number): HubView {
  const s = obj(status); const c = obj(s.members);
  return {
    ok: true, fetched_unix: nowUnix,
    hub: { hub_id: str(s.hub_id, 64), members: { pending: num(c.pending), approved: num(c.approved), revoked: num(c.revoked) }, connected: num(s.connected) },
    members: arr(obj(members).members, 200).map((x) => {
      const m = obj(x); const cap = obj(m.capacity); const st = obj(m.stats);
      const requests = num(st.requests), ok = num(st.ok);
      return {
        member_id: str(m.member_id, 64), label: str(m.label, 64), status: str(m.status, 16), trust: str(m.trust, 16), connected: m.connected === true,
        last_seen: str(m.last_seen, 40), software: str(m.software, 64), in_flight: num(m.in_flight), entries: arr(m.entries, 10_000).length,
        models: arr(cap.models, 200).map((y) => {
          const md = obj(y); const nodes: Record<string, number> = {};
          for (const [t, n] of Object.entries(obj(md.nodes))) if (TRUST.has(t)) nodes[t] = num(n); // allow-listed keys only
          return { name: str(md.name, 200), nodes };
        }),
        free_slots: num(cap.free_slots), max_concurrent: num(cap.max_concurrent),
        requests, ok, errors: num(st.errors), reliability: requests > 0 ? Math.min(1, ok / requests) : null,
      };
    }),
  };
}

/** Reads the key file (owner-only, 16-512 printable characters). @throws Error without file content in the message. */
export function loadHubKey(file: string): string {
  const st = statSync(file);
  if (!st.isFile()) throw new Error("DGW_HUB_MONITOR_KEY_FILE must be a regular file");
  if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error("DGW_HUB_MONITOR_KEY_FILE must not be readable by group or others (chmod 600)");
  const k = readFileSync(file, "utf8").trim();
  if (!/^[\x21-\x7e]{16,512}$/.test(k)) throw new Error("DGW_HUB_MONITOR_KEY_FILE must hold one key of 16-512 printable characters");
  return k;
}

export class HubClient {
  private key: string;
  private cache?: { at: number; view: HubView };
  /** @throws Error when the key file is unsafe (fail closed at start-up). */
  constructor(private cfg: HubConfig, private clock: () => number = () => Date.now()) {
    this.key = loadHubKey(cfg.keyFile);
    if (cfg.caFile) this.ca = readFileSync(cfg.caFile); // a missing CA file stops start-up (fail closed)
  }

  private ca?: Buffer;
  private get(path: string): Promise<unknown> {
    const u = new URL(this.cfg.url + path);
    const lib = u.protocol === "https:" ? https : http;
    return new Promise((resolve, reject) => {
      // SECURITY: the key goes only to the configured origin; a redirect is an error (3xx is not followed by node:http), TLS is
      // always verified, optionally against the operator's CA file (CWE-295, CWE-522).
      const req = lib.get(u, { headers: { Authorization: "Bearer " + this.key, Accept: "application/json" }, timeout: TIMEOUT_MS, ...(this.ca ? { ca: this.ca } : {}) }, (res) => {
        const st = res.statusCode ?? 0;
        if (st === 401 || st === 403) { res.resume(); reject(new Error("the hub refused the key")); return; }
        if (st !== 200) { res.resume(); reject(new Error("the hub answered " + st)); return; }
        const chunks: Buffer[] = []; let n = 0;
        res.on("data", (c: Buffer) => { n += c.length; if (n > MAX_BYTES) { req.destroy(); reject(new Error("the hub's answer is too large")); return; } chunks.push(c); });
        res.on("end", () => { try { resolve(JSON.parse(Buffer.concat(chunks).toString("utf8"))); } catch { reject(new Error("bad json")); } });
        res.on("error", reject);
      });
      req.on("timeout", () => req.destroy(new Error("timeout")));
      req.on("error", reject);
    });
  }

  /** The current view (cached 15 s). Never throws: a failure becomes {ok:false, error} with a fixed text. */
  async view(): Promise<HubView> {
    const now = this.clock();
    if (this.cache && now - this.cache.at < CACHE_MS) return this.cache.view;
    let view: HubView;
    try {
      const [s, m] = await Promise.all([this.get("/v1/admin/federation/hub"), this.get("/v1/admin/federation/members")]);
      view = shapeHub(s, m, Math.floor(now / 1000));
    } catch (e) {
      const msg = e instanceof Error && /^the hub( refused the key| answered \d{3}|'s answer is too large)$/.test(e.message) ? e.message : "the hub is unreachable or answered something unexpected";
      view = { ok: false, error: msg, fetched_unix: Math.floor(now / 1000) }; // SECURITY: fixed texts only (CWE-209)
    }
    this.cache = { at: now, view };
    return view;
  }
}
