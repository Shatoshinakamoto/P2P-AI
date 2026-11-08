// Unit tests driven by the shared cross-language vectors (spec/vectors.json).
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { Identity, EnvelopeVerifier, authBytes, envelopeBytes } from "../src/crypto.js";
import { authorize } from "../src/policy.js";
import { DEFAULT_CATALOG, selectModels, parseNvidiaSmi, parseRocmSmi, parseWmi, vendorFromText, defaultBackend, appleGpu } from "../src/models.js";
import { CompressionError, compressB64, decompressB64, sha256Hex } from "../src/compression.js";
import { preparePrompt, RateLimiter } from "../src/executor.js";
import { parse, ConfigError } from "../src/config.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const V = JSON.parse(readFileSync(path.resolve(here, "../../../spec/vectors.json"), "utf8"));

test("peer id vector", () => {
  const i = new Identity(Buffer.from(V.peer_id.seed_hex, "hex"));
  assert.equal(i.publicKey.toString("hex"), V.peer_id.public_key_hex);
  assert.equal(i.peerId, V.peer_id.peer_id);
});

test("auth signature vector", () => {
  const a = V.auth; const i = new Identity(Buffer.from(V.peer_id.seed_hex, "hex"));
  const sb = authBytes(Buffer.from(a.client_nonce_hex, "hex"), Buffer.from(a.server_nonce_hex, "hex"), a.gateway_id);
  assert.equal(sb.toString("hex"), a.signed_bytes_hex);
  assert.equal(i.sign(sb).toString("hex"), a.signature_hex);
});

test("envelope vector and failures", () => {
  const e = V.envelope; const pub = Buffer.from(e.gateway_public_key_hex, "hex");
  const env = { payload_b64: e.payload_b64, signature_hex: e.signature_hex, gateway_id: e.gateway_id, issued_at_unix: 1000, expires_at_unix: 1100, nonce_hex: e.nonce_hex };
  assert.equal(envelopeBytes(e.gateway_id, 1000, 1100, Buffer.from(e.nonce_hex, "hex"), Buffer.from(e.payload_b64, "base64")).toString("hex"), e.signed_bytes_hex);
  const v = new EnvelopeVerifier("gw-1", pub);
  assert.equal(v.verify(env, 1010).type, "health_check");
  assert.throws(() => v.verify(env, 1010), { code: "replay" });
  const code = (mod: any, now = 1010, gid = "gw-1") => { try { new EnvelopeVerifier(gid, pub).verify({ ...env, ...mod }, now); return "none"; } catch (x: any) { return x.code; } };
  assert.equal(code({}, 1010, "other"), "untrusted_gateway");
  assert.equal(code({}, 1100), "expired");
  assert.equal(code({}, 900), "from_future");
  assert.equal(code({ expires_at_unix: 1500 }), "ttl_too_long");
  assert.equal(code({ signature_hex: "00".repeat(64) }), "bad_signature");
  assert.equal(code({ payload_b64: Buffer.from("{}").toString("base64") }), "bad_signature");
  assert.equal(code({ nonce_hex: "zz" }), "invalid_argument");
});

for (const c of V.policy) test("policy: " + c.name, () => assert.equal(authorize(c.policy, c.request, c.state), c.expect));

test("default catalog matches vectors", () => assert.deepEqual(DEFAULT_CATALOG, V.default_catalog));
for (const c of V.select) test("select: " + c.name, () => assert.deepEqual(selectModels(c.hardware, DEFAULT_CATALOG, c.max_models), c.expect));

test("compression vectors", () => {
  const c = V.compression;
  const out = decompressB64(c.gzip_b64, 1 << 20);
  assert.equal(out.toString(), c.plain_utf8); assert.equal(sha256Hex(out), c.plain_sha256);
  assert.equal(decompressB64(compressB64(Buffer.from("abc")), 10).toString(), "abc");
  assert.throws(() => decompressB64(c.bomb_gzip_b64, c.bomb_limit), CompressionError);
  assert.throws(() => decompressB64("!!!", 10), CompressionError);
  assert.throws(() => decompressB64(Buffer.from("notgzip").toString("base64"), 10), CompressionError);
});

test("preparePrompt files and limits", () => {
  const cfg = { max_decompressed_bytes: 1000, max_prompt_bytes: 500 };
  const f = { name: "a.txt", gzip_b64: compressB64(Buffer.from("filedata")), sha256: sha256Hex("filedata") };
  const out = preparePrompt({ prompt: "hi", files: [f] }, cfg);
  assert.ok(out.includes("filedata") && out.startsWith("hi"));
  assert.throws(() => preparePrompt({ prompt: "hi", files: [{ ...f, sha256: "0".repeat(64) }] }, cfg), CompressionError);
  assert.throws(() => preparePrompt({ prompt: "x".repeat(600) }, cfg), CompressionError);
  assert.throws(() => preparePrompt({ prompt: "  " }, cfg), CompressionError);
});

