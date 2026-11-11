// Tests for the model catalog, completions, embeddings, show, ps and pull routes and the option bounds
// (src/api_routes.ts, src/options.ts). The same behaviour as the Go gateway's api_routes_test.go / options_test.go.
//
// Security cases covered:
//   - per-key model allow-list: a refused model is missing from every list and answers 404, like an unknown one
//     (OWASP API5, CWE-639, CWE-204); invalid lists are refused at creation and skipped when loaded (fail closed);
//   - stale or failing nodes leave the catalog at once (routing would not use them);
//   - trust levels: the catalog and embeddings use only nodes at or above the required level, no fallback;
//   - embeddings: node calls are HMAC-signed, node vectors are validated, bounded inputs (CWE-20, CWE-345, CWE-770);
//   - /api/show never returns modelfile or license (CWE-200);
//   - /api/pull: admin only, one at a time, a digest mismatch keeps the model out of routing (NIST AC-6, CWE-494);
//   - generation options type- and range-checked, output always capped (CWE-20, CWE-770).
// No network beyond loopback.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { createHash, createHmac } from "node:crypto";
import { gunzipSync } from "node:zlib";
import { defaultConfig, validateConfig, Config } from "../src/config.js";
import { KeyStore, mayUse, validModelScope } from "../src/core.js";
import { capOutput, checkOptions } from "../src/options.js";
import { Gateway } from "../src/server.js";

const ADMIN = "admin-key-0123456789abcdef", ENROLL = "enroll-token-0123456789", SIGN = "sign-key-for-tests";
const DIGEST = "a".repeat(64);

function readJson(req: http.IncomingMessage): Promise<{ raw: Buffer; body: any }> {
  return new Promise((resolve) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => {
      let raw = Buffer.concat(chunks);
      if (req.headers["content-encoding"] === "gzip") raw = gunzipSync(raw);
      let body: any = null; try { body = JSON.parse(raw.toString() || "null"); } catch { /* not JSON */ }
      resolve({ raw, body });
    });
  });
}
const json = (res: http.ServerResponse, status: number, body: unknown) => { res.writeHead(status, { "Content-Type": "application/json" }); res.end(JSON.stringify(body)); };
const signed = (req: http.IncomingMessage, raw: Buffer): boolean =>
  createHmac("sha256", SIGN).update(`${req.headers["x-p2p-timestamp"]}.${req.headers["x-p2p-nonce"]}.${createHash("sha256").update(raw).digest("hex")}`).digest("hex") === req.headers["x-p2p-signature"];

/** A contributor node: /api/chat (stream or not) and /api/embed. embed: ok | none (404) | bad (one vector short) | fail (500). */
class MockNode {
  server!: http.Server; badSig = 0; lastChat: any = null; embeds: any[] = []; embedHeaders: any[] = [];
  constructor(public name: string, public embed = "ok") {}
  async start(): Promise<string> {
    this.server = http.createServer(async (req, res) => {
      const { raw, body } = await readJson(req);
      if (!signed(req, raw) || req.headers["authorization"]) { this.badSig++; return json(res, 401, {}); }
      if (req.url === "/api/embed") {
        if (this.embed === "none") return json(res, 404, { error: "not found" });
        if (this.embed === "fail") return json(res, 500, {});
        this.embeds.push(body); this.embedHeaders.push(req.headers);
        const n = body.input.length - (this.embed === "bad" ? 1 : 0);
        return json(res, 200, { model: body.model, embeddings: Array.from({ length: n }, (_, i) => [0.5, -1, i]), prompt_eval_count: 7 });
      }
      this.lastChat = body;
      const text = `${this.name}:${body.messages[body.messages.length - 1].content}`;
      if (body.stream) {
        res.writeHead(200, { "Content-Type": "application/x-ndjson" });
        for (const w of text.split(" ")) res.write(JSON.stringify({ message: { role: "assistant", content: w + " " }, done: false }) + "\n");
        return res.end(JSON.stringify({ message: { role: "assistant", content: "" }, done: true, done_reason: "stop", prompt_eval_count: 10, eval_count: 5 }) + "\n");
      }
      json(res, 200, { message: { role: "assistant", content: text }, done: true, done_reason: "stop", prompt_eval_count: 10, eval_count: 5 });
    });
    await new Promise<void>((r) => this.server.listen(0, "127.0.0.1", r));
    return `http://127.0.0.1:${(this.server.address() as any).port}`;
  }
  stop(): Promise<void> { this.server.closeAllConnections(); return new Promise((r) => this.server.close(() => r())); }
}

