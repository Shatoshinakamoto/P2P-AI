// Master registry tests (ADR-032 phase 3): signed lists against tampering, wrong keys and expiry (CWE-345, CWE-347,
// CWE-294), Stuns registration against forgery, replay, private targets and probe floods (CWE-918, CWE-406, CWE-770),
// the real STUN probe against a loopback responder, and the HTTP routes.
import { test } from "node:test";
import assert from "node:assert/strict";
import { createSocket } from "node:dgram";
import { AddressInfo } from "node:net";
import { GatewayKey, canonicalize } from "../../protocol/src/index.js";
import { ListSigner, signOnlineCert, verifyMasterList, LIST_LIFETIME_S } from "../src/signed.js";
import { StunsStore, StunsDeps, stunProbe, REG_PREFIX, verifyRegistration, PROBE_TRACK_MAX } from "../src/stuns.js";
import { Store } from "../src/store.js";
import { makeServer } from "../src/server.js";

const NOW = 1800000000;
const root = new GatewayKey(Buffer.alloc(32, 7));
const online = new GatewayKey(Buffer.alloc(32, 8));
const signer = new ListSigner(online, signOnlineCert(root, online.publicKey, NOW - 10, 90));
const stunKey = new GatewayKey(Buffer.alloc(32, 9));
const volKey = new GatewayKey(Buffer.alloc(32, 10));

function reg(k: GatewayKey, host: string, port: number, seq: number, at = NOW, life = 900): string {
  const r = { v: 1, kind: "stuns_register", public_key: k.publicKey.toString("base64"), host, port, seq, issued_at: at, expires_at: at + life };
  return JSON.stringify({ ...r, sig: k.sign(Buffer.from(REG_PREFIX + canonicalize(r))).toString("base64") });
}
function deps(over: Partial<StunsDeps> = {}): StunsDeps & { probes: string[] } {
  const probes: string[] = [];
  let ms = 1_000_000;
  return { probes, resolve: async () => ["203.0.113.10"], probe: async (a, p) => { probes.push(`${a}:${p}`); return true; }, nowMs: () => (ms += 61_000), ...over };
}

test("signed list: verifies with the pinned root; tampering, other roots, wrong kind and expiry are refused", () => {
  const doc = signer.sign("stuns_list", [{ host: "stun1.example.org", port: 3478, operator: "project" }], NOW);
  const text = JSON.stringify(doc);
  const ok = verifyMasterList(text, [root.publicKey], "stuns_list", NOW + 5);
  assert.ok(ok.ok);
  assert.deepEqual((ok as any).items, [{ host: "stun1.example.org", port: 3478, operator: "project" }]);
  assert.equal((verifyMasterList(text.replace("stun1.example", "evil1.example"), [root.publicKey], "stuns_list", NOW) as any).error, "bad_sig");
  assert.equal((verifyMasterList(text, [online.publicKey], "stuns_list", NOW) as any).error, "bad_cert");
  assert.equal((verifyMasterList(text, [root.publicKey], "gateways_list", NOW) as any).error, "wrong_kind");
  assert.equal((verifyMasterList(text, [root.publicKey], "stuns_list", NOW + LIST_LIFETIME_S) as any).error, "list_expired");
  assert.equal((verifyMasterList(text, [root.publicKey], "stuns_list", NOW + 91 * 86400) as any).error, "cert_expired");
  // A certificate the root never signed (signed by the online key itself) is refused.
  const selfCert = { ...doc, ...signOnlineCert(online, online.publicKey, NOW - 10, 90) };
  assert.equal((verifyMasterList(JSON.stringify(selfCert), [root.publicKey], "stuns_list", NOW) as any).error, "bad_cert");
  // Duplicate keys and garbage fail closed.
  assert.equal((verifyMasterList('{"list":1,"list":2}', [root.publicKey], "stuns_list", NOW) as any).error, "malformed");
  assert.equal((verifyMasterList("not json", [root.publicKey], "stuns_list", NOW) as any).error, "malformed");
  // Root rotation: either of two pinned roots works.
  assert.ok(verifyMasterList(text, [online.publicKey, root.publicKey], "stuns_list", NOW).ok);
});

