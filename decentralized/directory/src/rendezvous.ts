// File: decentralized/directory/src/rendezvous.ts
// Purpose: the HTTPS reach rendezvous (ADR-026 phase 3b, docs/features/reach-rendezvous.md) on the discovery directory:
//   POST /v1/reach/register, GET /v1/reach/inbox, POST /v1/reach/answer, POST /v1/reach/connect. A public directory can
//   carry the hole-punch signaling for gateways behind NAT, as a fallback beside their relays (Pheonix, 2026-11-17:
//   "Both so there is fallbacks here"). Opt-in with DIRECTORY_REACH_RENDEZVOUS=on (main.ts).
//   The same protocol runs in P2P-AI-Nodes/Go/internal/reach/rendezvous.go (p2preach rendezvous, and the client side of
//   both agents) and P2P-AI-Gateways/Go/internal/gateway/reach_rendezvous.go; all three pass
//   decentralized/protocol/vectors/reach-rendezvous.json.
// Trust boundary: every request is untrusted. The rendezvous is not a trust anchor: answers are signed by the gateway
//   key and checked by the dialer; registrations are signed by the gateway key over its id, a fresh nonce, an expiry at
//   most 120 s ahead and this host's name.
// Security controls:
//   - CWE-290, CWE-294, CWE-345: signed, host-bound, short-lived, single-use registrations; the id must be the key's hash.
//   - CWE-208: 256-bit random tokens, compared in constant time (timingSafeEqual).
//   - CWE-639: a gateway can answer only offers made to it.
//   - CWE-406, CWE-918: a dialer's candidates are kept only when they are its own source address, or private.
//   - CWE-400, CWE-770, NIST SC-5: 4 KiB bodies with a read timeout, bounded registrations, 8 offers per gateway, one
//     long poll per gateway, a per-source connect budget, fixed waits, stale state swept on every request.
//   - CWE-20: every field is type-, pattern- and size-checked; unknown fields are refused (connect also takes the
//     optional phase 7 turn_cands, at most 2 public candidates, and turn_lend, P2P-AI PR 688).
//   - CWE-532: log lines carry gateway ids and outcomes, never addresses or tokens.
// Dependencies: node:crypto (Ed25519, randomBytes, timingSafeEqual), node:net (isIP); ../../protocol/src/keys.ts.
import { randomBytes, timingSafeEqual } from "node:crypto";
import { IncomingMessage, ServerResponse } from "node:http";
import { isIP } from "node:net";
import { b64decode, gatewayIdOf, verifySig } from "../../protocol/src/keys.js";
import { rateKey } from "./client_ip.js";

const REG_PREFIX = "P2PREACH-RV-REG-V1";
const MAX_BODY = 4096, MAX_ANSWER = 3072, TOKEN_TTL_S = 600, MAX_EXPIRY_S = 120, OFFERS_PER_GW = 8, MAX_CANDS = 8;
/** Most TURN relayed candidates a dialer may offer (same as the Go service's maxTurnCands, phase 7). */
const MAX_TURN_CANDS = 2;
const ID_RE = /^[0-9a-f]{40}$/, NONCE_RE = /^[0-9a-f]{64}$/, OFFER_RE = /^[0-9a-f]{32}$/, TOKEN_RE = /^[0-9a-f]{64}$/;

/** The exact byte string a gateway signs to register (shared vectors). */
export function rendezvousRegPayload(gatewayId: string, nonce: string, expiresAt: number, host: string): Buffer {
  return Buffer.from(`${REG_PREFIX}\n${gatewayId}\n${nonce}\n${expiresAt}\n${host}`, "utf8");
}

/** Parses an IPv4 address in dotted form into 4 bytes, or null (no leading zeros, so the text is canonical). */
function v4(s: string): number[] | null {
  const p = s.split(".");
  if (p.length !== 4) return null;
  const out: number[] = [];
  for (const x of p) { if (!/^(0|[1-9][0-9]{0,2})$/.test(x) || Number(x) > 255) return null; out.push(Number(x)); }
  return out;
}

