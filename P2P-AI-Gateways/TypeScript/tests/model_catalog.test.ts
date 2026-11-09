// Tests for the model catalog (src/model_catalog.ts, GATEWAY_MODEL_CATALOG_FILE). The same rules as the Go gateway's
// models_catalog_test.go and the Python gateway's test_model_catalog.py, for this gateway's nodes (the local Ollama
// reports digests; HTTP-registered and distributed nodes cannot).
//
// Security cases covered:
//   - the file: unknown keys, wrong types, bad names (URL, upper case, "..", spaces, newline), bad digests, sources
//     outside allowed_sources, duplicates, size and count caps, and a group-writable file or a FIFO all stop start-up
//     (CWE-20, CWE-732, CWE-770, CWE-829, fail closed CWE-636); errors never echo file content (CWE-117);
//   - routing: an unlisted model answers 404 on every route, like an unknown one (CWE-204); a listed model reaches
//     only a node that proves the pinned digest, so a tag swap on the local Ollama, HTTP nodes and distributed
//     workers without a digest get no work (CWE-494, CWE-345);
//   - /api/pull: only catalog models, always the pinned digest, which is checked after the pull (CWE-494);
//   - GATEWAY_MODEL_AUTO_PROVISION is refused (it needs attached nodes, Go only).
// No network beyond loopback.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { execFileSync } from "node:child_process";
import { chmodSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { Config, ConfigError, configFromEnv, defaultConfig } from "../src/config.js";
import { CatalogError, MAX_CATALOG_FILE_BYTES, MAX_CATALOG_MODELS, loadModelCatalog, parseModelCatalog } from "../src/model_catalog.js";
import { Gateway } from "../src/server.js";

const ADMIN = "admin-key-0123456789abcdef", ENROLL = "enroll-token-0123456789", SIGN = "sign-key-for-tests";
const DIGEST = "a".repeat(64), OTHER = "b".repeat(64);

const doc = (models?: unknown[], top: Record<string, unknown> = {}): string =>
  JSON.stringify({ version: 1, models: models ?? [{ name: "local:1b", digest: "sha256:" + DIGEST }], ...top });

function writeCatalog(dir: string, data: string | Buffer, mode = 0o600): string {
  const p = path.join(dir, "catalog.json");
  writeFileSync(p, data); chmodSync(p, mode);
  return p;
}

// ---------------------------------------------------------------- parsing and loading
test("catalog: a valid file", () => {
  const c = parseModelCatalog(doc([{ name: "local:1b", digest: "sha256:" + DIGEST, vram_gb: 1.5 },
    { name: "hf.co/org/model:Q4_K_M", digest: OTHER, auto_provision: true }], { allowed_sources: ["registry.ollama.ai", "hf.co"] }));
  assert.deepEqual(c.sources, ["hf.co", "registry.ollama.ai"]);
  assert.equal(c.lookup("local:1b")?.digest, DIGEST);
  assert.equal(c.lookup("hf.co/org/model:Q4_K_M")?.source, "hf.co");
  assert.equal(c.lookup("local:3b"), undefined);
  assert.deepEqual(c.sizes(), { "local:1b": 1.5 });
  assert.deepEqual(c.public()[1], { name: "local:1b", digest: "sha256:" + DIGEST, source: "registry.ollama.ai", auto_provision: false, vram_gb: 1.5 });
  const m = parseModelCatalog(doc([{ name: "m", digest: DIGEST }]));
  assert.ok(m.lookup("m:latest"), "m and m:latest are one model");
  assert.deepEqual(m.sources, ["registry.ollama.ai"], "deny by default: only Ollama's registry");
});

test("catalog: bad files are refused (fail closed)", () => {
  const entry = { name: "local:1b", digest: DIGEST };
  const bad: Record<string, string> = {
    "not json": "{",
    "not an object": "[]",
    "trailing data": doc() + " {}",
    "unknown top key": doc(undefined, { allowed_source: ["hf.co"] }),
    "prototype key": '{"version":1,"__proto__":{},"models":[{"name":"m","digest":"' + DIGEST + '"}]}',
    "version 2": doc(undefined, { version: 2 }),
    "version string": doc(undefined, { version: "1" }),
    "no models": doc([]),
    "too many models": doc(Array.from({ length: MAX_CATALOG_MODELS + 1 }, (_, i) => ({ name: `m${i}`, digest: DIGEST }))),
    "too many sources": doc(undefined, { allowed_sources: Array.from({ length: 33 }, (_, i) => `h${i}.example.org`) }),
    "source with scheme": doc(undefined, { allowed_sources: ["https://hf.co"] }),
    "source with port": doc(undefined, { allowed_sources: ["hf.co:443"] }),
    "source not a list": doc(undefined, { allowed_sources: "hf.co" }),
    "unknown model key": doc([{ ...entry, url: "http://x" }]),
    "model not an object": doc(["local:1b"]),
    "name with scheme": doc([{ name: "http://evil.example/m", digest: DIGEST }]),
    "name upper case": doc([{ name: "Local:1b", digest: DIGEST }]),
    "name with dots": doc([{ name: "a..b", digest: DIGEST }]),
    "name with space": doc([{ name: "a b", digest: DIGEST }]),
    "name with newline": doc([{ name: "local:1b\n", digest: DIGEST }]),
    "name with credentials": doc([{ name: "user:pw@hf.co/m", digest: DIGEST }]),
    "short digest": doc([{ name: "m", digest: "sha256:abc" }]),
    "upper-case digest": doc([{ name: "m", digest: DIGEST.toUpperCase() }]),
    "md5 digest": doc([{ name: "m", digest: "md5:" + "a".repeat(32) }]),
    "negative vram": doc([{ ...entry, vram_gb: -1 }]),
    "huge vram": doc([{ ...entry, vram_gb: 5000 }]),
    "string vram": doc([{ ...entry, vram_gb: "1" }]),
    "string auto_provision": doc([{ ...entry, auto_provision: "yes" }]),
    "source not allowed": doc([{ name: "hf.co/org/m", digest: DIGEST }]),
    "listed twice": doc([{ name: "m", digest: DIGEST }, { name: "m:latest", digest: OTHER }]),
  };
  for (const [why, data] of Object.entries(bad)) assert.throws(() => parseModelCatalog(data), CatalogError, why);
  assert.throws(() => parseModelCatalog(Buffer.from([0x7b, 0xff, 0x7d])), CatalogError, "invalid UTF-8");
  // SECURITY: messages name the entry by index, not the rejected value (CWE-117)
  try { parseModelCatalog(doc([{ name: "x\r\nFAKE LOG LINE", digest: DIGEST }])); assert.fail("accepted"); } catch (e) {
    assert.ok(e instanceof CatalogError && !e.message.includes("FAKE"));
  }
});

test("catalog: file checks", () => {
  assert.equal(loadModelCatalog(""), undefined);
  const dir = mkdtempSync(path.join(tmpdir(), "p2p-cat-"));
  const p = writeCatalog(dir, doc(), 0o644);
  assert.ok(loadModelCatalog(p)?.lookup("local:1b"));
  assert.throws(() => loadModelCatalog(path.join(dir, "missing.json")), CatalogError);
  assert.throws(() => loadModelCatalog(dir), CatalogError, "a directory");
  if (process.platform !== "win32") {
    // SECURITY: an allow-list others can change is no allow-list (CWE-732)
    for (const mode of [0o664, 0o646, 0o666]) { chmodSync(p, mode); assert.throws(() => loadModelCatalog(p), CatalogError, mode.toString(8)); }
    // SECURITY: a FIFO at the path is refused without blocking start-up (CWE-400)
    const fifo = path.join(dir, "fifo");
    execFileSync("mkfifo", ["-m", "600", fifo]);
    assert.throws(() => loadModelCatalog(fifo), CatalogError);
  }
  assert.throws(() => loadModelCatalog(writeCatalog(dir, doc() + " ".repeat(MAX_CATALOG_FILE_BYTES))), CatalogError, "CWE-770");
});

test("catalog: configuration", () => {
  const dir = mkdtempSync(path.join(tmpdir(), "p2p-cat-"));
  const env = { GATEWAY_ADMIN_KEY: ADMIN };
  assert.ok(configFromEnv({ ...env, GATEWAY_MODEL_CATALOG_FILE: writeCatalog(dir, doc()) }).modelCatalog?.lookup("local:1b"));
  assert.equal(configFromEnv(env).modelCatalog, undefined);
  assert.throws(() => configFromEnv({ ...env, GATEWAY_MODEL_CATALOG_FILE: writeCatalog(dir, doc(undefined, { version: 2 })) }),
    (e: unknown) => e instanceof ConfigError && e.message.startsWith("GATEWAY_MODEL_CATALOG_FILE"));
  assert.throws(() => configFromEnv({ ...env, GATEWAY_MODEL_CATALOG_FILE: path.join(dir, "missing.json") }), ConfigError);
  // needs attached nodes (Go gateway only): refused, not silently ignored
  assert.throws(() => configFromEnv({ ...env, GATEWAY_MODEL_AUTO_PROVISION: "true" }), ConfigError);
});

// ---------------------------------------------------------------- routes
const json = (res: http.ServerResponse, status: number, body: unknown) => { res.writeHead(status, { "Content-Type": "application/json" }); res.end(JSON.stringify(body)); };
function readBody(req: http.IncomingMessage): Promise<any> {
  return new Promise((resolve) => {
    const chunks: Buffer[] = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => { try { resolve(JSON.parse(Buffer.concat(chunks).toString() || "null")); } catch { resolve(null); } });
  });
}

