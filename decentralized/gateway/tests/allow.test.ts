// File: decentralized/gateway/tests/allow.test.ts
// Purpose: tests of the operator network allow-list: default loopback only, CIDR and IPv6 handling, IPv4-mapped addresses,
//   bad entries refused, and the gateway's operator gate (network first, then the admin key).
import test from "node:test";
import assert from "node:assert/strict";
import { defaultConfig } from "p2p-gateway/config";
import { AllowList } from "../src/allow.js";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv, DConfigError } from "../src/config.js";

test("AllowList: loopback by default, extra CIDRs on request, everything else refused", () => {
  const d = new AllowList([]);
  for (const ok of ["127.0.0.1", "127.9.9.9", "::1", "::ffff:127.0.0.1"]) assert.ok(d.allows(ok), ok);
  for (const no of ["10.0.0.1", "203.0.113.9", "::2", "fe80::1", "", undefined, "garbage", "::ffff:10.0.0.1"]) assert.ok(!d.allows(no), String(no));
  const a = new AllowList(["203.0.113.0/24", "198.51.100.7", "2001:db8::/32"]);
  assert.ok(a.allows("203.0.113.200")); assert.ok(a.allows("198.51.100.7")); assert.ok(a.allows("2001:db8::5")); assert.ok(a.allows("::ffff:203.0.113.1"));
  assert.ok(!a.allows("203.0.114.1")); assert.ok(!a.allows("198.51.100.8"));
  for (const bad of ["example.org", "10.0.0.0/33", "10.0.0.0/x", "::1/129", ""]) assert.throws(() => new AllowList([bad]), /DGW_ADMIN_ALLOW|CIDR/, bad);
});

test("operator gate: a peer outside the list gets 404 even with the right key; an allowed peer still needs the key", async () => {
  const cfg = defaultConfig(); cfg.adminKey = "admin-key-0123456789abcdef"; cfg.enrollToken = "enroll-token-0123456789";
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), adminAllow: ["203.0.113.0/24"] });
  const gate = (peer: string, key: string) => (gw as any).operatorGate({ ip: peer, url: new URL("http://x/"), res: {}, req: { socket: { remoteAddress: peer }, headers: { authorization: "Bearer " + key } } });
  assert.throws(() => gate("198.51.100.1", cfg.adminKey), (e: any) => e.status === 404);
  assert.throws(() => gate("203.0.113.5", "wrong-key-0123456789"), (e: any) => e.status === 401);
  assert.doesNotThrow(() => gate("203.0.113.5", cfg.adminKey));
  assert.doesNotThrow(() => gate("127.0.0.1", cfg.adminKey));
});

test("DGW_ADMIN_ALLOW config", () => {
  assert.deepEqual(dConfigFromEnv({ DGW_ADMIN_ALLOW: "10.0.0.0/8, 192.0.2.1" }).adminAllow, ["10.0.0.0/8", "192.0.2.1"]);
  assert.throws(() => dConfigFromEnv({ DGW_ADMIN_ALLOW: "not-an-ip" }), DConfigError);
});
