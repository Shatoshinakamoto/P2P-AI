// Tests of the bounded Ollama status reads (src/ollama.ts statusRead, NODE-SPEC 3 "Heartbeats while busy"): /api/tags and
// /api/ps run on the heartbeat loop and before a job is acknowledged, so a busy backend may hold them up for at most
// STATUS.timeoutMs, after which the last good answer (at most STATUS.staleMs old) is used; with nothing usable cached a
// read gets STATUS.coldTimeoutMs. Same cases as the Python node's tests/test_status_timeout.py.
// Security: bounded waits (CWE-400); a stale answer is only the node's own earlier reading and expires; a read time-out
// does not open the breaker, while a dead backend still fails fast (fail closed, NIST SI-17).
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import type { AddressInfo } from "node:net";
import { OllamaClient, STATUS } from "../src/ollama.js";

const MODEL = { name: "m:1b", model: "m:1b", digest: "A".repeat(64), size: 10, size_vram: 5 };
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** A loopback backend whose every answer waits `delay.ms`; `close` stops it. */
async function slowBackend(): Promise<{ url: string; delay: { ms: number }; close: () => Promise<void> }> {
  const delay = { ms: 0 };
  const srv = http.createServer((_req, res) => {
    const t = setTimeout(() => {
      const body = JSON.stringify({ models: [MODEL], version: "x" });
      res.writeHead(200, { "Content-Type": "application/json", "Content-Length": Buffer.byteLength(body) });
      res.end(body);
    }, delay.ms);
    res.on("close", () => clearTimeout(t)); // the client gave up (the time-out under test)
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const url = `http://127.0.0.1:${(srv.address() as AddressInfo).port}`;
  return { url, delay, close: () => new Promise<void>((r) => { srv.closeAllConnections(); srv.close(() => r()); }) };
}

/** Shortened bounds for one test; restored afterwards. */
async function withBounds(fn: () => Promise<void>) {
  const saved = { ...STATUS };
  Object.assign(STATUS, { timeoutMs: 300, staleMs: 1500, coldTimeoutMs: 1000, retryMs: 2000 });
  try { await fn(); } finally { Object.assign(STATUS, saved); }
}

test("a slow status read returns the last good answer fast", () => withBounds(async () => {
  const b = await slowBackend();
  try {
    const o = new OllamaClient(b.url);
    assert.deepEqual((await o.tags()).map((t) => t.name), ["m:1b"]);
    assert.deepEqual((await o.ps()).map((m) => m.digest), ["a".repeat(64)]);
    b.delay.ms = 2000; // busy now: every status read would take 2 s
    const t0 = performance.now();
    assert.deepEqual((await o.tags()).map((t) => t.name), ["m:1b"]);
    assert.deepEqual((await o.ps()).map((m) => m.name), ["m:1b"]);
    const took = performance.now() - t0;
    assert.ok(took < 1500, `a slow backend held the status reads up for ${took} ms`);
    assert.equal(o.down(), false, "a read time-out opened the breaker");
  } finally { await b.close(); }
}));

test("within the retry window the cached answer is used without a new wait", () => withBounds(async () => {
  const b = await slowBackend();
  try {
    const o = new OllamaClient(b.url);
    await o.ps();
    b.delay.ms = 2000;
    await o.ps(); // times out once (300 ms)
    const t0 = performance.now();
    await o.ps();
    assert.ok(performance.now() - t0 < 150, "the read waited for the backend again inside the retry window");
  } finally { await b.close(); }
}));

test("a stale answer expires", () => withBounds(async () => {
  const b = await slowBackend();
  try {
    const o = new OllamaClient(b.url);
    await o.ps();
    b.delay.ms = 3000;
    await sleep(1600); // past STATUS.staleMs
    await assert.rejects(o.ps(), /timeout/);
  } finally { await b.close(); }
}));

test("with nothing cached a read gets the longer cold bound", () => withBounds(async () => {
  const b = await slowBackend();
  try {
    const o = new OllamaClient(b.url);
    b.delay.ms = 600; // longer than STATUS.timeoutMs, shorter than STATUS.coldTimeoutMs
    assert.deepEqual((await o.tags()).map((t) => t.name), ["m:1b"], "a first read was cut at the short bound");
    b.delay.ms = 1500; // longer than the cold bound too
    const o2 = new OllamaClient(b.url);
    const t0 = performance.now();
    await assert.rejects(o2.ps(), /timeout/);
    assert.ok(performance.now() - t0 < 1400, "the cold read was not bounded");
  } finally { await b.close(); }
}));

test("a backend that is gone still fails fast and is never hidden behind the cache", () => withBounds(async () => {
  const b = await slowBackend();
  const o = new OllamaClient(b.url);
  await o.ps();
  await b.close(); // nothing listens any more: the connect is refused
  await assert.rejects(o.ps());
  assert.equal(o.down(), true, "a refused connect did not open the breaker");
  await assert.rejects(o.tags());
}));
