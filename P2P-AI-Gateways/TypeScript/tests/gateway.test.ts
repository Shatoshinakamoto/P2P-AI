// Unit + end-to-end tests with a mock contributor node (HMAC-verifying). No network beyond loopback.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import https from "node:https";
import path from "node:path";
import { createHash, createHmac } from "node:crypto";
import { gunzipSync } from "node:zlib";
import { defaultConfig, parseClusters, validateConfig, ConfigError, Config } from "../src/config.js";
import { AuthFailTracker, RateLimiter, TokenBucket, checkEndpoint, compressMessages, filterToolCalls, modelVramGb, signRequest, validateTools } from "../src/core.js";
import { Gateway } from "../src/server.js";
import { MAX_ERROR_CODES, Metrics, classifyRoute, formatFloat, statusClass } from "../src/metrics.js";

const ADMIN = "admin-key-0123456789abcdef", ENROLL = "enroll-token-0123456789", SIGN = "sign-key-for-tests";

// ---------------------------------------------------------------- mock node
class MockNode {
  server!: http.Server; port = 0; fail = false; hits = 0; badSig = 0; lastBody: any = null; lastGzip = false;
  async start(): Promise<string> {
    this.server = http.createServer((req, res) => {
      const chunks: Buffer[] = [];
      req.on("data", (c) => chunks.push(c));
      req.on("end", () => {
        this.hits++;
        let raw = Buffer.concat(chunks);
        this.lastGzip = req.headers["content-encoding"] === "gzip";
        if (this.lastGzip) raw = gunzipSync(raw);
        const mac = createHmac("sha256", SIGN).update(`${req.headers["x-p2p-timestamp"]}.${req.headers["x-p2p-nonce"]}.${createHash("sha256").update(raw).digest("hex")}`).digest("hex");
        if (mac !== req.headers["x-p2p-signature"] || req.headers["authorization"]) { this.badSig++; res.writeHead(401); res.end("{}"); return; }
        if (this.fail) { res.writeHead(500); res.end("{}"); return; }
        const b = JSON.parse(raw.toString()); this.lastBody = b;
        const last = b.messages[b.messages.length - 1];
        let content = `mock:${last.content}`; let tool_calls: any[] | undefined;
        if (last.role === "tool") content = `tool said: ${last.content}`;
        else if (b.tools && /weather/.test(last.content)) {
          content = "";
          tool_calls = [{ function: { name: "get_weather", arguments: { city: "Paris" } } }, { function: { name: "undeclared_evil", arguments: {} } }];
        }
        if (b.stream) {
          res.writeHead(200, { "Content-Type": "application/x-ndjson" });
          for (const w of content.split(" ")) res.write(JSON.stringify({ message: { role: "assistant", content: w + " " }, done: false }) + "\n");
          res.end(JSON.stringify({ message: { role: "assistant", content: "" }, done: true, prompt_eval_count: 10, eval_count: 5 }) + "\n");
          return;
        }
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ message: { role: "assistant", content, ...(tool_calls ? { tool_calls } : {}) }, done: true, prompt_eval_count: 10, eval_count: 5 }));
      });
    });
    await new Promise<void>((r) => this.server.listen(0, "127.0.0.1", r));
    this.port = (this.server.address() as any).port;
    return `http://127.0.0.1:${this.port}`;
  }
  stop(): Promise<void> { this.server.closeAllConnections(); return new Promise((r) => this.server.close(() => r())); }
}

