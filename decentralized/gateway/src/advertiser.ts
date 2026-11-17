// File: decentralized/gateway/src/advertiser.ts
// Purpose: this gateway's discovery identity and publisher (ADR-021 phase 1c, TypeScript side): loads or creates the
//   Ed25519 discovery key, builds and signs the advertisement with the shared protocol library, and POSTs it to the
//   directories the operator listed. Also answers the signed latency probe.
// Inputs: the base gateway's registry (node counts and model names only), DecentralizedConfig. Outputs: HTTPS POSTs.
// Security controls:
//   - key file is created owner-only (0600, flag wx) and refused when group/other can read it on POSIX (CWE-732);
//   - only coarse numbers and model names leave the gateway, never node ids, endpoints or addresses (CWE-200);
//   - directories are POSTed with redirects refused, a short timeout and the connect-time address check of the shared
//     library (connectLookup: a directory name that resolves, or later rebinds, to a private address is refused);
//     answers are never used or logged (CWE-918, CWE-367, CWE-532);
//   - the advert is signed by the shared library, so Go, TypeScript and the directory agree byte for byte (CWE-347).
// Dependencies: p2p-decentralized-protocol (same repo), node:fs, node:http and node:https.
import { existsSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { randomBytes } from "node:crypto";
import http from "node:http";
import https from "node:https";
import { GatewayKey, signAdvert, answerProbe, connectLookup, type Advert, type ProbeReply } from "p2p-decentralized-protocol";
import type { Registry } from "p2p-gateway/core";
import type { DecentralizedConfig } from "./config.js";

export const ADVERT_TTL_S = 3600;

/** Loads the 32-byte seed (64 hex chars) from keyFile, or creates it. @throws Error on an unsafe or malformed file. */
export function loadOrCreateKey(path: string): GatewayKey {
  if (!existsSync(path)) {
    // SECURITY: wx = fail if it exists (no overwrite race), 0600 = owner only (CWE-732, CWE-367).
    writeFileSync(path, randomBytes(32).toString("hex") + "\n", { flag: "wx", mode: 0o600 });
  }
  const st = statSync(path);
  if (!st.isFile()) throw new Error("discovery key file must be a regular file");
  if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error("discovery key file must not be readable by group or others");
  const hex = readFileSync(path, "utf8").trim();
  if (!/^[0-9a-f]{64}$/.test(hex)) throw new Error("discovery key file must hold 64 hex characters"); // never echo the content
  return new GatewayKey(Buffer.from(hex, "hex"));
}

/**
 * POSTs a JSON body and resolves with the status code only (the answer is drained, never read).
 * Security: no redirects are followed (node:http never does), the socket is not pooled (agent: false) and connects only
 * to an address connectLookup allowed (CWE-918, CWE-367, CWE-601); 10 s timeout (CWE-400).
 */
function postStatus(url: string, body: string, allowPrivate: boolean): Promise<number> {
  return new Promise((resolve, reject) => {
    const u = new URL(url);
    const lib = u.protocol === "https:" ? https : http;
    const data = Buffer.from(body);
    const req = lib.request(u, { method: "POST", agent: false, lookup: connectLookup(allowPrivate), timeout: 10000,
      headers: { "Content-Type": "application/json", "Content-Length": data.length } }, (res) => { res.resume(); resolve(res.statusCode ?? 0); });
    req.on("timeout", () => req.destroy(new Error("timeout")));
    req.on("error", reject);
    req.end(data);
  });
}

export interface DirectoryState { url: string; lastStatus: number; lastAttemptUnix: number; lastOkUnix: number }

export class Advertiser {
  readonly key: GatewayKey;
  readonly dirs: DirectoryState[];
  private lastSeq = 0;
  private timer?: NodeJS.Timeout;
  constructor(private cfg: DecentralizedConfig, private registry: Registry, private identity: { nodeGatewayId: string; nodePublicKeyHex: string },
    private allowPrivate = false, private clock: () => number = () => Math.floor(Date.now() / 1000)) {
    this.key = loadOrCreateKey(cfg.keyFile);
    this.dirs = cfg.directories.map((url) => ({ url: url.replace(/\/+$/, ""), lastStatus: 0, lastAttemptUnix: 0, lastOkUnix: 0 }));
  }

  /** Coarse summary: model names and node counts per trust level. Offline nodes are not counted. */
  summary(): Advert["summary"] {
    const models = new Set<string>(); const nodes = { private: 0, trusted: 0, public: 0 };
    for (const n of this.registry.nodes.values()) {
      if (!this.registry.online(n)) continue;
      nodes[n.trust]++;
      for (const m of n.models) models.add(m);
    }
    return { models: [...models].sort().slice(0, 64).map((m) => m.slice(0, 128)), nodes, region: this.cfg.region };
  }

  /** Signs a fresh advertisement. The sequence is the issue time, raised above the last one within the same second. */
  advertText(): string {
    const now = this.clock();
    const seq = Math.max(now, this.lastSeq + 1); this.lastSeq = seq;
    const base = this.cfg.publicUrl.replace(/\/+$/, "");
    return signAdvert(this.key, {
      endpoints: { api: base + "/", attach: this.cfg.attachUrl.replace(/\/+$/, "") + "/", probe: base + "/v1/probe" },
      seq, issued_at: now, expires_at: now + ADVERT_TTL_S,
      node_gateway_id: this.identity.nodeGatewayId, node_public_key: this.identity.nodePublicKeyHex,
      enrollment: "closed", offers_public: false, hub_url: "", hub_public_key: "",
      summary: this.summary(), terms_url: this.cfg.termsUrl, contact: this.cfg.contact,
    }, this.allowPrivate);
  }

  /** POSTs one fresh advertisement to every directory. Only status codes are kept. */
  async publishOnce(): Promise<void> {
    let text: string;
    try { text = this.advertText(); } catch { console.error("discovery: advertisement not published (invalid settings)"); return; }
    await Promise.all(this.dirs.map(async (d) => {
      d.lastAttemptUnix = this.clock(); d.lastStatus = 0;
      try {
        // SECURITY: no redirects and the connect-time address check, so a directory cannot steer the POST to an
        // internal host, by a redirect or by rebinding its name (CWE-918, CWE-601, CWE-367).
        const status = await postStatus(d.url + "/v1/adverts", text, this.allowPrivate);
        d.lastStatus = status;
        if (status >= 200 && status < 300) d.lastOkUnix = this.clock();
      } catch { /* status stays 0 */ }
    }));
  }

  start(): void {
    void this.publishOnce();
    this.timer = setInterval(() => { void this.publishOnce(); }, this.cfg.intervalSec * 1000);
    this.timer.unref();
  }
  stop(): void { if (this.timer) clearInterval(this.timer); }

  probe(nonce: string): ProbeReply | null { return answerProbe(this.key, nonce, this.clock()); }

  /** Admin view: id, settings summary and the last result per directory (no advert text, no key material). */
  status(): Record<string, unknown> {
    return { enabled: true, gateway_id: this.key.id, public_key: this.key.publicKey.toString("base64"), interval_sec: this.cfg.intervalSec,
      public_url: this.cfg.publicUrl, directories: this.dirs.map((d) => ({ url: d.url, last_status: d.lastStatus, last_attempt_unix: d.lastAttemptUnix, last_ok_unix: d.lastOkUnix })) };
  }
}
