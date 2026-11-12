// The embed command (src/embed.ts, NODE-SPEC 3.2 "Embeddings"); same cases as the Go node's embed_test.go and the
// Python node's tests/test_embed.py. Vectors are packed as little-endian float32 base64; embed is refused exactly like
// run_inference by the policy; input bounds, an invalid backend answer and the job slot are checked; the
// capabilities list the feature. SECURITY tests: hostile inputs and backend answers (CWE-20, CWE-400, CWE-209).
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { parse } from "../src/config.js";
import { EMBED_MAX_INPUTS, EMBED_MAX_INPUT_BYTES } from "../src/embed.js";
import { Node } from "../src/node.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0"; // deterministic: tests must not depend on the host GPU
const D1 = "1".repeat(64), D2 = "2".repeat(64);
const embedCmd = (id: string, body: any) => ({ command_id: id, type: "embed", embed: { request_id: "em_" + id, model_digest: D1, ...body } });
const decode = (s: string, dims: number) => {
  const b = Buffer.from(s, "base64");
  assert.equal(b.length, 4 * dims);
  return Array.from({ length: dims }, (_, i) => b.readFloatLE(4 * i));
};
const embedReqs = (ol: MockOllama) => ol.requests.filter(([p]) => p === "/api/embed").map(([, b]) => b);

/** A node with llama3.2:1b loaded, registered with the mock gateway. */
async function ready(fn: (gw: MockGateway, ol: MockOllama, n: Node) => Promise<void>) {
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": D1, "llama3.2:3b": D2, "random-model:1": "f".repeat(64) }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-"));
  const n = new Node(parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
    identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
    max_cpu_util_pct: 100, max_ram_util_pct: 100 })));
  ol.loaded.add("llama3.2:1b");
  try { await n.cycle(); await fn(gw, ol, n); } finally { n.shutdown(); await gw.close(); await ol.close(); }
}

/** Send one command, run a cycle and wait for its result. */
async function answer(gw: MockGateway, n: Node, c: any) {
  gw.send(c); await n.cycle();
  assert.ok(await waitFor(() => gw.results[c.command_id] !== undefined), "no result");
  return gw.results[c.command_id];
}

test("embed returns packed vectors and sends only the allowed fields", () => ready(async (gw, ol, n) => {
  assert.deepEqual(gw.capabilities.features, ["embed_v1", "model_info_v1"]);
  const r = await answer(gw, n, embedCmd("e1", { input: ["hello", "hi"], dimensions: 3, truncate: true, options: { context_tokens: 2048 } }));
  assert.equal(r.ok, true, JSON.stringify(r));
  const e = r.embed;
  assert.equal(e.dims, 3); assert.equal(e.vectors_b64.length, 2); assert.equal(e.prompt_eval_count, 2);
  assert.deepEqual(decode(e.vectors_b64[0], 3), [5, 0.5, -1]);
  assert.equal(decode(e.vectors_b64[1], 3)[0], 2);
  // The node sends the model by its own name and passes only the allowed options.
  assert.deepEqual(embedReqs(ol).at(-1), { model: "llama3.2:1b", input: ["hello", "hi"], truncate: true, dimensions: 3, options: { num_ctx: 2048 } });
  assert.ok(await waitFor(() => n.executor.activeJobs() === 0), "the job slot was not freed");
}));

const refusals: [string, any, string][] = [
  ["bad-id", { request_id: "has space", input: ["a"] }, "invalid_argument"],
  ["no-input", { input: [] }, "invalid_argument"],
  ["string-input", { input: "a" }, "invalid_argument"],
  ["empty-item", { input: ["a", ""] }, "invalid_argument"],
  ["token-ids", { input: [1] }, "invalid_argument"],
  ["too-many", { input: Array(EMBED_MAX_INPUTS + 1).fill("x") }, "invalid_argument"],
  ["too-large", { input: ["a".repeat(EMBED_MAX_INPUT_BYTES + 1)] }, "invalid_argument"],
  ["dims", { input: ["a"], dimensions: 0 }, "invalid_argument"],
  ["dims-bool", { input: ["a"], dimensions: true }, "invalid_argument"],
  ["dims-fraction", { input: ["a"], dimensions: 2.5 }, "invalid_argument"],
  ["truncate", { input: ["a"], truncate: "yes" }, "invalid_argument"],
  ["not-loaded", { input: ["a"], model_digest: D2 }, "permission_denied"],
  ["not-allowed", { input: ["a"], model_digest: "f".repeat(64) }, "permission_denied"],
  ["public-net", { input: ["a"], origin: "public_network" }, "permission_denied"],
  ["ctx", { input: ["a"], options: { context_tokens: 1e9 } }, "invalid_argument"],
];
for (const [cid, body, code] of refusals) {
  test(`embed refusal: ${cid}`, () => ready(async (gw, ol, n) => {
    const r = await answer(gw, n, embedCmd(cid, body));
    assert.equal(r.ok, false); assert.equal(r.error.code, code, JSON.stringify(r));
    assert.equal(embedReqs(ol).length, 0, "a refused embed reached the backend");
  }));
}

const backend: [string, any, number, string][] = [
  ["one vector for two inputs", { embeddings: [[1, 2]] }, 0, "internal"],
  ["unequal lengths", { embeddings: [[1, 2], [1]] }, 0, "internal"],
  ["does not fit a float32", { embeddings: [[1e39, 2], [1, 2]] }, 0, "internal"],
  ["empty vectors", { embeddings: [[], []] }, 0, "internal"],
  ["not a number", { embeddings: [[true, 2], [1, 2]] }, 0, "internal"],
  ["not a list", { embeddings: "x" }, 0, "internal"],
  ["backend error", null, 500, "unavailable"],
  ["fine", { embeddings: [[1, 2], [3, 4]] }, 0, ""],
];
for (const [name, reply, status, code] of backend) {
  test(`embed backend answer: ${name}`, () => ready(async (gw, ol, n) => {
    ol.embedReply = reply; ol.embedStatus = status;
    const r = await answer(gw, n, embedCmd("b", { input: ["a", "b"] }));
    if (code) {
      assert.equal(r.ok, false); assert.equal(r.error.code, code, JSON.stringify(r));
      // SECURITY: the backend's error is not echoed (CWE-209).
      assert.ok(!JSON.stringify(r).includes("backend failure"));
    } else {
      assert.equal(r.ok, true); assert.equal(r.embed.dims, 2);
      assert.deepEqual(decode(r.embed.vectors_b64[1], 2), [3, 4]);
    }
    assert.ok(await waitFor(() => n.executor.activeJobs() === 0), "the job slot was not freed");
  }));
}

test("an embed takes a job slot, so max_concurrent_jobs refuses it when none is free", () => ready(async (gw, ol, n) => {
  n.cfg.max_concurrent_jobs = 0;
  const r = await answer(gw, n, embedCmd("busy", { input: ["a"] }));
  assert.equal(r.ok, false); assert.equal(r.error.code, "resource_exhausted");
  assert.equal(embedReqs(ol).length, 0);
}));

test("no embed starts once shutdown has begun", () => ready(async (gw, ol, n) => {
  n.executor.shutdown();
  const r = await answer(gw, n, embedCmd("late", { input: ["a"] }));
  assert.equal(r.ok, false); assert.equal(r.error.code, "unavailable");
  assert.equal(embedReqs(ol).length, 0);
}));