test("signed list: certificate rules (no key mismatch, at most 120 days)", () => {
  assert.throws(() => new ListSigner(online, signOnlineCert(root, stunKey.publicKey, NOW, 90)), /not for the online key/);
  assert.throws(() => signOnlineCert(root, online.publicKey, NOW, 121));
  assert.throws(() => signOnlineCert(root, online.publicKey, NOW, 0));
});

test("registration: signature, exact fields, lifetime, host form", () => {
  assert.ok(verifyRegistration(reg(stunKey, "stun1.example.org", 3478, 1), NOW).ok);
  assert.equal((verifyRegistration(reg(stunKey, "stun1.example.org", 3478, 1).replace("3478", "3479"), NOW) as any).error, "bad_sig");
  assert.equal((verifyRegistration(reg(stunKey, "stun1.example.org", 3478, 1, NOW - 1000), NOW) as any).error, "expired");
  assert.equal((verifyRegistration(reg(stunKey, "stun1.example.org", 3478, 1, NOW, 3600), NOW) as any).error, "expired");
  for (const bad of ["Stun1.Example.org", "stun1.example.org:3478", "[::1]", "1.2.3", "a..b", "-x.org", "x".repeat(254)]) {
    assert.equal((verifyRegistration(reg(stunKey, bad, 3478, 1), NOW) as any).error, "bad_host", bad);
  }
  assert.equal((verifyRegistration(reg(stunKey, "stun1.example.org", 0, 1), NOW) as any).error, "malformed");
  const extra = JSON.parse(reg(stunKey, "stun1.example.org", 3478, 1)); extra.admin = true;
  assert.equal((verifyRegistration(JSON.stringify(extra), NOW) as any).error, "malformed");
});

test("stuns store: project keys only by default, volunteers when open, replay and private targets refused", async () => {
  const d = deps();
  const s = new StunsStore({ allowKeys: new Set([stunKey.publicKey.toString("base64")]), open: false }, d);
  assert.deepEqual(await s.register(reg(volKey, "vol.example.org", 3478, 1), "198.51.100.1", NOW), { ok: false, error: "not_allowed" });
  assert.deepEqual(await s.register(reg(stunKey, "stun1.example.org", 3478, 1), "198.51.100.1", NOW), { ok: true });
  assert.deepEqual(await s.register(reg(stunKey, "stun1.example.org", 3478, 1), "198.51.100.1", NOW), { ok: false, error: "stale_seq" });
  // A refresh of the same host soon after a good probe does not probe again.
  assert.deepEqual(await s.register(reg(stunKey, "stun1.example.org", 3478, 2), "198.51.100.1", NOW + 60), { ok: true });
  assert.equal(d.probes.length, 1);
  assert.deepEqual(s.list(NOW + 60), [{ host: "stun1.example.org", port: 3478, operator: "project" }]);
  assert.deepEqual(s.list(NOW + 60 + 900), [], "expired registrations drop out");

  const open = new StunsStore({ allowKeys: new Set(), open: true }, deps());
  assert.deepEqual(await open.register(reg(volKey, "vol.example.org", 3478, 1), "198.51.100.1", NOW), { ok: true });
  assert.equal(open.list(NOW)[0].operator, "volunteer");

  // SECURITY: a name that resolves to loopback, private or metadata addresses is never probed (CWE-918).
  for (const addr of ["127.0.0.1", "10.0.0.5", "169.254.169.254", "::1", "192.168.1.2"]) {
    const dp = deps({ resolve: async () => ["203.0.113.10", addr] });
    const st = new StunsStore({ allowKeys: new Set(), open: true }, dp);
    assert.deepEqual(await st.register(reg(volKey, "rebind.example.org", 3478, 1), "", NOW), { ok: false, error: "bad_host" }, addr);
    assert.equal(dp.probes.length, 0);
  }
});

