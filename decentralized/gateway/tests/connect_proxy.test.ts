// File: decentralized/gateway/tests/connect_proxy.test.ts
// Purpose: tests of src/connect_proxy.ts (ADR-026 phase 3: a hub behind NAT reached through the reach sidecar, a CONNECT
//   proxy): setting rules, DGW_FEDERATION_PROXY / DGW_HUB_PROXY parsing, a request through an in-process CONNECT proxy to an
//   in-process HTTPS server whose certificate holds a relay name, the name check inside the tunnel, and a refusing proxy.
// INSECURE - DEV ONLY: the test certificate is generated per run with openssl and never leaves the temp folder.
import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import https from "node:https";
import net from "node:net";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { ConnectProxyAgent, parseConnectProxy } from "../src/connect_proxy.js";
import { dConfigFromEnv, DConfigError } from "../src/config.js";

const RELAY_NAME = "ab".repeat(20) + ".reach.p2p-ai.invalid";
const HAS_OPENSSL = spawnSync("openssl", ["version"], { stdio: "ignore" }).status === 0;

test("proxy setting rules", () => {
  assert.equal(parseConnectProxy("", "X"), null);
  assert.deepEqual(parseConnectProxy("http://reach-egress:3128", "X"), { host: "reach-egress", port: 3128 });
  assert.deepEqual(parseConnectProxy("http://[::1]:3128/", "X"), { host: "::1", port: 3128 });
  for (const bad of ["https://reach:3128", "http://reach", "http://u:p@reach:3128", "http://reach:3128/x", "http://reach:3128?x=1",
    "http://reach:3128#f", "http://reach:3128 x", "socks5://reach:1080", "reach:3128", "http://reach:0"])
    assert.throws(() => parseConnectProxy(bad, "X"), /X must be http:\/\/host:port/, bad);
});

test("DGW_FEDERATION_PROXY and DGW_HUB_PROXY are parsed and fail closed", () => {
  const fed = { DGW_FEDERATION: "on", DGW_FEDERATION_URL: `https://${RELAY_NAME}:8443`, DGW_FEDERATION_TOKEN_FILE: "t", DGW_FEDERATION_KEY_FILE: "k",
    DGW_FEDERATION_HUB_KEYS: "ab".repeat(32), DGW_FEDERATION_PROXY: "http://reach-egress:3128" };
  assert.deepEqual(dConfigFromEnv(fed).federation!.proxy, { host: "reach-egress", port: 3128 });
  assert.equal(dConfigFromEnv({ ...fed, DGW_FEDERATION_PROXY: "" }).federation!.proxy, null);
  assert.throws(() => dConfigFromEnv({ ...fed, DGW_FEDERATION_PROXY: "http://u:p@x:1" }), DConfigError);
  const hub = { DGW_HUB_ADMIN_URL: `https://${RELAY_NAME}:8443`, DGW_HUB_MONITOR_KEY_FILE: "/k/monitor", DGW_HUB_PROXY: "http://reach-egress:3128" };
  assert.deepEqual(dConfigFromEnv(hub).hub!.proxy, { host: "reach-egress", port: 3128 });
  assert.throws(() => dConfigFromEnv({ ...hub, DGW_HUB_PROXY: "https://x:1" }), DConfigError);
  // SECURITY: the monitor key never crosses the proxy in clear: a loopback http hub URL cannot be combined with a proxy.
  assert.throws(() => dConfigFromEnv({ ...hub, DGW_HUB_ADMIN_URL: "http://127.0.0.1:8080" }), DConfigError);
});