type Addr = { text: string; v4?: number[]; v6?: string };

/**
 * Parses one candidate "ip:port" (IPv4) or "[ip6]:port" in canonical text only (the form Go's netip prints), so a
 * signature over the list has one meaning (CWE-347). IPv4-mapped IPv6 and zones are refused.
 */
function parseCand(s: string): { addr: Addr; port: number } | null {
  if (typeof s !== "string" || s.length > 64) return null;
  let host: string, portText: string;
  if (s.startsWith("[")) {
    const i = s.indexOf("]:");
    if (i < 0) return null;
    host = s.slice(1, i); portText = s.slice(i + 2);
    if (isIP(host) !== 6 || host.includes("%") || host.includes(".")) return null;
    // WHATWG serialization is RFC 5952 (lower case, longest zero run compressed), like Go's netip.
    let canon: string;
    try { canon = new URL(`http://[${host}]/`).hostname.slice(1, -1); } catch { return null; }
    if (canon !== host) return null;
  } else {
    const i = s.lastIndexOf(":");
    if (i < 0) return null;
    host = s.slice(0, i); portText = s.slice(i + 1);
    if (!v4(host)) return null;
  }
  if (!/^[1-9][0-9]{0,4}$/.test(portText) || Number(portText) > 65535) return null;
  const a = v4(host);
  return { addr: a ? { text: host, v4: a } : { text: host, v6: host }, port: Number(portText) };
}

function isLoopback(a: Addr): boolean { return a.v4 ? a.v4[0] === 127 : a.v6 === "::1"; }
/** A private (LAN) address: RFC 1918, CGNAT 100.64/10, unique local fc00::/7, or loopback. */
function isHostCand(a: Addr): boolean {
  if (a.v4) { const [x, y] = a.v4; return x === 10 || (x === 172 && y >= 16 && y < 32) || (x === 192 && y === 168) || (x === 100 && y >= 64 && y < 128) || x === 127; }
  return /^f[cd]/.test(a.v6!) || a.v6 === "::1";
}
/** Never a destination: unspecified, multicast, link-local; loopback only in tests. */
function candAllowed(a: Addr, allowLoopback: boolean): boolean {
  if (a.v4) { const [x, y] = a.v4; if (a.text === "0.0.0.0" || x >= 224 && x < 240 || (x === 169 && y === 254)) return false; }
  else if (a.v6 === "::" || /^ff/.test(a.v6!) || /^fe[89ab]/.test(a.v6!)) return false;
  return allowLoopback || !isLoopback(a);
}

/** The request's source address as a candidate address (IPv4-mapped forms are unmapped, as Go's Unmap). */
/** Most sources the connect budget tracks at once (bounded memory, CWE-770); see allowConnect. */
export const RATE_MAX_SOURCES = 10000;

function srcAddr(src: string): string {
  const s = src.startsWith("::ffff:") && v4(src.slice(7)) ? src.slice(7) : src;
  return s;
}

export type RendezvousOptions = {
  maxGateways?: number; connectPerMin?: number; pollWaitMs?: number; answerWaitMs?: number;
  /** The host[:port] registrations must sign; empty = the request's Host header (lower case). */
  host?: string;
  /** Tests only: loopback candidates. */
  allowLoopback?: boolean;
  now?: () => number; // milliseconds
  log?: (line: string) => void;
};

// turn_cands / turn_lend (ADR-026 phase 7, P2P-AI PR 688): optional, present only when the dialer sent them, so a
// gateway agent built before TURN sees the same offer bytes as before.
type Offer = { offer_id: string; nonce: string; cands: string[]; turn_cands?: string[]; turn_lend?: boolean };
type Gw = { token: string; expires: number; offers: Offer[]; waiter: ((o: Offer[]) => void) | null; pending: number };
type Pending = { gateway: string; deliver: ((answer: unknown) => void) | null };

