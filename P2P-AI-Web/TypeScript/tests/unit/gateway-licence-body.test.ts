// gatewayRun forwards a project's licence block to the gateway's /v1/chat/completions body (LIC-9), and sends no
// `licence` key at all when the run has none (so a caller without a block behaves exactly as before).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/config", () => ({ config: { gatewayUrl: "http://gw.test", gatewayKey: "fixture-key", tracingSample: 0, gatewayRoutingMode: "" } }));
vi.mock("@/lib/gateway-credentials", () => ({
  perUserKeysEnabled: vi.fn(() => false),
  userGatewayKey: vi.fn(),
  forgetRejectedKey: vi.fn(),
  processRevocations: vi.fn(),
}));
vi.mock("@/lib/universal-accounts", () => ({ isAccountUser: vi.fn(() => false), accountGatewayToken: vi.fn(), forgetAccountToken: vi.fn() }));

import { gatewayRun } from "@/lib/gateway";

const block = { accepted: ["mit"], unknown: "stop" as const, on_unresolved: "stop" as const };

async function bodyOf(input: Parameters<typeof gatewayRun>[0]): Promise<Record<string, unknown>> {
  const f = vi.fn(async () => new Response("data: [DONE]\n\n", { status: 200, headers: { "content-type": "text/event-stream" } }));
  vi.stubGlobal("fetch", f);
  try {
    for await (const _ of gatewayRun(input)) { /* drain */ }
  } catch { /* the stub stream is minimal; only the request body matters here */ }
  const calls = f.mock.calls as unknown as [string, RequestInit][];
  return JSON.parse(String(calls[0][1].body)) as Record<string, unknown>;
}

describe("gateway body licence (LIC-9)", () => {
  beforeEach(() => vi.unstubAllGlobals());
  afterEach(() => vi.unstubAllGlobals());
  it("carries the block", async () => {
    const b = await bodyOf({ model: "m", messages: [{ role: "user", content: "hi" }], licence: block });
    expect(b.licence).toEqual(block);
  });
  it("omits the key without a block", async () => {
    const b = await bodyOf({ model: "m", messages: [{ role: "user", content: "hi" }] });
    expect("licence" in b).toBe(false);
  });
});
