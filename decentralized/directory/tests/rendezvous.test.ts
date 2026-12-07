// File: decentralized/directory/tests/rendezvous.test.ts
// Purpose: tests of src/rendezvous.ts (ADR-026 phase 3b): the shared vectors are accepted as real registrations (the
//   same file the Go agent and the Go hub pass), a full exchange (register, long poll, connect, answer), and the
//   refusals: replay, other host, bad expiry, unknown fields, foreign candidates (CWE-918), other gateway's offer
//   (CWE-639), unknown token, connect budget (CWE-400). TEST ONLY keys: the vector seeds are public.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { AddressInfo } from "node:net";
import { randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { GatewayKey, gatewayIdOf } from "../../protocol/src/index.js";
import { Store } from "../src/store.js";
import { makeServer } from "../src/server.js";
import { Rendezvous, rendezvousRegPayload, validRendezvousHost, RATE_MAX_SOURCES } from "../src/rendezvous.js";

// dist/directory/tests -> decentralized/protocol/vectors
const here = path.dirname(fileURLToPath(import.meta.url));
const VEC = JSON.parse(readFileSync(path.join(here, "../../../../protocol/vectors/reach-rendezvous.json"), "utf8")).register as
  { seed: string; gateway_id: string; public_key: string; nonce: string; expires_at: number; host: string; payload: string; sig: string }[];

async function serve(rv: Rendezvous): Promise<{ url: string; host: string; close: () => void }> {
  const srv = makeServer(new Store(), { rendezvous: rv, ratePerMin: 10000 });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", () => r()));
  const port = (srv.address() as AddressInfo).port;
  return { url: `http://127.0.0.1:${port}`, host: `127.0.0.1:${port}`, close: () => { srv.closeAllConnections(); srv.close(); } };
}

async function call(method: string, url: string, body?: unknown, token = ""): Promise<{ status: number; json: any }> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["content-type"] = "application/json";
  if (token) headers.authorization = "Bearer " + token;
  const r = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await r.text();
  return { status: r.status, json: text ? JSON.parse(text) : null };
}

const reg = (v: (typeof VEC)[number]) => ({ v: 1, gateway_id: v.gateway_id, public_key: v.public_key, nonce: v.nonce, expires_at: v.expires_at, sig: v.sig });

test("shared vectors: payload, key and signature match, and the server accepts them", async () => {
  for (const v of VEC) {
    const k = new GatewayKey(Buffer.from(v.seed, "hex"));
    assert.equal(k.publicKey.toString("base64"), v.public_key);
    assert.equal(k.id, v.gateway_id);
    const p = rendezvousRegPayload(v.gateway_id, v.nonce, v.expires_at, v.host);
    assert.equal(p.toString("utf8"), v.payload);
    assert.equal(k.sign(p).toString("base64"), v.sig);
    const at = (v.expires_at - 60) * 1000;
    const s = await serve(new Rendezvous({ host: v.host, now: () => at }));
    const other = await serve(new Rendezvous({ host: "other.example.org", now: () => at }));
    try {
      const r = await call("POST", s.url + "/v1/reach/register", reg(v));
      assert.equal(r.status, 200);
      assert.match(r.json.token, /^[0-9a-f]{64}$/);
      assert.equal(r.json.expires_in, 600);
      // SECURITY: the same registration again is a replay (CWE-294); at another host the signature fails (CWE-290).
      assert.equal((await call("POST", s.url + "/v1/reach/register", reg(v))).status, 409);
      assert.equal((await call("POST", other.url + "/v1/reach/register", reg(v))).status, 401);
    } finally { s.close(); other.close(); }
  }
});

function signed(k: GatewayKey, host: string, exp: number) {
  const nonce = randomBytes(32).toString("hex");
  return { v: 1, gateway_id: k.id, public_key: k.publicKey.toString("base64"), nonce, expires_at: exp,
    sig: k.sign(rendezvousRegPayload(k.id, nonce, exp, host)).toString("base64") };
}

