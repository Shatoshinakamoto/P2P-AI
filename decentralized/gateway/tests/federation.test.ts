// File: decentralized/gateway/tests/federation.test.ts
// Purpose: tests of the TypeScript federation member against an in-process fake hub (HTTPS with a throw-away self-signed
//   certificate) and a mock Ollama node: join handshake, capacity record, signed fed_infer end to end, refusals, replay,
//   forged commands, envelope rules, config rules.
// INSECURE - DEV ONLY: the test CA and keys are generated per run and never leave the temp folder.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import https from "node:https";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { randomBytes, createPublicKey } from "node:crypto";
import { defaultConfig } from "p2p-gateway/config";
import { GatewayKey, verifySig } from "p2p-decentralized-protocol";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv, DConfigError } from "../src/config.js";
import { EnvelopeVerifier, envelopeBytes, authBytes, parseFedInfer, errorCode, fedAnswer } from "../src/federation.js";

const CMD_TAG = Buffer.from("P2PFED-CMD-V1");
const HUB_ID = "test-hub";
const hubKey = new GatewayKey(randomBytes(32));
const otherKey = new GatewayKey(randomBytes(32));

function envelope(cmd: object, key = hubKey, o: { issued?: number; expires?: number; nonce?: Buffer; hub?: string } = {}): object {
  const issued = o.issued ?? Math.floor(Date.now() / 1000), expires = o.expires ?? issued + 60, nonce = o.nonce ?? randomBytes(16);
  const payload = Buffer.from(JSON.stringify(cmd));
  const sig = key.sign(envelopeBytes(CMD_TAG, o.hub ?? HUB_ID, issued, expires, nonce, payload));
  return { payload_b64: payload.toString("base64"), signature_hex: sig.toString("hex"), gateway_id: o.hub ?? HUB_ID, issued_at_unix: issued, expires_at_unix: expires, nonce_hex: nonce.toString("hex") };
}
const infer = (id: string, extra: object = {}) => ({ command_id: "c-" + id, type: "fed_infer", fed_infer: { request_id: id, model: "m1", min_trust: "trusted",
  messages: [{ role: "user", content: "hi" }], ...extra } });

test("envelope verifier: signature, key pinning, lifetime, replay, strict fields", () => {
  const v = new EnvelopeVerifier([hubKey.publicKey], 1 << 20), now = Math.floor(Date.now() / 1000);
  const ok = envelope({ command_id: "a", type: "x", x: {} });
  assert.ok("cmd" in v.verify(ok, HUB_ID, now));
  assert.deepEqual(v.verify(ok, HUB_ID, now), { code: "replay" });
  assert.deepEqual(v.verify(envelope({ command_id: "a" }, otherKey), HUB_ID, now), { code: "bad_signature" });
  assert.deepEqual(v.verify(envelope({ command_id: "a" }), "other-hub", now), { code: "untrusted_hub" });
  assert.deepEqual(v.verify(envelope({ command_id: "a" }, hubKey, { expires: now + 1000, issued: now }), HUB_ID, now), { code: "ttl_too_long" });
  assert.deepEqual(v.verify(envelope({ command_id: "a" }, hubKey, { issued: now + 500, expires: now + 560 }), HUB_ID, now), { code: "from_future" });
  assert.deepEqual(v.verify(envelope({ command_id: "a" }, hubKey, { issued: now - 200, expires: now - 100 }), HUB_ID, now), { code: "expired" });
  assert.deepEqual(v.verify({ ...envelope({ command_id: "a" }) as object, extra: 1 }, HUB_ID, now), { code: "invalid_argument" });
  assert.deepEqual(v.verify({ ...envelope({ command_id: "a" }) as object, nonce_hex: "zz" }, HUB_ID, now), { code: "invalid_argument" });
  assert.deepEqual(v.verify(null, HUB_ID, now), { code: "invalid_argument" });
  // a tampered payload fails the signature, not the parser
  const t = envelope({ command_id: "a" }) as any; t.payload_b64 = Buffer.from('{"command_id":"b"}').toString("base64");
  assert.deepEqual(v.verify(t, HUB_ID, now), { code: "bad_signature" });
  // tag separation: an envelope signed with the node tag is not a federation command
  const n = envelope({ command_id: "a" }) as any;
  const bad = hubKey.sign(envelopeBytes(Buffer.from("P2PNODE-CMD-V1"), HUB_ID, n.issued_at_unix, n.expires_at_unix, Buffer.from(n.nonce_hex, "hex"), Buffer.from(n.payload_b64, "base64")));
  assert.deepEqual(v.verify({ ...n, signature_hex: bad.toString("hex"), nonce_hex: randomBytes(16).toString("hex") }, HUB_ID, now), { code: "bad_signature" });
});

