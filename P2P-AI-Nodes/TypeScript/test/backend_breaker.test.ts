// Tests for the backend circuit breaker (src/breaker.ts, wired into src/http.ts and src/ollama.ts): after a backend
// request that got no answer, every backend call fails at once until a probe reaches the backend again, and the node
// refuses run_inference with "unavailable" so the gateway fails over at once. The same cases as the Go node's
// backend_breaker_test.go and the Python node's test_backend_breaker.py.
// Security: bounded waits on a dead backend (NIST SC-5, CWE-400); an HTTP error from a live backend or a request the
// node stopped itself never opens the breaker.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import net from "node:net";
import { mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { BackendDown, Breaker } from "../src/breaker.js";
import { Http } from "../src/http.js";
import { PolicyError } from "../src/netpolicy.js";
import { OllamaClient } from "../src/ollama.js";
import { parse } from "../src/config.js";
import { Node } from "../src/node.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0";
Breaker.probeEveryMs = 50; // probe fast, so recovery is seen within the test

/** A minimal backend: every GET answers `status` with an empty model list. Listens on `port` (0 = any free one). */
async function serve(port = 0, status = 200): Promise<http.Server> {
  const s = http.createServer((_req, res) => {
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ models: [], version: "x" }));
  });
  await new Promise<void>((resolve, reject) => { s.once("error", reject); s.listen(port, "127.0.0.1", () => resolve()); });
  return s;
}
const portOf = (s: http.Server) => (s.address() as net.AddressInfo).port;
async function stop(s: http.Server) { s.closeAllConnections(); await new Promise((r) => s.close(r)); }

test("an unreachable backend fails at once and the breaker closes when it comes back", async () => {
  const srv = await serve();
  const port = portOf(srv);
  const o = new OllamaClient(`http://127.0.0.1:${port}`);
  assert.deepEqual(await o.tags(), []);
  assert.equal(o.down(), false);
  await stop(srv); // the backend is gone
  await assert.rejects(o.tags());
  assert.equal(o.down(), true, "the breaker did not open after a request with no answer");
  const t0 = Date.now();
  await assert.rejects(o.ps(), BackendDown);
  assert.ok(Date.now() - t0 < 50, "an open breaker still waited");
  assert.equal(await o.alive(), false);
  let back: http.Server;
  try { back = await serve(port); } catch { return; } // the port was taken meanwhile: recovery cannot be shown here
  try {
    assert.ok(await waitFor(() => !o.down(), 5000), "the breaker did not close after the backend came back");
    assert.deepEqual(await o.tags(), []);
  } finally { await stop(back); }
});

test("an HTTP error from a live backend does not open the breaker", async () => {
  const srv = await serve(0, 500);
  try {
    const o = new OllamaClient(`http://127.0.0.1:${portOf(srv)}`);
    await assert.rejects(o.tags());
    assert.equal(o.down(), false, "an HTTP 500 opened the breaker");
  } finally { await stop(srv); }
});

test("a free port that never answered opens the breaker", async () => {
  const s = net.createServer();
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", () => r()));
  const port = (s.address() as net.AddressInfo).port;
  await new Promise((r) => s.close(r));
  const o = new OllamaClient(`http://127.0.0.1:${port}`);
  await assert.rejects(o.tags());
  assert.equal(o.down(), true);
});

test("an address the policy refused does not open the breaker", async () => {
  // A lookup that answers like policyLookup for a name that resolved only to refused addresses (netpolicy.ts).
  const refuse = (_h: string, _o: any, cb: any) => {
    const e: any = new PolicyError("ollama_url resolved only to addresses the node policy does not allow");
    e.code = "EPOLICY";
    (typeof _o === "function" ? _o : cb)(e);
  };
  const br = new Breaker(async () => undefined);
  const h = new Http("http://backend.test:11434", undefined, 5000, refuse, br);
  await assert.rejects(h.json("GET", "/api/tags"), PolicyError);
  assert.equal(br.isOpen(), false, "a policy refusal opened the breaker");
});

/** A lookup that fails after `ms` with a DNS error, like a lookup of a stopped container's name. */
const failingLookup = (ms: number) => (_h: string, o: any, cb: any) => {
  const done = typeof o === "function" ? o : cb;
  const t = setTimeout(() => done(Object.assign(new Error("getaddrinfo EAI_AGAIN backend.test"), { code: "EAI_AGAIN" })), ms);
  t.unref();
};

