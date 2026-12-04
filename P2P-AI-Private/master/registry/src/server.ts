// File: master/registry/src/server.ts (copied from P2P-AI decentralized/directory/src/server.ts, see master/SOURCE.md)
// Purpose: HTTP front of the master registry: POST /v1/adverts, GET /v1/adverts, GET /healthz, (opt-in, ADR-026
//   phase 3b) the reach rendezvous /v1/reach/* (rendezvous.ts), and, added for the master (ADR-032 phase 3):
//   POST /v1/stuns/register (stuns.ts), GET /v1/stuns and GET /v1/gateways (master-signed lists, signed.ts).
// Trust boundary: every request is from an untrusted party. Controls: body cap 4 KiB and read timeout (CWE-400),
//   per-source token bucket (NIST SC-5), content-type check, no cookies, no CORS, no outbound requests (CWE-918),
//   generic errors with a machine code only, the advertisement text is never logged (CWE-532), nosniff header.
import { createServer, IncomingMessage, Server, ServerResponse } from "node:http";
import { createServer as createTlsServer } from "node:https";
import { createHash } from "node:crypto";
import { Store } from "./store.js";
import { Rendezvous } from "./rendezvous.js";
import { clientIp, ClientIpHeader, rateKey, TrustedProxies } from "./client_ip.js";
import { StunsStore } from "./stuns.js";
import { ListSigner } from "./signed.js";

const MAX_BODY = 4096;

/** Token bucket per source address: `rate` requests per minute, burst `rate`. Bounded map (CWE-770). */
export class Limiter {
  private b = new Map<string, { t: number; at: number }>();
  constructor(private rate: number, private maxKeys = 10000) {}
  allow(key: string, nowMs: number): boolean {
    let e = this.b.get(key);
    if (!e) {
      // SECURITY: bounded memory (CWE-770). When full, drop the OLDEST key (Map keeps insertion order) instead of clearing
      // the whole map: a flood of new sources then only refreshes the least recently created buckets, it no longer
      // resets every client's limit at once (finding P7-S1, docs/brainstorm/12).
      if (this.b.size >= this.maxKeys) { const oldest = this.b.keys().next().value; if (oldest !== undefined) this.b.delete(oldest); }
      e = { t: this.rate, at: nowMs }; this.b.set(key, e);
    }
    e.t = Math.min(this.rate, e.t + ((nowMs - e.at) / 60000) * this.rate); e.at = nowMs;
    if (e.t < 1) return false;
    e.t -= 1; return true;
  }
}

/**
 * Reads a JSON body of at most MAX_BODY bytes within 5 s, then calls `then` with its text.
 * SECURITY: size cap and read timeout against slow or huge bodies (CWE-400).
 */
function readBody(req: IncomingMessage, res: ServerResponse, then: (text: string) => void): void {
  let size = 0; const chunks: Buffer[] = []; let done = false;
  req.setTimeout(5000, () => { if (!done) { done = true; send(res, 408, { error: "timeout" }); req.destroy(); } });
  req.on("data", (c: Buffer) => {
    size += c.length;
    if (size > MAX_BODY && !done) { done = true; send(res, 413, { error: "too_large" }); req.destroy(); return; }
    chunks.push(c);
  });
  req.on("end", () => { if (done) return; done = true; then(Buffer.concat(chunks).toString("utf8")); });
}

function send(res: ServerResponse, code: number, body: unknown, extra: Record<string, string> = {}): void {
  const text = JSON.stringify(body);
  res.writeHead(code, { "content-type": "application/json", "x-content-type-options": "nosniff", "cache-control": "no-store", ...extra });
  res.end(text);
}

/**
 * Builds the server. @param opts.now clock (seconds) for tests; @param opts.trusted proxies whose forwarded client address
 * is believed (client_ip.ts; null or absent = always the TCP peer); @param opts.clientIpHeader where they put it; @param opts.tls PEM certificate and key to serve HTTPS directly (TLS 1.2 minimum, NIST SC-8), else plain HTTP for a
 * TLS-terminating reverse proxy; @param opts.rendezvous serve the reach rendezvous on /v1/reach/* (off when absent).
 */