test("fed_infer parser refuses private, streaming, unknown fields and bad messages", () => {
  const base = { request_id: "r1", model: "m1", min_trust: "trusted", messages: [{ role: "user", content: "x" }] };
  assert.ok("req" in parseFedInfer(base, 1000));
  const code = (b: object) => (parseFedInfer(b, 1000) as any).code;
  assert.equal(code({ ...base, min_trust: "private" }), "private_not_federated");
  assert.equal(code({ ...base, stream: true }), "unsupported");
  assert.equal(code({ ...base, extra: 1 }), "invalid_request");
  assert.equal(code({ ...base, request_id: "a b" }), "invalid_request");
  assert.equal(code({ ...base, messages: [{ role: "tool", content: "x" }] }), "invalid_request");
  assert.equal(code({ ...base, messages: [{ role: "user", content: "x", name: "n" }] }), "invalid_request");
  assert.equal(code({ ...base, messages: [{ role: "user", content: "x".repeat(2000) }] }), "too_large");
  assert.equal(code({ ...base, options: { bogus: 1 } }), "invalid_request");
  assert.equal(code({ ...base, options: { temperature: 9 } }), "invalid_request");
  assert.equal(errorCode(503, "no node at the required trust level is available"), "no_eligible_node");
  assert.equal(errorCode(404, "model not found"), "model_not_found");
  const a = fedAnswer({ message: { content: "ok", role: "evil" }, done_reason: "weird", extra: "x" }, "m1", 3, 4);
  assert.deepEqual(a, { model: "m1", message: { role: "assistant", content: "ok" }, done_reason: "stop", truncated: false, usage: { prompt_tokens: 3, completion_tokens: 4 } });
});

test("config rules for DGW_FEDERATION_*", () => {
  const env = { DGW_FEDERATION: "on", DGW_FEDERATION_URL: "https://hub.example.org", DGW_FEDERATION_TOKEN_FILE: "t", DGW_FEDERATION_KEY_FILE: "k",
    DGW_FEDERATION_HUB_KEYS: "ab".repeat(32) };
  assert.equal(dConfigFromEnv({}).federation, null);
  const c = dConfigFromEnv(env).federation!;
  assert.equal(c.minNodeTrust, "trusted"); assert.equal(c.maxConcurrent, 2);
  for (const bad of [{ DGW_FEDERATION: "maybe" }, { DGW_FEDERATION_URL: "http://hub.example.org" }, { DGW_FEDERATION_URL: "https://127.0.0.1" }, { DGW_FEDERATION_TOKEN_FILE: "" },
    { DGW_FEDERATION_HUB_KEYS: "zz" }, { DGW_FEDERATION_HUB_KEYS: ("ab".repeat(32) + ",").repeat(3) }, { DGW_FEDERATION_MIN_NODE_TRUST: "all" },
    { DGW_FEDERATION_MAX_CONCURRENT: "0" }, { DGW_FEDERATION_MONTHLY_TOKENS: "-1" }, { DGW_FEDERATION_KEY_FILE: "same", DGW_DISCOVERY_KEY_FILE: "same" }])
    assert.throws(() => dConfigFromEnv({ ...env, ...bad }), DConfigError);
});