/** A CONNECT proxy that records the asked targets and carries every tunnel to `to` (like the reach sidecar), or refuses all. */
async function fakeProxy(to: number, refuse = false): Promise<{ port: number; targets: string[]; close: () => void }> {
  const targets: string[] = [];
  const srv = http.createServer((_q, r) => { r.writeHead(405); r.end(); });
  srv.on("connect", (req: http.IncomingMessage, sock: net.Socket, head: Buffer) => {
    targets.push(String(req.url));
    if (refuse) { sock.end("HTTP/1.1 403 Forbidden\r\n\r\n"); return; }
    const up = net.connect(to, "127.0.0.1", () => { sock.write("HTTP/1.1 200 Connection established\r\n\r\n"); if (head.length) up.write(head); up.pipe(sock); sock.pipe(up); });
    up.on("error", () => sock.destroy()); sock.on("error", () => up.destroy());
  });
  await new Promise<void>((r) => srv.listen(0, "127.0.0.1", () => r()));
  return { port: (srv.address() as net.AddressInfo).port, targets, close: () => srv.close() };
}

function get(url: string, agent: https.Agent, ca: string): Promise<{ status: number; body: string }> {
  return new Promise((resolve, reject) => {
    const req = https.get(url, { agent, ca, timeout: 10000 }, (res) => {
      const ch: Buffer[] = []; res.on("data", (c: Buffer) => ch.push(c)); res.on("end", () => resolve({ status: res.statusCode ?? 0, body: Buffer.concat(ch).toString() }));
    });
    req.on("timeout", () => req.destroy(new Error("timeout"))); req.on("error", reject);
  });
}

test("requests go through the CONNECT proxy with TLS verified for the hub's relay name", { timeout: 30000, skip: HAS_OPENSSL ? false : "openssl is not installed" }, async () => {
  const dir = mkdtempSync(path.join(tmpdir(), "cproxy-"));
  const certFile = path.join(dir, "c.pem"), keyFile = path.join(dir, "k.pem");
  const gen = spawnSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-keyout", keyFile, "-out", certFile, "-days", "1",
    "-subj", "/CN=hub", "-addext", `subjectAltName=DNS:${RELAY_NAME}`], { stdio: "ignore" });
  assert.equal(gen.status, 0);
  const cert = readFileSync(certFile, "utf8");
  const hub = https.createServer({ cert, key: readFileSync(keyFile, "utf8") }, (req, res) => { res.writeHead(200); res.end("hub saw " + req.url); });
  await new Promise<void>((r) => hub.listen(0, "127.0.0.1", () => r()));
  const hubPort = (hub.address() as net.AddressInfo).port;
  const proxy = await fakeProxy(hubPort), refusing = await fakeProxy(hubPort, true);
  try {
    const agent = new ConnectProxyAgent({ host: "127.0.0.1", port: proxy.port }, { minVersion: "TLSv1.2" });
    // The relay name never resolves (.invalid): the answer can only have come through the proxy.
    const r = await get(`https://${RELAY_NAME}:${hubPort}/v1/x`, agent, cert);
    assert.deepEqual(r, { status: 200, body: "hub saw /v1/x" });
    assert.deepEqual(proxy.targets, [`${RELAY_NAME}:${hubPort}`]);
    // SECURITY: a certificate that does not hold the asked name is refused inside the tunnel (CWE-295).
    const other = "cd".repeat(20) + ".reach.p2p-ai.invalid";
    await assert.rejects(get(`https://${other}:${hubPort}/`, new ConnectProxyAgent({ host: "127.0.0.1", port: proxy.port }), cert));
    // Without the CA the self-signed certificate is refused too (verification stays on).
    await assert.rejects(get(`https://${RELAY_NAME}:${hubPort}/`, new ConnectProxyAgent({ host: "127.0.0.1", port: proxy.port }), ""));
    // A proxy that refuses the tunnel fails the request (fail closed).
    await assert.rejects(get(`https://${RELAY_NAME}:${hubPort}/`, new ConnectProxyAgent({ host: "127.0.0.1", port: refusing.port }), cert), /proxy_refused/);
    // A proxy that is down fails the request.
    await assert.rejects(get(`https://${RELAY_NAME}:${hubPort}/`, new ConnectProxyAgent({ host: "127.0.0.1", port: 1 }), cert), /proxy_unreachable/);
    agent.destroy();
  } finally {
    hub.close(); proxy.close(); refusing.close(); rmSync(dir, { recursive: true, force: true });
  }
});