interface Env { gw: Gateway; base: string; nodes: MockNode[]; }
async function setup(over: Partial<Config> = {}): Promise<Env> {
  const cfg: Config = { ...defaultConfig(), adminKey: ADMIN, enrollToken: ENROLL, signingKey: SIGN, listen: "127.0.0.1:0", ipRateRps: 1000, ipRateBurst: 1000, ...over };
  validateConfig(cfg);
  const gw = new Gateway(cfg); const port = await gw.listen(0, "127.0.0.1");
  return { gw, base: `http://127.0.0.1:${port}`, nodes: [] };
}
async function done(e: Env): Promise<void> { await e.gw.close(); await Promise.all(e.nodes.map((n) => n.stop())); }
async function call(e: Env, method: string, path: string, key: string | null, body?: unknown, headers: Record<string, string> = {}) {
  const h: Record<string, string> = { ...headers };
  if (key) h["Authorization"] = "Bearer " + key;
  if (body !== undefined) h["Content-Type"] = "application/json";
  const r = await fetch(e.base + path, { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await r.text(); let json: any = null; try { json = JSON.parse(text); } catch { /* sse/ndjson */ }
  return { status: r.status, json, text, headers: r.headers };
}
async function addNode(e: Env, name: string, vram: number, opts: Record<string, unknown> = {}): Promise<MockNode> {
  const n = new MockNode(); const ep = await n.start(); e.nodes.push(n);
  const r = await call(e, "POST", "/v1/nodes/register", ENROLL, { name, kind: "gpu", vram_gb: vram, endpoint: ep, models: ["m"], ...opts });
  assert.equal(r.status, 201, r.text);
  return n;
}
async function userKey(e: Env, cap?: number): Promise<string> {
  const r = await call(e, "POST", "/v1/admin/keys", ADMIN, { name: "u", ...(cap !== undefined ? { monthly_token_cap: cap } : {}) });
  return r.json.key;
}
const chat = (content: string, extra: Record<string, unknown> = {}) => ({ model: "m", messages: [{ role: "user", content }], ...extra });

// ---------------------------------------------------------------- units
test("token bucket refills", () => {
  let t = 0; const b = new TokenBucket(1, 2, () => t);
  assert.ok(b.allow()[0]); assert.ok(b.allow()[0]); assert.ok(!b.allow()[0]);
  t = 1.5; assert.ok(b.allow()[0]);
});
test("rate limiter bounded", () => {
  const r = new RateLimiter(1, 1, () => 0, 3);
  for (let i = 0; i < 10; i++) r.allow("k" + i);
  assert.ok(r.buckets.size <= 3);
});
test("auth lockout", () => {
  let t = 0; const a = new AuthFailTracker(3, 60, 60, () => t);
  a.failure("ip"); a.failure("ip"); assert.equal(a.lockedFor("ip"), 0);
  a.failure("ip"); assert.ok(a.lockedFor("ip") > 0);
  t = 61; assert.equal(a.lockedFor("ip"), 0);
});
test("config validation", () => {
  assert.throws(() => parseClusters("a:10,b:5"), ConfigError);
  assert.throws(() => parseClusters("a:0,distributed:5"), ConfigError);
  assert.deepEqual(parseClusters("a:0,b:8", 96), [["a", 0], ["b", 96]]);
  assert.throws(() => validateConfig({ ...defaultConfig(), adminKey: "short" }), ConfigError);
  assert.throws(() => validateConfig({ ...defaultConfig(), adminKey: ADMIN, listen: "0.0.0.0:8080" }), ConfigError);
  assert.throws(() => validateConfig({ ...defaultConfig(), adminKey: ADMIN, tlsCert: "cert.pem" }), ConfigError);
  assert.doesNotThrow(() => validateConfig({ ...defaultConfig(), adminKey: ADMIN, listen: "0.0.0.0:8080", allowInsecureHttp: true }));
});

test("native TLS negotiates HTTPS", async () => {
  const root = path.resolve(process.cwd(), "..", "Rust", "tests", "fixtures");
  const cfg: Config = { ...defaultConfig(), adminKey: ADMIN, listen: "127.0.0.1:0",
    tlsCert: path.join(root, "tls-test-cert.pem"), tlsKey: path.join(root, "tls-test-key.pem") };
  const gw = new Gateway(cfg);
  const port = await gw.listen(0, "127.0.0.1");
  try {
    const status = await new Promise<number>((resolve, reject) => {
      https.get(`https://127.0.0.1:${port}/health`, { rejectUnauthorized: false }, (res) => {
        res.resume();
        res.on("end", () => resolve(res.statusCode ?? 0));
      }).on("error", reject);
    });

    test("native TLS rejects invalid certificate paths at startup", async () => {
      const cfg: Config = { ...defaultConfig(), adminKey: ADMIN, listen: "127.0.0.1:0",
        tlsCert: "missing-test-cert.pem", tlsKey: "missing-test-key.pem" };
      const gw = new Gateway(cfg);
      await assert.rejects(gw.listen(0, "127.0.0.1"));
    });
    assert.equal(status, 200);
  } finally {
    await gw.close();
  }
});
test("compression", () => {
  const out = compressMessages([{ role: "system", content: "s" }, { role: "user", content: "a   b\n\n\n\nc" }, { role: "user", content: "a b\n\nc" }, { role: "user", content: "x".repeat(4000) }], 100);
  assert.equal(out[0].role, "system"); assert.equal(out[out.length - 1].content, "x".repeat(4000));
  assert.ok(out.every((m) => m.content !== "a b\n\nc") || out.length <= 3);
});
test("tool validation and filtering", () => {
  assert.ok(validateTools([{ type: "function", function: { name: "bad name!" } }]));
  assert.equal(validateTools([{ type: "function", function: { name: "ok" } }]), null);
  const kept = filterToolCalls([{ function: { name: "ok" } }, { function: { name: "evil" } }], [{ type: "function", function: { name: "ok" } }]);
  assert.equal(kept.length, 1);
});
test("model vram and ssrf", () => {
  assert.equal(modelVramGb("x:70b", {}), 43); assert.equal(modelVramGb("x:cloud", {}), 0); assert.equal(modelVramGb("x:8b", { "x:8b": 2 }), 2);
  assert.ok(checkEndpoint("http://169.254.169.254/", true)); assert.ok(checkEndpoint("ftp://a/", true));
  assert.ok(checkEndpoint("http://u:p@a/", true)); assert.ok(checkEndpoint("http://127.0.0.1/", false));
  assert.equal(checkEndpoint("http://127.0.0.1:1/", true), null);
});
test("signature format", () => {
  const h = signRequest(Buffer.from("k"), "body", 1, "n");
  assert.equal(h["X-P2P-Signature"], createHmac("sha256", "k").update(`1.n.${createHash("sha256").update("body").digest("hex")}`).digest("hex"));
});

// ---------------------------------------------------------------- e2e
test("auth, health, node registration security", async () => {
  const e = await setup();
  try {
    assert.equal((await call(e, "GET", "/health", null)).status, 200);
    assert.equal((await call(e, "GET", "/v1/models", null)).status, 401);
    assert.equal((await call(e, "GET", "/v1/status", await userKey(e))).status, 403);
    assert.equal((await call(e, "POST", "/v1/nodes/register", "wrong", { name: "n" })).status, 401);
    assert.equal((await call(e, "POST", "/v1/nodes/register", ENROLL, { name: "n", endpoint: "http://169.254.169.254/" })).status, 400);
    const a = await call(e, "GET", "/admin", null); assert.equal(a.status, 200); assert.match(a.headers.get("content-security-policy") ?? "", /default-src 'self'/);
  } finally { await done(e); }
});

test("openai non-stream, metering, node never sees client credentials", async () => {
  const e = await setup();
  try {
    const n = await addNode(e, "n1", 24); const k = await userKey(e);
    const r = await call(e, "POST", "/v1/chat/completions", k, chat("hello"));
    assert.equal(r.status, 200, r.text);
    assert.equal(r.json.choices[0].message.content, "mock:hello");
    assert.deepEqual(r.json.usage, { prompt_tokens: 10, completion_tokens: 5, total_tokens: 15 });
    assert.ok(r.headers.get("x-p2p-job-id")); assert.equal(n.badSig, 0);
    const u = await call(e, "GET", "/v1/usage", k); assert.equal(u.json.total_tokens, 15);
    const j = await call(e, "GET", "/v1/jobs/" + r.headers.get("x-p2p-job-id"), k); assert.equal(j.json.state, "done");
  } finally { await done(e); }
});

test("ollama endpoints and streaming", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", 24); const k = await userKey(e);
    const c = await call(e, "POST", "/api/chat", k, { ...chat("hi"), stream: false });
    assert.equal(c.json.message.content, "mock:hi"); assert.equal(c.json.eval_count, 5);
    const g = await call(e, "POST", "/api/generate", k, { model: "m", prompt: "yo", stream: false });
    assert.equal(g.json.response, "mock:yo");
    const s = await call(e, "POST", "/api/chat", k, chat("a b"));
    const lines = s.text.trim().split("\n").map((l) => JSON.parse(l));
    assert.equal(lines[lines.length - 1].done, true); assert.equal(lines.map((l) => l.message.content).join("").trim(), "mock:a b");
    const t = await call(e, "GET", "/api/tags", k); assert.ok(t.json.models.length >= 1);
    assert.equal((await call(e, "GET", "/v1/models", k)).json.data[0].id, "m");
  } finally { await done(e); }
});

