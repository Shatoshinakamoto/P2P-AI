// Discovery suggest mode: shared protocol vectors, filters, ranking, hysteresis, SSRF rules.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { GatewayKey } from "../src/protocol/keys.js";
import { signAdvert } from "../src/protocol/advert.js";
import { answerProbe } from "../src/protocol/probe.js";
import { HISTORY_MAX_GATEWAYS, recordRound, reselectAuto, resolveAuto, discover, selectGateway, validateDiscoveryConfig, privateAddress, DiscoveryConfig, DiscoveryEntry } from "../src/discovery.js";
import { verifyAdvert } from "../src/protocol/advert.js";
import { canonicalize, parseStrict } from "../src/protocol/canonical.js";
import { parse, ConfigError } from "../src/config.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const VEC = JSON.parse(readFileSync(path.join(here, "..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"), "utf8")) as {
  now: number; advert: string; advert_reach: string; advert_reach_refused: { name: string; error: string; text: string }[];
  advert_client: string; advert_client_refused: { name: string; error: string; text: string }[];
  advert_offers: string; advert_offers_refused: { name: string; error: string; text: string }[];
};
const NOW = VEC.now;

test("shared vector verifies and canonical form reproduces its bytes", () => {
  const r = verifyAdvert(VEC.advert, NOW);
  assert.ok(r.ok);
  assert.equal(canonicalize(parseStrict(VEC.advert)), VEC.advert);
});

// ADR-026 (2026-11-16): the relayed advert verifies; every refusal case fails with the reference error code.
test("reach vectors verify and refuse like the reference", () => {
  const r = verifyAdvert(VEC.advert_reach, NOW);
  assert.ok(r.ok);
  assert.deepEqual((r as any).advert.reach.relays, ["https://relay.example.org/"]);
  assert.equal(VEC.advert_reach_refused.length, 11);
  for (const c of VEC.advert_reach_refused) {
    const got = verifyAdvert(c.text, NOW);
    assert.equal(got.ok, false, c.name);
    assert.equal((got as any).error, c.error, c.name);
  }
});

// ADR-037 P3c (2026-12-01): a gateway with its own sandbox verifies with offers.sandbox; each refused offers fails like
// the reference.
test("offers vectors verify and refuse like the reference", () => {
  const r = verifyAdvert(VEC.advert_offers, NOW);
  assert.ok(r.ok);
  assert.deepEqual((r as any).advert.offers, { sandbox: true });
  assert.equal(VEC.advert_offers_refused.length, 5);
  for (const c of VEC.advert_offers_refused) {
    const got = verifyAdvert(c.text, NOW);
    assert.equal(got.ok, false, c.name);
    assert.equal((got as any).error, c.error, c.name);
  }
});

// ADR-028 client side (2026-11-17): a gateway listed for users verifies; each refused client_access fails like the reference.
test("client_access vectors verify and refuse like the reference", () => {
  const r = verifyAdvert(VEC.advert_client, NOW);
  assert.ok(r.ok);
  assert.equal((r as any).advert.client_access.mode, "signup");
  assert.equal(VEC.advert_client_refused.length, 14);
  for (const c of VEC.advert_client_refused) {
    const got = verifyAdvert(c.text, NOW);
    assert.equal(got.ok, false, c.name);
    assert.equal((got as any).error, c.error, c.name);
  }
});

test("discovery config rules", () => {
  const ok = { discovery: "suggest", discovery_directories: ["https://dir.example.org"], discovery_probes: 5 };
  assert.equal(validateDiscoveryConfig(ok), "");
  for (const bad of [{ discovery: "bogus" }, { discovery_directories: [] }, { discovery_directories: ["http://x.org"] }, { discovery_probes: 0 }, { discovery_denylist: [""] }])
    assert.notEqual(validateDiscoveryConfig({ ...ok, ...bad }), "");
  assert.equal(validateDiscoveryConfig({ discovery: "off", discovery_directories: "garbage" as unknown as string[] }), "");
  assert.throws(() => parse(JSON.stringify({ gateway_url: "https://g.example.org", gateway_id: "g", gateway_public_key_hex: "00".repeat(32), discovery: "auto" })), ConfigError);
});

