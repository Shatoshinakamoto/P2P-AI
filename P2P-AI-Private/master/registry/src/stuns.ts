// File: master/registry/src/stuns.ts
// Purpose: P2P-AI-Stuns registration for the master registry (ADR-032 M6, phase 3). A STUN server (`p2preach
//   stun-serve`, packaged as P2P-AI-Stuns in phase 4) signs a short registration with its own key and posts it every
//   few minutes; the registry checks it, asks the server one STUN Binding request, and lists it only after a correct
//   answer. GET /v1/stuns serves the listed servers in a master-signed list (signed.ts).
// Inputs / trust boundaries: registration bodies from anyone on the internet (untrusted); DNS answers (untrusted); the
//   UDP answer of the probed server (untrusted, only checked, never stored).
// Security controls:
//   - Signed registration (Ed25519 over canonical JSON with prefix P2PSTUNS-REG-V1), short validity (at most 15
//     minutes), increasing seq per key: no forged or replayed entry (CWE-345, CWE-294, NIST SC-8).
//   - M6 "project first": unless REGISTRY_STUNS_OPEN=true only keys in the operator's allow-list may register
//     (deny by default, NIST AC-3); open entries are marked "volunteer" so apps can tell them apart.
//   - SSRF and reflection (CWE-918, CWE-406): the host is a plain name or IPv4 literal, every resolved address must be
//     public (addressBlocked from the public protocol), the probe is ONE 20-byte packet with a random transaction id,
//     at most one probe per target address per minute, and registrations are rate limited per source by the server.
//     So the registry can never be used to flood a host or to reach an internal one.
//   - Bounded state (CWE-770): record cap, per-source cap, expiry sweep.
//   - The STUN answer must carry our transaction id and the magic cookie (RFC 8489 §6); nothing from it is stored.
// Dependencies: node:dgram, node:dns, node:crypto (built-ins) and the public protocol helpers.

import { createSocket } from "node:dgram";
import { lookup } from "node:dns/promises";
import { randomBytes } from "node:crypto";
import { isIPv4 } from "node:net";
import { canonicalize, parseStrict, verifySig, b64decode, addressBlocked, GatewayKey } from "../../protocol/src/index.js";

export const REG_PREFIX = "P2PSTUNS-REG-V1\n";
/** Longest registration life (seconds) and the clock skew accepted on issued_at. */
export const MAX_REG_LIFETIME = 900;
export const MAX_SKEW = 300;
/** Probe pacing per resolved target address (ms), and how long a passed probe counts (s) before a refresh re-probes. */
export const PROBE_MIN_GAP_MS = 60_000;
export const PROBE_VALID_S = 600;
/** Most probe targets tracked for pacing at once (bounded memory, CWE-770); see register(). */
export const PROBE_TRACK_MAX = 4096;

export interface StunRegistration { v: 1; kind: "stuns_register"; public_key: string; host: string; port: number; seq: number; issued_at: number; expires_at: number }
/** What GET /v1/stuns lists. `operator` says who runs it: the project (allow-listed key) or a volunteer (open). */
export interface StunEntry { host: string; port: number; operator: "project" | "volunteer" }

/** A host name (RFC 1123 labels) or an IPv4 literal; no IPv6 literals, no ports, at most 253 characters. */
const HOST_RE = /^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export type RegError = "malformed" | "bad_sig" | "expired" | "stale_seq" | "not_allowed" | "bad_host" | "probe_failed" | "full" | "source_limit" | "probe_busy";

/**
 * Builds a signed registration body (used by keytool and the Stuns image's register loop).
 * @param key the Stuns server's key; @param host its public name or IPv4; @param port UDP port; @param seq must grow
 *   with every registration (the Stuns loop uses unix seconds); @param now unix seconds.
 * @returns the JSON text to POST to /v1/stuns/register.
 */
export function signRegistration(key: GatewayKey, host: string, port: number, seq: number, now: number): string {
  const reg = { v: 1, kind: "stuns_register", public_key: key.publicKey.toString("base64"), host: host.toLowerCase(), port, seq, issued_at: now, expires_at: now + MAX_REG_LIFETIME };
  return JSON.stringify({ ...reg, sig: key.sign(Buffer.from(REG_PREFIX + canonicalize(reg))).toString("base64") });
}

/**
 * Parses and verifies a registration body. Pure: no I/O.
 * @param text body (untrusted); @param now unix seconds.
 * @returns the registration, or why it was refused. SECURITY: strict parse, exact field set (CWE-20, CWE-694).
 */
