// Mock Ollama and mock gateway for integration tests.
import http from "node:http";
import { createPrivateKey, generateKeyPairSync, randomBytes, sign, createPublicKey } from "node:crypto";
import { authBytes, envelopeBytes, verifySignature } from "../src/crypto.js";

type H = (req: http.IncomingMessage, res: http.ServerResponse, body: any) => void;

export class Srv {
  server: http.Server; url = "";
  constructor(h: H) {
    this.server = http.createServer((req, res) => {
      const ch: Buffer[] = [];
      req.on("data", (c) => ch.push(c));
      req.on("end", () => { const t = Buffer.concat(ch).toString(); h(req, res, t ? JSON.parse(t) : {}); });
    });
  }
  async start() { await new Promise<void>((r) => this.server.listen(0, "127.0.0.1", r)); this.url = `http://127.0.0.1:${(this.server.address() as any).port}`; return this; }
  async close() { this.server.closeAllConnections(); await new Promise((r) => this.server.close(r)); }
}
const reply = (res: http.ServerResponse, o: any, code = 200) => { const s = JSON.stringify(o); res.writeHead(code, { "Content-Type": "application/json" }); res.end(s); };
const nd = (res: http.ServerResponse, objs: any[]) => { res.writeHead(200, { "Content-Type": "application/x-ndjson" }); res.end(objs.map((o) => JSON.stringify(o) + "\n").join("")); };

export class MockOllama extends Srv {
  loaded = new Set<string>(); requests: [string, any][] = [];
  sizes: Record<string, number> = {}; // model name -> /api/tags size in bytes (default 1000)
  constructor(public installed: Record<string, string>) {
    super((req, res, b) => {
      if (req.method === "GET") {
        if (req.url === "/api/tags") return reply(res, { models: Object.entries(this.installed).map(([name, digest]) => ({ name, digest, size: this.sizes[name] ?? 1000 })) });
        if (req.url === "/api/ps") return reply(res, { models: [...this.loaded].map((n) => ({ name: n, digest: this.installed[n], size: 1000, size_vram: 500 })) });
        if (req.url === "/api/version") return reply(res, { version: "mock" });
        return reply(res, {}, 404);
      }
      this.requests.push([req.url!, b]);
      if (req.url === "/api/generate") {
        if (b.prompt === "") { if (b.keep_alive === 0) this.loaded.delete(b.model); else this.loaded.add(b.model); return reply(res, { done: true }); }
        const words = ("echo:" + b.prompt).split(" ");
        return nd(res, [...words.map((w: string) => ({ response: w + " ", done: false })), { response: "", done: true, eval_count: words.length }]);
      }
      if (req.url === "/api/chat") {
        if (b.tools) return nd(res, [{ message: { role: "assistant", content: "", tool_calls: [{ function: { name: b.tools[0].function.name, arguments: { x: 1 } } }] }, done: false }, { done: true, eval_count: 1 }]);
        return nd(res, [{ message: { content: "hi " }, done: false }, { message: { content: "there" }, done: false }, { done: true, eval_count: 2 }]);
      }
      if (req.url === "/api/pull") { this.installed[b.model] = "e".repeat(64); return reply(res, { status: "success" }); }
      reply(res, {}, 404);
    });
  }
}

export class MockGateway extends Srv {
  gatewayIdReply = "gw-1"; token: string | null = null; queue: any[] = []; heartbeats: any[] = []; events: Record<string, any[]> = {};
  results: Record<string, any> = {}; capabilities: any = null; authOk: boolean | null = null;
  private sn = Buffer.alloc(0); private cn = Buffer.alloc(0); private nodePub = Buffer.alloc(0);
  key; pub: Buffer; gatewayId = "gw-1";
  constructor() {
    super((req, res, b) => {
      const p = req.url!;
      if (p === "/v1/node/hello") { this.sn = randomBytes(32); this.cn = Buffer.from(b.client_nonce_hex, "hex"); this.nodePub = Buffer.from(b.identity.public_key_hex, "hex"); return reply(res, { gateway_id: this.gatewayIdReply, server_nonce_hex: this.sn.toString("hex") }); }
      if (p === "/v1/node/auth") {
        this.authOk = verifySignature(this.nodePub, authBytes(this.cn, this.sn, this.gatewayId), Buffer.from(b.signature_hex, "hex"));
        if (!this.authOk) return reply(res, {}, 401);
        this.token = randomBytes(16).toString("hex"); return reply(res, { session_token: this.token });
      }
      if (req.headers.authorization !== "Bearer " + this.token) return reply(res, {}, 401);
      if (p === "/v1/node/capabilities") { this.capabilities = b; return reply(res, {}); }
      if (p === "/v1/node/heartbeat") { this.heartbeats.push(b); const c = this.queue; this.queue = []; return reply(res, { commands: c }); }
      if (p === "/v1/node/events") { (this.events[b.job_id] ??= []).push(b.event); return reply(res, {}); }
      if (p === "/v1/node/command_result") { this.results[b.command_id] = b; return reply(res, {}); }
      reply(res, {}, 404);
    });
    const kp = generateKeyPairSync("ed25519");
    this.key = kp.privateKey;
    this.pub = Buffer.from(kp.publicKey.export({ format: "der", type: "spki" })).subarray(-32);
  }
  envelope(cmd: any, o: { issued?: number; expires?: number; key?: any; nonce?: Buffer; gatewayId?: string } = {}) {
    const now = Math.floor(Date.now() / 1000);
    const issued = o.issued ?? now, expires = o.expires ?? issued + 60, nonce = o.nonce ?? randomBytes(16);
    const payload = Buffer.from(JSON.stringify(cmd)); const gid = o.gatewayId ?? this.gatewayId;
    const sig = sign(null, envelopeBytes(gid, issued, expires, nonce, payload), o.key ?? this.key);
    return { payload_b64: payload.toString("base64"), signature_hex: sig.toString("hex"), gateway_id: gid, issued_at_unix: issued, expires_at_unix: expires, nonce_hex: nonce.toString("hex"), command_id: cmd.command_id };
  }
  send(cmd: any, o = {}) { this.queue.push(this.envelope(cmd, o)); }
}

export async function waitFor(cond: () => boolean, ms = 10000) { const end = Date.now() + ms; while (Date.now() < end) { if (cond()) return true; await new Promise((r) => setTimeout(r, 20)); } return false; }
export { generateKeyPairSync };