/** The gateway's own Ollama: tags with digests, show, pull, delete. */
class MockOllama {
  server!: http.Server; models = new Map<string, string>([["local:1b", DIGEST]]); pulls: any[] = []; deletes: string[] = [];
  pullDigest = DIGEST; deleteFails = false; tagsFail = false;
  async start(): Promise<string> {
    this.server = http.createServer(async (req, res) => {
      const { body } = await readJson(req);
      if (req.url === "/api/tags" && this.tagsFail) return json(res, 500, {});
      if (req.url === "/api/tags") return json(res, 200, { models: [...this.models].map(([name, digest]) => ({ name, model: name, digest })) });
      if (req.url === "/api/show") {
        if (!this.models.has(body?.model)) return json(res, 404, { error: "not found" });
        return json(res, 200, { modelfile: "FROM /root/.ollama/models/blobs/sha256-secret", license: "LICENSE TEXT", parameters: "stop <eos>",
          template: "{{ .Prompt }}", details: { family: "llama" }, model_info: { "general.architecture": "llama" }, capabilities: ["completion"] });
      }
      if (req.url === "/api/pull") { this.pulls.push(body); this.models.set(body.model, this.pullDigest); return json(res, 200, { status: "success" }); }
      if (req.url === "/api/delete") {
        this.deletes.push(body.model);
        if (this.deleteFails) return json(res, 500, {});
        this.models.delete(body.model); res.writeHead(200); return res.end();
      }
      json(res, 404, {});
    });
    await new Promise<void>((r) => this.server.listen(0, "127.0.0.1", r));
    return `http://127.0.0.1:${(this.server.address() as any).port}`;
  }
  stop(): Promise<void> { this.server.closeAllConnections(); return new Promise((r) => this.server.close(() => r())); }
}

interface Env { gw: Gateway; base: string; nodes: MockNode[]; ollama: MockOllama; }
async function setup(over: Partial<Config> = {}): Promise<Env> {
  const ollama = new MockOllama(); const ourl = await ollama.start();
  const cfg: Config = { ...defaultConfig(), adminKey: ADMIN, enrollToken: ENROLL, signingKey: SIGN, listen: "127.0.0.1:0", ipRateRps: 1000,
    ipRateBurst: 1000, keyRateRps: 1000, keyRateBurst: 1000, ollamaUrl: ourl, localVramGb: 8, rebalanceIntervalSec: 3600, ...over };
  validateConfig(cfg);
  const gw = new Gateway(cfg); const port = await gw.listen(0, "127.0.0.1");
  return { gw, base: `http://127.0.0.1:${port}`, nodes: [], ollama };
}
async function done(e: Env): Promise<void> { await e.gw.close(); await Promise.all([...e.nodes.map((n) => n.stop()), e.ollama.stop()]); }
async function call(e: Env, method: string, p: string, key: string | null, body?: unknown, headers: Record<string, string> = {}) {
  const h: Record<string, string> = { ...headers };
  if (key) h["Authorization"] = "Bearer " + key;
  if (body !== undefined) h["Content-Type"] = "application/json";
  const r = await fetch(e.base + p, { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await r.text(); let j: any = null; try { j = JSON.parse(text); } catch { /* sse */ }
  return { status: r.status, json: j, text, headers: r.headers };
}
async function addNode(e: Env, name: string, models: string[], embed = "ok", vram = 24): Promise<MockNode> {
  const n = new MockNode(name, embed); const ep = await n.start(); e.nodes.push(n);
  const r = await call(e, "POST", "/v1/nodes/register", ENROLL, { name, kind: "gpu", vram_gb: vram, ram_gb: 64, cpu_cores: 8, endpoint: ep, models });
  assert.equal(r.status, 201, r.text);
  return n;
}
async function key(e: Env, models?: unknown): Promise<any> {
  const r = await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "u", ...(models !== undefined ? { models } : {}) });
  assert.equal(r.status, 201, r.text);
  return r.json;
}
const ids = async (e: Env, k = ADMIN): Promise<string[]> => (await call(e, "GET", "/v1/models", k)).json.data.map((m: any) => m.id);
const nodeNamed = (e: Env, name: string) => [...e.gw.registry.nodes.values()].find((n) => n.name === name)!;