function send(res: ServerResponse, code: number, body?: unknown): void {
  if (body === undefined) { res.writeHead(code, { "cache-control": "no-store" }); res.end(); return; }
  res.writeHead(code, { "content-type": "application/json", "x-content-type-options": "nosniff", "cache-control": "no-store" });
  res.end(JSON.stringify(body));
}
const err = (res: ServerResponse, code: number, e: string) => send(res, code, { error: e });

/** Reads a strict JSON object body: application/json, at most 4 KiB, 5 s read timeout; null on any problem. */
function readJson(req: IncomingMessage): Promise<Record<string, unknown> | null> {
  return new Promise((resolve) => {
    if (!String(req.headers["content-type"] ?? "").startsWith("application/json")) { resolve(null); req.resume(); return; }
    let size = 0, done = false; const chunks: Buffer[] = [];
    const finish = (v: Record<string, unknown> | null) => { if (!done) { done = true; resolve(v); } };
    req.setTimeout(5000, () => { finish(null); req.destroy(); });
    // Over the cap: answer 400 at once and drop the rest (nothing more is kept, CWE-400); the read timeout above ends
    // a sender that keeps going. Not destroying here lets a normal client read the 400 instead of a reset.
    req.on("data", (c: Buffer) => { size += c.length; if (size > MAX_BODY) finish(null); else if (!done) chunks.push(c); });
    req.on("error", () => finish(null));
    req.on("end", () => {
      try {
        const v = JSON.parse(Buffer.concat(chunks).toString("utf8"));
        finish(v && typeof v === "object" && !Array.isArray(v) ? v : null);
      } catch { finish(null); }
    });
  });
}

/** True when o has exactly the listed keys (unknown fields refused, CWE-20). */
function exactKeys(o: Record<string, unknown>, keys: string[]): boolean {
  const k = Object.keys(o);
  return k.length === keys.length && keys.every((x) => Object.prototype.hasOwnProperty.call(o, x));
}

/** True when o has every key in need, and any other key only from may (unknown fields still refused, CWE-20). */
function keysWithin(o: Record<string, unknown>, need: string[], may: string[]): boolean {
  const k = Object.keys(o);
  return need.every((x) => Object.prototype.hasOwnProperty.call(o, x)) && k.every((x) => need.includes(x) || may.includes(x));
}

/**
 * Checks a dialer's optional turn_cands (ADR-026 phase 7, as the Go service's keepTurnCands): an array of at most 2
 * canonical ip:port candidates, no duplicates, each a public address (loopback only in tests).
 * @param x the turn_cands value, or undefined when absent. @param allowLoopback tests only.
 * @returns the list (empty when absent) or null when anything is wrong.
 * SECURITY: a TURN relayed address is always public; private, loopback, link-local, multicast and unspecified targets
 * are refused so the gateway is never steered at a private network through a TURN server (R4, CWE-406, CWE-918).
 */
function turnCands(x: unknown, allowLoopback: boolean): string[] | null {
  if (x === undefined) return [];
  if (!Array.isArray(x) || x.length > MAX_TURN_CANDS) return null;
  const seen = new Set<string>();
  for (const c of x as unknown[]) {
    const p = typeof c === "string" ? parseCand(c) : null;
    if (!p || seen.has(c as string) || !candAllowed(p.addr, allowLoopback)) return null;
    if (isHostCand(p.addr) && !(allowLoopback && isLoopback(p.addr))) return null;
    seen.add(c as string);
  }
  return x as string[];
}

export class Rendezvous {
  private gws = new Map<string, Gw>();
  private tokens = new Map<string, string>();
  private pending = new Map<string, Pending>();
  private nonces = new Map<string, number>();
  private rate = new Map<string, number[]>();
  private o: Required<RendezvousOptions>;

  constructor(opts: RendezvousOptions = {}) {
    this.o = { maxGateways: 1024, connectPerMin: 30, pollWaitMs: 25000, answerWaitMs: 6000, host: "", allowLoopback: false,
      now: () => Date.now(), log: () => {}, ...opts };
  }

