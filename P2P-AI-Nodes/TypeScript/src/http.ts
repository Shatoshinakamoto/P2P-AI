// HTTP client with optional mTLS / SHA-256 certificate pin; size-capped responses (CWE-770); NDJSON streaming.
// Optional `lookup` (NODE-SPEC 10.1): a resolver filter that only returns policy-allowed addresses, used for the
// provider-Ollama client so it cannot be pointed at metadata or remote hosts (CWE-918).
import http from "node:http";
import https from "node:https";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import type { Config } from "./config.js";

const MAX_RESPONSE = 64 * 1024 * 1024;

export class HttpError extends Error { constructor(public status: number, public body = "") { super(`http ${status}`); } }

export class Http {
  private u: URL;
  private agentOpts: https.RequestOptions = {};
  private pin: string;
  /** @param lookup optional `net` lookup function (see netpolicy.policyLookup); undefined = system resolver. */
  constructor(base: string, tls?: Config["tls"], private timeoutMs = 30000, private lookup?: any) {
    this.u = new URL(base);
    if (this.u.protocol !== "http:" && this.u.protocol !== "https:") throw new Error("invalid url");
    this.pin = (tls?.pin_sha256 ?? "").toLowerCase().replace(/:/g, "");
    if (this.u.protocol === "https:") {
      if (tls?.ca_file) this.agentOpts.ca = readFileSync(tls.ca_file);
      if (tls?.client_cert_file) { this.agentOpts.cert = readFileSync(tls.client_cert_file); this.agentOpts.key = readFileSync(tls.client_key_file || tls.client_cert_file); }
      this.agentOpts.minVersion = "TLSv1.2"; // SECURITY: TLS verification stays on (CWE-295)
    }
  }

  private open(method: string, path: string, body: any, headers: Record<string, string>): Promise<http.IncomingMessage> {
    return new Promise((resolve, reject) => {
      const data = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
      const mod = this.u.protocol === "https:" ? https : http;
      const req = mod.request({
        hostname: this.u.hostname, port: this.u.port || undefined, method, path: this.u.pathname.replace(/\/$/, "") + path,
        headers: { "Content-Type": "application/json", Accept: "application/json", ...(data ? { "Content-Length": String(data.length) } : {}), ...headers },
        timeout: this.timeoutMs, ...this.agentOpts,
        // SECURITY: the socket connects only to addresses returned by the policy lookup (CWE-918, CWE-367).
        ...(this.lookup ? { lookup: this.lookup, agent: false } : {}),
      }, resolve);
      req.on("socket", (s: any) => {
        if (this.pin && this.u.protocol === "https:") s.on("secureConnect", () => {
          const raw = s.getPeerCertificate().raw as Buffer;
          if (createHash("sha256").update(raw).digest("hex") !== this.pin) req.destroy(new Error("certificate pin mismatch"));
        });
      });
      req.on("timeout", () => req.destroy(new Error("timeout")));
      req.on("error", reject);
      req.end(data);
    });
  }

  async json(method: string, path: string, body?: any, headers: Record<string, string> = {}): Promise<any> {
    const res = await this.open(method, path, body, headers);
    const chunks: Buffer[] = []; let n = 0;
    for await (const c of res) { n += c.length; if (n > MAX_RESPONSE) { res.destroy(); throw new HttpError(502, "response too large"); } chunks.push(c); }
    const text = Buffer.concat(chunks).toString("utf8");
    if ((res.statusCode ?? 0) >= 300) throw new HttpError(res.statusCode ?? 0, text.slice(0, 512));
    return text.trim() ? JSON.parse(text) : {};
  }

  async *streamLines(method: string, path: string, body?: any): AsyncGenerator<any> {
    const res = await this.open(method, path, body, {});
    if ((res.statusCode ?? 0) >= 300) throw new HttpError(res.statusCode ?? 0);
    let buf = "";
    try {
      for await (const c of res) {
        buf += c.toString("utf8");
        if (buf.length > MAX_RESPONSE) throw new HttpError(502, "line too large");
        let i: number;
        while ((i = buf.indexOf("\n")) >= 0) { const line = buf.slice(0, i).trim(); buf = buf.slice(i + 1); if (line) yield JSON.parse(line); }
      }
      if (buf.trim()) yield JSON.parse(buf);
    } finally {
      // Runs on normal end, on error and when the caller stops early (output-token cap, cancel): free the socket.
      res.destroy();
    }
  }
}
