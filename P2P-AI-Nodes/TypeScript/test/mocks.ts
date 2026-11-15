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
/** NDJSON with a pause after every line (a slow model), stopping when the client goes away. */
const ndSlow = async (res: http.ServerResponse, objs: any[], delayS: number) => {
  res.writeHead(200, { "Content-Type": "application/x-ndjson" });
  for (const o of objs) { if (res.destroyed || res.writableEnded) return; res.write(JSON.stringify(o) + "\n"); await new Promise((r) => setTimeout(r, delayS * 1000)); }
  res.end();
};

export class MockOllama extends Srv {
  loaded = new Set<string>(); requests: [string, any][] = [];
  sizes: Record<string, number> = {}; // model name -> /api/tags size in bytes (default 1000)
  chunkDelay = 0; // seconds between /api/generate chunks
  hang = 0; // seconds before /api/generate answers at all
  // NODE-SPEC 4.1 tests: a streamed /api/pull sends pullEvents (null = just success) with pullDelay seconds between
  // them. Like Ollama, the model (with /api/tags size pullSize, 0 = 1000) is installed just before the "success" line,
  // so a stream the node closes earlier installs nothing. { __raw: text } sends text as a line that is not JSON.
  pullEvents: any[] | null = null; pullDelay = 0; pullSize = 0;
  timings: Record<string, unknown> = {}; // added to the final /api/generate chunk (Ollama's backend timings; NODE-SPEC 3.3 tests)
  // /api/embed (NODE-SPEC 3.2 embed tests): by default vector i is [len(input_i), 0.5, -1] padded to `dimensions` and
  // prompt_eval_count is the number of inputs; embedReply replaces the answer, embedStatus != 0 fails with that status.
  embedReply: any = null; embedStatus = 0;
  // /api/show (NODE-SPEC 3.2 model_info tests): a llama-like record with parts the node must drop (modelfile, template,
  // licence, tokenizer data, a path in details); showReply replaces it, showStatus != 0 fails with that status.
  showReply: any = null; showStatus = 0;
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
        const objs = [...words.map((w: string) => ({ response: w + " ", done: false })), { response: "", done: true, eval_count: words.length, ...this.timings }];
        if (this.hang || this.chunkDelay) { void (async () => { if (this.hang) await new Promise((r) => setTimeout(r, this.hang * 1000)); if (!res.destroyed) await ndSlow(res, objs, this.chunkDelay); })(); return; }
        return nd(res, objs);
      }
      if (req.url === "/api/chat") {
        if (b.tools) return nd(res, [{ message: { role: "assistant", content: "", tool_calls: [{ function: { name: b.tools[0].function.name, arguments: { x: 1 } } }] }, done: false }, { done: true, eval_count: 1 }]);
        return nd(res, [{ message: { content: "hi " }, done: false }, { message: { content: "there" }, done: false }, { done: true, eval_count: 2 }]);
      }
      if (req.url === "/api/show") {
        if (this.showStatus) return reply(res, { error: "backend failure" }, this.showStatus);
        if (this.showReply !== null) return reply(res, this.showReply);
        return reply(res, { modelfile: "FROM /home/user/.ollama/blobs/x", template: "{{ .Prompt }}", parameters: "stop x", license: "text",
          details: { format: "gguf", family: "llama", families: ["llama"], parameter_size: "1.2B", quantization_level: "Q8_0", parent_model: "/tmp/x" },
          model_info: { "general.architecture": "llama", "general.parameter_count": 1235814432, "llama.context_length": 131072,
            "llama.embedding_length": 2048, "tokenizer.ggml.tokens": ["a", "b"], "general.basename": "<b>x</b>" },
          capabilities: ["completion", "tools", "admin"] });
      }
      if (req.url === "/api/embed") {
        if (this.embedStatus) return reply(res, { error: "backend failure" }, this.embedStatus);
        if (this.embedReply !== null) return reply(res, this.embedReply);
        const dims = b.dimensions ?? 3;
        return reply(res, { embeddings: b.input.map((x: string) => [x.length, 0.5, -1, ...Array(Math.max(0, dims - 3)).fill(0)]), prompt_eval_count: b.input.length });
      }
      if (req.url === "/api/delete") { delete this.installed[b.model]; delete this.sizes[b.model]; return reply(res, {}); }
      if (req.url === "/api/pull") {
        if (b.stream !== true) { this.installed[b.model] = "e".repeat(64); return reply(res, { status: "success" }); }
        void this.pullNd(res, b.model); return;
      }
      reply(res, {}, 404);
    });
  }
  private async pullNd(res: http.ServerResponse, name: string) {
    res.writeHead(200, { "Content-Type": "application/x-ndjson" });
    for (const ev of this.pullEvents ?? [{ status: "success" }]) {
      if (res.destroyed || res.writableEnded) return; // the node closed the stream: the download stops
      if (ev.status === "success") { this.installed[name] = "e".repeat(64); if (this.pullSize) this.sizes[name] = this.pullSize; }
      res.write(typeof ev.__raw === "string" ? ev.__raw + "\n" : JSON.stringify(ev) + "\n");
      await new Promise((r) => setTimeout(r, this.pullDelay * 1000));
    }
    res.end();
  }
}