  /** Serves a /v1/reach/* request; returns false for any other path (the caller routes it). @param src source address. */
  handle(req: IncomingMessage, res: ServerResponse, src: string): boolean {
    const path = (req.url ?? "").split("?")[0];
    if (!path.startsWith("/v1/reach/")) return false;
    this.sweep();
    const m = req.method;
    const run = (p: Promise<void>) => { p.catch(() => { if (!res.headersSent) err(res, 500, "internal"); }); };
    if (m === "POST" && path === "/v1/reach/register") run(this.register(req, res));
    else if (m === "GET" && path === "/v1/reach/inbox") this.inbox(req, res);
    else if (m === "POST" && path === "/v1/reach/answer") run(this.answer(req, res));
    else if (m === "POST" && path === "/v1/reach/connect") run(this.connect(req, res, src));
    else { req.resume(); err(res, 404, "not_found"); }
    return true;
  }

  /** Drops expired registrations and nonces (bounded state, CWE-770). */
  private sweep(): void {
    const now = this.o.now();
    for (const [id, g] of this.gws) if (now > g.expires) { this.tokens.delete(g.token); this.gws.delete(id); g.waiter?.([]); }
    for (const [n, exp] of this.nonces) if (now > exp) this.nonces.delete(n);
  }

  private async register(req: IncomingMessage, res: ServerResponse): Promise<void> {
    const b = await readJson(req);
    if (!b || !exactKeys(b, ["v", "gateway_id", "public_key", "nonce", "expires_at", "sig"]) || b.v !== 1 ||
      typeof b.gateway_id !== "string" || !ID_RE.test(b.gateway_id) || typeof b.nonce !== "string" || !NONCE_RE.test(b.nonce) ||
      typeof b.public_key !== "string" || typeof b.sig !== "string" || !Number.isSafeInteger(b.expires_at)) return err(res, 400, "bad_request");
    const id = b.gateway_id, nonce = b.nonce, exp = b.expires_at as number, now = this.o.now();
    // SECURITY: a short, future expiry bounds how long a captured registration could be replayed (CWE-294).
    if (exp * 1000 <= now || exp * 1000 - now > MAX_EXPIRY_S * 1000) return err(res, 400, "bad_expiry");
    // Go's base64 decoder accepts only canonical padding too; b64decode refuses any other encoding.
    const pub = b64decode(b.public_key, 32), sig = b64decode(b.sig, 64);
    if (!pub || !sig || gatewayIdOf(pub) !== id) return err(res, 400, "bad_request");
    const host = this.o.host || String(req.headers.host ?? "").toLowerCase();
    // SECURITY: the signature names this rendezvous's host, so it is useless at another one (CWE-290).
    if (!verifySig(pub, rendezvousRegPayload(id, nonce, exp, host), sig)) {
      this.o.log(`reach rendezvous kind=register gateway=${id} outcome=refused:signature`);
      return err(res, 401, "bad_signature");
    }
    if (this.nonces.has(nonce)) return err(res, 409, "replay");
    const old = this.gws.get(id);
    if (!old && this.gws.size >= this.o.maxGateways) {
      this.o.log(`reach rendezvous kind=register gateway=${id} outcome=refused:full`);
      return err(res, 503, "full");
    }
    this.nonces.set(nonce, exp * 1000);
    const token = randomBytes(32).toString("hex");
    const g: Gw = { token, expires: now + TOKEN_TTL_S * 1000, offers: old?.offers ?? [], waiter: null, pending: old?.pending ?? 0 };
    if (old) { this.tokens.delete(old.token); old.waiter?.([]); } // a new registration ends the old token and poll
    this.gws.set(id, g); this.tokens.set(token, id);
    this.o.log(`reach rendezvous kind=register gateway=${id} outcome=ok`);
    send(res, 200, { token, expires_in: TOKEN_TTL_S, poll_s: Math.round(this.o.pollWaitMs / 1000) });
  }

