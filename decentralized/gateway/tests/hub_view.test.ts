// File: decentralized/gateway/tests/hub_view.test.ts
// Purpose: tests of the read-only federation hub view (hub_view.ts) and GET /v1/admin/hub: allow-list shaping (internal and
//   unknown fields dropped, strings cut, lists capped), settings validation, the key file rules, the client against a fake
//   hub (key sent, redirects refused, oversized answers refused, fixed error texts, 15 s cache), the admin-only route, and
//   cluster changes (allow-listed calls only, admin key only for them, cache cleared, hub's 409 passed on as text, audit).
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
import { HubClient, shapeHub, loadHubKey, clusterRequest, shapePlacement, whatIf, type HubView } from "../src/hub_view.js";

const ADMIN = "admin-key-0123456789abcdef";
const STATUS = { enabled: true, hub_id: "hub-1", hub_public_key_hex: "ab".repeat(32), listen: "10.0.0.5:8443", members: { pending: 1, approved: 2, revoked: 0 }, connected: 2, tokens: 3 };
const MEMBERS = { members: [
  { member_id: "a".repeat(40), public_key_hex: "cd".repeat(32), label: "Gateway\u0007 A", status: "approved", trust: "trusted", token_id: "tok-secret-id", approved_by: "admin-root", connected: true, last_seen: "2026-11-12T12:00:00Z", software: "p2p-gateway/1", in_flight: 2, entries: ["n1", "n2"],
    capacity: { models: [{ name: "qwen2.5:3b", digests: ["x"], nodes: { trusted: 2, public: 1, root: 9 } }], free_slots: 3, max_concurrent: 4, quota_remaining_tokens: 5 }, stats: { requests: 10, ok: 9, errors: 1 }, verification: "self_reported", extra: "drop me" },
  { member_id: "b".repeat(40), label: "x".repeat(500), status: "pending", trust: 7, connected: "yes" },
] };

const PLACEMENT = { projects: 3, gateways_total: 2, power_total: 12, share: 4, gateways_per_project: 2, sampled: false, pseudonyms: ["x".repeat(32)],
  members: [{ member_id: "a".repeat(40), cluster: "volunteers", kind: "go", gateways: 1, slots: 8, reliability: 1, eligible: true, power: 8, projects: 3 },
    { member_id: "b".repeat(40), cluster: "", kind: "decentralized", gateways: 1, slots: 4, reliability: 1, eligible: true, power: 4, projects: 3 }, { member_id: "../x", slots: 99 }] };

test("shapePlacement keeps counts and checked ids only; whatIf mirrors placement over the hub's own rows", () => {
  const p = shapePlacement(PLACEMENT);
  assert.equal(p.members.length, 2); assert.ok(!JSON.stringify(p).includes("xxxxxxxx"), "no pseudonyms");
  assert.deepEqual([p.projects, p.share, p.sampled], [3, 4, false]);
  const view: HubView = { ok: true, fetched_unix: 0, placement: { ...p, members: [...p.members, { ...p.members[0], member_id: "c".repeat(40), eligible: false }] }, members: [] };
  const one = whatIf(view, 1); assert.deepEqual(one.members.map((m) => m.projects), [1, 1], "one project takes the whole pool"); assert.equal(one.power_total, 12);
  const many = whatIf(view, 500);
  assert.equal(many.members.reduce((t, m) => t + m.projects, 0), 1000, "two members each (failover minimum)");
  assert.ok(!many.members.some((m) => m.member_id === "c".repeat(40)), "ineligible members get nothing");
  assert.equal(many.gateways_per_project, 2);
});

