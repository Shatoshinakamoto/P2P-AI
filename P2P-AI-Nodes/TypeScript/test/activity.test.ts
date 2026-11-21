// Tests of the activity list (src/activity.ts, NODE-SPEC 9.1): the shared cases in spec/vectors.json "activity" (the Go
// and Python nodes run the same ones: cleaning and cutting, CWE-117 and CWE-400; outcomes; metadata only, CWE-200;
// the limit rule), the ring's bounds, and the real node against the mock gateway with GET /activity on loopback.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, readFileSync } from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { ACTIVITY_CAP, ACTIVITY_DEFAULT_LIMIT, ACTIVITY_WAIT, Activity, cleanText, outcomeOf, parseLimit } from "../src/activity.js";
import { parse } from "../src/config.js";
import { Node } from "../src/node.js";
import { MockGateway, MockOllama, generateKeyPairSync } from "./mocks.js";

// dist/test/activity.test.js -> P2P-AI-Nodes/spec/vectors.json
const here = path.dirname(fileURLToPath(import.meta.url));
const V = JSON.parse(readFileSync(path.join(here, "..", "..", "..", "spec", "vectors.json"), "utf8")).activity;

test("activity vectors: text", () => {
  for (const c of V.text) assert.equal(cleanText(c.in, c.n), c.out, JSON.stringify(c));
});

test("activity vectors: outcome", () => {
  for (const c of V.outcome) assert.deepEqual(outcomeOf(c.ok, c.code), [c.outcome, c.code_out], JSON.stringify(c));
});

test("activity vectors: begin keeps metadata only", () => {
  for (const c of V.begin) {
    const a = new Activity();
    a.begin("c", c.type, c.body);
    a.end("c", true, "");
    const [[e], total] = a.list(1);
    assert.equal(total, 1);
    const kept: Record<string, string> = {};
    for (const k of ["command", "tool", "path", "workspace", "model"]) if ((e as any)[k] !== undefined) kept[k] = (e as any)[k];
    assert.deepEqual(kept, c.entry, c.type);
    // SECURITY: nothing beyond the listed metadata (CWE-200).
    for (const k of Object.keys(e)) assert.ok(["time", "command", "tool", "path", "workspace", "model", "outcome", "code", "ms"].includes(k), k);
  }
});

test("activity vectors: limit", () => {
  const a = new Activity();
  for (let i = 0; i < 600; i++) { a.begin(String(i), "health_check", null); a.end(String(i), true, ""); }
  for (const c of V.limit) {
    // q is the decoded value, so it is percent-encoded here ("+" in a raw query string would mean a space).
    const q = c.q === null ? "" : new URLSearchParams({ limit: c.q }).toString();
    const [got, total] = a.list(parseLimit(q));
    assert.equal(got.length, c.count, JSON.stringify(c));
    assert.equal(total, 600);
  }
  assert.equal(parseLimit("limit=" + "9".repeat(5000)), ACTIVITY_DEFAULT_LIMIT);
});

test("activity ring: order, outcomes and bounds", () => {
  const a = new Activity();
  a.begin("c1", "health_check", null); a.end("c1", true, undefined);
  a.begin("c2", "run_inference", {}); a.end("c2", false, "resource_exhausted");
  a.begin("c3", "run_inference", {}); a.end("c3", false, "internal");
  a.begin("c4", "run_job", {}); a.settle("c4");
  a.end("nobody-began-this", true, undefined);
  a.begin("", "health_check", null);
  const [got, total] = a.list(10);
  assert.equal(total, 4);
  assert.deepEqual(got.map((e) => e.outcome), ["forwarded", "failed", "refused", "ok"]);
  const b = new Activity();
  for (let i = 0; i < ACTIVITY_WAIT + 5; i++) b.begin(`w${i}`, "run_job", {});
  assert.deepEqual(b.list(500)[0].map((e) => e.outcome), Array(5).fill("forwarded"));
  const c = new Activity();
  for (let i = 0; i < ACTIVITY_CAP + 50; i++) c.refused("unverified", "unauthenticated");
  const [all, t] = c.list(500);
  assert.equal(all.length, ACTIVITY_CAP); assert.equal(t, ACTIVITY_CAP + 50);
});

async function freePort(): Promise<number> {
  return new Promise((resolve) => { const s = net.createServer().listen(0, "127.0.0.1", () => { const p = (s.address() as net.AddressInfo).port; s.close(() => resolve(p)); }); });
}

test("node records commands and serves GET /activity on loopback", async () => {
  process.env.P2P_NODE_GPU_PROBE = "0";
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": "1".repeat(64) }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-act-"));
  const port = await freePort();
  const cfg = parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
    identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: `127.0.0.1:${port}`, hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
    max_cpu_util_pct: 100, max_ram_util_pct: 100 }));
  const n = new Node(cfg);
  n.startStatus();
  const base = `http://127.0.0.1:${port}`;
  try {
    await n.cycle();
    gw.send({ command_id: "ok1", type: "health_check", health_check: {} });
    gw.send({ command_id: "bad", type: "health_check", health_check: {} }, { key: generateKeyPairSync("ed25519").privateKey });
    gw.send({ command_id: "sh", type: "exec_shell", exec_shell: { cmd: "SECRET-ARG" } });
    gw.send({ command_id: "inf", type: "run_inference", run_inference: { job_id: "j1", model_digest: "9".repeat(64), prompt: "SECRET-PROMPT" } });
    await n.cycle();
    const r = await fetch(base + "/activity?limit=10");
    assert.equal(r.status, 200);
    const raw = await r.text();
    // SECURITY: no prompt or other argument reaches the list (CWE-200).
    assert.ok(!raw.includes("SECRET"));
    const doc = JSON.parse(raw);
    assert.equal(doc.object, "list"); assert.equal(doc.total, 4);
    const by: Record<string, any> = Object.fromEntries(doc.data.map((e: any) => [e.command, e]));
    assert.equal(by.health_check.outcome, "ok");
    assert.equal(by.unverified.outcome, "refused"); assert.equal(by.unverified.code, "unauthenticated");
    assert.equal(by.exec_shell.outcome, "refused");
    assert.equal(by.run_inference.outcome, "refused");
    assert.equal((await (await fetch(base + "/activity?limit=1")).json()).data.length, 1);
    assert.equal((await fetch(base + "/activity", { method: "POST", body: "{}" })).status, 405);
    assert.equal((await fetch(base + "/nothing")).status, 404);
  } finally { n.shutdown(); await gw.close(); await ol.close(); }
});
