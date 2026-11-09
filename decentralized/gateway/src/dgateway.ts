// File: decentralized/gateway/src/dgateway.ts
// Purpose: the maintainer's main gateway (ADR-021 phase 4a): the proven TypeScript gateway (P2P-AI-Gateways/TypeScript,
//   which passes the shared conformance suite) plus the decentralized layer. This class only ADDS routes; every route
//   of the base gateway is handled by it unchanged, so conformance results carry over.
// Added routes (all off with 404 unless discovery is on):
//   GET /v1/probe?nonce=<32 hex>   signed latency probe, unauthenticated by design (answers a fixed form only)
//   GET /v1/admin/decentralized    admin: discovery status (key id, directories, last results)
// Security controls: deny by default (404 when off), admin routes use the base gateway's auth and lockout (CWE-306,
//   CWE-307), probe input is validated before signing (CWE-20) and rate limited by the base gateway's per-IP limiter.
import type http from "node:http";
import { Gateway, ApiError, type Ctx } from "p2p-gateway";
import type { Config } from "p2p-gateway/config";
import { Advertiser } from "./advertiser.js";
import { type DecentralizedConfig, defaultDConfig } from "./config.js";
import { ProjectStore } from "./projects.js";
import { isProjectPath, projectRoute } from "./project_routes.js";

export class DecentralizedGateway extends Gateway {
  advertiser?: Advertiser;
  projects?: ProjectStore;
  constructor(cfg: Config, public dcfg: DecentralizedConfig = defaultDConfig(), allowPrivate = false, clock?: () => number) {
    super(cfg);
    if (dcfg.projectsDir) this.projects = new ProjectStore(dcfg.projectsDir);
    if (dcfg.advertise) {
      // The HTTP-registration node port has no signed attach identity yet: the advert names this gateway's discovery id
      // and key so the fields are well formed; nodes learn the enrollment token from the operator (enrollment is closed).
      this.advertiser = new Advertiser(dcfg, this.registry, { nodeGatewayId: "pending", nodePublicKeyHex: "00".repeat(32) }, allowPrivate, clock);
      const k = this.advertiser.key;
      (this.advertiser as unknown as { identity: { nodeGatewayId: string; nodePublicKeyHex: string } }).identity = { nodeGatewayId: k.id, nodePublicKeyHex: k.publicKey.toString("hex") };
    }
  }

  override async listen(port?: number, host?: string): Promise<number> {
    const p = await super.listen(port, host);
    this.advertiser?.start();
    return p;
  }
  override async close(): Promise<void> {
    this.advertiser?.stop();
    return super.close();
  }

  override async handle(req: http.IncomingMessage, res: http.ServerResponse): Promise<void> {
    const url = new URL(req.url ?? "/", "http://x");
    if (isProjectPath(url.pathname)) return this.guarded(req, res, url, (c) => projectRoute(this, this.projects, c));
    if (req.method === "GET" && (url.pathname === "/v1/probe" || url.pathname === "/v1/admin/decentralized")) {
      return this.guarded(req, res, url, (c) => this.decentralizedRoute(c));
    }
    const revoke = this.projects && req.method === "DELETE" ? /^\/v1\/admin\/keys\/([^/]+)$/.exec(url.pathname) : null;
    await super.handle(req, res);
    // Right to erasure: when the operator deletes a key and the base gateway accepted it, the key's projects go too (NIST SI-12).
    if (revoke && res.statusCode === 200) { try { this.projects!.purgeOwner(decodeURIComponent(revoke[1])); } catch { /* malformed id: nothing to purge */ } }
  }

  /** Runs a decentralized route behind the base gateway's lockout and per-IP limiter, with its error answer format. */
  private async guarded(req: http.IncomingMessage, res: http.ServerResponse, url: URL, fn: (c: Ctx) => void | Promise<void>): Promise<void> {
    const ip = req.socket.remoteAddress ?? "?";
    const c: Ctx = { ip, req, res, url };
    try {
      const lock = this.fails.lockedFor(ip);
      if (lock > 0) throw new ApiError(429, "too many failed authentication attempts", "locked_out", lock);
      const [ok, ra] = this.ipLimit.allow(ip);
      if (!ok) throw new ApiError(429, "rate limit exceeded", "rate_limit_exceeded", ra);
      await fn(c);
    } catch (e) {
      if (e instanceof ApiError) this.send(res, e.status, { error: { message: e.message, type: e.code, code: e.code } }, e.retryAfter ? { "Retry-After": String(Math.max(1, Math.ceil(e.retryAfter))) } : {});
      else { console.error("unhandled error", e); this.send(res, 500, { error: { message: "internal error", type: "internal", code: "internal" } }); }
    }
  }

  private decentralizedRoute(c: Ctx): void {
    if (!this.advertiser) throw new ApiError(404, "not found", "not_found"); // deny by default
    if (c.url.pathname === "/v1/probe") {
      const r = this.advertiser.probe(c.url.searchParams.get("nonce") ?? "");
      if (!r) throw new ApiError(400, "nonce must be 32 lowercase hex characters", "invalid_request");
      this.send(c.res, 200, r);
      return;
    }
    this.auth(c, true); // admin only
    this.send(c.res, 200, this.advertiser.status());
  }
}