/** The gateway's own Ollama (tags with digests, show, pull, delete, chat) or, with node=true, a contributor node. */
class Mock {
  server!: http.Server; models = new Map<string, string>([["local:1b", DIGEST]]); pulls: any[] = []; deletes: string[] = [];
  calls = 0; pullDigest = DIGEST;
  async start(): Promise<string> {
    this.server = http.createServer(async (req, res) => {
      const body = await readBody(req);
      if (req.url === "/api/tags") return json(res, 200, { models: [...this.models].map(([name, digest]) => ({ name, model: name, digest })) });
      if (req.url === "/api/show") return json(res, this.models.has(body?.model) ? 200 : 404, { details: {} });
      if (req.url === "/api/pull") { this.pulls.push(body); this.models.set(body.model, this.pullDigest); return json(res, 200, { status: "success" }); }
      if (req.url === "/api/delete") { this.deletes.push(body.model); this.models.delete(body.model); res.writeHead(200); return res.end(); }
      this.calls++;
      if (req.url === "/api/embed") return json(res, 200, { model: body.model, embeddings: body.input.map(() => [0.5]) });
      json(res, 200, { message: { role: "assistant", content: "hi" }, done: true, done_reason: "stop", prompt_eval_count: 1, eval_count: 1 });
    });
    await new Promise<void>((r) => this.server.listen(0, "127.0.0.1", r));
    return `http://127.0.0.1:${(this.server.address() as any).port}`;
  }
  stop(): Promise<void> { this.server.closeAllConnections(); return new Promise((r) => this.server.close(() => r())); }
}

