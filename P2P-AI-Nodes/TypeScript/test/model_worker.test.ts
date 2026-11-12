// Model commands on the model worker (NODE-SPEC 3.2 "Model commands"; same cases as the Go node's
// modelwork_test.go and the Python node's tests/test_model_worker.py): heartbeats go on during a long pull, the queue
// is bounded (CWE-770), and shutdown stops a running pull at its next progress line with unavailable / shutting down.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { parse } from "../src/config.js";
import { MAX_MODEL_QUEUE, Node } from "../src/node.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0"; // deterministic: tests must not depend on the host GPU
const D1 = "1".repeat(64), PD = "e".repeat(64);
const cmd = (id: string, type: string, body: any) => ({ command_id: id, type, [type]: body });
const pullCmd = (id: string) => cmd(id, "load_model", { model: { name: "llama3.1:8b", digest: PD } });
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function pulling(fn: (gw: MockGateway, ol: MockOllama, n: Node) => Promise<void>) {
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": D1 }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-"));
  const n = new Node(parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
    identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
    max_cpu_util_pct: 100, max_ram_util_pct: 100, allow_pull: true, max_model_disk_gb: 100 })));
  try { await fn(gw, ol, n); } finally { n.shutdown(); await n.modelWork; await gw.close(); await ol.close(); }
}

/** The mock's next pull streams `lines` progress lines 50 ms apart, then succeeds. */
function slowPull(ol: MockOllama, lines: number) {
  ol.pullEvents = [{ status: "pulling manifest" },
    ...Array.from({ length: lines }, (_, i) => ({ status: "pulling", digest: "sha256:" + "a".repeat(64), total: 1000, completed: i })),
    { status: "success" }];
  ol.pullSize = 1000; ol.pullDelay = 0.05;
}

test("heartbeats continue during a long pull", () => pulling(async (gw, ol, n) => {
  slowPull(ol, 30); // about 1.5 s
  await n.cycle();
  gw.send(pullCmd("p"));
  const start = Date.now();
  await n.cycle();
  assert.ok(Date.now() - start < 1000, "the cycle waited for the download");
  const before = gw.heartbeats.length;
  for (let i = 0; i < 3; i++) await n.cycle();
  assert.equal(gw.heartbeats.length, before + 3);
  assert.ok(!("p" in gw.results), "the pull answered before it ended");
  assert.ok(n.modelBusy && n.realWorkBusy(), "a model change is real work for idle checks");
  assert.ok(await waitFor(() => gw.results.p !== undefined));
  assert.equal(gw.results.p?.ok, true, JSON.stringify(gw.results.p));
  assert.ok(ol.loaded.has("llama3.1:8b"));
}));

test("the model queue is bounded", () => pulling(async (gw, ol, n) => {
  slowPull(ol, 20);
  await n.cycle();
  gw.send(pullCmd("p"));
  await n.cycle(); // the worker took "p" off the queue at once
  const ids = Array.from({ length: MAX_MODEL_QUEUE + 1 }, (_, i) => `u${i}`);
  for (const id of ids) gw.send(cmd(id, "unload_model", { digest: D1 }));
  await n.cycle();
  assert.deepEqual(gw.results[ids[ids.length - 1]!]?.error, { code: "resource_exhausted", message: "model queue full" });
  await n.modelWork;
  assert.equal(gw.results.p?.ok, true);
  for (const id of ids.slice(0, -1)) assert.ok(gw.results[id] !== undefined, id);
}));

test("shutdown stops a running pull", () => pulling(async (gw, ol, n) => {
  slowPull(ol, 200); // about 10 s if it ran to the end
  await n.cycle();
  gw.send(pullCmd("p"));
  gw.send(cmd("u", "unload_model", { digest: D1 }));
  await n.cycle();
  await sleep(200); // the download is under way
  const start = Date.now();
  n.shutdown();
  await n.modelWork;
  assert.ok(Date.now() - start < 2000, `stop took ${Date.now() - start} ms`);
  for (const id of ["p", "u"]) assert.deepEqual(gw.results[id]?.error, { code: "unavailable", message: "shutting down" }, id);
  assert.ok(!("llama3.1:8b" in ol.installed) && !ol.loaded.has("llama3.1:8b"));
}));

test("a model command after shutdown is refused", () => pulling(async (gw, _ol, n) => {
  await n.cycle();
  n.shutdown();
  await n.enqueueModel(pullCmd("late"));
  assert.equal(gw.results.late?.error.code, "unavailable");
  assert.equal(n.modelBusy, false);
}));

test("reconcile does not wait for a running model command", () => pulling(async (gw, ol, n) => {
  slowPull(ol, 30);
  await n.cycle();
  gw.send(pullCmd("p"));
  await n.cycle();
  assert.ok(await waitFor(() => ol.requests.some(([p]) => p === "/api/pull")), "no pull"); // past its policy check
  ol.loaded.add("llama3.2:1b");
  n.cfg.max_loaded_models = 0; // now over the cap
  const start = Date.now();
  await n.reconcile();
  assert.ok(Date.now() - start < 500 && ol.loaded.has("llama3.2:1b"), "reconcile waited for the pull");
  await n.modelWork;
  await n.reconcile();
  assert.equal(ol.loaded.size, 0);
}));
