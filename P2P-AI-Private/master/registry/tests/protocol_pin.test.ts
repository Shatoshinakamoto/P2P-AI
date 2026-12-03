// File: master/registry/tests/protocol_pin.test.ts (P2P-AI-Private, 2026-12-03, Pass 7 finding P7-F2)
// Purpose: the master registry must accept every advert the public gateways can sign today: tool offers (ADR-037 P3c,
//   `offers.sandbox`), certificate pins (ADR-037 P4, `tls_pin_sha256`) and dev-orchestrators (ADR-039 M0, `role`,
//   `open_slots`). A registry built against an older protocol pin refuses them as unknown fields, which silently hides
//   tool-only gateways and dev-orchestrators from the master's lists. Security: the records are still fully verified
//   (signature, expiry, field rules); this test only checks that the pinned parser knows the current fields (CWE-345).
import { test } from "node:test";
import assert from "node:assert/strict";
import { GatewayKey, signAdvert } from "../../protocol/src/index.js";
import { Store } from "../src/store.js";

const NOW = 1800000100;
const base = {
  endpoints: { api: "https://gw.example.org/", attach: "https://gw.example.org:8090/", probe: "https://gw.example.org/v1/probe" },
  node_gateway_id: "gw-1", node_public_key: "11".repeat(32), seq: 1, issued_at: 1800000000, expires_at: 1800003600, enrollment: "open" as const,
  offers_public: true, hub_url: "", hub_public_key: "",
  summary: { models: ["m"], nodes: { private: 0, trusted: 0, public: 1 }, region: "eu" }, terms_url: "", contact: "",
};

test("protocol pin: a gateway that offers a sandbox and pins its certificate is accepted", () => {
  const s = new Store();
  const r = s.publish(signAdvert(new GatewayKey(Buffer.alloc(32, 7)), { ...base, offers: { sandbox: true }, tls_pin_sha256: "ab".repeat(32) } as any), NOW);
  assert.ok(r.ok, JSON.stringify(r));
});

test("protocol pin: a dev-orchestrator advert (role + open_slots, no public offers) is accepted", () => {
  const s = new Store();
  const open_slots = { big_nexus: 1, big_ollama: 1, medium_nexus: 2, medium_ollama: 1, small_nexus: 4, small_ollama: 2, swarm_big: 0, swarm_medium: 1, swarm_small: 2, tools_linux: 1, tools_windows: 1, tools_mac: 0, tools_universal: 0 };
  const r = s.publish(signAdvert(new GatewayKey(Buffer.alloc(32, 8)), { ...base, offers_public: false, role: "dev-orchestrator", open_slots } as any), NOW);
  assert.ok(r.ok, JSON.stringify(r));
});