const CATALOG = doc([{ name: "local:1b", digest: "sha256:" + DIGEST }, { name: "mock:7b", digest: DIGEST }, { name: "new:1b", digest: DIGEST }]);
interface Env { gw: Gateway; base: string; ollama: Mock; mocks: Mock[]; cfg: Config; }
async function setup(catalog: string | null = CATALOG, over: Partial<Config> = {}): Promise<Env> {
  const ollama = new Mock(); const ourl = await ollama.start();
  const dir = mkdtempSync(path.join(tmpdir(), "p2p-cat-"));
  const cfg: Config = { ...defaultConfig(), adminKey: ADMIN, enrollToken: ENROLL, signingKey: SIGN, listen: "127.0.0.1:0", ipRateRps: 1000,
    ipRateBurst: 1000, keyRateRps: 1000, keyRateBurst: 1000, ollamaUrl: ourl, localVramGb: 8, rebalanceIntervalSec: 3600,
    modelCatalogFile: catalog === null ? "" : writeCatalog(dir, catalog), ...over };
  const gw = new Gateway(cfg); const port = await gw.listen(0, "127.0.0.1");
  return { gw, base: `http://127.0.0.1:${port}`, ollama, mocks: [], cfg };
}
async function done(e: Env): Promise<void> { await e.gw.close(); await Promise.all([...e.mocks.map((m) => m.stop()), e.ollama.stop()]); }
async function call(e: Env, method: string, p: string, key: string | null, body?: unknown) {
  const h: Record<string, string> = {};
  if (key) h["Authorization"] = "Bearer " + key;
  if (body !== undefined) h["Content-Type"] = "application/json";
  const r = await fetch(e.base + p, { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await r.text(); let j: any = null; try { j = JSON.parse(text); } catch { /* not JSON */ }
  return { status: r.status, json: j, text };
}
async function addNode(e: Env, name: string, models: string[], kind = "gpu"): Promise<Mock> {
  const m = new Mock(); const ep = await m.start(); e.mocks.push(m);
  const r = await call(e, "POST", "/v1/nodes/register", ENROLL, { name, kind, vram_gb: 24, ram_gb: 64, cpu_cores: 8, endpoint: ep, models });
  assert.equal(r.status, 201, r.text);
  return m;
}
const ids = async (e: Env): Promise<string[]> => (await call(e, "GET", "/v1/models", ADMIN)).json.data.map((m: any) => m.id);
const chat = (e: Env, model: string) => call(e, "POST", "/v1/chat/completions", ADMIN, { model, messages: [{ role: "user", content: "hi" }] });
const local = (e: Env) => [...e.gw.registry.nodes.values()].find((n) => n.isStatic)!;

test("catalog routes: a pinned model from the local Ollama; a tag swap gets no work", async () => {
  const e = await setup();
  try {
    assert.deepEqual(await ids(e), ["local:1b"]);
    assert.equal((await chat(e, "local:1b")).status, 200);
    assert.equal((await call(e, "POST", "/api/show", ADMIN, { model: "local:1b" })).status, 200);
    assert.equal((await call(e, "GET", "/v1/models/local:1b", ADMIN)).status, 200);
    // SECURITY: the local Ollama now holds other content under the pinned tag (CWE-345)
    e.ollama.models.set("local:1b", OTHER); await e.gw.refreshLocal();
    assert.deepEqual(await ids(e), []);
    const r = await chat(e, "local:1b");
    assert.equal(r.status, 503); assert.equal(r.json.error.code, "no_capacity");
    assert.equal((await call(e, "POST", "/api/show", ADMIN, { model: "local:1b" })).status, 404);
    assert.equal(e.gw.registry.catalogReason(local(e), "local:1b"), "node's model digest differs from the catalog");
    // a digest that is not sha256-shaped counts as no digest
    e.ollama.models.set("local:1b", "sha256:../../etc"); await e.gw.refreshLocal();
    assert.equal(e.gw.registry.catalogReason(local(e), "local:1b"), "node does not report the model's digest");
    // SECURITY: hex but too short is not a sha256 digest either, so it is dropped, not compared (CWE-20)
    e.ollama.models.set("local:1b", "sha256:abcd"); await e.gw.refreshLocal();
    assert.equal(e.gw.registry.catalogReason(local(e), "local:1b"), "node does not report the model's digest");
    e.ollama.models.set("local:1b", DIGEST); await e.gw.refreshLocal();
    assert.equal((await chat(e, "local:1b")).status, 200, "the right content again: routed again");
  } finally { await done(e); }
});

test("catalog routes: an unlisted model is 404 everywhere", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", ["other:7b"]);
    e.ollama.models.set("other:7b", DIGEST); await e.gw.refreshLocal(); // even the local Ollama holding it does not help
    assert.deepEqual(await ids(e), ["local:1b"]);
    const r = await chat(e, "other:7b");
    assert.equal(r.status, 404); assert.equal(r.json.error.code, "model_not_found");
    assert.equal((await call(e, "POST", "/v1/completions", ADMIN, { model: "other:7b", prompt: "hi" })).status, 404);
    assert.equal((await call(e, "POST", "/api/embed", ADMIN, { model: "other:7b", input: "hi" })).status, 404);
    assert.equal((await call(e, "POST", "/api/show", ADMIN, { model: "other:7b" })).status, 404);
    assert.equal((await call(e, "GET", "/v1/models/other:7b", ADMIN)).status, 404);
  } finally { await done(e); }
});

