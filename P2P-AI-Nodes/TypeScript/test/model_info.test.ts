// The model_info command (src/model_info.ts, NODE-SPEC 3.2 "Model metadata"); same cases as the Go node's
// model_info_test.go and the Python node's tests/test_model_info.py. The record holds only the allow-list (no
// modelfile, template, licence or tokenizer data); model_info is refused exactly like run_inference by the policy; a
// bad request_id, a backend error and hostile backend values are handled. SECURITY tests: CWE-20, CWE-116, CWE-209.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { parse } from "../src/config.js";
import { reduceModelInfo } from "../src/model_info.js";
import { Node } from "../src/node.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0"; // deterministic: tests must not depend on the host GPU
const D1 = "1".repeat(64), D2 = "2".repeat(64);
const infoCmd = (id: string, body: any = {}) => ({ command_id: id, type: "model_info", model_info: { request_id: "mi_" + id, model_digest: D1, ...body } });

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

async function answer(gw: MockGateway, n: Node, c: any) {
  gw.send(c); await n.cycle();
  assert.ok(await waitFor(() => gw.results[c.command_id] !== undefined), "no result");
  return gw.results[c.command_id];
}

test("model_info returns only the allow-listed record", () => ready(async (gw, ol, n) => {
  assert.ok(gw.capabilities.features.includes("model_info_v1"));
  assert.deepEqual(gw.capabilities.engines, [{ kind: "ollama" }]); // NR-9: only the lane this node serves
  const r = await answer(gw, n, infoCmd("i1"));
  assert.equal(r.ok, true, JSON.stringify(r));
  const mi = r.model_info;
  assert.deepEqual(mi.details, { format: "gguf", family: "llama", parameter_size: "1.2B", quantization_level: "Q8_0", families: ["llama"] });
  assert.deepEqual(mi.model_info, { "general.architecture": "llama", "general.parameter_count": 1235814432, "llama.context_length": 131072, "llama.embedding_length": 2048 });
  assert.deepEqual(mi.capabilities, ["completion", "tools"]);
  assert.deepEqual(Object.keys(mi).sort(), ["capabilities", "details", "model_info"]);
  assert.deepEqual(ol.requests.filter(([p]) => p === "/api/show").map(([, b]) => b).at(-1), { model: "llama3.2:1b" });
}));

const refusals: [string, any, string][] = [
  ["bad-id", { request_id: "has space" }, "invalid_argument"],
  ["not-loaded", { model_digest: D2 }, "permission_denied"],
  ["not-allowed", { model_digest: "f".repeat(64) }, "permission_denied"],
  ["public-net", { origin: "public_network" }, "permission_denied"],
];
for (const [id, body, code] of refusals) {
  test(`model_info refused: ${id}`, () => ready(async (gw, _ol, n) => {
    const r = await answer(gw, n, infoCmd(id, body));
    assert.equal(r.ok, false); assert.equal(r.error.code, code, JSON.stringify(r));
  }));
}

test("a backend error is unavailable, without its text", () => ready(async (gw, ol, n) => {
  ol.showStatus = 500;
  const r = await answer(gw, n, infoCmd("down"));
  assert.deepEqual(r.error, { code: "unavailable", message: "backend unavailable" });
}));

test("reduceModelInfo drops hostile values", () => {
  const big: Record<string, number> = {};
  for (let i = 0; i < 40; i++) big[`a${String(i).padStart(2, "0")}.context_length`] = i;
  const out = reduceModelInfo({ details: { format: "GGUF\n", family: "a".repeat(33), parameter_size: "1e9", families: "llama" },
    model_info: big, capabilities: ["vision", "vision", 3, "Tools"] });
  assert.deepEqual(out.details, {});
  assert.equal(Object.keys(out.model_info).length, 16);
  assert.deepEqual(out.capabilities, ["vision"]);
  assert.deepEqual(reduceModelInfo({ model_info: { "llama.context_length": 1.5, "llama.block_count": -1, "x.vocab_size": true } }).model_info, {});
  for (const v of [null, "x", [], 3]) assert.deepEqual(reduceModelInfo(v), { details: {}, model_info: {}, capabilities: [] });
});
