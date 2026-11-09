// File: decentralized/gateway/tests/static.test.ts
// Purpose: tests of web app serving: security headers, SPA fallback, reserved API prefixes never masked, only allow-listed
//   types, traversal attempts, start-up checks.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import net from "node:net";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig } from "../src/config.js";
import { WebApp, CSP } from "../src/static.js";

function site() {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-web-")); mkdirSync(path.join(dir, "assets"));
  writeFileSync(path.join(dir, "index.html"), "<!doctype html><title>app</title><script type=module src=/assets/app.js></script>");
  writeFileSync(path.join(dir, "assets", "app.js"), "console.log(1)"); writeFileSync(path.join(dir, "assets", "app.js.map"), "{}"); writeFileSync(path.join(dir, "secret.exe"), "MZ");
  return dir;
}
const rawGet = (port: number, p: string): Promise<string> => new Promise((ok) => { const s = net.connect(port, "127.0.0.1", () => s.write(`GET ${p} HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n`)); let d = ""; s.on("data", (c) => (d += c)); s.on("end", () => ok(d)); });

test("serves the app with a strict CSP, falls back to index.html for client routes, and keeps API prefixes", async () => {
  const dir = site(); const cfg = defaultConfig(); cfg.adminKey = "admin-key-0123456789abcdef"; cfg.enrollToken = "enroll-token-0123456789";
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), webDir: dir }); const port = await gw.listen(0, "127.0.0.1"); const base = `http://127.0.0.1:${port}`;
  try {
    const root = await fetch(base + "/");
    assert.equal(root.status, 200); assert.equal(root.headers.get("content-security-policy"), CSP); assert.equal(root.headers.get("x-content-type-options"), "nosniff");
    assert.equal(root.headers.get("referrer-policy"), "no-referrer"); assert.match(root.headers.get("content-type")!, /text\/html/); assert.equal(root.headers.get("cache-control"), "no-cache");
    assert.match(CSP, /frame-ancestors 'none'/); assert.match(CSP, /script-src 'self'/); assert.doesNotMatch(CSP, /unsafe-inline|unsafe-eval/);
    const asset = await fetch(base + "/assets/app.js"); assert.equal(asset.status, 200); assert.match(asset.headers.get("content-type")!, /javascript/); assert.match(asset.headers.get("cache-control")!, /immutable/);
    assert.equal((await fetch(base + "/projects/abc")).headers.get("content-type")?.startsWith("text/html"), true, "client route falls back to the app");
    assert.equal((await fetch(base + "/assets/missing.js")).status, 404);
    assert.equal((await fetch(base + "/assets/app.js.map")).status, 404, "source maps are not served");
    assert.equal((await fetch(base + "/secret.exe")).status, 404, "unlisted types are not served");
    const head = await fetch(base + "/", { method: "HEAD" }); assert.equal(head.status, 200); assert.equal((await head.text()), "");
    // traversal attempts never reach the file system: the answer is the app shell or 404, never other content
    for (const p of ["/..%2f..%2fetc%2fpasswd", "/%2e%2e/%2e%2e/etc/passwd", "/assets/../../etc/passwd", "/..\\..\\x"]) {
      const raw = await rawGet(port, p); assert.ok(!raw.includes("root:"), p);
    }
    // API prefixes are not masked by the fallback
    assert.equal((await fetch(base + "/health")).headers.get("content-type")?.startsWith("application/json"), true);
    assert.equal((await fetch(base + "/v1/models")).status, 401);
    assert.equal((await fetch(base + "/v1/no-such-route", { headers: { Authorization: "Bearer admin-key-0123456789abcdef" } })).status, 404);
    // non-GET to a page path is not served (the base gateway answers its own 404)
    assert.equal((await fetch(base + "/", { method: "POST", body: "{}" })).status, 404);
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
});

test("start-up refuses a folder without index.html or with oversized files", () => {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-web-"));
  try {
    assert.throws(() => new WebApp(dir), /index\.html/);
    writeFileSync(path.join(dir, "index.html"), "x"); writeFileSync(path.join(dir, "big.js"), Buffer.alloc(5 * 1024 * 1024 + 1));
    assert.throws(() => new WebApp(dir), /too large/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});