test("catalog routes: HTTP and distributed nodes cannot prove a digest", async () => {
  const e = await setup();
  try {
    const n = await addNode(e, "n1", ["mock:7b"]); const d = await addNode(e, "d1", ["mock:7b"], "distributed");
    assert.ok(!(await ids(e)).includes("mock:7b"));
    const r = await chat(e, "mock:7b");
    assert.equal(r.status, 503); assert.equal(r.json.error.code, "no_capacity");
    assert.equal((await call(e, "POST", "/api/embed", ADMIN, { model: "mock:7b", input: "hi" })).status, 503);
    assert.equal(n.calls + d.calls, 0, "the nodes were never asked");
    const node = [...e.gw.registry.nodes.values()].find((x) => x.name === "n1")!;
    assert.equal(e.gw.registry.catalogReason(node, "mock:7b"), "node does not report the model's digest");
  } finally { await done(e); }
});

test("catalog routes: /api/pull only for catalog models, always the pinned digest", async () => {
  const e = await setup();
  try {
    const user = (await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "u" })).json.key;
    assert.equal((await call(e, "POST", "/api/pull", user, { model: "new:1b", local: true })).status, 403);
    let r = await call(e, "POST", "/api/pull", ADMIN, { model: "evil:1b", local: true });
    assert.equal(r.status, 404); assert.deepEqual(r.json, { error: "model is not in the gateway catalog" });
    assert.equal((await call(e, "POST", "/api/pull", ADMIN, { model: "new:1b", local: true, digest: OTHER })).status, 400);
    assert.deepEqual(e.ollama.pulls, []);
    r = await call(e, "POST", "/api/pull", ADMIN, { model: "new:1b", local: true });
    assert.equal(r.status, 200, r.text); assert.equal(r.json.digest, DIGEST, "no digest given: the pin is used");
    assert.ok((await ids(e)).includes("new:1b"));
    // SECURITY: the registry serves other content under the pinned name: deleted again, never routed (CWE-494)
    e.ollama.pullDigest = OTHER;
    r = await call(e, "POST", "/api/pull", ADMIN, { model: "new:1b", local: true });
    assert.equal(r.status, 502); assert.equal(r.json.results[0].error, "digest_mismatch");
    assert.ok(!(await ids(e)).includes("new:1b"));
  } finally { await done(e); }
});