test("shapeHub keeps only allow-listed fields and computes reliability", () => {
  const v = shapeHub(STATUS, MEMBERS, 1_800_000_000); const s = JSON.stringify(v);
  for (const bad of ["tok-secret-id", "admin-root", "10.0.0.5", "drop me", "cdcd", "root", "quota_remaining"]) assert.ok(!s.includes(bad), bad);
  assert.deepEqual(v.hub, { hub_id: "hub-1", members: { pending: 1, approved: 2, revoked: 0 }, connected: 2 });
  const [a, b] = v.members!;
  assert.equal(a.label, "Gateway A"); assert.equal(a.entries, 2); assert.deepEqual(a.models, [{ name: "qwen2.5:3b", nodes: { trusted: 2, public: 1 } }]);
  assert.equal(a.reliability, 0.9); assert.equal(a.free_slots, 3);
  assert.equal(b.label.length, 64); assert.equal(b.trust, ""); assert.equal(b.connected, false); assert.equal(b.reliability, null);
  assert.equal(shapeHub("x", { members: Array.from({ length: 300 }, () => ({})) }, 0).members!.length, 200);
  assert.equal(v.clusters, null, "no cluster answer: null");
  assert.equal(a.kind, "unknown"); assert.equal(a.cluster, ""); assert.equal(a.gateways, 1); assert.equal(a.depth, 0);
});

test("shapeHub: 7e fields (kind, cluster, hub reliability) and clusters, with bad names dropped", () => {
  const v = shapeHub(STATUS, { members: [{ member_id: "a".repeat(40), kind: "decentralized", cluster: "volunteers", reliability: 0.75, gateways: 3, depth: 1, stats: { requests: 10, ok: 1 } }, { kind: "evil", cluster: "Bad Name", reliability: 7 }, { kind: "hub", gateways: 4, depth: 1 }] }, 0,
    { clusters: [{ name: "volunteers", label: "Vol\u0007s", members: ["a".repeat(40), "not-an-id"], open: true, created_at: 5, secret: "x" }, { name: "../x", label: "drop" }] });
  const [a, b] = v.members!;
  assert.deepEqual([a.kind, a.cluster, a.reliability, a.gateways, a.depth], ["decentralized", "volunteers", 0.75, 3, 1]);
  assert.deepEqual([b.kind, b.cluster, b.reliability], ["unknown", "", null]);
  assert.deepEqual([v.members![2].kind, v.members![2].gateways, v.members![2].depth], ["hub", 4, 1], "child hub (7g)");
  assert.deepEqual(v.clusters, [{ name: "volunteers", label: "Vols", members: ["a".repeat(40)], open: true, created_at: 5 }]);
});

test("clusterRequest allows only the four cluster calls with checked names, labels and member ids", () => {
  assert.deepEqual(clusterRequest({ action: "create", name: "eu-west", label: "EU" }), { method: "POST", path: "/v1/admin/federation/clusters", body: { name: "eu-west", label: "EU" } });
  assert.deepEqual(clusterRequest({ action: "relabel", name: "eu-west", label: "Europe" }), { method: "PATCH", path: "/v1/admin/federation/clusters/eu-west", body: { label: "Europe" } });
  assert.deepEqual(clusterRequest({ action: "delete", name: "eu-west" }), { method: "DELETE", path: "/v1/admin/federation/clusters/eu-west" });
  assert.deepEqual(clusterRequest({ action: "move", member_id: "a".repeat(40), cluster: "" }), { method: "POST", path: "/v1/admin/federation/members/cluster", body: { member_id: "a".repeat(40), cluster: "" } });
  for (const bad of [{ action: "create", name: "../keys", label: "" }, { action: "create", name: "Eu", label: "" }, { action: "create", name: "x".repeat(33), label: "" }, { action: "create", name: "ok", label: "x".repeat(65) },
    { action: "relabel", name: "ok", label: "a\nb" }, { action: "delete", name: "a/b" }, { action: "move", member_id: "A".repeat(40), cluster: "" }, { action: "move", member_id: "a".repeat(40), cluster: "-x" }] as const)
    assert.equal(typeof clusterRequest(bad as any), "string", JSON.stringify(bad));
});

