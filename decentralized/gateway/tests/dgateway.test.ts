// File: decentralized/gateway/tests/dgateway.test.ts
// Purpose: tests of the decentralized layer on the base gateway: off by default (404), signed probe, admin status,
//   advertisement built and published (verified with the shared protocol library), key file safety, config rules.
// INSECURE - DEV ONLY: allowPrivate=true lets the lab use loopback http endpoints; production never sets it.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdtempSync, rmSync, statSync, writeFileSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig, type Config } from "p2p-gateway/config";
import { verifyAdvert, verifyProbe, newNonce } from "p2p-decentralized-protocol";
import { DecentralizedGateway } from "../src/dgateway.js";
import { dConfigFromEnv, defaultDConfig, DConfigError, type DecentralizedConfig } from "../src/config.js";
import { loadOrCreateKey } from "../src/advertiser.js";

const ADMIN = "admin-key-0123456789abcdef", ENROLL = "enroll-token-0123456789";
const NOW = 1_800_000_000;

function baseCfg(): Config { const c = defaultConfig(); c.adminKey = ADMIN; c.enrollToken = ENROLL; c.signingKey = "sign-key-for-tests"; return c; }
async function get(port: number, p: string, key?: string): Promise<{ status: number; json: any }> {
  const r = await fetch(`http://127.0.0.1:${port}${p}`, { headers: key ? { Authorization: "Bearer " + key } : {} });
  return { status: r.status, json: await r.json().catch(() => null) };
}
function dirServer(): Promise<{ srv: http.Server; url: string; posts: string[] }> {
  const posts: string[] = [];
  const srv = http.createServer((req, res) => {
    const ch: Buffer[] = []; req.on("data", (c) => ch.push(c));
    req.on("end", () => { if (req.method === "POST") posts.push(Buffer.concat(ch).toString()); res.writeHead(201); res.end("{}"); });
  });
  return new Promise((ok) => srv.listen(0, "127.0.0.1", () => ok({ srv, url: `http://127.0.0.1:${(srv.address() as any).port}`, posts })));
}
function dcfg(dir: string, keyFile: string, url: string): DecentralizedConfig {
  return { ...defaultDConfig(), advertise: true, directories: [url], keyFile, publicUrl: "http://127.0.0.1:1", attachUrl: "http://127.0.0.1:1", region: "eu", intervalSec: 600 };
}

test("off by default: discovery routes answer 404 and the base gateway still works", async () => {
  const gw = new DecentralizedGateway(baseCfg());
  const port = await gw.listen(0, "127.0.0.1");
  try {
    assert.equal((await get(port, "/v1/probe?nonce=" + newNonce())).status, 404);
    assert.equal((await get(port, "/v1/admin/decentralized", ADMIN)).status, 404);
    assert.equal((await get(port, "/health")).status, 200);
  } finally { await gw.close(); }
});

