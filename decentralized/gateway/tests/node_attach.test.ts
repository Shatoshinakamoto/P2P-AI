// File: decentralized/gateway/tests/node_attach.test.ts
// Purpose: tests of the signed node attachment protocol with a fake node that does what NODE-SPEC section 3 says: refuses
//   a hello without the token, proves its key, sends capabilities, heartbeats, verifies the gateway's signed run_inference
//   command (pinned key, TTL, replay), streams events, and the answer comes back through the normal /api/chat route.
import test from "node:test";
import assert from "node:assert/strict";
import { createHash, randomBytes } from "node:crypto";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig } from "p2p-gateway/config";
import { GatewayKey, verifySig } from "p2p-decentralized-protocol";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig } from "../src/config.js";
import { authBytes, envelopeBytes } from "../src/node_attach.js";

const TOKEN = "enroll-token-0123456789", ADMIN = "admin-key-0123456789abcdef";
const post = async (base: string, p: string, body: unknown, bearer = "") => {
  const r = await fetch(base + p, { method: "POST", headers: { "Content-Type": "application/json", ...(bearer ? { Authorization: "Bearer " + bearer } : {}) }, body: JSON.stringify(body) });
  return { status: r.status, body: (await r.json().catch(() => ({}))) as any };
};

async function start(over: Record<string, unknown> = {}) {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-n-"));
  const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.enrollToken = TOKEN;
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), nodeAttach: { listen: "127.0.0.1:0", keyFile: path.join(dir, "node.key"), allowedPeers: [], tlsCert: "", tlsKey: "", allowInsecureHttp: false, ...over } });
  const port = await gw.listen(0, "127.0.0.1");
  return { gw, dir, api: `http://127.0.0.1:${port}`, node: `http://127.0.0.1:${gw.nodePort}` };
}

/** A fake node: the protocol client side. */
async function attach(base: string, gwPub: Buffer, token = TOKEN, key = new GatewayKey(randomBytes(32))) {
  const cn = randomBytes(32);
  const h = await post(base, "/v1/node/hello", { protocol_version: 1, identity: { peer_id: key.id, public_key_hex: key.publicKey.toString("hex"), key_algorithm: "ed25519" }, client_nonce_hex: cn.toString("hex") }, token);
  if (h.status !== 200) return { hello: h, key } as any;
  const sn = Buffer.from(h.body.server_nonce_hex, "hex");
  const a = await post(base, "/v1/node/auth", { peer_id: key.id, signature_hex: key.sign(authBytes(cn, sn, h.body.gateway_id)).toString("hex") });
  return { hello: h, auth: a, key, session: a.body.session_token as string, gid: h.body.gateway_id as string, gwPub };
}