test("settings: DGW_HUB_ADMIN_URL and DGW_HUB_MONITOR_KEY_FILE together, https or loopback http, absolute key path", () => {
  assert.equal(dConfigFromEnv({}).hub, null);
  for (const env of [{ DGW_HUB_ADMIN_URL: "https://hub.example.org" }, { DGW_HUB_MONITOR_KEY_FILE: "/k" }, { DGW_HUB_ADMIN_URL: "http://hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k" },
    { DGW_HUB_ADMIN_URL: "https://u:p@hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k" }, { DGW_HUB_ADMIN_URL: "https://hub.example.org", DGW_HUB_MONITOR_KEY_FILE: "k" }, { DGW_HUB_ADMIN_URL: "not a url", DGW_HUB_MONITOR_KEY_FILE: "/k" }])
    assert.throws(() => dConfigFromEnv(env), DConfigError, JSON.stringify(env));
  assert.deepEqual(dConfigFromEnv({ DGW_HUB_ADMIN_URL: "https://hub.example.org:8080/", DGW_HUB_MONITOR_KEY_FILE: "/k" }).hub, { url: "https://hub.example.org:8080", keyFile: "/k" });
  assert.deepEqual(dConfigFromEnv({ DGW_HUB_ADMIN_URL: "http://127.0.0.1:8080", DGW_HUB_MONITOR_KEY_FILE: "/k" }).hub, { url: "http://127.0.0.1:8080", keyFile: "/k" });
  assert.deepEqual(dConfigFromEnv({ DGW_HUB_ADMIN_URL: "https://h.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k", DGW_HUB_ADMIN_KEY_FILE: "/a" }).hub, { url: "https://h.example.org", keyFile: "/k", adminKeyFile: "/a" });
  for (const a of ["a", "/k"]) assert.throws(() => dConfigFromEnv({ DGW_HUB_ADMIN_URL: "https://h.example.org", DGW_HUB_MONITOR_KEY_FILE: "/k", DGW_HUB_ADMIN_KEY_FILE: a }), DConfigError, a);
});

function keyFile(content: string, mode = 0o600) { const dir = mkdtempSync(path.join(tmpdir(), "hubkey-")); const f = path.join(dir, "k"); writeFileSync(f, content, { mode }); chmodSync(f, mode); return { dir, f }; }

test("key file must be owner-only and hold one key", () => {
  const good = keyFile("hub-key-" + randomBytes(12).toString("hex") + "\n"); assert.match(loadHubKey(good.f), /^hub-key-/);
  const short = keyFile("short"); assert.throws(() => loadHubKey(short.f), /16-512/);
  if (process.platform !== "win32") { const open = keyFile("hub-key-" + randomBytes(12).toString("hex"), 0o644); assert.throws(() => loadHubKey(open.f), /group or others/); rmSync(open.dir, { recursive: true, force: true }); }
  for (const d of [good.dir, short.dir]) rmSync(d, { recursive: true, force: true });
});