export class MockGateway extends Srv {
  gatewayIdReply = "gw-1"; token: string | null = null; queue: any[] = []; heartbeats: any[] = []; events: Record<string, any[]> = {};
  /** Instant pickup: hold heartbeats that carry wait_ms for holdDelayMs and answer held: true. */
  hold = false; holdDelayMs = 0;
  results: Record<string, any> = {}; capabilities: any = null; authOk: boolean | null = null;
  // NODE-SPEC 11 retry tests: answer the next N terminal events / command results with failStatus.
  failTerminal = 0; failResults = 0; failStatus = 503; terminalAttempts: Record<string, number> = {}; resultAttempts: Record<string, number> = {};
  // Run inputs by reference (GET /v1/node/files/{id}): files by id, the one grant that may read them, statuses to
  // answer first (each once, with Retry-After 1), and every authorised request as [file id, grant header].
  files: Record<string, Buffer> = {}; fileGrant = ""; fileStatus: number[] = []; fileRequests: [string, string][] = [];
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
      if (p.startsWith("/v1/node/files/")) {
        const fid = p.slice("/v1/node/files/".length), grant = String(req.headers["x-p2p-grant"] ?? "");
        this.fileRequests.push([fid, grant]);
        const st = this.fileStatus.shift();
        if (st) { res.writeHead(st, { "Retry-After": "1" }); return res.end(); }
        if (grant !== this.fileGrant) return reply(res, {}, 403);
        if (!(fid in this.files)) return reply(res, {}, 404);
        res.writeHead(200, { "Content-Type": "application/octet-stream" }); return res.end(this.files[fid]);
      }
      if (p === "/v1/node/heartbeat") {
        // Instant pickup (NODE-SPEC 4, test/instant_pickup.test.ts): with hold set, a heartbeat that asks for wait_ms
        // is answered with held: true after holdDelayMs, as a gateway that holds heartbeats does.
        this.heartbeats.push(b);
        const held = this.hold && Number.isInteger(b.wait_ms) && b.wait_ms > 0;
        const answer = () => {
          if (res.destroyed) return; // the node gave up on the held request (shutdown)
          const c = this.queue; this.queue = [];
          reply(res, held ? { commands: c, held: true } : { commands: c });
        };
        if (held && this.holdDelayMs > 0) { setTimeout(answer, this.holdDelayMs).unref(); return; }
        return answer();
      }
      if (p === "/v1/node/events") {
        if (b.event?.type === "completed" || b.event?.type === "error") {
          this.terminalAttempts[b.job_id] = (this.terminalAttempts[b.job_id] ?? 0) + 1;
          if (this.failTerminal > 0) { this.failTerminal--; return reply(res, {}, this.failStatus); }
        }
        (this.events[b.job_id] ??= []).push(b.event); return reply(res, {});
      }
      if (p === "/v1/node/command_result") {
        this.resultAttempts[b.command_id] = (this.resultAttempts[b.command_id] ?? 0) + 1;
        if (this.failResults > 0) { this.failResults--; return reply(res, {}, this.failStatus); }
        this.results[b.command_id] = b; return reply(res, {});
      }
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