/** A fake hub: speaks the member protocol over https, hands out the queued commands on each heartbeat, records results. */
function fakeHub(cert: string, key: string) {
  const st = { hello: 0, heartbeats: [] as any[], results: [] as any[], queue: [] as object[], memberPub: Buffer.alloc(0), authed: false, cn: Buffer.alloc(0), sn: randomBytes(32) };
  const srv = https.createServer({ cert, key }, (req, res) => {
    const ch: Buffer[] = []; req.on("data", (c) => ch.push(c));
    req.on("end", () => {
      const body = JSON.parse(Buffer.concat(ch).toString() || "{}"); const j = (o: object, s = 200) => { res.writeHead(s, { "Content-Type": "application/json" }); res.end(JSON.stringify(o)); };
      if (req.url === "/v1/member/hello") {
        if (req.headers.authorization !== "Bearer " + "enroll-token-0123456789") return j({}, 401);
        st.hello++; st.memberPub = Buffer.from(body.identity.public_key_hex, "hex"); st.cn = Buffer.from(body.client_nonce_hex, "hex");
        return j({ hub_id: HUB_ID, server_nonce_hex: st.sn.toString("hex") });
      }
      if (req.url === "/v1/member/auth") {
        st.authed = verifySig(st.memberPub, authBytes(st.cn, st.sn, HUB_ID), Buffer.from(body.signature_hex, "hex"));
        return st.authed ? j({ session_token: "session-token-0123456789" }) : j({}, 401);
      }
      if (req.headers.authorization !== "Bearer session-token-0123456789") return j({}, 401);
      if (req.url === "/v1/member/heartbeat") { st.heartbeats.push(body.capacity); const cmds = st.queue.splice(0); return j({ commands: cmds }); }
      if (req.url === "/v1/member/command_result") { st.results.push(body); return j({}); }
      j({});
    });
  });
  return new Promise<{ srv: https.Server; url: string; st: typeof st }>((ok) => srv.listen(0, "127.0.0.1", () => ok({ srv, url: `https://127.0.0.1:${(srv.address() as any).port}`, st })));
}
const until = async (f: () => boolean, ms = 12000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error("timeout"); await new Promise((r) => setTimeout(r, 50)); } };

