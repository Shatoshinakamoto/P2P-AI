// Operator identity and per-person caps (NR-16, NR-17; docs/brainstorm/21). Hostile cases: forged, replayed, expired,
// wrong-audience and wrong-scope tokens (CWE-347, CWE-294, CWE-613), one person hogging gateway or Dev-Orchestrator
// places (CWE-770), and the rate-limit switch. The token vector is written by the Go account service's own test
// (P2P-AI-Gateways/Go/internal/accounts/operate_test.go, fixed test seed, no real key).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { AddressInfo } from "node:net";
import { GatewayKey, signAdvert, SLOT_KEYS } from "../../protocol/src/index.js";
import { Store } from "../src/store.js";
import { makeServer } from "../src/server.js";
import { OperatorGate, parseOperatorKeys, verifyOperatorToken, validOperatorAudience, operatorKeyId } from "../src/operator.js";

const here = dirname(fileURLToPath(import.meta.url));
const vec = JSON.parse(readFileSync(join(here, "..", "..", "..", "tests", "fixtures", "operator-vector.json"), "utf8"));
const cfg = () => ({ issuer: vec.issuer, audience: vec.audience, keys: parseOperatorKeys(vec.key) });
const NOW: number = vec.now;
const body = (seq: number, orch = false) => ({
  endpoints: { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq, issued_at: NOW - 100, expires_at: NOW + 3600, enrollment: "open" as const,
  offers_public: !orch, hub_url: "", hub_public_key: "",
  summary: { models: ["m"], nodes: { private: 0, trusted: 0, public: 1 }, region: "eu" }, terms_url: "", contact: "",
  ...(orch ? { role: "dev-orchestrator" as const, open_slots: Object.fromEntries(SLOT_KEYS.map((k) => [k, 0])) as Record<(typeof SLOT_KEYS)[number], number> } : {}),
});
const key = (n: number) => new GatewayKey(Buffer.alloc(32, n));

test("operator token: the Go service's vector verifies; every altered or misused token is refused", () => {
  const c = cfg();
  assert.equal(operatorKeyId(Buffer.from(vec.key, "base64url")), vec.kid);
  const ok = verifyOperatorToken(vec.token, c, NOW);
  assert.ok(ok.ok); assert.equal((ok as any).operator, vec.sub);
  assert.equal((verifyOperatorToken(vec.token_other, c, NOW) as any).operator, vec.sub_other);
  const bad = (t: string | undefined, conf = c, now = NOW) => assert.deepEqual(verifyOperatorToken(t, conf, now), { ok: false, error: "operator_invalid" });
  bad(vec.token_chat_only);                                  // no "operate" scope
  bad(vec.token, { ...c, audience: "other-directory" });     // another directory's audience
  bad(vec.token, { ...c, issuer: "https://evil.example" });  // another issuer
  bad(vec.token, c, NOW + 300);                              // expired
  bad(vec.token, c, NOW - 61);                               // issued in the future
  bad(undefined); bad(""); bad("a.b"); bad("x".repeat(5000));
  const [h, p, s] = vec.token.split(".");
  bad(`${h}.${p}.${s.slice(0, -2)}AA`);                     // signature changed
  const claims = JSON.parse(Buffer.from(p, "base64url").toString());
  bad(`${h}.${Buffer.from(JSON.stringify({ ...claims, sub: vec.sub_other })).toString("base64url")}.${s}`); // claim swapped
  bad(`${Buffer.from('{"alg":"none","typ":"at+jwt","kid":"' + vec.kid + '"}').toString("base64url")}.${p}.${s}`);
  bad(`${Buffer.from('{"alg":"EdDSA","typ":"at+jwt","kid":"0000000000000000"}').toString("base64url")}.${p}.${s}`);
  bad(`${h}=.${p}.${s}`);                                    // not strict base64url
  // A different pinned key refuses the token.
  bad(vec.token, { ...c, keys: parseOperatorKeys(Buffer.alloc(32, 9).toString("base64url")) });
});

test("operator settings: key list and audience shapes", () => {
  assert.throws(() => parseOperatorKeys(""));
  assert.throws(() => parseOperatorKeys("abc"));
  assert.throws(() => parseOperatorKeys(Array(9).fill(vec.key).join(",")));
  assert.equal(parseOperatorKeys(`${vec.key}, ${Buffer.alloc(32, 7).toString("base64url")}`).size, 2);
  assert.ok(validOperatorAudience("p2p-ai-directory"));
  for (const a of ["", "ab", "-x1", "Upper", "a b c", "x".repeat(129)]) assert.ok(!validOperatorAudience(a), a);
});

test("operator gate: one use per token after a successful publish; bounded memory", () => {
  const g = new OperatorGate(cfg(), 1);
  const r = g.check(vec.token, NOW);
  assert.ok(r.ok);
  assert.ok(g.consume((r as any).jti, (r as any).exp, NOW));
  assert.deepEqual(g.check(vec.token, NOW), { ok: false, error: "operator_invalid" });
  assert.ok(!g.hasRoom(NOW));               // memory full of a live id: refuse new publishes (fail closed)
  assert.ok(g.hasRoom(NOW + 301));          // the id expired with its token
});

test("store: per-person caps on gateways and Dev-Orchestrators, refresh never refused, moves and expiry release", () => {
  const s = new Store(100, false, 0, { maxPerOperator: 3, maxOrchPerOperator: 1 });
  for (const n of [1, 2, 3]) assert.ok(s.publish(signAdvert(key(n), body(5)), NOW, "", "u_a").ok);
  assert.equal((s.publish(signAdvert(key(4), body(5)), NOW, "", "u_a") as any).error, "operator_limit");
  assert.ok(s.publish(signAdvert(key(1), body(6)), NOW, "", "u_a").ok); // refresh of a held id
  assert.deepEqual(s.heldBy("u_a", NOW), { all: 3, orch: 0 });
  // Dev-Orchestrators: one per person.
  assert.ok(s.publish(signAdvert(key(5), body(5, true)), NOW, "", "u_b").ok);
  assert.equal((s.publish(signAdvert(key(6), body(5, true)), NOW, "", "u_b") as any).error, "orchestrator_limit");
  // Turning a held gateway into a second Dev-Orchestrator is refused too.
  assert.ok(s.publish(signAdvert(key(7), body(5)), NOW, "", "u_b").ok);
  assert.equal((s.publish(signAdvert(key(7), body(6, true)), NOW, "", "u_b") as any).error, "orchestrator_limit");
  // Moving a gateway to another person charges the new person and frees the old one.
  assert.ok(s.publish(signAdvert(key(3), body(7)), NOW, "", "u_c").ok);
  assert.deepEqual(s.heldBy("u_a", NOW), { all: 2, orch: 0 });
  assert.ok(s.publish(signAdvert(key(4), body(5)), NOW, "", "u_a").ok);
  // Expiry releases everything.
  assert.deepEqual(s.heldBy("u_a", NOW + 3600), { all: 0, orch: 0 });
  // No operator (DIRECTORY_OPERATOR=off): no per-person counting at all.
  assert.ok(new Store(100, false, 0, { maxPerOperator: 1, maxOrchPerOperator: 1 }).publish(signAdvert(key(8), body(5)), NOW).ok);
});

test("store: a Dev-Orchestrator needs a signed-in operator; the verified list names those ids only (ADR-039 M5)", () => {
  const s = new Store(100, false, 0);
  assert.equal((s.publish(signAdvert(key(1), body(5, true)), NOW) as any).error, "operator_required");
  assert.ok(s.publish(signAdvert(key(2), body(5)), NOW).ok); // a plain gateway still needs none
  assert.ok(s.publish(signAdvert(key(3), body(5, true)), NOW, "", "u_a").ok);
  assert.ok(s.publish(signAdvert(key(4), body(5)), NOW, "", "u_b").ok);
  assert.equal(s.list(NOW).length, 3);
  assert.equal(s.verified(NOW).length, 2);
  assert.ok(!s.verified(NOW).some((v) => v.startsWith("u_")), "operator ids never listed");
  assert.deepEqual(s.verified(NOW + 3600), []);
  // DIRECTORY_ORCH_WITHOUT_OPERATOR=allow (private network or test only).
  assert.ok(new Store(100, false, 0, { maxPerOperator: 3, maxOrchPerOperator: 1 }, true, false).publish(signAdvert(key(5), body(5, true)), NOW).ok);
});

test("store: DIRECTORY_RATE_LIMITS=off lifts the per-source and per-person caps, never the record cap", () => {
  const s = new Store(3, false, 1, { maxPerOperator: 1, maxOrchPerOperator: 1 }, false);
  for (const n of [1, 2, 3]) assert.ok(s.publish(signAdvert(key(n), body(5, true)), NOW, "198.51.100.1", "u_a").ok);
  assert.equal((s.publish(signAdvert(key(4), body(5)), NOW, "198.51.100.1", "u_a") as any).error, "full");
  const on = new Store(10, false, 1);
  assert.ok(on.publish(signAdvert(key(1), body(5)), NOW, "198.51.100.1").ok);
  assert.equal((on.publish(signAdvert(key(2), body(5)), NOW, "198.51.100.1") as any).error, "source_limit");
});

async function post(port: number, text: string, op?: string): Promise<{ status: number; body: any }> {
  const headers: Record<string, string> = { "content-type": "application/json" };
  if (op !== undefined) headers["x-p2p-operator"] = op;
  const r = await fetch(`http://127.0.0.1:${port}/v1/adverts`, { method: "POST", headers, body: text });
  return { status: r.status, body: await r.json() };
}

test("server: DIRECTORY_OPERATOR=on needs a valid, unused operator token; per-person cap holds", async () => {
  const srv = makeServer(new Store(100, false, 0, { maxPerOperator: 1, maxOrchPerOperator: 1 }), { ratePerMin: 1000, now: () => NOW, operator: new OperatorGate(cfg()) });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
  const port = (srv.address() as AddressInfo).port;
  try {
    assert.deepEqual(await post(port, signAdvert(key(1), body(5))), { status: 401, body: { error: "operator_required" } });
    assert.deepEqual(await post(port, signAdvert(key(1), body(5)), vec.token_chat_only), { status: 401, body: { error: "operator_invalid" } });
    assert.equal((await post(port, signAdvert(key(1), body(5)), vec.token)).status, 200);
    // The same token cannot list a second gateway (replay, CWE-294).
    assert.deepEqual(await post(port, signAdvert(key(2), body(5)), vec.token), { status: 401, body: { error: "operator_invalid" } });
    // Another person's token works; that person is then at their cap of one.
    assert.equal((await post(port, signAdvert(key(2), body(5)), vec.token_other)).status, 200);
    const list = await (await fetch(`http://127.0.0.1:${port}/v1/adverts`)).text();
    // SECURITY: the token is never part of the listing (CWE-200).
    assert.ok(!list.includes(vec.token.split(".")[2]) && !list.includes(vec.sub));
    // ADR-039 M5: both gateways came with an operator, so both are named as verified.
    assert.equal(JSON.parse(list).operator_verified.length, 2);
  } finally { srv.close(); }
});

test("server: DIRECTORY_RATE_LIMITS=off skips the per-source token bucket", async () => {
  for (const [rateLimits, want] of [[true, 429], [false, 404]] as const) {
    const srv = makeServer(new Store(), { ratePerMin: 1, rateLimits });
    await new Promise<void>((r) => srv.listen(0, "127.0.0.1", r));
    const port = (srv.address() as AddressInfo).port;
    try {
      await fetch(`http://127.0.0.1:${port}/nope`);
      assert.equal((await fetch(`http://127.0.0.1:${port}/nope`)).status, want);
    } finally { srv.close(); }
  }
});