test("private addresses are refused", () => {
  for (const ip of ["127.0.0.1", "10.1.2.3", "169.254.169.254", "192.168.1.1", "172.16.0.1", "100.64.0.1", "0.0.0.0", "::1", "fe80::1"]) assert.ok(privateAddress(ip), ip);
  assert.ok(!privateAddress("8.8.8.8"));
});

test("hysteresis", () => {
  const e = (id: string, ms: number) => ({ gateway_id: id, median_ms: ms }) as DiscoveryEntry;
  const r = [e("a", 30), e("b", 100), e("c", 45)];
  assert.equal(selectGateway("", r)?.gateway_id, "a");
  assert.equal(selectGateway("b", r)?.gateway_id, "a");
  assert.equal(selectGateway("c", r)?.gateway_id, "c");
  assert.equal(selectGateway("gone", r)?.gateway_id, "a");
  assert.equal(selectGateway("a", []), null);
});

test("discover ranks, filters and probes", async () => {
  const mk = (n: number) => new GatewayKey(Buffer.alloc(32, n));
  const keys = { fast: mk(1), slow: mk(2), closed: mk(3) };
  const body = (k: GatewayKey, seq: number, enrollment: "open" | "closed" = "open") => ({
    endpoints: { api: `https://${k.id.slice(0, 6)}.example.org/`, attach: `https://${k.id.slice(0, 6)}.example.org:8090/`, probe: `https://${k.id.slice(0, 6)}.example.org/v1/probe` },
    seq, issued_at: NOW - 100, expires_at: NOW + 3000, node_gateway_id: "gw-1", node_public_key: "11".repeat(32), enrollment, offers_public: false,
    hub_url: "", hub_public_key: "", summary: { models: ["m"], nodes: { private: 0, trusted: 1, public: 0 }, region: "eu" }, terms_url: "", contact: "",
  });
  const adverts = [signAdvert(keys.fast, body(keys.fast, 5)), signAdvert(keys.fast, body(keys.fast, 4)), signAdvert(keys.slow, body(keys.slow, 5)),
    signAdvert(keys.closed, body(keys.closed, 5, "closed")), "garbage"];
  const byPrefix = new Map(Object.values(keys).map((k) => [k.id.slice(0, 6), k]));
  const get = async (url: string): Promise<Buffer> => {
    if (url.endsWith("/v1/adverts")) return Buffer.from(JSON.stringify({ adverts }));
    const host = new URL(url).hostname.split(".")[0];
    const k = byPrefix.get(host)!;
    const nonce = new URL(url).searchParams.get("nonce")!;
    if (k === keys.slow) await new Promise((r) => setTimeout(r, 40));
    return Buffer.from(JSON.stringify(answerProbe(k, nonce, NOW)));
  };
  const cfg: DiscoveryConfig = { discovery: "suggest", discovery_directories: ["https://dir.example.org"], discovery_denylist: [], discovery_allow_regions: [], discovery_require_terms: false, discovery_probes: 3 };
  const run = (c: DiscoveryConfig) => discover(c, () => NOW * 1000, { get });
  let r = await run(cfg);
  assert.deepEqual(r.gateways.map((g) => g.gateway_id), [keys.fast.id, keys.slow.id]);
  assert.equal(r.rejected[keys.closed.id], "enrollment closed (no token)");
  assert.ok(!JSON.stringify(r.rejected).includes("garbage"));
  r = await run({ ...cfg, discovery_denylist: [keys.fast.id] });
  assert.deepEqual(r.gateways.map((g) => g.gateway_id), [keys.slow.id]);
  r = await run({ ...cfg, discovery_allow_regions: ["us"] });
  assert.deepEqual(r.gateways, []);
  assert.deepEqual((await run({ ...cfg, discovery: "off" })).rejected, { discovery: "off" });
});