test("stuns store: failed probe is not listed; one probe per target per minute; per-source and total caps", async () => {
  const fail = new StunsStore({ allowKeys: new Set(), open: true }, deps({ probe: async () => false }));
  assert.deepEqual(await fail.register(reg(volKey, "dead.example.org", 3478, 1), "", NOW), { ok: false, error: "probe_failed" });
  assert.deepEqual(fail.list(NOW), []);

  let ms = 0;
  const paced = deps({ nowMs: () => ms });
  const p = new StunsStore({ allowKeys: new Set(), open: true }, paced);
  const keys = [11, 12, 13].map((b) => new GatewayKey(Buffer.alloc(32, b)));
  assert.ok((await p.register(reg(keys[0], "victim.example.org", 3478, 1), "a", NOW)).ok);
  // SECURITY: other keys naming the same target inside a minute get no probe (no reflection flood, CWE-406).
  ms += 10_000;
  assert.deepEqual(await p.register(reg(keys[1], "victim.example.org", 3478, 1), "b", NOW), { ok: false, error: "probe_busy" });
  assert.equal(paced.probes.length, 1);
  ms += 61_000;
  assert.ok((await p.register(reg(keys[1], "victim.example.org", 3478, 1), "b", NOW)).ok);
  assert.equal(p.list(NOW).length, 1, "two keys for one host:port are listed once");

  const capped = new StunsStore({ allowKeys: new Set(), open: true, maxPerSource: 1, max: 2 }, deps({ resolve: async (h) => [h.startsWith("a") ? "203.0.113.1" : h.startsWith("b") ? "203.0.113.2" : "203.0.113.3"] }));
  assert.ok((await capped.register(reg(keys[0], "a.example.org", 3478, 1), "src1", NOW)).ok);
  assert.deepEqual(await capped.register(reg(keys[1], "b.example.org", 3478, 1), "src1", NOW), { ok: false, error: "source_limit" });
  assert.ok((await capped.register(reg(keys[1], "b.example.org", 3478, 1), "src2", NOW)).ok);
  assert.deepEqual(await capped.register(reg(keys[2], "c.example.org", 3478, 1), "src3", NOW), { ok: false, error: "full" });
});

test("stuns store: filling the probe-pacing map never resets the pacing of a victim (P7-S2, CWE-770, CWE-406)", async () => {
  let ms = 0;
  const dp = deps({ nowMs: () => ms, resolve: async (h) => [h === "victim.example.org" ? "203.0.113.77" : "198.51.100.7"] });
  const st = new StunsStore({ allowKeys: new Set(), open: true, max: 10 }, dp);
  const k = new GatewayKey(Buffer.alloc(32, 21));
  assert.ok((await st.register(reg(k, "victim.example.org", 3478, 1), "a", NOW)).ok);
  // One key re-registers with a new port each time: every request names a new target (seq rises, so no replay).
  for (let i = 0; i < PROBE_TRACK_MAX - 1; i++) assert.ok((await st.register(reg(k, "filler.example.org", 1024 + i, 2 + i), "a", NOW)).ok);
  // The map is now full of fresh entries: a new target is refused, not allowed by a flush ...
  assert.deepEqual(await st.register(reg(k, "filler.example.org", 60000, 99999), "a", NOW), { ok: false, error: "probe_busy" });
  // ... and the victim, probed less than a minute ago, is still paced.
  const k2 = new GatewayKey(Buffer.alloc(32, 22));
  assert.deepEqual(await st.register(reg(k2, "victim.example.org", 3478, 1), "b", NOW), { ok: false, error: "probe_busy" });
  // After the gap, old entries age out and probing works again.
  ms += 61_000;
  assert.ok((await st.register(reg(k2, "victim.example.org", 3478, 1), "b", NOW)).ok);
});