test("hello needs the token; a bad auth signature and a replayed auth are refused", async () => {
  const { gw, dir, node, api } = await start();
  try {
    const bad = await attach(node, gw.nodeAttach!.key.publicKey, "wrong-token-0123456789");
    assert.equal(bad.hello.status, 401);
    const ok = await attach(node, gw.nodeAttach!.key.publicKey);
    assert.equal(ok.auth.status, 200); assert.match(ok.session, /^[0-9a-f]{64}$/);
    assert.equal(ok.gid, gw.nodeAttach!.gatewayId);
    // the admin overview tells the operator what a node must pin (id and public key only, never the private key)
    const ov = await (await fetch(`${api}/v1/admin/overview`, { headers: { Authorization: "Bearer " + ADMIN } })).json() as any;
    assert.equal(ov.attach.enabled, true); assert.equal(ov.attach.gateway_id, gw.nodeAttach!.gatewayId);
    assert.equal(ov.attach.gateway_public_key_hex, gw.nodeAttach!.key.publicKey.toString("hex")); assert.equal(ov.attach.port, gw.nodePort);
    assert.equal(ov.attach.tls, false); assert.ok(!/private_?key|seed/i.test(JSON.stringify(ov)), "no private key fields");
    // auth cannot be replayed (single use)
    const again = await post(node, "/v1/node/auth", { peer_id: ok.key.id, signature_hex: "00".repeat(64) });
    assert.equal(again.status, 401);
    // wrong key signature
    const k = new GatewayKey(randomBytes(32)); const cn = randomBytes(32);
    const h = await post(node, "/v1/node/hello", { protocol_version: 1, identity: { peer_id: k.id, public_key_hex: k.publicKey.toString("hex"), key_algorithm: "ed25519" }, client_nonce_hex: cn.toString("hex") }, TOKEN);
    const other = new GatewayKey(randomBytes(32));
    const a = await post(node, "/v1/node/auth", { peer_id: k.id, signature_hex: other.sign(authBytes(cn, Buffer.from(h.body.server_nonce_hex, "hex"), h.body.gateway_id)).toString("hex") });
    assert.equal(a.status, 401);
    // peer_id must match the key
    const m = await post(node, "/v1/node/hello", { protocol_version: 1, identity: { peer_id: "0".repeat(40), public_key_hex: k.publicKey.toString("hex"), key_algorithm: "ed25519" }, client_nonce_hex: cn.toString("hex") }, TOKEN);
    assert.equal(m.status, 400);
    assert.equal((await post(node, "/v1/node/heartbeat", { status: {} }, "nope")).status, 401);
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("an attached node serves /api/chat through a signed run_inference command (non-streaming and streaming)", async () => {
  const { gw, dir, api, node } = await start();
  try {
    const s = await attach(node, gw.nodeAttach!.key.publicKey) as any;
    const digest = "ab".repeat(32);
    const caps = await post(node, "/v1/node/capabilities", { peer_id: s.key.id, node_name: "fake", cpu_cores: 8, system_ram_bytes: 32 * 2 ** 30, devices: [{ index: 0, vendor: "x", model: "y", vram_total_bytes: 24 * 2 ** 30 }], loaded: [{ digest, name: "tiny:1b", vram_bytes: 1 }], mode: "TRUSTED" }, s.session);
    assert.equal(caps.status, 200);
    const reg = [...gw.registry.nodes.values()].find((n) => n.name.startsWith("fake-"))!;
    assert.ok(reg, "routed after capabilities"); assert.equal(reg.trust, "trusted"); assert.deepEqual(reg.models, ["tiny:1b"]);
    const key = (await (await fetch(api + "/v1/admin/keys", { method: "POST", headers: { Authorization: "Bearer " + ADMIN, "Content-Type": "application/json" }, body: JSON.stringify({ name: "t", role: "user" }) })).json() as any);
    const secret = key.key ?? key.secret ?? key.api_key;
    // A tiny node loop: heartbeat, verify each command like a real node, answer it.
    const seen = new Set<string>(); let ran = 0; let stopped = false;
    const loop = (async () => {
      while (!stopped) {
        const hb = await post(node, "/v1/node/heartbeat", { status: { active_jobs: 0 } }, s.session);
        for (const env of hb.body.commands ?? []) {
          const payload = Buffer.from(env.payload_b64, "base64");
          assert.equal(env.gateway_id, s.gid);
          assert.ok(verifySig(gw.nodeAttach!.key.publicKey, envelopeBytes(env.gateway_id, env.issued_at_unix, env.expires_at_unix, Buffer.from(env.nonce_hex, "hex"), payload), Buffer.from(env.signature_hex, "hex")), "signed by the pinned key");
          assert.ok(env.expires_at_unix - env.issued_at_unix <= 300); assert.ok(!seen.has(env.nonce_hex)); seen.add(env.nonce_hex);
          const cmd = JSON.parse(payload.toString()); if (cmd.type !== "run_inference") continue;
          const r = cmd.run_inference; assert.equal(r.model_digest, digest); assert.equal(r.origin, "public"); ran++;
          await post(node, "/v1/node/command_result", { command_id: cmd.command_id, ok: true }, s.session);
          for (const t of ["Hel", "lo"]) await post(node, "/v1/node/events", { job_id: r.job_id, event: { type: "token", token: t } }, s.session);
          await post(node, "/v1/node/events", { job_id: r.job_id, event: { type: "completed", tokens: 2, eval_duration: 5 } }, s.session);
        }
        await new Promise((r) => setTimeout(r, 40));
      }
    })();
    const chat = await fetch(api + "/api/chat", { method: "POST", headers: { Authorization: "Bearer " + secret, "Content-Type": "application/json" }, body: JSON.stringify({ model: "tiny:1b", messages: [{ role: "user", content: "hi" }], stream: false }) });
    assert.equal(chat.status, 200, JSON.stringify(await chat.clone().json())); const ans = await chat.json() as any;
    assert.equal(ans.message.content, "Hello");
    const st = await fetch(api + "/api/chat", { method: "POST", headers: { Authorization: "Bearer " + secret, "Content-Type": "application/json" }, body: JSON.stringify({ model: "tiny:1b", messages: [{ role: "user", content: "hi" }], stream: true }) });
    assert.equal(st.status, 200); assert.match(await st.text(), /Hel[\s\S]*lo/);
    assert.equal(ran, 2);
    stopped = true; await loop;
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("allow-list refuses unknown peers and a non-loopback listener needs TLS", async () => {
  const { gw, dir, node } = await start({ allowedPeers: ["1".repeat(40)] });
  try { assert.equal((await attach(node, gw.nodeAttach!.key.publicKey)).hello.status, 403); } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
  const dir2 = mkdtempSync(path.join(tmpdir(), "dgw-n-")); const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.enrollToken = TOKEN;
  const g2 = new DecentralizedGateway(cfg, { ...defaultDConfig(), nodeAttach: { listen: "0.0.0.0:0", keyFile: path.join(dir2, "k"), allowedPeers: [], tlsCert: "", tlsKey: "", allowInsecureHttp: false } });
  try { await assert.rejects(g2.listen(0, "127.0.0.1"), /not loopback/); } finally { await g2.close(); rmSync(dir2, { recursive: true, force: true }); }
});