  /** The gateway of the bearer token, or null. SECURITY: constant-time compare of the stored token (CWE-208). */
  private gatewayOf(req: IncomingMessage): { id: string; g: Gw } | null {
    const h = String(req.headers.authorization ?? "");
    if (!h.startsWith("Bearer ")) return null;
    const tok = h.slice(7);
    if (!TOKEN_RE.test(tok)) return null;
    const id = this.tokens.get(tok);
    const g = id ? this.gws.get(id) : undefined;
    if (!id || !g || !timingSafeEqual(Buffer.from(g.token), Buffer.from(tok))) return null;
    return { id, g };
  }

  private inbox(req: IncomingMessage, res: ServerResponse): void {
    req.resume();
    const who = this.gatewayOf(req);
    if (!who) return err(res, 401, "unknown_token");
    const { id, g } = who;
    // One long poll per gateway: a new one ends the old one (CWE-400).
    g.waiter?.([]);
    g.waiter = null;
    const reply = (offers: Offer[]) => {
      if (res.headersSent || res.destroyed) return;
      if (offers.length === 0) return send(res, 204);
      this.o.log(`reach rendezvous kind=inbox gateway=${id} offers=${offers.length}`);
      send(res, 200, { offers });
    };
    if (g.offers.length > 0) return reply(g.offers.splice(0, OFFERS_PER_GW));
    const timer = setTimeout(() => { if (g.waiter === w) g.waiter = null; reply([]); }, this.o.pollWaitMs);
    const w = (offers: Offer[]) => { clearTimeout(timer); if (g.waiter === w) g.waiter = null; reply(offers); };
    g.waiter = w;
    res.on("close", () => { clearTimeout(timer); if (g.waiter === w) g.waiter = null; });
  }

  private async answer(req: IncomingMessage, res: ServerResponse): Promise<void> {
    const who = this.gatewayOf(req);
    const b = await readJson(req);
    if (!who) return err(res, 401, "unknown_token");
    const a = b?.answer;
    if (!b || !exactKeys(b, ["offer_id", "answer"]) || typeof b.offer_id !== "string" || !OFFER_RE.test(b.offer_id) ||
      !a || typeof a !== "object" || Array.isArray(a) || JSON.stringify(a).length > MAX_ANSWER) return err(res, 400, "bad_request");
    const p = this.pending.get(b.offer_id);
    // SECURITY: a gateway can answer only offers made to it (CWE-639).
    if (!p || p.gateway !== who.id) return err(res, 404, "unknown_offer");
    if (!p.deliver) return err(res, 409, "answered");
    const d = p.deliver; p.deliver = null; d(a);
    send(res, 204);
  }

  /** The per-source budget for connect requests (sliding minute); bounded map (CWE-770). */
  private allowConnect(src: string): boolean {
    const now = this.o.now();
    // SECURITY (P7-S3, 2026-12-03, CWE-770, NIST SC-5): an IPv6 /64 counts as one source (rateKey), and a full map is
    // never cleared. The old `clear()` at 10,000 sources let one client with fresh addresses reset every budget at once.
    // Now sources whose last request is over a minute old are dropped first (the map is kept ordered by last use), and
    // if it is still full the least recently used source loses its budget, never everyone's.
    const key = rateKey(src);
    const keep = (this.rate.get(key) ?? []).filter((t) => now - t < 60000);
    this.rate.delete(key); // re-inserted below: Map order is then least recently used first
    if (this.rate.size >= RATE_MAX_SOURCES) {
      for (const [k, ts] of this.rate) { if (now - ts[ts.length - 1] < 60000) break; this.rate.delete(k); }
      if (this.rate.size >= RATE_MAX_SOURCES) { const lru = this.rate.keys().next().value; if (lru !== undefined) this.rate.delete(lru); }
    }
    if (keep.length >= this.o.connectPerMin) { this.rate.set(key, keep); return false; }
    keep.push(now); this.rate.set(key, keep);
    return true;
  }