export function verifyRegistration(text: string, now: number): { ok: true; reg: StunRegistration } | { ok: false; error: RegError } {
  let d: any;
  try { d = parseStrict(text, 2048); } catch { return { ok: false, error: "malformed" }; }
  const keys = d && typeof d === "object" && !Array.isArray(d) ? Object.keys(d).sort().join(",") : "";
  if (keys !== "expires_at,host,issued_at,kind,port,public_key,seq,sig,v" || d.v !== 1 || d.kind !== "stuns_register") return { ok: false, error: "malformed" };
  if (typeof d.host !== "string" || !Number.isInteger(d.port) || d.port < 1 || d.port > 65535 || !Number.isSafeInteger(d.seq) || d.seq < 0
    || !Number.isSafeInteger(d.issued_at) || !Number.isSafeInteger(d.expires_at)) return { ok: false, error: "malformed" };
  const pub = b64decode(d.public_key, 32), sig = b64decode(d.sig, 64);
  if (!pub || !sig) return { ok: false, error: "malformed" };
  const { sig: _s, ...reg } = d;
  if (!verifySig(pub, Buffer.from(REG_PREFIX + canonicalize(reg)), sig)) return { ok: false, error: "bad_sig" };
  if (Math.abs(now - d.issued_at) > MAX_SKEW || d.expires_at <= now || d.expires_at - d.issued_at > MAX_REG_LIFETIME) return { ok: false, error: "expired" };
  // SECURITY: lower case only, so one server cannot appear twice under two spellings; no IPv6 literal (fail closed).
  if (!HOST_RE.test(d.host) || (/^[0-9.]+$/.test(d.host) && !isIPv4(d.host))) return { ok: false, error: "bad_host" };
  return { ok: true, reg: reg as StunRegistration };
}

/**
 * Sends one STUN Binding request and waits for the matching success answer (RFC 8489).
 * @param address resolved IP (already checked public by the caller); @param port UDP port; @param timeoutMs wait.
 * @returns true when a Binding success with our transaction id arrived from that address and port.
 * SECURITY: one 20-byte packet (no amplification); answers from any other address, port or transaction are ignored.
 */
export function stunProbe(address: string, port: number, timeoutMs = 2000): Promise<boolean> {
  return new Promise((resolve) => {
    const sock = createSocket(isIPv4(address) ? "udp4" : "udp6");
    const tid = randomBytes(12); // SECURITY: CSPRNG transaction id, so a spoofed answer cannot be guessed (CWE-330)
    const req = Buffer.concat([Buffer.from([0x00, 0x01, 0x00, 0x00, 0x21, 0x12, 0xa4, 0x42]), tid]);
    let done = false;
    const finish = (v: boolean) => { if (done) return; done = true; clearTimeout(t); try { sock.close(); } catch { /* already closed */ } resolve(v); };
    const t = setTimeout(() => finish(false), timeoutMs);
    sock.on("error", () => finish(false));
    sock.on("message", (m, rinfo) => {
      if (rinfo.address !== address || rinfo.port !== port || m.length < 20) return;
      // Binding success (0x0101), length a multiple of 4 and inside the packet, magic cookie, our transaction id.
      const len = m.readUInt16BE(2);
      if (m.readUInt16BE(0) === 0x0101 && len % 4 === 0 && 20 + len <= m.length && m.readUInt32BE(4) === 0x2112a442 && m.subarray(8, 20).equals(tid)) finish(true);
    });
    sock.send(req, port, address, (err) => { if (err) finish(false); });
  });
}

/** Resolver and prober are injectable so tests run without the network. */
export interface StunsDeps { resolve(host: string): Promise<string[]>; probe(address: string, port: number): Promise<boolean>; nowMs(): number }
export const realDeps: StunsDeps = {
  resolve: async (h) => (await lookup(h, { all: true, verbatim: true })).map((a) => a.address),
  probe: (a, p) => stunProbe(a, p),
  nowMs: () => Date.now(),
};

interface Rec { reg: StunRegistration; operator: StunEntry["operator"]; source: string; probedAt: number }

/** The registry's STUN server records. */
export class StunsStore {
  private recs = new Map<string, Rec>(); // by public key
  private held = new Map<string, number>();
  private lastProbe = new Map<string, number>(); // target "addr:port" -> ms
  /**
   * @param opts.allowKeys project key allow-list (base64 public keys); @param opts.open accept other keys as volunteers;
   * @param opts.max record cap; @param opts.maxPerSource distinct keys per source address (0 = no limit);
   * @param opts.allowPrivate INSECURE — DEV ONLY: lets local test runs register loopback servers.
   */
  constructor(private opts: { allowKeys: Set<string>; open: boolean; max?: number; maxPerSource?: number; allowPrivate?: boolean }, private deps: StunsDeps = realDeps) {}