// ---------------------------------------------------------------- requirements (capability records: Go only)
test("requirements find no peer here: chat 503, filtered model list empty, null is plain", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", ["mock:7b"]);
    const req = { languages: ["python>=3.12"] };
    const msgs = [{ role: "user", content: "hi" }];
    for (const [p, b] of [["/v1/chat/completions", { model: "mock:7b", messages: msgs }],
      ["/api/chat", { model: "mock:7b", messages: msgs, stream: false }],
      ["/api/generate", { model: "mock:7b", prompt: "hi", stream: false }]] as [string, any][]) {
      const r = await call(e, "POST", p, ADMIN, { ...b, requirements: req });
      assert.equal(r.status, 503, p); assert.match(r.text, /capability records/, p);
      assert.equal((await call(e, "POST", p, ADMIN, { ...b, requirements: null })).status, 200, p);
    }
    const l = await call(e, "GET", "/v1/models?requirements=" + encodeURIComponent(JSON.stringify(req)), ADMIN);
    assert.equal(l.status, 200); assert.deepEqual(l.json.data, []);
    assert.ok((await ids(e)).includes("mock:7b"));
  } finally { await done(e); }
});

// ---------------------------------------------------------------- catalog
test("catalog is filtered by the key's allow-list; refused = unknown", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", ["mock:7b", "big:70b"]); // big:70b needs 43 GB, more than this node has
    assert.deepEqual(await ids(e), ["local:1b", "mock:7b"]);
    const scoped = await key(e, ["mock*"]);
    assert.deepEqual(scoped.models, ["mock*"]);
    assert.deepEqual(await ids(e, scoped.key), ["mock:7b"]);
    assert.deepEqual((await call(e, "GET", "/api/tags", scoped.key)).json.models.map((m: any) => m.name), ["mock:7b"]);
    const one = await call(e, "GET", "/v1/models/mock:7b", scoped.key);
    assert.equal(one.status, 200); assert.equal(one.json.p2p.providers, 1);
    for (const p of ["/v1/models/local:1b", "/v1/models/nope:1b"]) {
      const r = await call(e, "GET", p, scoped.key);
      assert.equal(r.status, 404); assert.equal(r.json.error.code, "model_not_found");
    }
    assert.equal((await call(e, "POST", "/v1/chat/completions", scoped.key, { model: "local:1b", messages: [{ role: "user", content: "hi" }] })).status, 404);
    assert.equal((await call(e, "POST", "/api/show", scoped.key, { model: "local:1b" })).status, 404);
    assert.equal((await call(e, "GET", "/v1/models", "wrong")).status, 401);
    for (const bad of [["bad model"], "mock:7b", [1], Array(65).fill("x"), ["\nx"]]) {
      assert.equal((await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "u", models: bad })).status, 400, JSON.stringify(bad));
    }
  } finally { await done(e); }
});

test("allow-list helpers and fail-closed state loading", () => {
  assert.equal(validModelScope(["*", "llama3*", "hf.co/org/x:Q4_K_M"]), null);
  const u = { id: "k1", name: "u", role: "user" as const, hash: "h", monthlyCap: null, rps: null, minTrust: "trusted" as const, models: ["llama3.2:1b"] };
  assert.ok(mayUse(u, "llama3.2:1b")); assert.ok(!mayUse(u, "llama3.2:3b"));
  assert.ok(mayUse({ ...u, models: ["m"] }, "m:latest"));
  assert.ok(mayUse({ ...u, role: "admin", models: ["x"] }, "y"));
  assert.ok(!mayUse(undefined, "x"));
  const dir = mkdtempSync(path.join(tmpdir(), "gw-")); const file = path.join(dir, "state.json");
  const ks = new KeyStore(ADMIN, 1000, file);
  const [good, goodSecret] = ks.create("good", "user", null, null, undefined, ["mock:7b"]);
  const [bad, badSecret] = ks.create("bad", "user", null, null, undefined, ["mock:7b"]);
  ks.save();
  const d = JSON.parse(readFileSync(file, "utf8"));
  for (const k of d.keys) if (k.id === bad.id) k.models = "not-a-list";
  writeFileSync(file, JSON.stringify(d));
  const again = new KeyStore(ADMIN, 1000, file);
  assert.deepEqual(again.authenticate(goodSecret)?.models, ["mock:7b"]);
  assert.equal(good.id, again.authenticate(goodSecret)?.id);
  assert.equal(again.authenticate(badSecret), undefined); // SECURITY: a malformed list must not mean "every model"
});