test("catalog routes: the admin route; sizes; off without a file", async () => {
  let e = await setup();
  try {
    const r = await call(e, "GET", "/v1/admin/models/catalog", ADMIN);
    assert.equal(r.status, 200);
    assert.equal(r.json.enabled, true); assert.equal(r.json.auto_provision, false);
    assert.deepEqual(r.json.allowed_sources, ["registry.ollama.ai"]);
    assert.deepEqual(r.json.models.map((m: any) => m.name), ["local:1b", "mock:7b", "new:1b"]);
    assert.equal(r.json.models[0].digest, "sha256:" + DIGEST); assert.deepEqual(r.json.provisioning, []);
    const user = (await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "u" })).json.key;
    assert.equal((await call(e, "GET", "/v1/admin/models/catalog", user)).status, 403, "admin only (NIST AC-6)");
    assert.equal((await call(e, "GET", "/v1/admin/models/catalog", null)).status, 401);
  } finally { await done(e); }
  // The catalog says local:1b needs 20 GB, more than the 8 GB local Ollama; GATEWAY_MODEL_VRAM_GB wins for x:1b.
  e = await setup(doc([{ name: "local:1b", digest: DIGEST, vram_gb: 20 }, { name: "x:1b", digest: DIGEST, vram_gb: 20 }]), { modelVramGb: { "x:1b": 1 } });
  try {
    e.ollama.models.set("x:1b", DIGEST); await e.gw.refreshLocal();
    assert.deepEqual(await ids(e), ["x:1b"]);
    assert.deepEqual(e.gw.cfg.modelVramGb, { "local:1b": 20, "x:1b": 1 });
    assert.deepEqual(e.cfg.modelVramGb, { "x:1b": 1 }, "the caller's Config is not changed");
  } finally { await done(e); }
  e = await setup(null);
  try {
    assert.deepEqual((await call(e, "GET", "/v1/admin/models/catalog", ADMIN)).json,
      { enabled: false, auto_provision: false, allowed_sources: [], models: [], provisioning: [] });
    await addNode(e, "n1", ["mock:7b"]);
    assert.deepEqual(await ids(e), ["local:1b", "mock:7b"], "the rules are off: routing by name, as before");
    assert.equal((await chat(e, "mock:7b")).status, 200);
  } finally { await done(e); }
});
