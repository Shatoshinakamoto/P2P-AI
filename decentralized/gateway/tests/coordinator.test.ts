// File: decentralized/gateway/tests/coordinator.test.ts
// Purpose: tests of the coordinator recommendations: each rule, stable ids, no endpoints in output, decisions persisted,
//   operator routes (admin key needed, unknown id refused), and that nothing changes by itself.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { Registry } from "p2p-gateway/core";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig } from "../src/config.js";
import { Decisions, recommend } from "../src/coordinator.js";
import type { Peer } from "../src/peers.js";

const reg = () => new Registry([["edge", 0], ["mid", 16], ["apex", 64]], 30);
const rules = (r: Registry, peers: Peer[] = []) => recommend(r, peers).map((x) => x.rule);

test("rules fire for the situations they describe and stay quiet otherwise", () => {
  const r = reg();
  assert.deepEqual(rules(r), ["no_nodes_online"]);
  r.register("gpu-a", "gpu", 24, 32, 8, "http://10.1.1.1:1", ["llama3.2:1b"], false, true, "private");
  r.register("gpu-b", "gpu", 8, 16, 4, "http://10.1.1.2:1", ["llama3.2:1b", "qwen2.5:7b"], false, true, "trusted");
  const got = recommend(r, []);
  const byRule = (x: string) => got.filter((g) => g.rule === x);
  assert.equal(byRule("no_nodes_online").length, 0);
  assert.equal(byRule("single_provider").length, 1); assert.match(byRule("single_provider")[0].title, /qwen2\.5:7b/); // llama3.2:1b has two providers
  const pull = byRule("model_to_pull").find((g) => g.title.startsWith("gpu-a"))!;
  assert.match(pull.title, /qwen2\.5:32b/, "largest model that fits 24 GB and is not served"); assert.match(pull.steps[0], /ollama pull qwen2\.5:32b/);
  assert.ok(!JSON.stringify(got).includes("10.1.1."), "endpoints must not appear");
  for (const g of got) assert.match(g.id, /^rec-[0-9a-f]{12}$/);
  assert.deepEqual(recommend(r, []).map((x) => x.id), got.map((x) => x.id), "ids are stable");
  // failing node, only-public
  const [bad] = r.register("flaky", "gpu", 8, 16, 4, "http://10.1.1.3:1", [], false, true, "public"); bad.failures = 7;
  assert.ok(rules(r).includes("failing_node"));
  const p = reg(); p.register("pub", "gpu", 8, 16, 4, "http://10.1.1.4:1", [], false, true, "public");
  assert.ok(rules(p).includes("only_public_nodes"));
  // peer suggestion only when nothing local is online
  const peer = { gateway_id: "a".repeat(40), median_ms: 42, models: ["m"] } as Peer;
  assert.ok(rules(reg(), [peer]).includes("peer_capacity")); assert.ok(!rules(r, [peer]).includes("peer_capacity"));
  assert.ok(!rules(reg(), [{ ...peer, median_ms: null }]).includes("peer_capacity"));
  // reputation: an unreliable or stale peer is not suggested; an established peer beats a faster new one
  const now = Math.floor(Date.now() / 1000);
  assert.ok(!rules(reg(), [{ ...peer, reliability_recent: 0.5 }]).includes("peer_capacity"));
  assert.ok(!rules(reg(), [{ ...peer, stale: true }]).includes("peer_capacity"));
  assert.ok(rules(reg(), [{ ...peer, stale: true }]).includes("peer_directories_down"));
  assert.ok(!rules(reg(), [peer]).includes("peer_directories_down"));
  const fresh = { ...peer, gateway_id: "b".repeat(40), median_ms: 5, first_seen_unix: now - 60, reliability_recent: 1 };
  const old = { ...peer, gateway_id: "c".repeat(40), median_ms: 80, first_seen_unix: now - 10 * 86400, reliability_recent: 0.95 };
  const pick = recommend(reg(), [fresh, old]).find((x) => x.rule === "peer_capacity")!;
  assert.match(pick.why, /^cccccccccccc… answers in 80 ms .*first seen 10 days ago, answered 95% of recent probes\.$/);
  assert.match(recommend(reg(), [fresh]).find((x) => x.rule === "peer_capacity")!.why, /first seen today \(new: be careful\), answered 100%/);
});

test("decisions apply by id, persist 0600, and unknown ids are refused", () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-c-")); const f = path.join(dir, "d.json");
  try {
    const r = reg(); const recs = recommend(r, []); const id = recs[0].id;
    const d = new Decisions(f, () => 1234);
    assert.equal(d.apply(recs)[0].status, "open");
    assert.equal(d.decide("rec-000000000000", "approved", recs), false);
    assert.equal(d.decide(id, "approved", recs), true);
    assert.deepEqual([d.apply(recs)[0].status, d.apply(recs)[0].decided_unix], ["approved", 1234]);
    if (process.platform !== "win32") assert.equal(statSync(f).mode & 0o077, 0);
    assert.equal(new Decisions(f).apply(recs)[0].status, "approved", "survives a restart");
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("operator routes: admin key required; approve and dismiss record the decision and change nothing else", async () => {
  const ADMIN = "admin-key-0123456789abcdef"; const dir = mkdtempSync(path.join(tmpdir(), "dgw-c-"));
  const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.enrollToken = "enroll-token-0123456789";
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), projectsDir: path.join(dir, "p") }); const port = await gw.listen(0, "127.0.0.1"); const base = `http://127.0.0.1:${port}`;
  const call = (m: string, p: string, key?: string) => fetch(base + p, { method: m, headers: key ? { Authorization: "Bearer " + key } : {} });
  try {
    assert.equal((await call("GET", "/v1/admin/recommendations")).status, 401);
    const list = await (await call("GET", "/v1/admin/recommendations", ADMIN)).json() as any;
    assert.equal(list.data[0].rule, "no_nodes_online"); assert.equal(list.data[0].status, "open"); assert.match(list.note, /advice/);
    const id = list.data[0].id; const nodesBefore = gw.registry.nodes.size;
    const ok = await (await call("POST", `/v1/admin/recommendations/${id}/approve`, ADMIN)).json() as any;
    assert.equal(ok.status, "approved"); assert.ok(Array.isArray(ok.steps));
    assert.equal((await (await call("POST", `/v1/admin/recommendations/${id}/dismiss`, ADMIN)).json() as any).status, "dismissed");
    assert.equal((await call("POST", "/v1/admin/recommendations/rec-000000000000/approve", ADMIN)).status, 404);
    assert.equal((await call("POST", "/v1/admin/recommendations/..%2Fx/approve", ADMIN)).status, 404);
    assert.equal((await call("POST", `/v1/admin/recommendations/${id}/approve`)).status, 401);
    assert.equal(gw.registry.nodes.size, nodesBefore, "approval must not change the gateway");
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
});