test("stale and failing nodes leave the catalog; the local Ollama recovers; ETag", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", ["mock:7b"]); const n = nodeNamed(e, "n1");
    assert.ok((await ids(e)).includes("mock:7b"));
    n.lastSeen -= e.gw.cfg.heartbeatTimeoutSec + 1; // missed heartbeats
    assert.ok(!(await ids(e)).includes("mock:7b"));
    n.lastSeen += e.gw.cfg.heartbeatTimeoutSec + 1; n.failures = 3;
    assert.ok(!(await ids(e)).includes("mock:7b"));
    n.failures = 0;
    assert.ok((await call(e, "GET", "/api/ps", ADMIN)).json.models.some((m: any) => m.name === "mock:7b"));
    const local = [...e.gw.registry.nodes.values()].find((x) => x.isStatic)!;
    local.failures = 3; assert.ok(!(await ids(e)).includes("local:1b"));
    await e.gw.refreshLocal(); assert.equal(local.failures, 0); assert.ok((await ids(e)).includes("local:1b"));
    const r = await call(e, "GET", "/v1/models", ADMIN); const tag = r.headers.get("etag")!;
    assert.equal(r.headers.get("cache-control"), "private, no-cache"); assert.match(r.headers.get("vary") ?? "", /Authorization/);
    assert.equal((await call(e, "GET", "/v1/models", ADMIN, undefined, { "If-None-Match": tag })).status, 304);
    n.models = ["mock:7b", "other:7b"];
    const r2 = await call(e, "GET", "/v1/models", ADMIN, undefined, { "If-None-Match": tag });
    assert.equal(r2.status, 200); assert.notEqual(r2.headers.get("etag"), tag);
  } finally { await done(e); }
});

test("/api/show filters local metadata and answers for remote models", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", ["mock:7b"]);
    const r = await call(e, "POST", "/api/show", ADMIN, { model: "local:1b" });
    assert.equal(r.status, 200); assert.equal(r.json.template, "{{ .Prompt }}"); assert.equal(r.json.details.family, "llama");
    assert.ok(!("modelfile" in r.json) && !("license" in r.json) && !r.text.includes("sha256-secret")); // SECURITY: CWE-200
    const rr = await call(e, "POST", "/api/show", ADMIN, { name: "mock:7b" });
    assert.equal(rr.status, 200); assert.equal(rr.json.p2p.providers, 1); assert.deepEqual(rr.json.details, {});
    assert.equal((await call(e, "POST", "/api/show", ADMIN, { model: "unknown:1b" })).status, 404);
    assert.equal((await call(e, "POST", "/api/show", ADMIN, { model: "bad name" })).status, 400);
  } finally { await done(e); }
});