test("requests still resolving the name fail at once when the breaker opens", async () => {
  // Node.js resolves names on 4 threads; requests queued behind slow lookups of a dead name must not wait them out.
  const br = new Breaker(async () => { throw new Error("still down"); });
  const slow = new Http("http://backend.test:11434", undefined, 5000, failingLookup(3000), br);
  const fast = new Http("http://backend.test:11434", undefined, 5000, failingLookup(50), br);
  // A socket still resolving its name holds no event-loop handle, and the fake lookups' timers are unref'd, so on
  // Linux (Node 22.23, cloud retest 2026-11-15) the loop drained and the test was cancelled before the 50 ms lookup
  // fired. A running node always has its heartbeat loop; this timer stands in for it while the test waits.
  const keepAlive = setInterval(() => {}, 1000);
  try {
    const t0 = Date.now();
    const waiting = slow.json("GET", "/api/ps");
    await assert.rejects(fast.json("GET", "/api/tags")); // its failed lookup opens the breaker
    await assert.rejects(waiting, BackendDown);
    assert.ok(Date.now() - t0 < 1000, `the waiting request took ${Date.now() - t0} ms`);
    assert.equal(br.isOpen(), true);
  } finally { clearInterval(keepAlive); }
});

test("a connected request is not cut short when the breaker opens", async () => {
  const s = http.createServer(() => { /* reached the backend, which is still working on it */ });
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", () => r()));
  try {
    const br = new Breaker(async () => undefined);
    const h = new Http(`http://127.0.0.1:${portOf(s)}`, undefined, 5000, undefined, br);
    const p = h.json("GET", "/api/generate").then(() => "answered", (e) => `failed: ${e.message}`);
    await new Promise((r) => setTimeout(r, 100)); // connected and waiting for the answer
    br.trip(); // another request found the backend unreachable
    const state = await Promise.race([p, new Promise((r) => setTimeout(() => r("pending"), 200))]);
    assert.equal(state, "pending", "the open breaker failed a request that had already reached the backend");
  } finally { s.closeAllConnections(); await new Promise((r) => s.close(r)); }
});

test("a stream the node stops itself does not open the breaker", async () => {
  // The backend accepts the request and stays silent; the eval worker's abort ends it (http.ts abortableLines).
  const s = http.createServer(() => { /* never answers */ });
  await new Promise<void>((r) => s.listen(0, "127.0.0.1", () => r()));
  try {
    const o = new OllamaClient(`http://127.0.0.1:${portOf(s)}`);
    const st = o.generateStream("m", "hi", 4);
    const first = st.lines.next();
    await new Promise((r) => setTimeout(r, 50)); // the request is open and waiting
    st.abort();
    await assert.rejects(first);
    assert.equal(o.down(), false, "a request the node stopped opened the breaker");
  } finally { s.closeAllConnections(); await new Promise((r) => s.close(r)); }
});

test("run_inference is refused as unavailable while the backend is down", async () => {
  const D = "1".repeat(64);
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": D }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-breaker-"));
  const n = new Node(parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1",
    gateway_public_key_hex: gw.pub.toString("hex"), identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: "",
    hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] }, max_cpu_util_pct: 100, max_ram_util_pct: 100 })));
  ol.loaded.add("llama3.2:1b");
  try {
    await n.cycle(); // registered, with the model loaded
    await ol.close(); // the backend dies
    gw.send({ command_id: "c1", type: "run_inference", run_inference: { job_id: "j1", model_digest: D, prompt: "hi" } });
    const t0 = Date.now();
    await n.cycle();
    assert.ok(await waitFor(() => gw.results.c1 !== undefined), "no result");
    assert.equal(gw.results.c1.ok, false);
    assert.deepEqual(gw.results.c1.error, { code: "unavailable", message: "backend unreachable" });
    assert.deepEqual(gw.events.j1?.at(-1), { type: "error", error: { code: "unavailable", message: "backend unreachable" } });
    assert.ok(Date.now() - t0 < 3000, `the refusal took ${Date.now() - t0} ms`);
  } finally { n.shutdown(); await gw.close(); }
});
