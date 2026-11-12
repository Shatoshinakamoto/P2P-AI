/**
 * client.test.ts -- tests of the TypeScript client against node:http / node:https test gateways.
 *
 * What it checks: the URL, key and option checks of the constructor; the headers sent and the base
 * path; the error format and that no error or inspect output holds the key; redirects are not
 * followed; the response, SSE line and download caps; streamed chat (comments, chunks, [DONE], error
 * events, a cut stream, early break); id allow-lists (nothing is sent for a bad id); multipart upload
 * (Buffer and stream); download digest checks; TLS with a private CA, without it, and a server limited
 * to TLS 1.1 (openssl makes the certificates; the TLS test is skipped without it).
 * SECURITY: CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-400, CWE-345, CWE-532, CWE-117.
 */
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import * as http from "node:http";
import * as https from "node:https";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Readable, Writable } from "node:stream";
import { test } from "node:test";
import { inspect } from "node:util";

import { APIError, Client, InvalidIdError, MAX_SSE_LINE } from "../src/index.js";

const KEY = "p2p-test-0123456789abcdef0123456789abcdef";

type Handler = (req: http.IncomingMessage, res: http.ServerResponse, body: Buffer) => void;

async function serve(h: Handler): Promise<{ url: string; hits: () => number; close: () => Promise<void> }> {
  let hits = 0;
  const srv = http.createServer((req, res) => {
    hits++;
    const parts: Buffer[] = [];
    req.on("data", (c: Buffer) => parts.push(c));
    req.on("end", () => h(req, res, Buffer.concat(parts)));
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const { port } = srv.address() as AddressInfo;
  return {
    url: `http://127.0.0.1:${port}`, hits: () => hits,
    close: () => new Promise((r) => { srv.closeAllConnections(); srv.close(() => r()); }),
  };
}

function json(res: http.ServerResponse, status: number, v: unknown, headers: Record<string, string> = {}): void {
  res.writeHead(status, { "Content-Type": "application/json", ...headers });
  res.end(typeof v === "string" ? v : JSON.stringify(v));
}

test("constructor checks", () => {
  for (const u of ["https://gw.example:8080", "http://127.0.0.1:8080", "http://[::1]:1/", "http://localhost:9/base/"]) {
    assert.doesNotThrow(() => new Client(u, KEY), u);
  }
  for (const u of ["", "gw.example", "ftp://gw.example", "http://gw.example", "http://10.0.0.1:8080",
    "https://user:pw@gw.example", "https://gw.example/?a=1", "https://gw.example/#x", "http://127.0.0.2.example"]) {
    assert.throws(() => new Client(u, KEY), Error, u);
  }
  assert.doesNotThrow(() => new Client("http://gw.example", KEY, { allowInsecureHttp: true }));
  for (const k of ["", "a\r\nX-Evil: 1", "a b", "k".repeat(513), "kéy"]) {
    assert.throws(() => new Client("https://gw.example", k), (e: Error) => k === "" || !e.message.includes(k));
  }
  assert.throws(() => new Client("https://gw.example", KEY, { trust: "root" as "private" }));
  const dir = mkdtempSync(join(tmpdir(), "p2pai-ts-"));
  try {
    assert.throws(() => new Client("https://gw.example", KEY, { caFile: join(dir, "none.pem") }));
    writeFileSync(join(dir, "bad.pem"), "not a cert");
    assert.throws(() => new Client("https://gw.example", KEY, { caFile: join(dir, "bad.pem") }));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
  assert.throws(() => new Client("https://gw.example", KEY, { userAgent: "a\nb" }));
  const c = new Client("https://gw.example/x/", KEY);
  assert.equal(c.baseUrl, "https://gw.example/x");
  // SECURITY: neither String() nor inspect() shows the key (CWE-532).
  assert.ok(!String(c).includes(KEY) && !inspect(c, { showHidden: true }).includes(KEY));
});

test("headers and base path", async () => {
  let seen: http.IncomingHttpHeaders = {};
  let path = "";
  const s = await serve((req, res) => { seen = req.headers; path = req.url ?? ""; json(res, 200, { status: "ok", nodes_online: 3 }); });
  try {
    const c = new Client(s.url, KEY);
    assert.deepEqual(await c.health(), { status: "ok", nodes_online: 3 });
    assert.equal(seen.authorization, `Bearer ${KEY}`);
    assert.match(String(seen["user-agent"]), /^p2pai-ts\//);
    assert.equal(seen["x-p2p-trust"], undefined);
    assert.equal(path, "/health");
    const c2 = new Client(s.url + "/prefix/", KEY, { trust: "private", userAgent: "app/1" });
    await c2.health();
    assert.equal(path, "/prefix/health");
    assert.equal(seen["x-p2p-trust"], "private");
    assert.match(String(seen["user-agent"]), /^app\/1 p2pai-ts\//);
    c.close();
    c2.close();
  } finally {
    await s.close();
  }
});

test("API errors", async () => {
  const s = await serve((req, res) => {
    if (req.url === "/v1/usage") {
      json(res, 429, '{"error":{"message":"quota\\u001b[31m exceeded\\nforged","type":"rate_limit","code":"quota_exceeded"}}',
        { "X-Request-Id": "req-0123456789abcdef", "Retry-After": "30" });
    } else if (req.url === "/v1/files") json(res, 401, { error: "invalid key" });
    else { res.writeHead(502); res.end("<html>bad gateway</html>"); }
  });
  const c = new Client(s.url, KEY);
  try {
    await assert.rejects(c.usage(), (e: unknown) => {
      assert.ok(e instanceof APIError);
      assert.equal(e.status, 429);
      assert.equal(e.code, "quota_exceeded");
      assert.equal(e.retryAfter, 30);
      assert.equal(e.requestId, "req-0123456789abcdef");
      // SECURITY: control characters removed, and no key in the error (CWE-117, CWE-532).
      assert.ok(!/[\u001b\n]/.test(e.message) && !e.message.includes(KEY));
      return true;
    });
    await assert.rejects(c.files(), (e: unknown) => e instanceof APIError && e.status === 401 && e.detail === "invalid key");
    await assert.rejects(c.models(), (e: unknown) => e instanceof APIError && e.status === 502 && e.detail === "");
  } finally {
    c.close();
    await s.close();
  }
});

test("redirects are not followed", async () => {
  const other = await serve((_req, res) => json(res, 200, {}));
  const s = await serve((_req, res) => { res.writeHead(302, { Location: other.url + "/steal" }); res.end(); });
  const c = new Client(s.url, KEY);
  try {
    await assert.rejects(c.models(), (e: unknown) => e instanceof APIError && e.status === 302);
    assert.equal(other.hits(), 0, "the redirect was followed");
  } finally {
    c.close();
    await s.close();
    await other.close();
  }
});

test("response cap and bad JSON", async () => {
  const s = await serve((req, res) => {
    if (req.url === "/v1/models") json(res, 200, { data: [{ id: "m".repeat(2000) }] });
    else json(res, 200, '{"data":');
  });
  const c = new Client(s.url, KEY, { maxResponseBytes: 1024 });
  try {
    await assert.rejects(c.models(), /maxResponseBytes/);
    await assert.rejects(c.usage(), /not valid JSON/);
  } finally {
    c.close();
    await s.close();
  }
});

test("chat: typed fields win over extra", async () => {
  let body: Record<string, unknown> = {};
  const s = await serve((_req, res, raw) => {
    body = JSON.parse(raw.toString());
    json(res, 200, { id: "c1", object: "chat.completion", created: 1, model: "m:1b",
      choices: [{ index: 0, message: { role: "assistant", content: "pong" }, finish_reason: "stop" }],
      usage: { prompt_tokens: 3, completion_tokens: 1, total_tokens: 4 } });
  });
  const c = new Client(s.url, KEY);
  try {
    const r = await c.chat({ model: "m:1b", temperature: 0.2,
      messages: [{ role: "user", content: "ping" }, { role: "user", content: [{ type: "text", text: "x" }] }],
      extra: { model: "evil", stream: true, messages: [], p2p: { tools: "inline" } } });
    assert.equal(r.choices[0].message.content, "pong");
    assert.equal(r.usage?.total_tokens, 4);
    assert.equal(body.model, "m:1b");
    assert.equal(body.stream, false);
    assert.equal(body.temperature, 0.2);
    assert.deepEqual(body.p2p, { tools: "inline" });
    assert.equal((body.messages as unknown[]).length, 2);
    assert.equal(body.extra, undefined);
  } finally {
    c.close();
    await s.close();
  }
});

function sse(lines: string[]): Handler {
  return (req, res, raw) => {
    const b = JSON.parse(raw.toString() || "{}");
    if (b.stream !== true || req.headers.accept !== "text/event-stream") { res.writeHead(400); res.end(); return; }
    res.writeHead(200, { "Content-Type": "text/event-stream", "X-Request-Id": "req-s" });
    res.end(lines.map((l) => l + "\n").join(""));
  };
}

const chunk = (s: string) => `data: ${JSON.stringify({ choices: [{ index: 0, delta: { content: s } }] })}`;

async function readStream(c: Client): Promise<string> {
  let out = "";
  for await (const ch of c.chatStream({ model: "m", messages: [{ role: "user", content: "x" }] })) {
    out += ch.choices[0]?.delta.content ?? "";
  }
  return out;
}

test("chat stream", async () => {
  const cases: Array<[string[], (c: Client) => Promise<void>]> = [
    [[': p2p {"stage":"queued"}', "", chunk("hel"), "", "event: x", "id: 4", chunk("lo"), "", "data: [DONE]", "", chunk("after")],
      async (c) => assert.equal(await readStream(c), "hello")],
    [[chunk("a"), 'data: {"error":{"message":"node lost","code":"upstream_error"}}', chunk("b")],
      async (c) => assert.rejects(readStream(c), (e: unknown) => e instanceof APIError && e.code === "upstream_error" && e.requestId === "req-s")],
    [[chunk("a")], async (c) => assert.rejects(readStream(c), /before \[DONE\]/)],
    // SECURITY: a line over 1 MiB ends the stream (CWE-400).
    [["data: " + "x".repeat(MAX_SSE_LINE + 10)], async (c) => assert.rejects(readStream(c), /1 MiB/)],
    [["data: {not json"], async (c) => assert.rejects(readStream(c), /not valid JSON/)],
  ];
  for (const [lines, check] of cases) {
    const s = await serve(sse(lines));
    const c = new Client(s.url, KEY);
    try {
      await check(c);
    } finally {
      c.close();
      await s.close();
    }
  }
  // Not an event stream.
  const s = await serve((_req, res) => json(res, 200, {}));
  const c = new Client(s.url, KEY);
  try {
    await assert.rejects(readStream(c), /event stream/);
  } finally {
    c.close();
    await s.close();
  }
  // Breaking out early closes the stream without an error.
  const s2 = await serve(sse([chunk("a"), chunk("b"), "data: [DONE]"]));
  const c2 = new Client(s2.url, KEY);
  try {
    for await (const ch of c2.chatStream({ model: "m", messages: [] })) {
      assert.equal(ch.choices[0].delta.content, "a");
      break;
    }
  } finally {
    c2.close();
    await s2.close();
  }
});

test("ids are checked before sending", async () => {
  const s = await serve((_req, res) => json(res, 200, {}));
  const c = new Client(s.url, KEY);
  try {
    for (const id of ["", "../admin", "a/b", "a?b", "a%2fb", "a".repeat(129), "a b"]) {
      assert.throws(() => c.file(id), InvalidIdError, id);
      assert.throws(() => c.project(id), InvalidIdError, id);
      assert.throws(() => c.job(id), InvalidIdError, id);
      await assert.rejects(c.deleteFile(id), InvalidIdError);
      await assert.rejects(c.downloadFile(id, new Writable({ write: (_c, _e, cb) => cb() })), InvalidIdError);
    }
    for (const m of ["", "../x", "a/../b", "m?x", "-m"]) assert.throws(() => c.model(m), InvalidIdError, m);
    for (const p of ["/admin", "/v1/../admin", "/v1/x?y=1", "/v1/a%2f", "/v1//x", "v1/x", "/v1/x/"]) {
      assert.throws(() => c.raw("GET", p), /clean/, p);
    }
    assert.throws(() => c.raw("TRACE" as "GET", "/v1/x"));
    assert.equal(s.hits(), 0, "requests were sent for bad ids");
    await c.model("library/qwen2.5:7b");
    await c.raw("GET", "/v1/toolkits");
    assert.equal(s.hits(), 2);
  } finally {
    c.close();
    await s.close();
  }
});

test("upload", async () => {
  const s = await serve((req, res, raw) => {
    const ct = String(req.headers["content-type"]);
    const boundary = /boundary=(\S+)/.exec(ct)?.[1] ?? "";
    const text = raw.toString("latin1");
    const name = /filename="([^"]*)"/.exec(text)?.[1];
    const purpose = /name="purpose"\r\n\r\n([^\r]*)/.exec(text)?.[1] ?? "";
    const content = text.split("\r\n\r\n").slice(-1)[0].replace(`\r\n--${boundary}--\r\n`, "");
    json(res, 201, { id: "a".repeat(32), bytes: content.length, filename: name, purpose, state: "available" });
  });
  const c = new Client(s.url, KEY);
  try {
    let f = await c.uploadFile("..\\dir/../notes.txt", Buffer.from("hello"), "assistants");
    assert.deepEqual([f.filename, f.bytes, f.purpose], ["notes.txt", 5, "assistants"]);
    f = await c.uploadFile("s.txt", Readable.from([Buffer.from("ab"), Buffer.from("cde")]));
    assert.deepEqual([f.filename, f.bytes, f.purpose], ["s.txt", 5, ""]);
    for (const n of ["", "/", "a\nb", 'a"b']) await assert.rejects(c.uploadFile(n, Buffer.from("x")), /invalid file name/, n);
    // A reader error aborts the upload.
    const bad = new Readable({ read() { this.destroy(new Error("disk error")); } });
    await assert.rejects(c.uploadFile("x.txt", bad));
  } finally {
    c.close();
    await s.close();
  }
});

test("download", async () => {
  const content = "file content";
  const etag = `"${createHash("sha256").update(content).digest("hex")}"`;
  const s = await serve((req, res) => {
    if (req.url === `/v1/files/${"a".repeat(32)}/content`) { res.writeHead(200, { ETag: etag }); res.end(content); }
    else if (req.url === `/v1/files/${"b".repeat(32)}/content`) { res.writeHead(200, { ETag: etag }); res.end("tampered"); }
    else { res.writeHead(200); res.end("z".repeat(100)); }
  });
  const c = new Client(s.url, KEY, { maxDownloadBytes: 50 });
  const sink = () => {
    const parts: Buffer[] = [];
    return { w: new Writable({ write: (ch, _e, cb) => { parts.push(ch); cb(); } }), text: () => Buffer.concat(parts).toString() };
  };
  try {
    const out = sink();
    assert.equal(await c.downloadFile("a".repeat(32), out.w), content.length);
    assert.equal(out.text(), content);
    await assert.rejects(c.downloadFile("b".repeat(32), sink().w), /SHA-256/);
    await assert.rejects(c.downloadFile("c".repeat(32), sink().w), /maxDownloadBytes/);
  } finally {
    c.close();
    await s.close();
  }
});

test("projects, runs, embeddings, usage, job", async () => {
  let runBody: Record<string, unknown> = {};
  const s = await serve((req, res, raw) => {
    if (req.method === "POST" && req.url === "/v1/projects") {
      json(res, 201, { id: "1".repeat(32), name: JSON.parse(raw.toString()).name, role: "owner", members: {} });
    } else if (req.url === "/v1/projects") json(res, 200, { object: "list", data: [{ id: "p1", name: "a", role: "viewer" }] });
    else if (req.method === "DELETE") json(res, 200, { deleted: true });
    else if (req.url === "/v1/runs") { runBody = JSON.parse(raw.toString()); json(res, 200, { job_id: "run-1", status: "succeeded" }); }
    else if (req.url === "/v1/embeddings") json(res, 200, { model: "e", data: [{ index: 0, embedding: [1, 0.5] }] });
    else if (req.url === "/v1/usage") json(res, 200, { key_id: "k1", role: "user", total_tokens: 7, monthly_cap: 100, remaining: 93 });
    else if (req.url === "/v1/jobs/job-1") json(res, 200, { state: "running" });
    else json(res, 404, { error: { message: "not found", code: "not_found" } });
  });
  const c = new Client(s.url, KEY);
  try {
    const p = await c.createProject("demo");
    assert.deepEqual([p.name, p.role], ["demo", "owner"]);
    assert.throws(() => c.createProject(" "));
    assert.equal((await c.projects())[0].role, "viewer");
    await c.deleteProject(p.id);
    assert.throws(() => c.run({ steps: [] }));
    const ev = await c.run({ steps: [{ argv: ["echo", "hi"] }], wall_s: 30 });
    assert.equal(ev.status, "succeeded");
    assert.equal(runBody.wall_s, 30);
    assert.equal((await c.embeddings({ model: "e", input: "x" })).data[0].embedding[1], 0.5);
    assert.equal((await c.usage()).remaining, 93);
    assert.equal((await c.job("job-1")).state, "running");
  } finally {
    c.close();
    await s.close();
  }
});

function haveOpenssl(): boolean {
  try {
    execFileSync("openssl", ["version"], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

test("TLS: private CA, unknown CA, TLS 1.1 refused", { skip: !haveOpenssl() && "openssl is not installed" }, async () => {
  const dir = mkdtempSync(join(tmpdir(), "p2pai-tls-"));
  try {
    const key = join(dir, "key.pem");
    const cert = join(dir, "cert.pem");
    // A self-signed P-256 certificate for 127.0.0.1; it is its own CA (test only).
    execFileSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes",
      "-keyout", key, "-out", cert, "-days", "1", "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1"],
    { stdio: "ignore" });
    const start = async (opts: https.ServerOptions) => {
      const srv = https.createServer({ key: readFileSync(key), cert: readFileSync(cert), ...opts },
        (_req, res) => json(res, 200, { data: [{ id: "m:1b" }] }));
      await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
      return { srv, url: `https://127.0.0.1:${(srv.address() as AddressInfo).port}` };
    };
    const a = await start({});
    const ok = new Client(a.url, KEY, { caFile: cert });
    assert.equal((await ok.models())[0].id, "m:1b");
    ok.close();
    // SECURITY: without the CA the certificate is refused (CWE-295).
    const noCa = new Client(a.url, KEY);
    await assert.rejects(noCa.models(), /certificate/);
    noCa.close();
    a.srv.closeAllConnections();
    a.srv.close();
    // SECURITY: a server limited to TLS 1.1 is refused (NIST SP 800-52r2).
    const old = await start({ minVersion: "TLSv1", maxVersion: "TLSv1.1", ciphers: "DEFAULT:@SECLEVEL=0" });
    const c = new Client(old.url, KEY, { caFile: cert });
    await assert.rejects(c.models());
    c.close();
    old.srv.closeAllConnections();
    old.srv.close();
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