// ---------------------------------------------------------------- completions
test("/v1/completions: non-stream, stream and refused fields", async () => {
  const e = await setup();
  try {
    const n = await addNode(e, "n1", ["mock:7b"]); const user = (await key(e)).key;
    const r = await call(e, "POST", "/v1/completions", user, { model: "mock:7b", prompt: "hello" });
    assert.equal(r.status, 200, r.text);
    assert.equal(r.json.object, "text_completion"); assert.match(r.json.id, /^cmpl-/);
    assert.equal(r.json.choices[0].text, "n1:hello"); assert.equal(r.json.choices[0].finish_reason, "stop");
    assert.deepEqual(r.json.usage, { prompt_tokens: 10, completion_tokens: 5, total_tokens: 15 });
    assert.deepEqual(n.lastChat.messages, [{ role: "user", content: "hello" }]);
    assert.equal(n.lastChat.options.num_predict, 16); assert.ok(!("tools" in n.lastChat));
    assert.equal((await call(e, "GET", "/v1/usage", user)).json.total_tokens, 15);
    const s = await call(e, "POST", "/v1/completions", user, { model: "mock:7b", prompt: ["one two"], max_tokens: 5, stop: ["\n"], stream: true, stream_options: { include_usage: true } });
    assert.match(s.headers.get("content-type") ?? "", /^text\/event-stream/);
    assert.ok(s.text.trimEnd().endsWith("data: [DONE]"));
    const ev = s.text.split("\n").filter((l) => l.startsWith("data: {")).map((l) => JSON.parse(l.slice(6)));
    assert.ok(ev.every((x) => x.object === "text_completion"));
    assert.equal(ev.filter((x) => x.choices.length).map((x) => x.choices[0].text).join(""), "n1:one two ");
    assert.equal(ev.filter((x) => x.choices.length).at(-1).choices[0].finish_reason, "stop");
    assert.equal(ev.at(-1).usage.total_tokens, 15);
    assert.equal(n.lastChat.options.num_predict, 5); assert.deepEqual(n.lastChat.options.stop, ["\n"]);
    // SECURITY: options that would change the meaning are refused, not ignored (CWE-20)
    for (const bad of [{ prompt: "x", suffix: "y" }, { prompt: "x", echo: true }, { prompt: "x", logprobs: 2 }, { prompt: "x", n: 2 },
      { prompt: "x", best_of: 3 }, { prompt: ["a", "b"] }, { prompt: [1, 2] }, { prompt: "x", max_tokens: 0 }, { prompt: "x", max_tokens: 1.5 },
      { prompt: "x", stop: Array(5).fill("a") }, { prompt: "x", temperature: 3 }, { prompt: "x", seed: "1" }, { prompt: "x", top_p: 1.5 }, {}]) {
      assert.equal((await call(e, "POST", "/v1/completions", ADMIN, { model: "mock:7b", ...bad })).status, 400, JSON.stringify(bad));
    }
  } finally { await done(e); }
});

// ---------------------------------------------------------------- embeddings
test("embeddings: formats, metering, signing and validation", async () => {
  const e = await setup();
  try {
    const n = await addNode(e, "n1", ["emb:1b"]); const user = (await key(e)).key;
    const r = await call(e, "POST", "/v1/embeddings", user, { model: "emb:1b", input: ["a", "b"] });
    assert.equal(r.status, 200, r.text);
    assert.deepEqual(r.json.data.map((d: any) => d.index), [0, 1]); assert.deepEqual(r.json.data[1].embedding, [0.5, -1, 1]);
    assert.deepEqual(r.json.usage, { prompt_tokens: 7, total_tokens: 7 });
    assert.equal(n.badSig, 0); assert.equal(n.embedHeaders[0].authorization, undefined); // SECURITY: signed, key never forwarded
    const b64 = (await call(e, "POST", "/v1/embeddings", user, { model: "emb:1b", input: "a", encoding_format: "base64" })).json.data[0].embedding;
    const buf = Buffer.from(b64, "base64"); assert.deepEqual([buf.readFloatLE(0), buf.readFloatLE(4), buf.readFloatLE(8)], [0.5, -1, 0]);
    const o = await call(e, "POST", "/api/embed", user, { model: "emb:1b", input: "a", truncate: true, options: { num_ctx: 512, x: 1 } });
    assert.deepEqual(o.json.embeddings, [[0.5, -1, 0]]); assert.deepEqual(n.embeds.at(-1).options, { num_ctx: 512 });
    assert.deepEqual((await call(e, "POST", "/api/embeddings", user, { model: "emb:1b", prompt: "a" })).json.embedding, [0.5, -1, 0]);
    assert.equal((await call(e, "GET", "/v1/usage", user)).json.prompt_tokens, 28);
    for (const [p, bad] of [["/v1/embeddings", { input: [] }], ["/v1/embeddings", { input: Array(257).fill("x") }], ["/v1/embeddings", { input: [""] }],
      ["/v1/embeddings", { input: "x", encoding_format: "hex" }], ["/v1/embeddings", { input: "x", dimensions: 0 }], ["/api/embeddings", { prompt: ["x"] }],
      ["/api/embed", { input: "x", truncate: "yes" }], ["/v1/embeddings", { input: [1] }]] as [string, object][]) {
      assert.equal((await call(e, "POST", p, ADMIN, { model: "emb:1b", ...bad })).status, 400, p + JSON.stringify(bad));
    }
    const scoped = (await key(e, ["other*"])).key;
    assert.equal((await call(e, "POST", "/v1/embeddings", scoped, { model: "emb:1b", input: "a" })).status, 404);
  } finally { await done(e); }
});