// The test makes a throw-away TLS certificate with the openssl program; where it is not installed (a plain Windows PC) the test is
// skipped, and says so, instead of failing after it has opened servers that would keep the test process alive.
const HAS_OPENSSL = spawnSync("openssl", ["version"], { stdio: "ignore" }).status === 0;
test("member joins a hub, reports capacity and runs signed commands through the gateway", { timeout: 60000, skip: HAS_OPENSSL ? false : "openssl is not installed" }, async () => {
  const dir = mkdtempSync(path.join(tmpdir(), "fedts-"));
  const mock = http.createServer((req, res) => {
    const ch: Buffer[] = []; req.on("data", (c) => ch.push(c));
    req.on("end", () => {
      res.writeHead(200, { "Content-Type": "application/json" });
      if (req.url === "/api/tags") return void res.end(JSON.stringify({ models: [{ name: "m1", digest: "a".repeat(64) }] }));
      const b = JSON.parse(Buffer.concat(ch).toString());
      res.end(JSON.stringify({ model: b.model, message: { role: "assistant", content: "answer to " + b.messages.at(-1).content }, done: true, done_reason: "stop", prompt_eval_count: 5, eval_count: 7 }));
    });
  });
  await new Promise<void>((r) => mock.listen(0, "127.0.0.1", () => r()));
  const certFile = path.join(dir, "c.pem"), keyFile = path.join(dir, "k.pem");
  const gen = spawnSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-keyout", keyFile, "-out", certFile, "-days", "1",
    "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1"], { stdio: "ignore" });
  assert.equal(gen.status, 0);
  const hub = await fakeHub(readFileSync(certFile, "utf8"), readFileSync(keyFile, "utf8"));
  const tokenFile = path.join(dir, "token"); writeFileSync(tokenFile, "enroll-token-0123456789\n", { mode: 0o600 });
  const gcfg = defaultConfig(); gcfg.adminKey = "admin-key-0123456789abcdef"; gcfg.signingKey = "sign-key"; gcfg.ollamaUrl = `http://127.0.0.1:${(mock.address() as any).port}`;
  const d = { ...defaultDConfig(), federation: { hubUrl: hub.url, tokenFile, keyFile: path.join(dir, "member.key"), hubKeys: [hubKey.publicKey.toString("hex")], caFile: certFile,
    minNodeTrust: "trusted" as const, maxConcurrent: 2, monthlyTokens: 1000, models: [] } };
  // keep the key file out of the shared "discovery" slot; the gateway reads GATEWAY_* from gcfg only
  const gw = new DecentralizedGateway(gcfg, d);
  const port = await gw.listen(0, "127.0.0.1");
  try {
    await until(() => hub.st.heartbeats.length >= 1 || hub.st.hello > 0);
    assert.ok(hub.st.authed, "the hub verified the member's auth signature");
    await until(() => hub.st.heartbeats.length >= 1);
    const cap = hub.st.heartbeats[0];
    assert.equal(cap.version, 1);
    assert.deepEqual(cap.models.map((m: any) => m.name), ["m1"]);
    assert.deepEqual(cap.models[0].digests, ["sha256:" + "a".repeat(64)]);
    assert.equal(cap.models[0].nodes.private, 1);
    assert.equal(cap.free_slots, 2);
    assert.ok(!JSON.stringify(cap).includes("127.0.0.1"), "no endpoint or address in the capacity record");

    // queue commands for the next heartbeat (about 5 s)
    const good = envelope(infer("r1"));
    hub.st.queue.push(good, good, // the same envelope twice: the second is a replay and gets no answer
      envelope(infer("r2", { min_trust: "private" })), envelope({ command_id: "c-x", type: "rm_rf", rm_rf: {} }),
      envelope(infer("r3"), otherKey), // forged: wrong key, no answer
      envelope(infer("r4", { stream: true })), envelope({ command_id: "c-y", type: "fed_cancel", fed_cancel: { request_id: "nope" } }));
    await until(() => hub.st.results.length >= 5);
    const by = (id: string) => hub.st.results.filter((r) => r.command_id === id);
    const r1 = by("c-r1"); assert.equal(r1.length, 1, "replay answered once");
    assert.equal(r1[0].status, "ok");
    assert.equal(r1[0].result.message.content, "answer to hi");
    assert.deepEqual(r1[0].result.usage, { prompt_tokens: 5, completion_tokens: 7 });
    assert.equal(by("c-r2")[0].error.code, "private_not_federated");
    assert.equal(by("c-x")[0].error.code, "unsupported_command");
    assert.equal(by("c-r4")[0].error.code, "unsupported");
    assert.equal(by("c-y")[0].result.cancelled, false);
    assert.equal(by("c-r3").length, 0, "a forged envelope is not answered");
    assert.ok(gw.federation!.counts.rejected >= 2);

    // the internal key carried the usage; the admin route shows state without secrets
    const a = await fetch(`http://127.0.0.1:${port}/v1/admin/federation`, { headers: { Authorization: "Bearer admin-key-0123456789abcdef" } });
    assert.equal(a.status, 200);
    const text = await a.text();
    assert.ok(!text.includes("session-token") && !text.includes("enroll-token"));
    assert.equal(JSON.parse(text).state, "connected");
    assert.equal((await fetch(`http://127.0.0.1:${port}/v1/admin/federation`)).status, 401);
    // the admin overview carries the same state for the Admin page, also without secrets
    const ovText = await (await fetch(`http://127.0.0.1:${port}/v1/admin/overview`, { headers: { Authorization: "Bearer admin-key-0123456789abcdef" } })).text();
    assert.ok(!ovText.includes("session-token") && !ovText.includes("enroll-token"));
    assert.equal(JSON.parse(ovText).federation.enabled, true); assert.equal(JSON.parse(ovText).federation.state, "connected");

    // leave: link down, marker written, stays out after a restart
    const left = await fetch(`http://127.0.0.1:${port}/v1/admin/federation/leave`, { method: "POST", headers: { Authorization: "Bearer admin-key-0123456789abcdef" } });
    assert.equal((await left.json() as any).state, "left");
    const hb = hub.st.heartbeats.length; await new Promise((r) => setTimeout(r, 300)); assert.equal(hub.st.heartbeats.length, hb);
  } finally {
    await gw.close(); mock.close(); hub.srv.close(); rmSync(dir, { recursive: true, force: true });
  }
});

test("a federation member refuses to start with GATEWAY_TLS_CERT", async () => {
  const gcfg = defaultConfig(); gcfg.adminKey = "admin-key-0123456789abcdef"; gcfg.tlsCert = "x"; gcfg.tlsKey = "y";
  const gw = new DecentralizedGateway(gcfg, { ...defaultDConfig(), federation: { hubUrl: "https://h.example.org", tokenFile: "t", keyFile: "k", hubKeys: ["ab".repeat(32)], caFile: "",
    minNodeTrust: "trusted", maxConcurrent: 1, monthlyTokens: 1, models: [] } });
  await assert.rejects(gw.listen(0, "127.0.0.1"));
});
void createPublicKey;
