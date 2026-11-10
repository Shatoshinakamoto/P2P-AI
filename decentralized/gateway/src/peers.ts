// File: decentralized/gateway/src/peers.ts
// Purpose: the admin's view of OTHER gateways (ADR-021 section 5.1, phase 4c): reads signed adverts from the directories
//   the operator listed, verifies each with the shared protocol library, measures latency itself with a signed probe, and
//   keeps what it observed. It never fetches a remote gateway's node list (a stranger owes us none) and holds no special
//   right anywhere: nothing here connects for work.
// Inputs: directory and probe answers (untrusted). Outputs: a list of verified peers for the admin overview.
// Security controls: https endpoints only (protocol endpoint rules) and the RESOLVED address is checked at connect time
//   in a custom DNS lookup, so DNS rebinding cannot reach internal hosts (CWE-918); no redirects (CWE-601); size and
//   time caps (CWE-400); adverts verified before use, signature before time (CWE-345); latency measured here, never read
//   from an advert (CWE-294).
// Dependencies: node:http/https/dns/net, p2p-decentralized-protocol.
import http from "node:http";
import https from "node:https";
import dns from "node:dns";
import net from "node:net";
import { verifyAdvert, verifyProbe, newNonce, type Advert } from "p2p-decentralized-protocol";

export interface Peer {
  gateway_id: string; api: string; region: string; enrollment: string; offers_public: boolean; terms_url: string;
  models: string[]; nodes: Advert["summary"]["nodes"]; median_ms: number | null; probe_ok: number; probe_fail: number; seen_unix: number; advert_expires_unix: number;
  /** When THIS gateway first saw the peer (age is a weak reputation signal: a throw-away key is always young). */
  first_seen_unix: number;
  /** Share of this gateway's own probes the peer answered correctly, 0-1; null until 3 probes. Measured here, never advertised. */
  reliability: number | null;
  /** true when the directories could not be reached and this is the last good record (kept until its advert expires). */
  stale: boolean;
}

const BLOCKED = new net.BlockList();
for (const [a, bits] of [["0.0.0.0", 8], ["10.0.0.0", 8], ["100.64.0.0", 10], ["127.0.0.0", 8], ["169.254.0.0", 16], ["172.16.0.0", 12], ["192.0.0.0", 24],
  ["192.168.0.0", 16], ["198.18.0.0", 15], ["224.0.0.0", 4], ["240.0.0.0", 4]] as const) BLOCKED.addSubnet(a, bits, "ipv4");
for (const [a, bits] of [["::", 128], ["::1", 128], ["fc00::", 7], ["fe80::", 10], ["ff00::", 8]] as const) BLOCKED.addSubnet(a, bits, "ipv6");
/** True for an address a discovery connection must never reach (loopback, private, link-local, metadata, multicast). */
export function blockedAddress(ip: string): boolean {
  const mapped = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(ip);
  const addr = mapped ? mapped[1] : ip;
  const fam = net.isIPv4(addr) ? "ipv4" : net.isIPv6(addr) ? "ipv6" : null;
  return fam === null || BLOCKED.check(addr, fam);
}

/** GET with a size cap, a timeout, no redirects and a DNS lookup that refuses blocked addresses unless allowPrivate (tests). */
export function safeGet(url: string, maxBytes: number, allowPrivate = false, timeoutMs = 8000): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    const u = new URL(url);
    const lib = u.protocol === "https:" ? https : http;
    const lookup: net.LookupFunction = (host, opts, cb) => dns.lookup(host, opts as dns.LookupOptions, (err, address, family) => {
      if (err) return (cb as any)(err);
      const list = Array.isArray(address) ? address : [{ address: address as string, family: family as number }];
      if (!allowPrivate && list.some((a) => blockedAddress(a.address))) return (cb as any)(new Error("address not allowed")); // SECURITY: CWE-918
      (cb as any)(null, address, family);
    });
    const req = lib.get(url, { lookup, timeout: timeoutMs, headers: { Accept: "application/json" } }, (res) => {
      if (res.statusCode !== 200) { res.resume(); reject(new Error("status " + res.statusCode)); return; }
      const chunks: Buffer[] = []; let n = 0;
      res.on("data", (ch: Buffer) => { n += ch.length; if (n > maxBytes) { req.destroy(); reject(new Error("too large")); return; } chunks.push(ch); });
      res.on("end", () => resolve(Buffer.concat(chunks)));
      res.on("error", () => reject(new Error("read failed")));
    });
    req.on("timeout", () => req.destroy(new Error("timeout")));
    req.on("error", () => reject(new Error("request failed")));
  });
}