  /**
   * Handles one registration: verify, allow-list, resolve, probe, store.
   * @param text body; @param source caller address ("" = unknown); @param now unix seconds.
   */
  async register(text: string, source: string, now: number): Promise<{ ok: true } | { ok: false; error: RegError }> {
    const v = verifyRegistration(text, now);
    if (!v.ok) return v;
    const reg = v.reg;
    const project = this.opts.allowKeys.has(reg.public_key);
    if (!project && !this.opts.open) return { ok: false, error: "not_allowed" };
    this.sweep(now);
    const cur = this.recs.get(reg.public_key);
    if (cur && reg.seq <= cur.reg.seq) return { ok: false, error: "stale_seq" };
    if (!cur && this.recs.size >= (this.opts.max ?? 256)) return { ok: false, error: "full" };
    const per = this.opts.maxPerSource ?? 4;
    if (!cur && source && per > 0 && (this.held.get(source) ?? 0) >= per) return { ok: false, error: "source_limit" };
    const same = cur && cur.reg.host === reg.host && cur.reg.port === reg.port && now - cur.probedAt < PROBE_VALID_S;
    let probedAt = cur?.probedAt ?? 0;
    if (!same) {
      // SECURITY: every resolved address must be public; one blocked address refuses the whole answer (CWE-918, CWE-367).
      let addrs: string[];
      try { addrs = await this.deps.resolve(reg.host); } catch { return { ok: false, error: "bad_host" }; }
      if (addrs.length === 0 || (!this.opts.allowPrivate && addrs.some((a) => addressBlocked(a)))) return { ok: false, error: "bad_host" };
      const target = `${addrs[0]}:${reg.port}`;
      const last = this.lastProbe.get(target) ?? -Infinity;
      // SECURITY: at most one probe per target per minute, whoever asks (no reflection flood, CWE-406).
      if (this.deps.nowMs() - last < PROBE_MIN_GAP_MS) return { ok: false, error: "probe_busy" };
      // SECURITY (P7-S2, 2026-12-03, CWE-770, CWE-406): the pacing map is bounded, but it must never be flushed.
      // The old `clear()` at 4096 let anyone who registered 4096 distinct targets wipe every pacing record and
      // probe a victim again at once. Now entries older than the pacing gap are dropped first (they no longer pace
      // anything; Map order is insertion order, so the oldest come first), and if 4096 targets were really probed
      // inside one minute, new probes are refused (fail closed) until entries age out.
      if (this.lastProbe.size >= PROBE_TRACK_MAX) {
        const cutoff = this.deps.nowMs() - PROBE_MIN_GAP_MS;
        for (const [k, at] of this.lastProbe) { if (at > cutoff) break; this.lastProbe.delete(k); }
        if (this.lastProbe.size >= PROBE_TRACK_MAX) return { ok: false, error: "probe_busy" };
      }
      this.lastProbe.delete(target); // re-insert so the map stays ordered by probe time
      this.lastProbe.set(target, this.deps.nowMs());
      if (!(await this.deps.probe(addrs[0], reg.port))) return { ok: false, error: "probe_failed" };
      probedAt = now;
    }
    if (!cur && source) this.held.set(source, (this.held.get(source) ?? 0) + 1);
    this.recs.set(reg.public_key, { reg, operator: project ? "project" : "volunteer", source: cur ? cur.source : source, probedAt });
    return { ok: true };
  }

  /** @returns the listed servers at `now`: project servers first, then by host and port (stable order). */
  list(now: number): StunEntry[] {
    this.sweep(now);
    // One entry per host:port even when two keys name it; a project key wins over a volunteer one.
    const by = new Map<string, StunEntry>();
    for (const r of this.recs.values()) {
      const k = `${r.reg.host}:${r.reg.port}`;
      if (!by.has(k) || r.operator === "project") by.set(k, { host: r.reg.host, port: r.reg.port, operator: r.operator });
    }
    return [...by.values()]
      .sort((a, b) => (a.operator === b.operator ? 0 : a.operator === "project" ? -1 : 1) || (a.host < b.host ? -1 : a.host > b.host ? 1 : a.port - b.port));
  }

  private sweep(now: number): void {
    for (const [k, r] of this.recs) {
      if (now >= r.reg.expires_at) {
        this.recs.delete(k);
        const n = (this.held.get(r.source) ?? 0) - 1;
        if (n > 0) this.held.set(r.source, n); else this.held.delete(r.source);
      }
    }
  }
}
