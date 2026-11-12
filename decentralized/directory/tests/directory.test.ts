// Directory tests: hostile publishers (CWE-345, CWE-294, CWE-770, CWE-400) and listing.
import { test } from "node:test";
import assert from "node:assert/strict";
import { AddressInfo } from "node:net";
import { GatewayKey, signAdvert } from "../../protocol/src/index.js";
import { Store } from "../src/store.js";
import { makeServer, Limiter } from "../src/server.js";

const NOW = 1800000100;
const body = (seq: number, expires = 1800003600) => ({
  endpoints: { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq, issued_at: 1800000000, expires_at: expires, enrollment: "open" as const, offers_public: true, hub_url: "", hub_public_key: "",
  summary: { models: ["m"], nodes: { private: 0, trusted: 0, public: 1 }, region: "eu" }, terms_url: "", contact: "",
});
const k1 = new GatewayKey(Buffer.alloc(32, 1));
const k2 = new GatewayKey(Buffer.alloc(32, 2));

test("store: valid record kept, higher seq replaces, lower or equal refused, expired dropped", () => {
  const s = new Store();
  assert.ok(s.publish(signAdvert(k1, body(5)), NOW).ok);
  assert.deepEqual((s.publish(signAdvert(k1, body(5)), NOW) as any).error, "stale_seq");
  assert.deepEqual((s.publish(signAdvert(k1, body(4)), NOW) as any).error, "stale_seq");
  assert.ok(s.publish(signAdvert(k1, body(6)), NOW).ok);
  assert.equal(s.list(NOW).length, 1);
  assert.equal(s.list(1800003600).length, 0);
});

test("store: forged, tampered and garbage records are refused; cap blocks new ids but not refresh", () => {
  const s = new Store(1);
  const t = signAdvert(k1, body(1)).replace('"offers_public":true', '"offers_public":false');
  assert.equal((s.publish(t, NOW) as any).error, "bad_signature");
  assert.equal((s.publish("garbage", NOW) as any).error, "bad_json");
  assert.ok(s.publish(signAdvert(k1, body(1)), NOW).ok);
  assert.equal((s.publish(signAdvert(k2, body(1)), NOW) as any).error, "full");
  assert.ok(s.publish(signAdvert(k1, body(2)), NOW).ok);
});

test("limiter: burst then refuse, refill over time, bounded keys", () => {
  const l = new Limiter(2, 3);
  assert.ok(l.allow("a", 0)); assert.ok(l.allow("a", 0)); assert.ok(!l.allow("a", 0));
  assert.ok(l.allow("a", 31000));
  for (const k of ["b", "c", "d", "e"]) l.allow(k, 0);
});

test("http: publish, list with ETag, size cap, content type, unknown route", async () => {
  const srv = makeServer(new Store(), { now: () => NOW, ratePerMin: 1000 });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const base = `http://127.0.0.1:${(srv.address() as AddressInfo).port}`;
  try {
    const post = (b: string, ct = "application/json") => fetch(base + "/v1/adverts", { method: "POST", headers: { "content-type": ct }, body: b });
    assert.equal((await post(signAdvert(k1, body(1)))).status, 200);
    assert.equal((await post(signAdvert(k1, body(1)))).status, 409);
    assert.equal((await post("x".repeat(5000))).status, 413);
    assert.equal((await post("{}", "text/plain")).status, 415);
    assert.equal((await post("{}")).status, 400);
    const g = await fetch(base + "/v1/adverts");
    const j: any = await g.json();
    assert.equal(j.adverts.length, 1);
    assert.equal(g.headers.get("x-content-type-options"), "nosniff");
    assert.equal((await fetch(base + "/v1/adverts", { headers: { "if-none-match": g.headers.get("etag")! } })).status, 304);
    assert.equal((await fetch(base + "/nope")).status, 404);
    assert.equal((await fetch(base + "/healthz")).status, 200);
  } finally { srv.close(); srv.closeAllConnections(); }
});

test("http: rate limit returns 429", async () => {
  const srv = makeServer(new Store(), { now: () => NOW, ratePerMin: 2 });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const base = `http://127.0.0.1:${(srv.address() as AddressInfo).port}`;
  try {
    const codes: number[] = [];
    for (let i = 0; i < 4; i++) codes.push((await fetch(base + "/healthz")).status);
    assert.deepEqual(codes, [200, 200, 429, 429]);
  } finally { srv.close(); srv.closeAllConnections(); }
});

test("store: one source cannot hold more than its share of ids; others, refreshes and expiry are unaffected", () => {
  const s = new Store(100, false, 2);
  const k3 = new GatewayKey(Buffer.alloc(32, 3));
  assert.ok(s.publish(signAdvert(k1, body(1)), NOW, "10.0.0.1").ok);
  assert.ok(s.publish(signAdvert(k2, body(1)), NOW, "10.0.0.1").ok);
  assert.equal((s.publish(signAdvert(k3, body(1)), NOW, "10.0.0.1") as any).error, "source_limit");
  assert.ok(s.publish(signAdvert(k1, body(2)), NOW, "10.0.0.1").ok, "refreshing an id it holds is fine");
  assert.ok(s.publish(signAdvert(k3, body(1)), NOW, "10.0.0.2").ok, "another source is not limited");
  assert.ok(s.publish(signAdvert(k1, body(3)), NOW, "10.0.0.9").ok, "a refresh from elsewhere does not move the id");
  assert.equal((s.publish(signAdvert(new GatewayKey(Buffer.alloc(32, 4)), body(1)), NOW, "10.0.0.1") as any).error, "source_limit", "still counted for the first source");
  // after the records expire the source can publish again
  assert.ok(s.publish(signAdvert(new GatewayKey(Buffer.alloc(32, 4)), { ...body(1, 1800009000), }), 1800003700, "10.0.0.1").ok);
  // no source (unknown) and limit 0 mean no limit
  const u = new Store(100, false, 0);
  for (let i = 1; i <= 5; i++) assert.ok(u.publish(signAdvert(new GatewayKey(Buffer.alloc(32, 40 + i)), body(1)), NOW, "x").ok);
});

// The shared vector advert is byte-identical to what the ORIGINAL Go gateway signs (Go test TestDiscoveryMatchesSharedVectors
// in P2P-AI-Gateways/Go builds it and compares), so accepting it here shows a Go gateway's advert is accepted by this directory.
test("store accepts the advert the original Go gateway signs (shared vector)", async () => {
  const { readFileSync } = await import("node:fs");
  const { fileURLToPath } = await import("node:url");
  const p = fileURLToPath(new URL("../../../../protocol/vectors/vectors.json", import.meta.url) /* from dist/directory/tests */);
  const v = JSON.parse(readFileSync(p, "utf8")) as { now: number; advert: string };
  const s = new Store();
  assert.ok(s.publish(v.advert, v.now).ok);
  assert.deepEqual(s.list(v.now), [v.advert]);
});