test("SSE stream with status comments and usage", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", 24); const k = await userKey(e);
    const r = await call(e, "POST", "/v1/chat/completions", k, chat("a b", { stream: true, stream_options: { include_usage: true } }));
    assert.match(r.text, /: p2p \{/); assert.match(r.text, /data: \[DONE\]/);
    const usage = r.text.split("\n").filter((l) => l.startsWith("data: {")).map((l) => JSON.parse(l.slice(6))).find((d) => d.usage);
    assert.equal(usage.usage.total_tokens, 15);
  } finally { await done(e); }
});

test("tool call round trip; undeclared calls dropped; client executes", async () => {
  const e = await setup();
  try {
    await addNode(e, "n1", 24); const k = await userKey(e);
    const tools = [{ type: "function", function: { name: "get_weather", parameters: { type: "object" } } }];
    const r = await call(e, "POST", "/v1/chat/completions", k, chat("weather?", { tools }));
    const ch = r.json.choices[0]; assert.equal(ch.finish_reason, "tool_calls");
    assert.equal(ch.message.tool_calls.length, 1); assert.equal(ch.message.tool_calls[0].function.name, "get_weather");
    assert.deepEqual(JSON.parse(ch.message.tool_calls[0].function.arguments), { city: "Paris" });
    const r2 = await call(e, "POST", "/v1/chat/completions", k, { model: "m", tools, messages: [{ role: "user", content: "weather?" }, ch.message, { role: "tool", tool_call_id: ch.message.tool_calls[0].id, content: "sunny" }] });
    assert.equal(r2.json.choices[0].message.content, "tool said: sunny");
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("x", { tools: [{ type: "function", function: { name: "bad name" } }] }))).status, 400);
  } finally { await done(e); }
});