export function makeServer(store: Store, opts: { ratePerMin?: number; now?: () => number; trusted?: TrustedProxies | null; clientIpHeader?: ClientIpHeader; tls?: { cert: Buffer; key: Buffer }; rendezvous?: Rendezvous; stuns?: StunsStore; signer?: ListSigner } = {}): Server {
  const now = opts.now ?? (() => Math.floor(Date.now() / 1000));
  const lim = new Limiter(opts.ratePerMin ?? 60);
  const handler = (req: IncomingMessage, res: ServerResponse) => {
    // SECURITY: the forwarded address is believed only from a trusted proxy peer, read right to left (client_ip.ts,
    // CWE-348); it feeds the limiter, the per-source caps and the rendezvous' own-address check.
    const src = clientIp(req.socket.remoteAddress, req.headers, opts.trusted ?? null, opts.clientIpHeader);
    // SECURITY: limits and per-source caps count an IPv6 /64 as one source (rateKey, P7-S3, CWE-770); the
    // rendezvous still gets the full address for its own-address check.
    const key = rateKey(src);
    if (!lim.allow(key, Date.now())) return send(res, 429, { error: "rate_limited" }, { "retry-after": "60" });
    // SECURITY: after the per-source limiter (NIST SC-5); the rendezvous adds its own limits (rendezvous.ts).
    if (opts.rendezvous && opts.rendezvous.handle(req, res, src)) return;
    const path = (req.url ?? "").split("?")[0];
    if (req.method === "GET" && path === "/healthz") return send(res, 200, { ok: true });
    if (req.method === "GET" && path === "/v1/adverts") {
      const list = store.list(now());
      const etag = '"' + createHash("sha256").update(list.join("\n")).digest("hex").slice(0, 32) + '"';
      if (req.headers["if-none-match"] === etag) { res.writeHead(304, { etag }); return res.end(); }
      // Records are signed strings; the client verifies each one itself and never trusts this list (T5).
      return send(res, 200, { adverts: list }, { etag });
    }
    // ADR-032: master-signed lists. Without an online key they are not served (503), never served unsigned (CWE-345).
    if (req.method === "GET" && (path === "/v1/stuns" || path === "/v1/gateways")) {
      if (!opts.signer || (path === "/v1/stuns" && !opts.stuns)) return send(res, 503, { error: "not_configured" });
      const t = now();
      const doc = path === "/v1/stuns" ? opts.signer.sign("stuns_list", opts.stuns!.list(t), t) : opts.signer.sign("gateways_list", store.list(t), t);
      return send(res, 200, doc, { "cache-control": "public, max-age=60" });
    }
    if (req.method === "POST" && path === "/v1/stuns/register") {
      if (!opts.stuns) return send(res, 404, { error: "not_found" });
      if (!String(req.headers["content-type"] ?? "").startsWith("application/json")) return send(res, 415, { error: "bad_content_type" });
      return readBody(req, res, (text) => {
        opts.stuns!.register(text, key, now()).then((r) => {
          if (r.ok) return send(res, 200, { ok: true });
          // 409 replayed seq, 403 key not allowed, 422 probe failed, 429 limits, 507 full, 400 otherwise.
          const code = r.error === "stale_seq" ? 409 : r.error === "not_allowed" ? 403 : r.error === "probe_failed" ? 422
            : r.error === "source_limit" || r.error === "probe_busy" ? 429 : r.error === "full" ? 507 : 400;
          return send(res, code, { error: r.error });
        }, () => send(res, 500, { error: "internal" })); // SECURITY: no internals in the answer (CWE-209)
      });
    }
    if (req.method === "POST" && path === "/v1/adverts") {
      if (!String(req.headers["content-type"] ?? "").startsWith("application/json")) return send(res, 415, { error: "bad_content_type" });
      let size = 0; const chunks: Buffer[] = []; let done = false;
      req.setTimeout(5000, () => { if (!done) { done = true; send(res, 408, { error: "timeout" }); req.destroy(); } });
      req.on("data", (c: Buffer) => {
        size += c.length;
        if (size > MAX_BODY && !done) { done = true; send(res, 413, { error: "too_large" }); req.destroy(); return; }
        chunks.push(c);
      });
      req.on("end", () => {
        if (done) return; done = true;
        const r = store.publish(Buffer.concat(chunks).toString("utf8"), now(), key);
        if (r.ok) return send(res, 200, { ok: true, gateway_id: r.id });
        // 409 for a replayed seq so a publisher knows to increase it; 507 when full; 400 otherwise.
        return send(res, r.error === "stale_seq" ? 409 : r.error === "full" ? 507 : r.error === "source_limit" ? 429 : 400, { error: r.error });
      });
      return;
    }
    return send(res, 404, { error: "not_found" });
  };
  // SECURITY: TLS 1.2 is the floor (NIST SP 800-52r2); node's default cipher list, no client certificates.
  return opts.tls ? createTlsServer({ cert: opts.tls.cert, key: opts.tls.key, minVersion: "TLSv1.2" }, handler) : createServer(handler);
}