test("embeddings: failover, skip nodes without embeddings, reject bad vectors", async () => {
  const e = await setup();
  try {
    await addNode(e, "no-embed", ["emb:1b"], "none"); await addNode(e, "bad", ["emb:1b"], "bad");
    const good = await addNode(e, "good", ["emb:1b"], "ok");
    const r = await call(e, "POST", "/v1/embeddings", ADMIN, { model: "emb:1b", input: ["a", "b"] });
    assert.equal(r.status, 200, r.text); assert.equal(good.embeds.length, 1);
    assert.equal(nodeNamed(e, "no-embed").failures, 0); // no embeddings there is not a node failure
    assert.equal(nodeNamed(e, "bad").failures, 1); // SECURITY: wrong vector count rejected (CWE-20)
    e.gw.registry.nodes.delete(nodeNamed(e, "good").id);
    assert.equal((await call(e, "POST", "/v1/embeddings", ADMIN, { model: "emb:1b", input: ["a", "b"] })).status, 502);
    await addNode(e, "fail", ["emb:1b"], "fail");
    e.gw.registry.nodes.delete(nodeNamed(e, "bad").id); e.gw.registry.nodes.delete(nodeNamed(e, "no-embed").id);
    assert.equal((await call(e, "POST", "/v1/embeddings", ADMIN, { model: "emb:1b", input: "a" })).status, 502);
    assert.equal(nodeNamed(e, "fail").failures, 1);
  } finally { await done(e); }
});

// ---------------------------------------------------------------- pull
test("trust levels: catalog and embeddings use only nodes at or above the required level", async () => {
  const e = await setup();
  try {
    const pub = await addNode(e, "pub", ["pub:7b"]);
    nodeNamed(e, "pub").trust = "public"; // what an admin's POST /v1/admin/nodes/{id}/trust would set
    const trusted = await key(e); // GATEWAY_DEFAULT_MIN_TRUST = trusted
    // SECURITY: a key never sees or reaches a model that only lower-trust nodes serve (gateway-trust-levels.md)
    assert.ok(!(await ids(e, trusted.key)).includes("pub:7b"));
    let r = await call(e, "POST", "/v1/embeddings", trusted.key, { model: "pub:7b", input: "secret text" });
    assert.equal(r.status, 503); assert.equal(r.json.error.code, "no_eligible_node");
    assert.equal(pub.embeds.length, 0); // no fallback to the lower level
    const pr = await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "p", min_trust: "public" });
    assert.equal(pr.status, 201, pr.text); assert.equal(pr.json.min_trust, "public");
    assert.ok((await ids(e, pr.json.key)).includes("pub:7b"));
    r = await call(e, "POST", "/v1/embeddings", pr.json.key, { model: "pub:7b", input: "hi" });
    assert.equal(r.status, 200, r.text); assert.equal(pub.embeds.length, 1);
    // X-P2P-Trust can only raise the level for one request; an unknown value is refused
    r = await call(e, "POST", "/v1/embeddings", pr.json.key, { model: "pub:7b", input: "hi" }, { "X-P2P-Trust": "trusted" });
    assert.equal(r.status, 503); assert.equal(r.json.error.code, "no_eligible_node");
    r = await call(e, "POST", "/v1/embeddings", pr.json.key, { model: "pub:7b", input: "hi" }, { "X-P2P-Trust": "secret" });
    assert.equal(r.status, 400);
    assert.equal(pub.embeds.length, 1);
    r = await call(e, "POST", "/v1/embeddings", trusted.key, { model: "none:7b", input: "hi" });
    assert.equal(r.status, 503); assert.equal(r.json.error.code, "no_capacity");
  } finally { await done(e); }
});