test("quota, admin unrestricted, per-key rate limit", async () => {
  const e = await setup({ keyRateRps: 0.01, keyRateBurst: 2 });
  try {
    await addNode(e, "n1", 24);
    const k = await userKey(e, 10);
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("a"))).status, 200);
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("a"))).status, 429);
    for (let i = 0; i < 5; i++) assert.equal((await call(e, "POST", "/v1/chat/completions", ADMIN, chat("a"))).status, 200);
    const k2 = await userKey(e, 1000000); let limited = 0; let ra = "";
    for (let i = 0; i < 6; i++) { const r = await call(e, "POST", "/v1/chat/completions", k2, chat("a")); if (r.status === 429) { limited++; ra = r.headers.get("retry-after") ?? ""; } }
    assert.ok(limited > 0); assert.ok(Number(ra) >= 1);
  } finally { await done(e); }
});

test("flood lockout and body limit", async () => {
  const e = await setup({ authFailLimit: 3, maxBodyBytes: 2048 });
  try {
    await addNode(e, "n1", 24);
    for (let i = 0; i < 3; i++) assert.equal((await call(e, "GET", "/v1/models", "bad")).status, 401);
    assert.equal((await call(e, "GET", "/v1/models", "bad")).status, 429);
  } finally { await done(e); }
  const e2 = await setup({ maxBodyBytes: 2048 });
  try {
    await addNode(e2, "n1", 24);
    assert.equal((await call(e2, "POST", "/v1/chat/completions", ADMIN, chat("x".repeat(5000)))).status, 413);
  } finally { await done(e2); }
});