test("exchange: register, long poll, connect, answer", { timeout: 20000 }, async () => {
  const s = await serve(new Rendezvous({ allowLoopback: true, pollWaitMs: 3000, answerWaitMs: 3000 }));
  try {
    const k = new GatewayKey(randomBytes(32));
    const r = await call("POST", s.url + "/v1/reach/register", signed(k, s.host, Math.floor(Date.now() / 1000) + 60));
    assert.equal(r.status, 200);
    const token = r.json.token as string;
    // An empty poll ends with 204 after the wait... here the offer arrives first.
    const gatewaySide = (async () => {
      const inbox = await call("GET", s.url + "/v1/reach/inbox", undefined, token);
      assert.equal(inbox.status, 200);
      assert.equal(inbox.json.offers.length, 1);
      const o = inbox.json.offers[0];
      assert.match(o.offer_id, /^[0-9a-f]{32}$/);
      // SECURITY: the foreign public address was dropped; only the dialer's own source address is kept (CWE-918).
      assert.deepEqual(o.cands, ["127.0.0.1:4000"]);
      const a = await call("POST", s.url + "/v1/reach/answer", { offer_id: o.offer_id, answer: { peer: o.cands, cands: ["127.0.0.1:9"] } }, token);
      assert.equal(a.status, 204);
      // A second answer to the same offer is refused.
      const again = await call("POST", s.url + "/v1/reach/answer", { offer_id: o.offer_id, answer: {} }, token);
      assert.ok(again.status === 409 || again.status === 404, String(again.status));
    })();
    await new Promise((r) => setTimeout(r, 100));
    const c = await call("POST", s.url + "/v1/reach/connect", { v: 1, gateway_id: k.id, nonce: "ab".repeat(32), cands: ["127.0.0.1:4000", "8.8.8.8:4000"] });
    assert.equal(c.status, 200);
    assert.deepEqual(c.json.answer, { peer: ["127.0.0.1:4000"], cands: ["127.0.0.1:9"] });
    await gatewaySide;
    // A poll with nothing waiting ends empty.
    const t0 = Date.now();
    assert.equal((await call("GET", s.url + "/v1/reach/inbox", undefined, token)).status, 204);
    assert.ok(Date.now() - t0 >= 2500);
  } finally { s.close(); }
});

test("refusals fail closed", { timeout: 20000 }, async () => {
  const now = Date.now();
  const s = await serve(new Rendezvous({ maxGateways: 1, connectPerMin: 3, answerWaitMs: 500, now: () => now }));
  try {
    const k = new GatewayKey(randomBytes(32)), k2 = new GatewayKey(randomBytes(32));
    const exp = Math.floor(now / 1000) + 60;
    const bad: [string, unknown, number][] = [
      ["unknown field", { ...signed(k, s.host, exp), extra: 1 }, 400],
      ["version", { ...signed(k, s.host, exp), v: 2 }, 400],
      ["past expiry", signed(k, s.host, Math.floor(now / 1000) - 1), 400],
      ["far expiry", signed(k, s.host, Math.floor(now / 1000) + 121), 400],
      ["id not of key", { ...signed(k, s.host, exp), gateway_id: "ab".repeat(20) }, 400],
      ["non-canonical base64", { ...signed(k, s.host, exp), public_key: k.publicKey.toString("base64").replace("=", "") }, 400],
      ["wrong host", signed(k, "wrong.example.org", exp), 401],
      ["big body", { v: 1, sig: "a".repeat(5000) }, 400],
    ];
    for (const [name, body, want] of bad) assert.equal((await call("POST", s.url + "/v1/reach/register", body)).status, want, name);
    const ok = await call("POST", s.url + "/v1/reach/register", signed(k, s.host, exp));
    assert.equal(ok.status, 200);
    assert.equal((await call("POST", s.url + "/v1/reach/register", signed(k2, s.host, exp))).status, 503, "full");
    assert.equal((await call("GET", s.url + "/v1/reach/inbox", undefined, "0".repeat(64))).status, 401);
    // SECURITY: a gateway cannot answer an offer that is not its own (CWE-639).
    assert.equal((await call("POST", s.url + "/v1/reach/answer", { offer_id: "ef".repeat(16), answer: {} }, ok.json.token)).status, 404);
    assert.equal((await call("GET", s.url + "/v1/reach/register")).status, 404);
    // Connect: loopback refused without the test switch, unknown gateway 404, then the per-source budget (CWE-400).
    assert.equal((await call("POST", s.url + "/v1/reach/connect", { v: 1, gateway_id: k.id, nonce: "ab".repeat(32), cands: ["127.0.0.1:1"] })).status, 400);
    assert.equal((await call("POST", s.url + "/v1/reach/connect", { v: 1, gateway_id: k.id, nonce: "ab".repeat(32), cands: ["8.8.8.8:1"] })).status, 400);
    assert.equal((await call("POST", s.url + "/v1/reach/connect", { v: 1, gateway_id: "cd".repeat(20), nonce: "ab".repeat(32), cands: ["10.0.0.5:1"] })).status, 404);
    assert.equal((await call("POST", s.url + "/v1/reach/connect", { v: 1 })).status, 429);
  } finally { s.close(); }
});