test("/api/pull: admin only, digest checked, rejected model never routed, one at a time", async () => {
  const e = await setup();
  try {
    const user = (await key(e)).key;
    assert.equal((await call(e, "POST", "/api/pull", user, { model: "new:1b", local: true })).status, 403); // SECURITY: NIST AC-6
    for (const bad of [{ model: "new:1b" }, { model: "bad name", local: true }, { model: "new:1b", local: true, digest: "xyz" }]) {
      assert.equal((await call(e, "POST", "/api/pull", ADMIN, bad)).status, 400, JSON.stringify(bad));
    }
    assert.equal((await call(e, "POST", "/api/pull", ADMIN, { model: "new:1b", peer_ids: ["a".repeat(40)] })).status, 404);
    const ok = await call(e, "POST", "/api/pull", ADMIN, { name: "new:1b", local: true, digest: "sha256:" + DIGEST });
    assert.equal(ok.status, 200, ok.text); assert.equal(ok.json.status, "success"); assert.equal(ok.json.digest, DIGEST);
    assert.deepEqual(e.ollama.pulls.at(-1), { model: "new:1b", stream: false });
    assert.ok((await ids(e)).includes("new:1b"));
    e.ollama.pullDigest = "b".repeat(64); // the registry served other content
    const mm = await call(e, "POST", "/api/pull", ADMIN, { model: "evil:1b", local: true, digest: DIGEST });
    assert.equal(mm.status, 502); assert.deepEqual(mm.json.results, [{ target: "local", ok: false, error: "digest_mismatch" }]);
    assert.deepEqual(e.ollama.deletes, ["evil:1b"]); assert.ok(!(await ids(e)).includes("evil:1b"));
    e.ollama.deleteFails = true; // SECURITY: still never routed when the delete fails (CWE-494, fail closed)
    const nr = await call(e, "POST", "/api/pull", ADMIN, { model: "evil2:1b", local: true, digest: DIGEST });
    assert.equal(nr.json.results[0].error, "digest_mismatch_not_removed"); assert.ok(e.ollama.models.has("evil2:1b"));
    await e.gw.refreshLocal(); assert.ok(!(await ids(e)).includes("evil2:1b"));
    assert.equal((await call(e, "POST", "/v1/chat/completions", ADMIN, { model: "evil2:1b", messages: [{ role: "user", content: "hi" }] })).status, 503);
    // SECURITY: a pull whose digest cannot be read back is treated as failed, not trusted (CWE-494)
    e.ollama.pullDigest = DIGEST; e.ollama.tagsFail = true;
    const unv = await call(e, "POST", "/api/pull", ADMIN, { model: "unv", local: true, digest: DIGEST });
    assert.equal(unv.json.results[0].error, "digest_unverified");
    e.ollama.tagsFail = false; e.ollama.models.set("unv:latest", DIGEST); // Ollama stores "unv" as "unv:latest"
    await e.gw.refreshLocal(); const after = await ids(e);
    assert.ok(!after.includes("unv") && !after.includes("unv:latest"), JSON.stringify(after));
    e.ollama.pullDigest = DIGEST; // the admin pulls the right content: routed again
    assert.equal((await call(e, "POST", "/api/pull", ADMIN, { model: "evil2:1b", local: true, digest: DIGEST })).status, 200);
    assert.ok((await ids(e)).includes("evil2:1b"));
    e.gw.pulling = true; // SECURITY: one pull at a time (CWE-770)
    const busy = await call(e, "POST", "/api/pull", ADMIN, { model: "new:1b", local: true });
    assert.equal(busy.status, 409); assert.ok(busy.headers.get("retry-after"));
    e.gw.pulling = false;
  } finally { await done(e); }
});