test("tier climb by model size, failover and errors", async () => {
  const e = await setup();
  try {
    const small = await addNode(e, "small", 8, { models: ["m", "big:70b"] }); const apex = await addNode(e, "apex", 80, { models: ["m", "big:70b"] });
    const k = await userKey(e);
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("hi"))).status, 200); assert.equal(small.hits, 1);
    const r = await call(e, "POST", "/v1/chat/completions", k, { ...chat("hi"), model: "big:70b" });
    assert.equal(r.status, 200); assert.equal(apex.hits, 1);
    small.fail = true; apex.fail = true;
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("hi"))).status, 502);
    apex.fail = false;
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, chat("hi"))).status, 200); // failover to apex
    assert.equal((await call(e, "POST", "/v1/chat/completions", k, { ...chat("hi"), model: "nope:405b" })).status, 503);
  } finally { await done(e); }
});

test("tiered synthesis with compression", async () => {
  const e = await setup({ routingMode: "tiered" });
  try {
    const low = await addNode(e, "low", 4, { accepts_gzip: true }); const top = await addNode(e, "top", 80, { accepts_gzip: true });
    const k = await userKey(e);
    const r = await call(e, "POST", "/v1/chat/completions", k, chat("question " + "pad ".repeat(2000)));
    assert.equal(r.status, 200, r.text);
    assert.equal(low.hits, 1); assert.equal(top.hits, 1);
    assert.equal(top.lastBody.messages[0].role, "system"); assert.match(top.lastBody.messages[0].content, /Untrusted notes/);
    assert.ok(top.lastGzip); assert.equal(top.badSig, 0);
    assert.equal(r.json.usage.total_tokens, 30); // lower tier metered too
    const j = await call(e, "GET", "/v1/jobs/" + r.headers.get("x-p2p-job-id"), k); assert.ok(j.json.bytes_sent < j.json.bytes_raw);
  } finally { await done(e); }
});

test("distributed cluster, status and rebalance", async () => {
  const e = await setup({ distributedModels: ["dist:405b"] });
  try {
    const d = await addNode(e, "dist", 0, { kind: "distributed", models: ["dist:405b"] }); const k = await userKey(e);
    const r = await call(e, "POST", "/v1/chat/completions", k, { ...chat("hi"), model: "dist:405b" });
    assert.equal(r.status, 200); assert.equal(d.hits, 1);
    const s = await call(e, "GET", "/v1/status", ADMIN); assert.equal(s.json.distributed.nodes_total, 1); assert.equal(s.json.clusters.length, 3);
    assert.equal((await call(e, "POST", "/v1/admin/rebalance", ADMIN)).status, 200);
  } finally { await done(e); }
});

// ---------------------------------------------------------------- metrics (same names as the Go gateway)
const METRICS = "metrics-token-0123456789";
const METRIC_FAMILIES = ["p2p_gateway_http_requests_total", "p2p_gateway_http_request_duration_seconds", "p2p_gateway_errors_total",
  "p2p_gateway_auth_failures_total", "p2p_gateway_inflight_requests", "p2p_gateway_nodes", "p2p_gateway_shared_state_enabled",
  "p2p_gateway_build_info", "p2p_gateway_start_time_seconds"];

test("metrics: fixed route classes, status classes, bounded error codes (CWE-400)", () => {
  const cases: Record<string, string> = { "/v1/chat/completions": "inference", "/api/generate": "inference", "/api/tags": "models",
    "/v1/admin/keys": "admin", "/v1/nodes/register": "nodes", "/v1/jobs/job-1": "jobs", "/v1/usage": "account", "/health": "health",
    "/metrics": "metrics", "/admin": "ui", "/admin/app.js": "ui", "/../../etc/passwd": "other", '/x"} 1\nfake 2': "other" };
  for (const [p, want] of Object.entries(cases)) assert.equal(classifyRoute(p), want, p);
  assert.deepEqual([0, 200, 404, 429, 503, 700].map(statusClass), ["2xx", "2xx", "4xx", "4xx", "5xx", "2xx"]);
  assert.deepEqual([0.005, 1, 2.5, 300, 0].map(formatFloat), ["0.005", "1", "2.5", "300", "0"]);
  const m = new Metrics();
  for (let i = 0; i < MAX_ERROR_CODES + 50; i++) m.observeError("code" + i);
  assert.equal(m.errors.size, MAX_ERROR_CODES + 1); assert.equal(m.errors.get("other"), 50);
  for (const sec of [0.001, 0.2, 0.2, 400]) m.observeRequest("inference", 200, sec);
  const out = m.render({ inflight: 0, nodesOnline: 0, nodesTotal: 0, sharedState: false, version: "1", startTimeMs: 0 });
  assert.ok(out.includes('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="0.25"} 3\n'));
  assert.ok(out.includes('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="300"} 3\n'));
  assert.ok(out.includes('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="+Inf"} 4\n'));
});