test("probe is signed, verifies under the advertised key, and rejects bad nonces; admin status needs the admin key", async () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-")); const d = await dirServer();
  const gw = new DecentralizedGateway(baseCfg(), dcfg(dir, path.join(dir, "k"), d.url), true);
  const port = await gw.listen(0, "127.0.0.1");
  try {
    const nonce = newNonce();
    const r = await get(port, "/v1/probe?nonce=" + nonce);
    assert.equal(r.status, 200);
    assert.ok(verifyProbe(r.json, nonce, gw.advertiser!.key.publicKey, gw.advertiser!.key.id, Math.floor(Date.now() / 1000)));
    for (const bad of ["", "xyz", "A".repeat(32), "0".repeat(31), "0".repeat(33)]) assert.equal((await get(port, "/v1/probe?nonce=" + bad)).status, 400, bad);
    assert.equal((await get(port, "/v1/admin/decentralized")).status, 401);
    const s = await get(port, "/v1/admin/decentralized", ADMIN);
    assert.equal(s.status, 200);
    assert.equal(s.json.gateway_id, gw.advertiser!.key.id);
    assert.ok(!JSON.stringify(s.json).includes(readFileSync(path.join(dir, "k"), "utf8").trim()), "status must not reveal the key");
  } finally { await gw.close(); d.srv.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("advertisement is published to the directory, verifies, and carries counts and model names only", async () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-")); const d = await dirServer();
  const gw = new DecentralizedGateway(baseCfg(), dcfg(dir, path.join(dir, "k"), d.url), true, () => NOW);
  gw.registry.register("n1", "gpu", 24, 32, 8, "http://127.0.0.1:9", ["llama3.2:1b", "qwen2.5:14b"], false, true, "private");
  gw.registry.register("n2", "gpu", 8, 16, 4, "http://127.0.0.1:9", ["llama3.2:1b"], false, true, "public");
  try {
    await gw.advertiser!.publishOnce();
    assert.equal(d.posts.length, 1);
    const v = verifyAdvert(d.posts[0], NOW + 1, true);
    assert.ok(v.ok, JSON.stringify(v));
    if (!v.ok) return;
    assert.deepEqual(v.advert.summary.models, ["llama3.2:1b", "qwen2.5:14b"]);
    assert.deepEqual(v.advert.summary.nodes, { private: 1, trusted: 0, public: 1 });
    assert.equal(v.advert.enrollment, "closed");
    assert.equal(v.advert.offers_public, false);
    assert.ok(!d.posts[0].includes("127.0.0.1:9"), "node endpoints must not leave the gateway");
    await gw.advertiser!.publishOnce();
    const a = verifyAdvert(d.posts[1], NOW + 1, true); const b = verifyAdvert(d.posts[0], NOW + 1, true);
    assert.ok(a.ok && b.ok && a.advert.seq > b.advert.seq, "seq must rise even within one second");
    assert.equal(gw.advertiser!.dirs[0].lastStatus, 201);
  } finally { await gw.close(); d.srv.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("a redirecting or failing directory is recorded by status code only", async () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-"));
  const srv = http.createServer((_q, r) => { r.writeHead(302, { Location: "http://127.0.0.1:1/x" }); r.end(); });
  await new Promise<void>((ok) => srv.listen(0, "127.0.0.1", () => ok()));
  const gw = new DecentralizedGateway(baseCfg(), dcfg(dir, path.join(dir, "k"), `http://127.0.0.1:${(srv.address() as any).port}`), true);
  try { await gw.advertiser!.publishOnce(); assert.equal(gw.advertiser!.dirs[0].lastStatus, 302); assert.equal(gw.advertiser!.dirs[0].lastOkUnix, 0); }
  finally { srv.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("key file: created owner-only, reused, and unsafe or malformed files are refused", { skip: process.platform === "win32" }, () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-")); const f = path.join(dir, "k");
  try {
    const k1 = loadOrCreateKey(f);
    assert.equal(statSync(f).mode & 0o077, 0);
    assert.equal(loadOrCreateKey(f).id, k1.id);
    const open = path.join(dir, "open"); writeFileSync(open, "ab".repeat(32), { mode: 0o644 });
    assert.throws(() => loadOrCreateKey(open), /group or others/);
    const bad = path.join(dir, "bad"); writeFileSync(bad, "nothex", { mode: 0o600 });
    assert.throws(() => loadOrCreateKey(bad), /64 hex/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test("DGW_* config: off by default, and every bad value stops start-up", () => {
  assert.equal(dConfigFromEnv({}).advertise, false);
  const ok = { DGW_DISCOVERY_ADVERTISE: "on", DGW_DISCOVERY_DIRECTORIES: "https://dir.example.org", DGW_DISCOVERY_KEY_FILE: "/k", DGW_DISCOVERY_PUBLIC_URL: "https://gw.example.org" };
  assert.equal(dConfigFromEnv(ok).attachUrl, "https://gw.example.org");
  const cases: Record<string, Record<string, string>> = {
    mode: { DGW_DISCOVERY_ADVERTISE: "maybe" }, "no directories": { DGW_DISCOVERY_DIRECTORIES: "" },
    "http directory": { DGW_DISCOVERY_DIRECTORIES: "http://dir.example.org" }, "private directory": { DGW_DISCOVERY_DIRECTORIES: "https://127.0.0.1" },
    "nine directories": { DGW_DISCOVERY_DIRECTORIES: Array.from({ length: 9 }, (_, i) => `https://d${i}.example.org`).join(",") },
    "no key file": { DGW_DISCOVERY_KEY_FILE: "" }, "no public url": { DGW_DISCOVERY_PUBLIC_URL: "" }, "http public url": { DGW_DISCOVERY_PUBLIC_URL: "http://gw.example.org" },
    "open enrollment": { DGW_DISCOVERY_ENROLLMENT: "open" }, interval: { DGW_DISCOVERY_INTERVAL_SEC: "5" },
  };
  for (const [name, over] of Object.entries(cases)) assert.throws(() => dConfigFromEnv({ ...ok, ...over }), DConfigError, name);
});