export class PeerView {
  private peers = new Map<string, Peer>();
  private counts = new Map<string, { ok: number; fail: number }>();
  private firstSeen = new Map<string, number>();
  private timer?: NodeJS.Timeout;
  lastRefreshUnix = 0; lastErrors: Record<string, string> = {};
  constructor(private dirs: string[], private selfId: () => string, private allowPrivate = false, private probes = 3, private clock: () => number = () => Math.floor(Date.now() / 1000)) {}

  async refresh(): Promise<void> {
    const errors: Record<string, string> = {}; const best = new Map<string, Advert>();
    for (const d of this.dirs) {
      let list: unknown;
      try { list = JSON.parse((await safeGet(d.replace(/\/+$/, "") + "/v1/adverts", 2 << 20, this.allowPrivate)).toString("utf8")); } catch { errors[d] = "directory unreachable or invalid"; continue; }
      const adverts = (list as { adverts?: unknown })?.adverts;
      if (!Array.isArray(adverts) || adverts.length > 500) { errors[d] = "bad directory answer"; continue; }
      for (const text of adverts) {
        if (typeof text !== "string") continue;
        const v = verifyAdvert(text, this.clock(), this.allowPrivate);
        if (!v.ok) { const k = "advert from " + d; errors[k] = errors[k] && !errors[k].split(",").includes(v.error) ? errors[k] + "," + v.error : (errors[k] ?? v.error); continue; } // reason codes only, never record text
        const cur = best.get(v.advert.gateway_id);
        if (!cur || v.advert.seq > cur.seq) best.set(v.advert.gateway_id, v.advert);
      }
    }
    // SECURITY/availability: when EVERY directory failed (outage, or a hostile network blocking them) keep the last good
    // records until their own adverts expire, flagged stale, instead of showing an empty list. Nothing is added from a
    // failed fetch, so an attacker who blocks the directory can hide peers for at most one advert lifetime, never invent one.
    if (this.dirs.length > 0 && this.dirs.every((d) => errors[d] !== undefined)) {
      const kept = new Map<string, Peer>();
      for (const [id, p] of this.peers) if (p.advert_expires_unix > this.clock()) kept.set(id, { ...p, stale: true });
      this.peers = kept; this.lastRefreshUnix = this.clock(); this.lastErrors = errors;
      return;
    }
    const next = new Map<string, Peer>();
    for (const [id, a] of best) {
      if (id === this.selfId()) continue;
      const c = this.counts.get(id) ?? { ok: 0, fail: 0 }; this.counts.set(id, c);
      const ms = await this.probe(a);
      if (ms === null) c.fail++; else c.ok++;
      if (!this.firstSeen.has(id)) { if (this.firstSeen.size >= 5000) this.firstSeen.clear(); this.firstSeen.set(id, this.clock()); } // bounded (CWE-770)
      const n = c.ok + c.fail;
      next.set(id, { first_seen_unix: this.firstSeen.get(id)!, reliability: n >= 3 ? Math.round((c.ok / n) * 100) / 100 : null, stale: false, gateway_id: id, api: a.endpoints.api, region: a.summary.region, enrollment: a.enrollment, offers_public: a.offers_public, terms_url: a.terms_url,
        models: a.summary.models, nodes: a.summary.nodes, median_ms: ms, probe_ok: c.ok, probe_fail: c.fail, seen_unix: this.clock(), advert_expires_unix: a.expires_at });
    }
    this.peers = next; this.lastRefreshUnix = this.clock(); this.lastErrors = errors;
  }

  private async probe(a: Advert): Promise<number | null> {
    const key = Buffer.from(a.public_key, "base64"); const rtts: number[] = [];
    for (let i = 0; i < this.probes; i++) {
      const nonce = newNonce(); const t0 = performance.now();
      try {
        const body = await safeGet(a.endpoints.probe + "?nonce=" + nonce, 2048, this.allowPrivate, 5000);
        const rtt = performance.now() - t0;
        if (!verifyProbe(JSON.parse(body.toString("utf8")), nonce, key, a.gateway_id, this.clock())) return null;
        rtts.push(rtt);
      } catch { return null; }
    }
    rtts.sort((x, y) => x - y);
    return Math.round(rtts[Math.floor(rtts.length / 2)] * 10) / 10;
  }

  list(): Peer[] { return [...this.peers.values()].sort((a, b) => (a.median_ms ?? Infinity) - (b.median_ms ?? Infinity) || a.gateway_id.localeCompare(b.gateway_id)); }
  start(intervalSec = 300): void { void this.refresh().catch(() => {}); this.timer = setInterval(() => { void this.refresh().catch(() => {}); }, intervalSec * 1000); this.timer.unref(); }
  stop(): void { if (this.timer) clearInterval(this.timer); }
}