/** A loopback STUN responder: answers Binding requests; `wrongTid` answers with another transaction id. */
async function responder(wrongTid = false): Promise<{ port: number; close: () => void }> {
  const s = createSocket("udp4");
  s.on("message", (m, r) => {
    if (m.length < 20 || m.readUInt16BE(0) !== 0x0001) return;
    const tid = wrongTid ? Buffer.alloc(12, 1) : m.subarray(8, 20);
    // Binding success with one XOR-MAPPED-ADDRESS (type 0x0020, 8 bytes).
    const attr = Buffer.alloc(12);
    attr.writeUInt16BE(0x0020, 0); attr.writeUInt16BE(8, 2); attr.writeUInt8(1, 5);
    attr.writeUInt16BE(r.port ^ 0x2112, 6);
    const head = Buffer.from([0x01, 0x01, 0x00, 0x0c, 0x21, 0x12, 0xa4, 0x42]);
    s.send(Buffer.concat([head, tid, attr]), r.port, r.address);
  });
  await new Promise<void>((res) => s.bind(0, "127.0.0.1", () => res()));
  return { port: (s.address() as AddressInfo).port, close: () => s.close() };
}

test("stun probe: a real Binding answer passes; a wrong transaction id or silence fails", async () => {
  const good = await responder();
  assert.equal(await stunProbe("127.0.0.1", good.port, 1000), true);
  good.close();
  const bad = await responder(true);
  assert.equal(await stunProbe("127.0.0.1", bad.port, 500), false);
  bad.close();
  const quiet = createSocket("udp4");
  await new Promise<void>((res) => quiet.bind(0, "127.0.0.1", () => res()));
  assert.equal(await stunProbe("127.0.0.1", (quiet.address() as AddressInfo).port, 300), false);
  quiet.close();
});

test("http: register, signed /v1/stuns and /v1/gateways, 503 without a signer, 403 for unknown keys", async () => {
  const stuns = new StunsStore({ allowKeys: new Set([stunKey.publicKey.toString("base64")]), open: false }, deps());
  const srv = makeServer(new Store(), { now: () => NOW, stuns, signer });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", () => r()));
  const base = `http://127.0.0.1:${(srv.address() as AddressInfo).port}`;
  const post = (body: string) => fetch(base + "/v1/stuns/register", { method: "POST", headers: { "content-type": "application/json" }, body });
  try {
    assert.equal((await post(reg(volKey, "vol.example.org", 3478, 1))).status, 403);
    assert.equal((await post(reg(stunKey, "stun1.example.org", 3478, 1))).status, 200);
    assert.equal((await post(reg(stunKey, "stun1.example.org", 3478, 1))).status, 409);
    assert.equal((await fetch(base + "/v1/stuns/register", { method: "POST", headers: { "content-type": "text/plain" }, body: "x" })).status, 415);
    assert.equal((await post("x".repeat(5000))).status, 413);
    const list = await (await fetch(base + "/v1/stuns")).text();
    const v = verifyMasterList(list, [root.publicKey], "stuns_list", NOW);
    assert.ok(v.ok);
    assert.deepEqual((v as any).items, [{ host: "stun1.example.org", port: 3478, operator: "project" }]);
    const gw = verifyMasterList(await (await fetch(base + "/v1/gateways")).text(), [root.publicKey], "gateways_list", NOW);
    assert.ok(gw.ok);
  } finally { srv.close(); }
  const bare = makeServer(new Store(), { now: () => NOW });
  await new Promise<void>((r) => bare.listen(0, "127.0.0.1", () => r()));
  try {
    const b = `http://127.0.0.1:${(bare.address() as AddressInfo).port}`;
    assert.equal((await fetch(b + "/v1/stuns")).status, 503, "never an unsigned list");
    assert.equal((await fetch(b + "/v1/stuns/register", { method: "POST", headers: { "content-type": "application/json" }, body: "{}" })).status, 404);
  } finally { bare.close(); }
});
