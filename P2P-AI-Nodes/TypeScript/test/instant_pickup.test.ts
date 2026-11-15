// Tests for instant pickup in the TypeScript node (node.ts cycle and run, NODE-SPEC 4), the same cases as the Go
// node's run_hold_test.go: run asks the gateway to hold each heartbeat (wait_ms) and, when the gateway did, sends the
// next one without sleeping; cycle() and --once never ask. Security: a gateway that claims a hold but answers at once
// with nothing cannot make the node spin, and a held heartbeat does not delay shutdown (CWE-400, CWE-835).
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { parse } from "../src/config.js";
import { MAX_WAIT_MS, Node, waitMs } from "../src/node.js";
import { MockGateway, MockOllama } from "./mocks.js";

process.env.P2P_NODE_GPU_PROBE = "0";

async function env(fn: (gw: MockGateway, n: Node, sleeps: number[]) => Promise<void>) {
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": "1".repeat(64) }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-hold-"));
  const cfg = parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
    identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
    max_cpu_util_pct: 100, max_ram_util_pct: 100 }));
  const n = new Node(cfg);
  // Record the sleeps run() asks for (the private sleep is wrapped; the waiting itself is unchanged).
  const sleeps: number[] = [];
  const orig = (n as any).sleep.bind(n);
  (n as any).sleep = (s: number) => { sleeps.push(s); return orig(s); };
  try { await fn(gw, n, sleeps); } finally { n.shutdown(); await gw.close(); await ol.close(); }
}

/** Run n.run() until enough(heartbeats) holds, then shut down; asserts run() returned 0. */
async function runUntil(gw: MockGateway, n: Node, enough: (hb: number) => boolean, limitMs = 10000) {
  const done = n.run();
  const end = Date.now() + limitMs;
  while (!enough(gw.heartbeats.length)) {
    assert.ok(Date.now() < end, `only ${gw.heartbeats.length} heartbeats`);
    await new Promise((r) => setTimeout(r, 5));
  }
  n.shutdown();
  assert.equal(await done, 0);
}

test("run asks for a hold and skips the sleep when the gateway holds", () => env(async (gw, n, sleeps) => {
  n.cfg.heartbeat_interval_s = 0.2;
  gw.hold = true; gw.holdDelayMs = 150; // at least half the interval: a real hold
  await runUntil(gw, n, (hb) => hb >= 4);
  assert.ok(gw.heartbeats.every((b) => b.wait_ms === 200), JSON.stringify(gw.heartbeats.map((b) => b.wait_ms)));
  assert.deepEqual(sleeps, []);
}));

test("run sleeps when the gateway does not hold", () => env(async (gw, n, sleeps) => {
  n.cfg.heartbeat_interval_s = 0.2; // an old gateway: wait_ms is ignored and no held comes back
  await runUntil(gw, n, (hb) => hb >= 3);
  assert.ok(sleeps.length >= 2, JSON.stringify(sleeps));
  assert.ok(sleeps.every((s) => s >= 0 && s <= 0.2), JSON.stringify(sleeps));
}));

test("run does not spin on an early held answer", () => env(async (gw, n, sleeps) => {
  n.cfg.heartbeat_interval_s = 0.2;
  gw.hold = true; // held: true at once, with no command: not a real hold
  const start = Date.now();
  await runUntil(gw, n, (hb) => hb >= 3);
  assert.ok(sleeps.length >= 1, "the node never slept on an early held answer");
  assert.ok(Date.now() - start >= 300, "three heartbeats came faster than the interval allows");
}));

test("shutdown cuts a held heartbeat short", () => env(async (gw, n) => {
  n.cfg.heartbeat_interval_s = 5;
  gw.hold = true; gw.holdDelayMs = 5000;
  const done = n.run();
  const end = Date.now() + 10000;
  while (gw.heartbeats.length === 0) { assert.ok(Date.now() < end); await new Promise((r) => setTimeout(r, 10)); }
  await new Promise((r) => setTimeout(r, 200)); // the heartbeat is now held by the gateway
  const started = Date.now();
  n.shutdown();
  assert.equal(await done, 0);
  assert.ok(Date.now() - started < 2000, "shutdown waited for the held heartbeat");
}));

test("cycle and --once never ask for a hold", () => env(async (gw, n) => {
  gw.hold = true; gw.holdDelayMs = 2000;
  await n.cycle();
  assert.equal(await n.run(true), 0);
  assert.ok(gw.heartbeats.length >= 2 && gw.heartbeats.every((b) => !("wait_ms" in b)));
}));

test("waitMs", () => {
  assert.equal(waitMs(0.2), 200);
  assert.equal(waitMs(1), 1000);
  assert.equal(waitMs(5), 5000);
  assert.equal(waitMs(30), MAX_WAIT_MS);
  assert.equal(MAX_WAIT_MS, 10000);
  assert.equal(waitMs(0.0004), 0);
});

test("capabilities report the job limits (NODE-SPEC 7)", () => env(async (gw, n) => {
  n.cfg.max_concurrent_jobs = 3; n.cfg.rate_limit_per_min = 90;
  await n.cycle();
  assert.deepEqual(gw.capabilities.limits, { max_concurrent_jobs: 3, rate_limit_per_min: 90 });
}));
