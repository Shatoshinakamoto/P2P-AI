// Tests for the decentralized network view (src/lib/network-view.ts) and its admin route, against a small in-process
// fake gateway. SECURITY focus: only allow-listed fields reach the browser (no token or unknown field passes), strings and
// lists are bounded, non-admins are refused, and a gateway without the route gives "not available" instead of an error.
// Fixtures use random throwaway keys only; nothing here is a real credential.
import { createServer, type Server } from "node:http";
import { randomBytes } from "node:crypto";
import type { AddressInfo } from "node:net";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { config } from "@/lib/config";
import { networkView, peerLabel } from "@/lib/network-view";
import { now, run, uid } from "@/lib/db";
import { hashPassword } from "@/lib/crypto";
import { createSession } from "@/lib/auth";
import { GET } from "@/app/api/gateway/network/route";

const NOW = 1_800_000_000;
const OVERVIEW = {
  gateway: { id: "gw", discovery: true, projects: true, uptime_s: 5 },
  own: { nodes_total: 2, nodes_online: 1, inflight: 3, nodes: [{ id: "n1", name: "secret-host.internal" }] },
  attach: { enabled: true, gateway_id: "a".repeat(40), gateway_public_key_hex: "b".repeat(64), port: 8091, tls: true, enroll_token: "must-not-pass" },
  federation: { enabled: true, state: "connected", hub_id: "c".repeat(64), running: 2, last_error: "x".repeat(5000), member_id: "m" },
  peers: { enabled: true, last_refresh_unix: NOW, errors: { "https://dir.example": "timeout" }, list: [
    { gateway_id: "d".repeat(40), region: "eu", enrollment: "open", offers_public: true, models: ["a", "b"], nodes: { private: 1, trusted: 2, public: 3 }, median_ms: 40, probe_ok: 19, probe_fail: 1, first_seen_unix: NOW - 3 * 86400, reliability: 0.95, reliability_recent: 0.5, stale: false, endpoint: "https://10.0.0.1" },
    { gateway_id: "e".repeat(40), region: 7, enrollment: "closed", offers_public: "yes", models: "x", nodes: null, median_ms: null, probe_ok: 0, probe_fail: 2, first_seen_unix: NOW - 60, reliability: null, stale: true },
  ] },
};
const RECS = { data: [{ id: "rec-aaaaaaaaaaaa", rule: "single_provider", severity: "nonsense", title: "<script>alert(1)</script>", why: "w", steps: ["s1", 5], status: "open" }], note: "advice" };

describe("peerLabel", () => {
  it("flags unreliable first, then new, else nothing", () => {
    expect(peerLabel({ first_seen_unix: NOW - 90 * 86400, reliability_recent: 0.5 }, NOW)).toBe("unreliable");
    expect(peerLabel({ first_seen_unix: NOW - 60, reliability_recent: 1 }, NOW)).toBe("new");
    expect(peerLabel({ first_seen_unix: NOW - 2 * 86400, reliability_recent: 0.8 }, NOW)).toBe("");
    expect(peerLabel({ first_seen_unix: NOW - 2 * 86400, reliability_recent: null }, NOW)).toBe("");
  });
});

