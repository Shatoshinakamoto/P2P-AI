// File: decentralized/directory/src/server.ts
// Purpose: HTTP front of the discovery directory: POST /v1/adverts, GET /v1/adverts, GET /healthz, and (opt-in, ADR-026
//   phase 3b) the reach rendezvous /v1/reach/* (rendezvous.ts).
// Trust boundary: every request is from an untrusted party. Controls: body cap 4 KiB and read timeout (CWE-400),
//   per-source token bucket (NIST SC-5), content-type check, no cookies, no CORS, no outbound requests (CWE-918),
//   generic errors with a machine code only, the advertisement text is never logged (CWE-532), nosniff header.
import { createServer, IncomingMessage, Server, ServerResponse } from "node:http";
import { createServer as createTlsServer } from "node:https";
import { createHash } from "node:crypto";
import { Store } from "./store.js";
import { Rendezvous } from "./rendezvous.js";

const MAX_BODY = 4096;

/** Token bucket per source address: `rate` requests per minute, burst `rate`. Bounded map (CWE-770). */
export class Limiter {
  private b = new Map<string, { t: number; at: number }>();
  constructor(private rate: number, private maxKeys = 10000) {}
  allow(key: string, nowMs: number): boolean {
    let e = this.b.get(key);
    if (!e) {
      if (this.b.size >= this.maxKeys) this.b.clear(); // SECURITY: bounded memory; a flood only resets limits, never grows state
      e = { t: this.rate, at: nowMs }; this.b.set(key, e);
    }
    e.t = Math.min(this.rate, e.t + ((nowMs - e.at) / 60000) * this.rate); e.at = nowMs;
    if (e.t < 1) return false;
    e.t -= 1; return true;
  }
}

function send(res: ServerResponse, code: number, body: unknown, extra: Record<string, string> = {}): void {
  const text = JSON.stringify(body);
  res.writeHead(code, { "content-type": "application/json", "x-content-type-options": "nosniff", "cache-control": "no-store", ...extra });
  res.end(text);
}

/**
 * Builds the server. @param opts.now clock (seconds) for tests; @param opts.trustProxy use X-Forwarded-For only behind a proxy
 * you run; @param opts.tls PEM certificate and key to serve HTTPS directly (TLS 1.2 minimum, NIST SC-8), else plain HTTP for a
 * TLS-terminating reverse proxy; @param opts.rendezvous serve the reach rendezvous on /v1/reach/* (off when absent).
 */
export function makeServer(store: Store, opts: { ratePerMin?: number; now?: () => number; trustProxy?: boolean; tls?: { cert: Buffer; key: Buffer }; rendezvous?: Rendezvous } = {}): Server {
  const now = opts.now ?? (() => Math.floor(Date.now() / 1000));
  const lim = new Limiter(opts.ratePerMin ?? 60);
  const handler = (req: IncomingMessage, res: ServerResponse) => {
    const src = (opts.trustProxy ? String(req.headers["x-forwarded-for"] ?? "").split(",")[0].trim() : "") || req.socket.remoteAddress || "?";
    if (!lim.allow(src, Date.now())) return send(res, 429, { error: "rate_limited" }, { "retry-after": "60" });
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
        const r = store.publish(Buffer.concat(chunks).toString("utf8"), now(), src);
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
