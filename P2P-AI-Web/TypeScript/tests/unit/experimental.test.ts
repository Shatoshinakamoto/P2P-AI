// Tests for the experimental proxy (src/lib/experimental.ts): only allow-listed routes with exact id formats are
// reachable, the user's own key signs the call, per-user keys are required, and error bodies are reduced to a code.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/gateway-credentials", () => ({
  perUserKeysEnabled: vi.fn(() => true),
  userGatewayKey: vi.fn(async (id: string) => `key-of-${id}`),
}));
vi.mock("@/lib/gateway", () => ({ gatewayEnabled: vi.fn(() => true) }));
vi.mock("@/lib/config", () => ({ config: { gatewayUrl: "http://gw.test" } }));

import { callExperimental, mapExperimental } from "@/lib/experimental";
import { perUserKeysEnabled } from "@/lib/gateway-credentials";

const pid = "0123456789abcdef0123456789abcdef";
const msn = "msn_0123456789abcdef";
const prp = "prp_0123456789abcdef";
const run = "run_0123456789abcdef0123456789abcdef";

describe("mapExperimental", () => {
  it("maps the allowed routes", () => {
    expect(mapExperimental(["overview"], "GET")).toBe("/v1/experimental");
    expect(mapExperimental(["projects", pid, "experimental"], "PUT")).toBe(`/v1/projects/${pid}/experimental`);
    expect(mapExperimental(["projects", pid, "proposals", prp, "accept"], "POST")).toBe(`/v1/projects/${pid}/proposals/${prp}/accept`);
    expect(mapExperimental(["missions"], "POST")).toBe("/v1/missions");
    expect(mapExperimental(["missions", "stats"], "GET")).toBe("/v1/missions/stats");
    expect(mapExperimental(["missions", msn, "stop"], "POST")).toBe(`/v1/missions/${msn}/stop`);
    expect(mapExperimental(["missions", msn, "dossier"], "GET")).toBe(`/v1/missions/${msn}/dossier`);
    expect(mapExperimental(["runs", run, "approvals"], "POST")).toBe(`/v1/agents/runs/${run}/approvals`);
  });
  it("refuses everything else", () => {
    const bad: [string[], string][] = [
      [["overview"], "POST"], [["missions", msn, "stop"], "GET"], [["missions", msn], "DELETE"],
      [["projects", "x", "experimental"], "GET"], [["projects", pid.toUpperCase(), "experimental"], "GET"],
      [["projects", pid, "experimental", "extra"], "GET"], [["missions", "..", "admin"], "GET"],
      [["admin", "experimental", "disable"], "POST"], [["missions", `${msn}%2f..`], "GET"], [[], "GET"],
      [["missions", msn, "dossier"], "POST"], [["runs", run, "cancel"], "POST"], [["runs", run], "GET"], [["runs", "run_1", "approvals"], "GET"],
      [["runs", run, "approvals"], "DELETE"], [["agents", "runs", run, "approvals"], "GET"],
      [["projects", pid, "proposals", "prp_zz", "accept"], "POST"], [["projects", pid, "proposals", prp, "delete"], "POST"],
    ];
    for (const [seg, m] of bad) expect(mapExperimental(seg, m), `${m} ${seg.join("/")}`).toBeNull();
  });
});

describe("callExperimental", () => {
  const f = vi.fn();
  beforeEach(() => { vi.stubGlobal("fetch", f); f.mockReset(); vi.mocked(perUserKeysEnabled).mockReturnValue(true); });
  afterEach(() => vi.unstubAllGlobals());

  it("signs with the user's own key and passes the answer", async () => {
    f.mockResolvedValue(new Response(JSON.stringify({ ok: 1 }), { status: 202 }));
    const r = await callExperimental("u1", "POST", "/v1/missions", null, { a: 1 });
    expect(r).toEqual({ status: 202, data: { ok: 1 } });
    const [url, init] = f.mock.calls[0];
    expect(url).toBe("http://gw.test/v1/missions");
    expect(init.headers.Authorization).toBe("Bearer key-of-u1");
  });
  it("passes only digits of `after` to the event log", async () => {
    f.mockResolvedValue(new Response("{}"));
    await callExperimental("u1", "GET", `/v1/missions/${msn}/events`, "12");
    expect(f.mock.calls[0][0]).toBe(`http://gw.test/v1/missions/${msn}/events?after=12`);
    await callExperimental("u1", "GET", `/v1/missions/${msn}/events`, "1&x=2");
    expect(f.mock.calls[1][0]).toBe(`http://gw.test/v1/missions/${msn}/events`);
  });
  it("fails closed without per-user keys", async () => {
    vi.mocked(perUserKeysEnabled).mockReturnValue(false);
    await expect(callExperimental("u1", "GET", "/v1/experimental", null)).rejects.toMatchObject({ code: "per_user_keys_required" });
    expect(f).not.toHaveBeenCalled();
  });
  it("reduces gateway errors to a short message and code, and maps 401 to 502", async () => {
    f.mockResolvedValue(new Response(JSON.stringify({ error: { message: "x".repeat(500), code: "project_toggle_off", stack: "secret" } }), { status: 403 }));
    const r = await callExperimental("u1", "POST", "/v1/missions", null, {});
    expect(r.status).toBe(403);
    expect(JSON.stringify(r.data)).not.toContain("secret");
    expect((r.data as { error: { message: string } }).error.message.length).toBe(200);
    f.mockResolvedValue(new Response("<html>boom", { status: 401 }));
    expect((await callExperimental("u1", "GET", "/v1/experimental", null)).status).toBe(502);
  });
  it("reports an unreachable gateway as 502", async () => {
    f.mockRejectedValue(new Error("ECONNREFUSED internal-host"));
    await expect(callExperimental("u1", "GET", "/v1/experimental", null)).rejects.toMatchObject({ status: 502 });
  });
});