test("rate limiter", () => {
  let t = 0; const r = new RateLimiter(2, () => t);
  assert.ok(r.allow() && r.allow() && !r.allow());
  t = 30; assert.ok(r.allow());
});

test("config validation", () => {
  const good = { node_name: "n", gateway_url: "http://x", gateway_id: "g", gateway_public_key_hex: "a".repeat(64) };
  const c = parse(JSON.stringify(good));
  assert.equal(c.max_loaded_models, 2); assert.equal(c.tls.pin_sha256, "");
  for (const bad of [{}, { ...good, mode: "X" }, { ...good, gateway_url: "ftp://x" }, { ...good, gateway_public_key_hex: "zz" }, { ...good, rate_limit_per_min: 0 }])
    assert.throws(() => parse(JSON.stringify(bad)), ConfigError);
  assert.throws(() => parse("not json"), ConfigError);
});

test("nvidia-smi parse", () => {
  const g = parseNvidiaSmi("NVIDIA RTX 4090, 24564, 20000, 12, 45\ngarbage\n");
  assert.equal(g.length, 1); assert.equal(Math.round(g[0].vram_gb), 24); assert.equal(g[0].temp_c, 45);
  assert.equal(g[0].vendor, "nvidia"); assert.equal(g[0].backend, "cuda");
});

const ROCM = "device,Card Series,Card Model,Card Vendor,VRAM Total Memory (B),VRAM Total Used Memory (B),GPU use (%),Temperature (Sensor edge) (C)\ncard0,Radeon RX 7900 XTX,0x744c,Advanced Micro Devices,25753026560,1073741824,7,41\ngarbage,x\n";
const WMI = "AMD Radeon RX 6800|4293918720|Advanced Micro Devices, Inc.|31.0.1\nMicrosoft Basic Display Adapter|0|Microsoft|10\n";

test("rocm-smi parse (mocked)", () => {
  const g = parseRocmSmi(ROCM);
  assert.equal(g.length, 1); assert.equal(g[0].vendor, "amd"); assert.equal(g[0].backend, "rocm");
  assert.equal(Math.round(g[0].vram_gb), 24); assert.equal(Math.round(g[0].vram_free_gb!), 23);
  assert.equal(g[0].util_pct, 7); assert.equal(g[0].temp_c, 41); assert.equal(g[0].model, "Radeon RX 7900 XTX");
  assert.deepEqual(parseRocmSmi(""), []); assert.deepEqual(parseRocmSmi("a,b\n1,2\n"), []);
});

test("WMI parse (mocked AMD on Windows) + vendor-neutral helpers", () => {
  const g = parseWmi(WMI);
  assert.equal(g.length, 1); assert.equal(g[0].vendor, "amd"); assert.equal(g[0].backend, "directml"); assert.equal(g[0].driver, "31.0.1");
  assert.deepEqual(["NVIDIA RTX", "Radeon RX", "Intel Arc", "Apple M2", "x"].map(vendorFromText), ["nvidia", "amd", "intel", "apple", "other"]);
  assert.equal(defaultBackend("amd"), "rocm"); assert.equal(defaultBackend("intel"), "vulkan");
  const a = appleGpu("darwin", "arm64", 16); assert.equal(a[0].backend, "metal"); assert.equal(a[0].vram_gb, 12);
  assert.deepEqual(appleGpu("linux", "x64", 16), []);
});

test("enroll_token_file is read from its own file and fails closed", async () => {
  const { mkdtempSync, writeFileSync } = await import("node:fs");
  const os = await import("node:os");
  const { readEnrollToken, ConfigError } = await import("../src/config.js");
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-enroll-"));
  const w = (n: string, s: string) => { const p = path.join(dir, n); writeFileSync(p, s); return p; };
  assert.equal(readEnrollToken(""), "");
  assert.equal(readEnrollToken(w("ok", "  enroll-token-0123456789\n")), "enroll-token-0123456789");
  for (const bad of ["short", "enroll token 0123456789", "enroll-token-0123\r\nX-Evil: 1"])
    assert.throws(() => readEnrollToken(w("bad", bad)), ConfigError);
  assert.throws(() => readEnrollToken(path.join(dir, "missing")), ConfigError);
});

// platform_file (NODE-SPEC section 10): every node accepts and refuses the same files.
// Security: oversized and malformed records fail closed at start-up (CWE-20, CWE-770).
test("platform_file vectors", async () => {
  const { mkdtempSync, writeFileSync } = await import("node:fs");
  const os = await import("node:os");
  const { readPlatform, ConfigError } = await import("../src/config.js");
  const vec = V.platform_file;
  assert.ok(vec.length > 0);
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-platform-"));
  vec.forEach((c: { name: string; content: string; ok: boolean }, i: number) => {
    const p = path.join(dir, `p${i}.json`);
    writeFileSync(p, c.content);
    if (c.ok) assert.equal(typeof readPlatform(p), "object", c.name);
    else assert.throws(() => readPlatform(p), ConfigError, c.name);
  });
  assert.equal(readPlatform(""), undefined);
  assert.throws(() => readPlatform(path.join(dir, "missing")), ConfigError);
});