async function fakeHub(key: string, adminKey = "") {
  const seen: string[] = []; const writes: { m: string; url: string; auth: string; body: string }[] = [];
  let mode: "ok" | "redirect" | "big" | "refuse" | "noclusters" = "ok"; let hits = 0;
  const clusters: { name: string; label: string; members: string[]; open: boolean }[] = [{ name: "volunteers", label: "Volunteers", members: ["a".repeat(40)], open: true }];
  const srv = http.createServer((req, res) => {
    hits++; const auth = String(req.headers.authorization); let body = "";
    req.on("data", (c) => { body += c; });
    req.on("end", () => {
      const send = (st: number, j: unknown) => { res.writeHead(st, { "Content-Type": "application/json" }); res.end(JSON.stringify(j)); };
      if (req.method !== "GET") {
        writes.push({ m: req.method!, url: req.url!, auth, body });
        if (auth !== "Bearer " + adminKey || !adminKey) return send(403, { error: { message: "admin key required" } });
        if (req.method === "DELETE") return send(409, { error: { message: "the cluster still has members; move them first" } });
        if (req.url === "/v1/admin/federation/clusters") { const b = JSON.parse(body); clusters.push({ name: b.name, label: b.label, members: [], open: false }); return send(201, b); }
        return send(200, {});
      }
      seen.push(auth);
      if (mode === "refuse" || auth !== "Bearer " + key) return send(403, {});
      if (mode === "redirect") { res.writeHead(302, { Location: "http://127.0.0.1:1/steal" }); res.end(); return; }
      if (mode === "big") return send(200, { members: [], pad: "x".repeat(3 << 20) });
      if (req.url === "/v1/admin/federation/placement") return mode === "noclusters" ? send(404, {}) : send(200, PLACEMENT);
      if (req.url === "/v1/admin/federation/clusters") return mode === "noclusters" ? send(404, { error: { message: "not found" } }) : send(200, { clusters });
      send(200, req.url === "/v1/admin/federation/hub" ? STATUS : MEMBERS);
    });
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", () => r()));
  return { url: `http://127.0.0.1:${(srv.address() as any).port}`, seen, writes, set: (m: typeof mode) => { mode = m; }, hits: () => hits, close: () => new Promise((r) => srv.close(r)) };
}

test("client: sends the key, caches 15 s, refuses redirects and huge answers, fixed error texts", async () => {
  const key = "hub-key-" + randomBytes(12).toString("hex"); const k = keyFile(key); const hub = await fakeHub(key);
  let now = 1_800_000_000_000; const c = new HubClient({ url: hub.url, keyFile: k.f }, () => now);
  try {
    const v = await c.view(); assert.equal(v.ok, true); assert.equal(v.members!.length, 2); assert.ok(hub.seen.every((h) => h === "Bearer " + key));
    assert.equal(v.clusters![0].name, "volunteers"); assert.equal(v.placement!.members.length, 2); assert.equal(c.canEditClusters, false);
    const before = hub.hits(); await c.view(); assert.equal(hub.hits(), before, "cached");
    hub.set("noclusters"); now += 16_000; const old = await c.view(); assert.equal(old.ok, true); assert.equal(old.clusters, null, "older hub: no clusters");
    assert.deepEqual(await c.changeCluster({ action: "create", name: "eu", label: "" }), { ok: false, status: 403, error: "cluster changes need DGW_HUB_ADMIN_KEY_FILE" });
    assert.equal(hub.writes.length, 0, "nothing sent without the admin key");
    for (const [m, text] of [["redirect", "the hub answered 302"], ["big", "the hub's answer is too large"], ["refuse", "the hub refused the key"]] as const) {
      hub.set(m); now += 16_000; const e = await c.view(); assert.equal(e.ok, false, m); assert.equal(e.error, text, m); assert.ok(!JSON.stringify(e).includes(key));
    }
  } finally { await hub.close(); rmSync(k.dir, { recursive: true, force: true }); }
});

test("client: cluster changes go with the admin key only, clear the cache, and pass the hub's 409 on as text", async () => {
  const key = "hub-key-" + randomBytes(12).toString("hex"), admin = "hub-admin-" + randomBytes(12).toString("hex");
  const k = keyFile(key), ka = keyFile(admin); const hub = await fakeHub(key, admin);
  const c = new HubClient({ url: hub.url, keyFile: k.f, adminKeyFile: ka.f }, () => 1_800_000_000_000);
  try {
    assert.equal(c.canEditClusters, true);
    assert.equal((await c.view()).clusters!.length, 1);
    assert.deepEqual(await c.changeCluster({ action: "create", name: "eu-west", label: "EU" }), { ok: true });
    assert.equal((await c.view()).clusters!.length, 2, "cache cleared after a change");
    assert.deepEqual(await c.changeCluster({ action: "delete", name: "volunteers" }), { ok: false, status: 409, error: "the cluster still has members; move them first" });
    assert.deepEqual(await c.changeCluster({ action: "create", name: "../admin/keys", label: "" }), { ok: false, status: 400, error: (clusterRequest({ action: "create", name: "../admin/keys", label: "" }) as string) });
    assert.equal(hub.writes.length, 2, "an invalid change is never sent");
    assert.ok(hub.writes.every((w) => w.auth === "Bearer " + admin)); assert.ok(hub.seen.every((h) => h === "Bearer " + key), "reads use the monitor key only");
  } finally { await hub.close(); for (const d of [k.dir, ka.dir]) rmSync(d, { recursive: true, force: true }); }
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
    assert.equal(j.can_edit_clusters, false); assert.equal(j.clusters[0].name, "volunteers");
    const post = (p: number, auth?: string) => fetch(`http://127.0.0.1:${p}/v1/admin/hub/clusters`, { method: "POST", headers: { "Content-Type": "application/json", ...(auth ? { Authorization: "Bearer " + auth } : {}) }, body: JSON.stringify({ name: "eu", label: "EU" }) });
    assert.equal((await post(p1)).status, 401);
    const off403 = await post(p1, ADMIN); assert.equal(off403.status, 403); assert.equal(((await off403.json()) as any).error.code, "cluster_editing_off");
    assert.equal((await post(p2, ADMIN)).status, 404, "no hub: not found");
    assert.equal(hub.writes.length, 0);
    const wi = (q: string) => fetch(`http://127.0.0.1:${p1}/v1/admin/hub/what-if?projects=${q}`, { headers: { Authorization: "Bearer " + ADMIN } });
    for (const bad of ["0", "2001", "1e3", "-1", "", "abc"]) assert.equal((await wi(bad)).status, 400, bad);
    const w = await (await wi("10")).json() as any; assert.equal(w.projects, 10); assert.equal(w.members.length, 2); assert.match(w.note, /Advice only/);
    assert.equal((await fetch(`http://127.0.0.1:${p1}/v1/admin/hub/what-if?projects=10`)).status, 401);
  } finally { await on.close(); await off.close(); await hub.close(); rmSync(k.dir, { recursive: true, force: true }); }
});

test("cluster routes with DGW_HUB_ADMIN_KEY_FILE: create, move, 409 passed on, bad names refused before the hub, audited", async () => {
  const key = "hub-key-" + randomBytes(12).toString("hex"), admin = "hub-admin-" + randomBytes(12).toString("hex");
  const k = keyFile(key), ka = keyFile(admin); const hub = await fakeHub(key, admin);
  const cfg = defaultConfig(); cfg.adminKey = ADMIN;
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), hub: { url: hub.url, keyFile: k.f, adminKeyFile: ka.f } });
  const p = await gw.listen(0, "127.0.0.1");
  const call = (m: string, path: string, body?: unknown) => fetch(`http://127.0.0.1:${p}${path}`, { method: m, headers: { Authorization: "Bearer " + ADMIN, "Content-Type": "application/json" }, ...(body ? { body: JSON.stringify(body) } : {}) });
  try {
    assert.equal(((await (await call("GET", "/v1/admin/hub")).json()) as any).can_edit_clusters, true);
    assert.equal((await call("POST", "/v1/admin/hub/clusters", { name: "eu", label: "EU" })).status, 200);
    assert.equal((await call("POST", "/v1/admin/hub/members/cluster", { member_id: "a".repeat(40), cluster: "eu" })).status, 200);
    assert.equal((await call("PATCH", "/v1/admin/hub/clusters/eu", { label: "Europe" })).status, 200);
    const del = await call("DELETE", "/v1/admin/hub/clusters/volunteers"); assert.equal(del.status, 409);
    assert.equal(((await del.json()) as any).error.message, "the cluster still has members; move them first");
    for (const [m, path, b] of [["POST", "/v1/admin/hub/clusters", { name: "../x" }], ["POST", "/v1/admin/hub/clusters", { name: 5 }], ["PATCH", "/v1/admin/hub/clusters/eu", { label: ["x"] }],
      ["POST", "/v1/admin/hub/members/cluster", { member_id: "x", cluster: "eu" }], ["DELETE", "/v1/admin/hub/clusters/..%2Fkeys", undefined]] as const)
      assert.equal((await call(m, path, b)).status, 400, path + JSON.stringify(b));
    assert.equal(hub.writes.length, 4, "only valid changes reach the hub");
    assert.ok(hub.writes.every((w) => w.auth === "Bearer " + admin));
    const audit = JSON.stringify(await (await call("GET", "/v1/admin/audit")).json());
    assert.ok(audit.includes("/v1/admin/hub/clusters") && audit.includes("/v1/admin/hub/members/cluster"), "changes are audited");
    assert.ok(!audit.includes(admin) && !audit.includes(key));
  } finally { await gw.close(); await hub.close(); for (const d of [k.dir, ka.dir]) rmSync(d, { recursive: true, force: true }); }
});