  private async connect(req: IncomingMessage, res: ServerResponse, srcRaw: string): Promise<void> {
    const src = srcAddr(srcRaw);
    if (!this.allowConnect(src)) { req.resume(); return err(res, 429, "rate_limited"); }
    const b = await readJson(req);
    // turn_cands and turn_lend are optional (phase 7); any other extra field is still refused (CWE-20).
    if (!b || !keysWithin(b, ["v", "gateway_id", "nonce", "cands"], ["turn_cands", "turn_lend"]) || b.v !== 1 || typeof b.gateway_id !== "string" ||
      !ID_RE.test(b.gateway_id) || typeof b.nonce !== "string" || !NONCE_RE.test(b.nonce) || !Array.isArray(b.cands) ||
      b.cands.length === 0 || b.cands.length > MAX_CANDS) return err(res, 400, "bad_request");
    if (b.turn_lend !== undefined && typeof b.turn_lend !== "boolean") return err(res, 400, "bad_request");
    const id = b.gateway_id;
    // SECURITY: relayed candidates pass only the TURN rules (at most 2, canonical, public: R4, CWE-406).
    const tc = turnCands(b.turn_cands, this.o.allowLoopback);
    if (tc === null) {
      this.o.log(`reach rendezvous kind=connect gateway=${id} outcome=refused:turn_candidates`);
      return err(res, 400, "bad_candidates");
    }
    const seen = new Set<string>(), kept: string[] = [];
    for (const c of b.cands as unknown[]) {
      const p = typeof c === "string" ? parseCand(c) : null;
      if (!p || seen.has(c as string) || !candAllowed(p.addr, this.o.allowLoopback)) return err(res, 400, "bad_request");
      seen.add(c as string);
      // SECURITY: only the dialer's own source address, or private ones (R4, CWE-406, CWE-918).
      if (p.addr.text === src || (isHostCand(p.addr) && !isLoopback(p.addr))) kept.push(c as string);
    }
    if (kept.length === 0) {
      this.o.log(`reach rendezvous kind=connect gateway=${id} outcome=refused:candidates`);
      return err(res, 400, "bad_candidates");
    }
    const g = this.gws.get(id);
    if (!g || g.pending >= OFFERS_PER_GW) {
      this.o.log(`reach rendezvous kind=connect gateway=${id} outcome=refused:no_gateway_or_busy`);
      return err(res, 404, "no_gateway");
    }
    if (g.offers.length >= OFFERS_PER_GW) return err(res, 503, "busy");
    const offerId = randomBytes(16).toString("hex");
    g.pending++;
    const answer = await new Promise<unknown>((resolve) => {
      const timer = setTimeout(() => resolve(null), this.o.answerWaitMs);
      const p: Pending = { gateway: id, deliver: (a) => { clearTimeout(timer); resolve(a); } };
      this.pending.set(offerId, p);
      res.on("close", () => { clearTimeout(timer); resolve(undefined); });
      const offer: Offer = { offer_id: offerId, nonce: b.nonce as string, cands: kept };
      // Omitted when unused, as the Go service's omitempty fields, so older gateway agents see unchanged offers.
      if (tc.length > 0) offer.turn_cands = tc;
      if (b.turn_lend === true) offer.turn_lend = true;
      if (g.waiter) g.waiter([offer]); else g.offers.push(offer);
    });
    this.pending.delete(offerId);
    if (g.pending > 0) g.pending--;
    if (answer === undefined) return; // the dialer went away
    if (answer === null) {
      this.o.log(`reach rendezvous kind=connect gateway=${id} outcome=failed:timeout`);
      return err(res, 504, "timeout");
    }
    this.o.log(`reach rendezvous kind=connect gateway=${id} outcome=ok`);
    send(res, 200, { answer });
  }
}

/** Checks a DIRECTORY_REACH_RENDEZVOUS_HOST value: a lower-case DNS name with an optional :port, not a relay name. */
export function validRendezvousHost(h: string): boolean {
  const m = /^([a-z0-9.-]{1,253})(?::([1-9][0-9]{0,4}))?$/.exec(h);
  if (!m || (m[2] && Number(m[2]) > 65535) || m[1].endsWith(".reach.p2p-ai.invalid")) return false;
  return m[1].split(".").every((l) => l.length > 0 && l.length <= 63 && !l.startsWith("-") && !l.endsWith("-"));
}