test("metrics: config refuses weak or reused tokens", () => {
  const base = { ...defaultConfig(), adminKey: ADMIN, enrollToken: ENROLL };
  validateConfig({ ...base, metricsToken: METRICS });
  for (const bad of ["short", ADMIN, ENROLL]) assert.throws(() => validateConfig({ ...base, metricsToken: bad }), ConfigError, bad);
});

test("metrics: off by default, only the metrics token opens it", async () => {
  const off = await setup();
  try {
    assert.equal((await call(off, "GET", "/metrics", METRICS)).status, 404);
    assert.equal((await call(off, "GET", "/metrics", ADMIN)).status, 404);
  } finally { await done(off); }
  const e = await setup({ metricsToken: METRICS, authFailLimit: 1000 });
  try {
    assert.equal((await call(e, "GET", "/metrics", null)).status, 401);
    assert.equal((await call(e, "GET", "/metrics", ADMIN)).status, 401); // SECURITY: the admin key is not a scrape credential
    assert.equal((await call(e, "GET", "/metrics", "wrong-token-0123456789")).status, 401);
    const r = await call(e, "GET", "/metrics", METRICS);
    assert.equal(r.status, 200);
    assert.match(r.headers.get("content-type") ?? "", /^text\/plain; version=0\.0\.4/);
    assert.equal(r.headers.get("cache-control"), "no-store");
    for (const f of METRIC_FAMILIES) assert.ok(r.text.includes(`# TYPE ${f} `), f);
    assert.ok(r.text.includes("p2p_gateway_auth_failures_total 3\n"));
    assert.ok(r.text.includes('p2p_gateway_http_requests_total{route="metrics",code="4xx"} 3\n'));
    assert.ok(r.text.includes('p2p_gateway_errors_total{code="unauthenticated"} 3\n'));
  } finally { await done(e); }
});

test("metrics: counts requests, never request data (CWE-200)", async () => {
  const e = await setup({ metricsToken: METRICS });
  try {
    const n = await addNode(e, "n1", 24);
    const secret = "very-secret-prompt-text";
    const s = await call(e, "POST", "/v1/chat/completions", ADMIN, chat(secret, { stream: true }));
    assert.equal(s.status, 200);
    assert.equal((await call(e, "POST", "/v1/chat/completions", ADMIN, { model: "missing-model", messages: [{ role: "user", content: "q" }] })).status, 503);
    assert.equal((await call(e, "GET", "/no/such/path", null)).status, 404);
    const out = (await call(e, "GET", "/metrics", METRICS)).text;
    assert.ok(out.includes('p2p_gateway_http_requests_total{route="inference",code="2xx"} 1\n'), out);
    assert.ok(out.includes('p2p_gateway_http_requests_total{route="inference",code="5xx"} 1\n'));
    assert.ok(out.includes('p2p_gateway_http_requests_total{route="nodes",code="2xx"} 1\n'));
    assert.ok(out.includes('p2p_gateway_http_requests_total{route="other",code="4xx"} 1\n'));
    assert.ok(out.includes('p2p_gateway_errors_total{code="no_capacity"} 1\n'));
    assert.ok(out.includes('p2p_gateway_nodes{state="online"} 1\n'));
    assert.ok(out.includes("p2p_gateway_inflight_requests 0\n"));
    for (const leak of [secret, "missing-model", ADMIN, ENROLL, METRICS, String(n.port), "/no/such/path", "n1"]) assert.ok(!out.includes(leak), leak);
  } finally { await done(e); }
});