// ---------------------------------------------------------------- option bounds
test("checkOptions and capOutput", () => {
  for (const o of [{}, { temperature: 0 }, { temperature: 2 }, { top_p: 1 }, { top_k: 40 }, { seed: -7 }, { num_ctx: 131072 }, { num_predict: 1 },
    { num_predict: -1 }, { num_predict: -2 }, { stop: "x" }, { stop: ["a", "b"] }, { temperature: null }]) {
    assert.equal(checkOptions({ ...o }), null, JSON.stringify(o));
  }
  for (const o of [{ temperature: 2.5 }, { temperature: "1" }, { top_p: 1.5 }, { top_k: 1.5 }, { top_k: 5000 }, { seed: 0.5 }, { seed: "1" },
    { num_ctx: 0 }, { num_ctx: 1e9 }, { num_predict: 0 }, { num_predict: -3 }, { num_predict: 2.5 }, { num_predict: "100" }, { stop: Array(17).fill("s") },
    { stop: "x".repeat(201) }, { stop: [1] }, { stop: 5 }]) {
    assert.notEqual(checkOptions({ ...o }), null, JSON.stringify(o));
  }
  const o: any = { num_gpu: 99, temperature: null }; assert.equal(checkOptions(o), null); assert.deepEqual(o, {});
  for (const [inp, want] of [[undefined, 64], [-1, 64], [-2, 64], [1e15, 64], [65, 64], [64, 64], [10, 10]] as [number | undefined, number][]) {
    const x: any = inp === undefined ? {} : { num_predict: inp }; capOutput(x, 64); assert.equal(x.num_predict, want);
  }
  const z: any = {}; capOutput(z, 0); assert.equal(z.num_predict, 4096);
});

test("every inference API caps the output and refuses invalid options", async () => {
  const e = await setup({ maxOutputTokens: 64 });
  try {
    const n = await addNode(e, "n1", ["m"]); const user = (await key(e)).key;
    const msgs = [{ role: "user", content: "hi" }];
    assert.equal((await call(e, "POST", "/v1/chat/completions", user, { model: "m", messages: msgs })).status, 200);
    assert.equal(n.lastChat.options.num_predict, 64);
    await call(e, "POST", "/v1/chat/completions", user, { model: "m", messages: msgs, max_tokens: 1e15 });
    assert.equal(n.lastChat.options.num_predict, 64);
    await call(e, "POST", "/v1/chat/completions", user, { model: "m", messages: msgs, max_completion_tokens: 10, seed: 3, stop: ["x"] });
    assert.equal(n.lastChat.options.num_predict, 10); assert.equal(n.lastChat.options.seed, 3);
    await call(e, "POST", "/api/chat", user, { model: "m", messages: msgs, stream: false, options: { num_predict: -1, num_gpu: 99, num_ctx: 2048 } });
    assert.equal(n.lastChat.options.num_predict, 64); assert.equal(n.lastChat.options.num_ctx, 2048); assert.ok(!("num_gpu" in n.lastChat.options));
    await call(e, "POST", "/api/generate", user, { model: "m", prompt: "hi", stream: false }); assert.equal(n.lastChat.options.num_predict, 64);
    await call(e, "POST", "/v1/completions", user, { model: "m", prompt: "hi", max_tokens: 1000 }); assert.equal(n.lastChat.options.num_predict, 64);
    assert.equal((await call(e, "GET", "/v1/status", ADMIN)).json.limits.max_output_tokens, 64);
    for (const b of [{ max_tokens: 0 }, { max_tokens: -1 }, { max_tokens: 2.5 }, { max_tokens: "5" }, { temperature: 9 }, { top_p: "x" }, { seed: 1.5 },
      { stop: ["a", "b", "c", "d", "e"] }]) {
      assert.equal((await call(e, "POST", "/v1/chat/completions", ADMIN, { model: "m", messages: msgs, ...b })).status, 400, JSON.stringify(b));
    }
    for (const o of [{ num_predict: 0 }, { num_predict: "1" }, { num_ctx: 1e9 }, { top_k: -1 }, { stop: 5 }]) {
      assert.equal((await call(e, "POST", "/api/chat", ADMIN, { model: "m", messages: msgs, options: o })).status, 400, JSON.stringify(o));
      assert.equal((await call(e, "POST", "/api/generate", ADMIN, { model: "m", prompt: "x", options: o })).status, 400, JSON.stringify(o));
    }
  } finally { await done(e); }
});