// Phase 7 TURN (P2P-AI PR 688): the Go dialer may add turn_cands (at most 2 public ip:port) and turn_lend; this service
// must pass them to the gateway (else TURN-borrowing dialers are refused) and keep refusing anything outside the rules.
test("connect carries the optional phase 7 turn_cands and turn_lend, and refuses bad ones", { timeout: 20000 }, async () => {
  const s = await serve(new Rendezvous({ allowLoopback: true, pollWaitMs: 3000, answerWaitMs: 3000, connectPerMin: 100 }));
  try {
    const k = new GatewayKey(randomBytes(32));
    const r = await call("POST", s.url + "/v1/reach/register", signed(k, s.host, Math.floor(Date.now() / 1000) + 60));
    const token = r.json.token as string;
    const base = { v: 1, gateway_id: k.id, nonce: "ab".repeat(32), cands: ["127.0.0.1:4000"] };
    // SECURITY: each refused before any offer is queued (CWE-20, CWE-406, CWE-918).
    const bad: [string, unknown][] = [
      ["three turn_cands", { ...base, turn_cands: ["8.8.8.8:1", "8.8.4.4:1", "1.1.1.1:1"] }],
      ["private turn cand", { ...base, turn_cands: ["10.0.0.5:3478"] }],
      ["link-local turn cand", { ...base, turn_cands: ["169.254.1.1:3478"] }],
      ["duplicate turn cand", { ...base, turn_cands: ["8.8.8.8:1", "8.8.8.8:1"] }],
      ["non-canonical turn cand", { ...base, turn_cands: ["8.8.8.08:1"] }],
      ["turn_cands not a list", { ...base, turn_cands: "8.8.8.8:1" }],
      ["turn_lend not a boolean", { ...base, turn_lend: "yes" }],
      ["other unknown field", { ...base, turn_cands: [], extra: 1 }],
    ];
    for (const [name, body] of bad) assert.equal((await call("POST", s.url + "/v1/reach/connect", body)).status, 400, name);
    const gatewaySide = (async () => {
      const inbox = await call("GET", s.url + "/v1/reach/inbox", undefined, token);
      assert.equal(inbox.status, 200);
      const o = inbox.json.offers[0];
      assert.deepEqual(o.turn_cands, ["8.8.8.8:3478"]);
      assert.equal(o.turn_lend, true);
      await call("POST", s.url + "/v1/reach/answer", { offer_id: o.offer_id, answer: { cands: ["127.0.0.1:9"], turn: { urls: ["turn:turn.example.org:3478"], username: "1800000000:x", credential: "c" } } }, token);
    })();
    await new Promise((res) => setTimeout(res, 100));
    const c = await call("POST", s.url + "/v1/reach/connect", { ...base, turn_cands: ["8.8.8.8:3478"], turn_lend: true });
    assert.equal(c.status, 200);
    assert.equal(c.json.answer.turn.username, "1800000000:x");
    await gatewaySide;
    // Without the new fields the offer keeps its earlier shape (no turn keys), for gateway agents built before TURN.
    const plain = (async () => {
      const inbox = await call("GET", s.url + "/v1/reach/inbox", undefined, token);
      const o = inbox.json.offers[0];
      assert.deepEqual(Object.keys(o).sort(), ["cands", "nonce", "offer_id"]);
      await call("POST", s.url + "/v1/reach/answer", { offer_id: o.offer_id, answer: {} }, token);
    })();
    await new Promise((res) => setTimeout(res, 100));
    assert.equal((await call("POST", s.url + "/v1/reach/connect", { ...base, turn_cands: [], turn_lend: false })).status, 200);
    await plain;
  } finally { s.close(); }
});

