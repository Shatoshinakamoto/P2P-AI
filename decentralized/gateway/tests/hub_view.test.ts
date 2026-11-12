// File: decentralized/gateway/tests/hub_view.test.ts
// Purpose: tests of the read-only federation hub view (hub_view.ts) and GET /v1/admin/hub: allow-list shaping (internal and
//   unknown fields dropped, strings cut, lists capped), settings validation, the key file rules, the client against a fake
//   hub (key sent, redirects refused, oversized answers refused, fixed error texts, 15 s cache) and the admin-only route.
// Fixtures are random throwaway keys only.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { randomBytes } from "node:crypto";
import { mkdtempSync, rmSync, writeFileSync, chmodSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv, DConfigError } from "../src/config.js";
import { HubClient, shapeHub, loadHubKey } from "../src/hub_view.js";

const ADMIN = "admin-key-0123456789abcdef";
const STATUS = { enabled: true, hub_id: "hub-1", hub_public_key_hex: "ab".repeat(32), listen: "10.0.0.5:8443", members: { pending: 1, approved: 2, revoked: 0 }, connected: 2, tokens: 3 };
const MEMBERS = { members: [
  { member_id: "a".repeat(40), public_key_hex: "cd".repeat(32), label: "Gateway\u0007 A", status: "approved", trust: "trusted", token_id: "tok-secret-id", approved_by: "admin-root", connected: true, last_seen: "2026-11-12T12:00:00Z", software: "p2p-gateway/1", in_flight: 2, entries: ["n1", "n2"],
    capacity: { models: [{ name: "qwen2.5:3b", digests: ["x"], nodes: { trusted: 2, public: 1, root: 9 } }], free_slots: 3, max_concurrent: 4, quota_remaining_tokens: 5 }, stats: { requests: 10, ok: 9, errors: 1 }, verification: "self_reported", extra: "drop me" },
  { member_id: "b".repeat(40), label: "x".repeat(500), status: "pending", trust: 7, connected: "yes" },
] };

test("shapeHub keeps only allow-listed fields and computes reliability", () => {
  const v = shapeHub(STATUS, MEMBERS, 1_800_000_000); const s = JSON.stringify(v);
  for (const bad of ["tok-secret-id", "admin-root", "10.0.0.5", "drop me", "cdcd", "root", "quota_remaining"]) assert.ok(!s.includes(bad), bad);
  assert.deepEqual(v.hub, { hub_id: "hub-1", members: { pending: 1, approved: 2, revoked: 0 }, connected: 2 });
  const [a, b] = v.members!;
  assert.equal(a.label, "Gateway A"); assert.equal(a.entries, 2); assert.deepEqual(a.models, [{ name: "qwen2.5:3b", nodes: { trusted: 2, public: 1 } }]);
  assert.equal(a.reliability, 0.9); assert.equal(a.free_slots, 3);
  assert.equal(b.label.length, 64); assert.equal(b.trust, ""); assert.equal(b.connected, false); assert.equal(b.reliability, null);
  assert.equal(shapeHub("x", { members: Array.from({ length: 300 }, () => ({})) }, 0).members!.length, 200);
});

