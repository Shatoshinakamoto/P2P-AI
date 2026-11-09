// Discovery suggest mode: shared protocol vectors, filters, ranking, hysteresis, SSRF rules.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { GatewayKey } from "../src/protocol/keys.js";
import { signAdvert } from "../src/protocol/advert.js";
import { answerProbe } from "../src/protocol/probe.js";
import { discover, selectGateway, validateDiscoveryConfig, privateAddress, DiscoveryConfig, DiscoveryEntry } from "../src/discovery.js";
import { verifyAdvert } from "../src/protocol/advert.js";
import { canonicalize, parseStrict } from "../src/protocol/canonical.js";
import { parse, ConfigError } from "../src/config.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const VEC = JSON.parse(readFileSync(path.join(here, "..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"), "utf8")) as { now: number; advert: string };
const NOW = VEC.now;

test("shared vector verifies and canonical form reproduces its bytes", () => {
  const r = verifyAdvert(VEC.advert, NOW);
  assert.ok(r.ok);
  assert.equal(canonicalize(parseStrict(VEC.advert)), VEC.advert);
});

test("discovery config rules", () => {
  const ok = { discovery: "suggest", discovery_directories: ["https://dir.example.org"], discovery_probes: 5 };
  assert.equal(validateDiscoveryConfig(ok), "");
  for (const bad of [{ discovery: "auto" }, { discovery_directories: [] }, { discovery_directories: ["http://x.org"] }, { discovery_probes: 0 }, { discovery_denylist: [""] }])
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