test("candidate text must be canonical", async () => {
  const s = await serve(new Rendezvous({ allowLoopback: true }));
  try {
    const k = new GatewayKey(randomBytes(32));
    await call("POST", s.url + "/v1/reach/register", signed(k, s.host, Math.floor(Date.now() / 1000) + 60));
    for (const c of ["10.0.0.01:1", "10.0.0.1:01", "10.0.0.1:0", "[::ffff:10.0.0.1]:1", "[FD00::1]:1", "[fd00:0:0:0:0:0:0:1]:1", "[fe80::1]:1", "224.0.0.1:1", "0.0.0.0:1", "x:1"])
      assert.equal((await call("POST", s.url + "/v1/reach/connect", { v: 1, gateway_id: k.id, nonce: "ab".repeat(32), cands: [c] })).status, 400, c);
  } finally { s.close(); }
});

test("rendezvous host setting", () => {
  for (const h of ["hub.example.org", "dir.example.org:8443", "localhost"]) assert.ok(validRendezvousHost(h), h);
  for (const h of ["", "Hub.example.org", "a..b", "-a.org", "a.org:0", "a.org:65536", "ab".repeat(20) + ".reach.p2p-ai.invalid", "a b"]) assert.ok(!validRendezvousHost(h), h);
  assert.equal(gatewayIdOf(Buffer.alloc(32)).length, 40);
});

test("connect budget: a full source map is never cleared, and an IPv6 /64 is one source (P7-S3, CWE-770)", () => {
  const now = 1_000_000;
  const rv = new Rendezvous({ connectPerMin: 2, now: () => now });
  const allow = (src: string): boolean => (rv as any).allowConnect(src);
  const flood = (tag: string, n: number) => { for (let i = 0; i < n; i++) allow(`${tag}-${i}`); };
  // Two clients spend their budgets.
  for (const c of ["203.0.113.1", "203.0.113.2"]) { assert.ok(allow(c)); assert.ok(allow(c)); assert.equal(allow(c), false); }
  // A flood of fresh sources inside the same minute; client 2 keeps trying (and stays recently used).
  flood("a", RATE_MAX_SOURCES / 2);
  assert.equal(allow("203.0.113.2"), false);
  flood("b", RATE_MAX_SOURCES / 2 + 5);
  // The old code cleared the whole map at 10,000 sources, giving client 2 a fresh budget. Now only the least
  // recently used sources (client 1 and the oldest flood entries) are dropped.
  assert.equal(allow("203.0.113.2"), false, "a flood of new sources does not reset a recently used budget");
  assert.ok(((rv as any).rate as Map<string, number[]>).size <= RATE_MAX_SOURCES, "map stays bounded");
  // Many addresses in one /64 share one budget.
  let ok = 0;
  for (let i = 1; i <= 10; i++) if (allow(`2001:db8:9:9::${i.toString(16)}`)) ok++;
  assert.equal(ok, 2);
});