test("auto config rules and resolution", async () => {
  const ok = { node_name: "n", discovery: "auto", discovery_directories: ["https://dir.example.org"] };
  parse(JSON.stringify(ok));
  for (const bad of [{ gateway_url: "https://g.example.org" }, { gateway_id: "g" }, { enroll_token_file: "t" }, { node_name: "" }])
    assert.throws(() => parse(JSON.stringify({ ...ok, ...bad })), ConfigError);
  const e = (id: string, ms: number, enr: string) => ({ gateway_id: id, api: "", attach: `https://${id}.example.org/`, enrollment: enr, region: "", terms_url: "", models: [], median_ms: ms, public_key: "", node_gateway_id: "gw-" + id, node_public_key: "ab".repeat(32) });
  const cfg = { ...ok, discovery_denylist: [], discovery_allow_regions: [], discovery_require_terms: false, discovery_probes: 3 };
  const r = await resolveAuto(cfg, Date.now, {}, async () => ({ gateways: [e("c", 5, "approval"), e("o1", 40, "open"), e("o2", 90, "open")], rejected: {} }));
  assert.equal(r.pick.gateway_id, "o1");
  assert.equal(r.cfg.gateway_url, "https://o1.example.org");
  assert.equal(r.cfg.gateway_id, "gw-o1");
  await assert.rejects(resolveAuto(cfg, Date.now, {}, async () => ({ gateways: [e("c", 5, "approval")], rejected: {} })));
  await assert.rejects(resolveAuto({ ...cfg, discovery: "suggest" }));
});

test("reselectAuto switches only when worth it", async () => {
  const e = (id: string, ms: number) => ({ gateway_id: id, api: "", attach: `https://${id}.example.org/`, enrollment: "open", region: "", terms_url: "", models: [], median_ms: ms, public_key: "", node_gateway_id: "gw-" + id, node_public_key: "ab".repeat(32) });
  const cfg = { discovery: "auto", discovery_directories: ["https://dir.example.org"], discovery_denylist: [], discovery_allow_regions: [], discovery_require_terms: false, discovery_probes: 3 };
  const ok = async () => ({ gateways: [e("fast", 10), e("slow", 100)], rejected: {} });
  const h = new Map<string, string>();
  // round 1: "fast" answered once only, so the node stays; round 2: twice in a row, so it moves
  let r = await reselectAuto(cfg, "slow", Date.now, {}, ok, h);
  assert.ok(!r.changed); assert.equal(r.pick.gateway_id, "slow");
  r = await reselectAuto(cfg, "slow", Date.now, {}, ok, h);
  assert.ok(r.changed); assert.equal(r.pick.gateway_id, "fast"); assert.equal(r.cfg.gateway_id, "gw-fast");
  r = await reselectAuto(cfg, "fast", Date.now, {}, ok, h);
  assert.ok(!r.changed); assert.equal(r.cfg, cfg);
  r = await reselectAuto(cfg, "gone", Date.now, {}, ok, h);
  assert.ok(r.changed && r.pick.gateway_id === "fast");
  await assert.rejects(reselectAuto(cfg, "fast", Date.now, {}, async () => ({ gateways: [], rejected: {} }), h));

  // a gateway that failed a probe in the last 4 rounds is not switched to
  const h2 = new Map<string, string>();
  const up = async () => ({ gateways: [e("flaky", 5), e("steady", 100)], rejected: {} });
  const down = async () => ({ gateways: [e("steady", 100)], rejected: { flaky: "probe failed" } as Record<string, string> });
  for (const f of [up, down, up, up, up]) assert.ok(!(await reselectAuto(cfg, "steady", Date.now, {}, f, h2)).changed);
  assert.equal(h2.get("flaky"), "0111");
  r = await reselectAuto(cfg, "steady", Date.now, {}, up, h2);
  assert.ok(r.changed && r.pick.gateway_id === "flaky");
  // current gone: a proven gateway beats a faster newcomer; first start: the fastest, as before
  const h3 = new Map([["steady", "1111"]]);
  const withNew = async () => ({ gateways: [e("new", 5), e("steady", 100)], rejected: {} });
  assert.equal((await reselectAuto(cfg, "gone", Date.now, {}, withNew, h3)).pick.gateway_id, "steady");
  assert.equal((await reselectAuto(cfg, "", Date.now, {}, withNew, new Map())).pick.gateway_id, "new");
  // bounded
  const h4 = new Map<string, string>();
  for (let i = 0; i < HISTORY_MAX_GATEWAYS + 10; i++) recordRound(h4, [e("g" + i, 1)], {});
  assert.equal(h4.size, HISTORY_MAX_GATEWAYS); assert.ok(!h4.has("g0"));
});