describe("networkView", () => {
  it("passes only allow-listed fields, with types checked and lengths bounded", () => {
    const v = networkView(OVERVIEW, RECS, NOW);
    const s = JSON.stringify(v);
    // SECURITY: unknown fields (a token, node names, peer endpoints, member id) never pass (OWASP API3, CWE-200)
    for (const bad of ["must-not-pass", "secret-host.internal", "10.0.0.1", "member_id", "endpoint"]) expect(s).not.toContain(bad);
    expect(v.own).toEqual({ nodes_total: 2, nodes_online: 1, inflight: 3 });
    expect(v.attach).toEqual({ gateway_id: "a".repeat(40), gateway_public_key_hex: "b".repeat(64), port: 8091, tls: true });
    expect(v.federation?.last_error).toHaveLength(200); expect(v.federation?.state).toBe("connected");
    expect(v.peers?.errors).toBe(1);
    const [p1, p2] = v.peers!.list;
    expect(p1).toMatchObject({ models: 2, label: "unreliable", reliability_recent: 0.5, nodes: { private: 1, trusted: 2, public: 3 } });
    // wrong types become safe defaults
    expect(p2).toMatchObject({ region: "", offers_public: false, models: 0, nodes: { private: 0, trusted: 0, public: 0 }, median_ms: null, reliability_recent: null, stale: true, label: "new" });
    expect(v.recommendations).toEqual([{ id: "rec-aaaaaaaaaaaa", severity: "info", title: "<script>alert(1)</script>", why: "w", steps: ["s1", ""], status: "open" }]);
  });
  it("copes with garbage and caps long lists", () => {
    const v = networkView("nope", 42);
    expect(v).toMatchObject({ available: true, attach: null, federation: null, peers: { enabled: false, errors: 0, list: [] }, recommendations: [] });
    const many = networkView({ peers: { enabled: true, list: Array.from({ length: 500 }, (_, i) => ({ gateway_id: String(i) })) } }, { data: Array.from({ length: 300 }, () => ({})) });
    expect(many.peers!.list).toHaveLength(200); expect(many.recommendations).toHaveLength(100);
  });
});

// ---- the admin route against a fake gateway
const ADMIN = `adm-${randomBytes(16).toString("hex")}`;
let server: Server; let mode: "decentralized" | "original" = "decentralized"; const seen: string[] = [];
beforeAll(async () => {
  server = createServer((req, res) => {
    seen.push(`${req.headers.authorization === `Bearer ${ADMIN}` ? "admin" : "other"} ${req.url}`);
    const send = (s: number, b: unknown) => { res.writeHead(s, { "Content-Type": "application/json" }); res.end(JSON.stringify(b)); };
    if (mode === "original") return send(404, { error: { message: "not found" } });
    if (req.url === "/v1/admin/overview") return send(200, OVERVIEW);
    if (req.url === "/v1/admin/recommendations") return send(200, RECS);
    send(404, {});
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", () => r()));
  config.gatewayUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`; config.gatewayAdminKey = ADMIN;
});
afterAll(async () => { config.gatewayUrl = ""; config.gatewayAdminKey = ""; await new Promise((r) => server.close(r)); });

async function sessionFor(role: "admin" | "user") {
  const id = uid();
  run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", id, `${id.slice(0, 8)}@fixture.test`, "F", role, hashPassword(`T-${randomBytes(8).toString("hex")}`), now());
  return createSession(id);
}

describe("GET /api/gateway/network", () => {
  it("refuses a normal user", async () => {
    const { token } = await sessionFor("user");
    const res = await GET(new Request("http://app.test/api/gateway/network", { headers: { host: "app.test", cookie: `p2p_session=${token}` } }) as never, { params: Promise.resolve({}) } as never);
    expect(res.status).toBe(403);
  });
  it("gives an admin the shaped view, using the admin key server-side, and 'not available' for an original gateway", async () => {
    const { token } = await sessionFor("admin");
    const req = () => new Request("http://app.test/api/gateway/network", { headers: { host: "app.test", cookie: `p2p_session=${token}` } }) as never;
    let res = await GET(req(), { params: Promise.resolve({}) } as never); expect(res.status).toBe(200);
    const body = await res.json(); expect(body).toMatchObject({ enabled: true, available: true, own: { nodes_online: 1 } });
    expect(JSON.stringify(body)).not.toContain("must-not-pass");
    expect(seen).toContain("admin /v1/admin/overview");
    mode = "original"; res = await GET(req(), { params: Promise.resolve({}) } as never);
    expect(await res.json()).toEqual({ enabled: true, available: false });
  });
});