test("settings: DGW_HUB_ADMIN_URL and DGW_HUB_MONITOR_KEY_FILE together, https or loopback http, absolute key path", () => {
  assert.equal(dConfigFromEnv({}).hub, null);
  for (const env of [{ DGW_HUB_ADMIN_URL: "https://hub.example.org" }, { DGW_HUB_MONITOR_KEY_FILE: "/k" }, { DGW_HUB_ADMIN_URL: "http://hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k" },
    { DGW_HUB_ADMIN_URL: "https://u:p@hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k" }, { DGW_HUB_ADMIN_URL: "https://hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "k" }, { DGW_HUB_ADMIN_URL: "not a url", DGW_HUB_MONITOR_KEY_FILE: "/k" }])
    assert.throws(() => dConfigFromEnv(env), DConfigError, JSON.stringify(env));
  assert.deepEqual(dConfigFromEnv({ DGW_HUB_ADMIN_URL: "https://hub.example.org:8080/", DGW_HUB_MONITOR_KEY_FILE: "/k" }).hub, { url: "https://hub.example.org:8080", keyFile: "/k" });
  assert.deepEqual(dConfigFromEnv({ DGW_HUB_ADMIN_URL: "http://127.0.0.1:8080", DGW_HUB_MONITOR_KEY_FILE: "/k" }).hub, { url: "http://127.0.0.1:8080", keyFile: "/k" });
});

function keyFile(content: string, mode = 0o600) { const dir = mkdtempSync(path.join(tmpdir(), "hubkey-")); const f = path.join(dir, "k"); writeFileSync(f, content, { mode }); chmodSync(f, mode); return { dir, f }; }

test("key file must be owner-only and hold one key", () => {
  const good = keyFile("hub-key-" + randomBytes(12).toString("hex") + "\n"); assert.match(loadHubKey(good.f), /^hub-key-/);
  const short = keyFile("short"); assert.throws(() => loadHubKey(short.f), /16-512/);
  if (process.platform !== "win32") { const open = keyFile("hub-key-" + randomBytes(12).toString("hex"), 0o644); assert.throws(() => loadHubKey(open.f), /group or others/); rmSync(open.dir, { recursive: true, force: true }); }
  for (const d of [good.dir, short.dir]) rmSync(d, { recursive: true, force: true });
});

async function fakeHub(key: string) {
  const seen: string[] = []; let mode: "ok" | "redirect" | "big" | "refuse" = "ok"; let hits = 0;
  const srv = http.createServer((req, res) => {
    hits++; seen.push(String(req.headers.authorization));
    if (mode === "refuse" || req.headers.authorization !== "Bearer " + key) { res.writeHead(403); res.end("{}"); return; }
    if (mode === "redirect") { res.writeHead(302, { Location: "http://127.0.0.1:1/steal" }); res.end(); return; }
    if (mode === "big") { res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify({ members: [], pad: "x".repeat(3 << 20) })); return; }
    res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify(req.url === "/v1/admin/federation/hub" ? STATUS : MEMBERS));
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", () => r()));
  return { url: `http://127.0.0.1:${(srv.address() as any).port}`, seen, set: (m: typeof mode) => { mode = m; }, hits: () => hits, close: () => new Promise((r) => srv.close(r)) };
}

test("client: sends the key, caches 15 s, refuses redirects and huge answers, fixed error texts", async () => {
  const key = "hub-key-" + randomBytes(12).toString("hex"); const k = keyFile(key); const hub = await fakeHub(key);
  let now = 1_800_000_000_000; const c = new HubClient({ url: hub.url, keyFile: k.f }, () => now);
  try {
    const v = await c.view(); assert.equal(v.ok, true); assert.equal(v.members!.length, 2); assert.ok(hub.seen.every((h) => h === "Bearer " + key));
    const before = hub.hits(); await c.view(); assert.equal(hub.hits(), before, "cached");
    for (const [m, text] of [["redirect", "the hub answered 302"], ["big", "the hub's answer is too large"], ["refuse", "the hub refused the key"]] as const) {
      hub.set(m); now += 16_000; const e = await c.view(); assert.equal(e.ok, false, m); assert.equal(e.error, text, m); assert.ok(!JSON.stringify(e).includes(key));
    }
  } finally { await hub.close(); rmSync(k.dir, { recursive: true, force: true }); }
});

test("GET /v1/admin/hub: admin only, shaped members, configured:false when off", async () => {
  const key = "hub-key-" + randomBytes(12).toString("hex"); const k = keyFile(key); const hub = await fakeHub(key);
  const cfg = defaultConfig(); cfg.adminKey = ADMIN;
  const on = new DecentralizedGateway(cfg, { ...defaultDConfig(), hub: { url: hub.url, keyFile: k.f } });
  const off = new DecentralizedGateway(cfg, defaultDConfig());
  const p1 = await on.listen(0, "127.0.0.1"), p2 = await off.listen(0, "127.0.0.1");
  const get = (p: number, auth?: string) => fetch(`http://127.0.0.1:${p}/v1/admin/hub`, { headers: auth ? { Authorization: "Bearer " + auth } : {} });
  try {
    assert.equal((await get(p1)).status, 401);
    const r = await get(p1, ADMIN); assert.equal(r.status, 200); const j = await r.json() as any;
    assert.equal(j.configured, true); assert.equal(j.ok, true); assert.equal(j.self_member_id, null); assert.equal(j.members.length, 2);
    assert.ok(!JSON.stringify(j).includes(key) && !JSON.stringify(j).includes("tok-secret-id"));
    assert.deepEqual(await (await get(p2, ADMIN)).json(), { configured: false });
  } finally { await on.close(); await off.close(); await hub.close(); rmSync(k.dir, { recursive: true, force: true }); }
});
