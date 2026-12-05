// Tests for the per-project licence block (LIC-9, docs/features/licence-routing.md): the owner saves a block on the
// project, every run of the project carries it to the pipeline (and from there to the gateway body), the schema
// refuses unknown keys/ids (CWE-20), PATCH without `licence` keeps it, null clears it, and another user cannot set
// it (owner-scoped, CWE-639). Fixtures use random throwaway values only.
import { randomBytes } from "node:crypto";
import { beforeEach, describe, expect, it, vi } from "vitest";

const seen = vi.hoisted(() => [] as { model: string; licence?: unknown }[]);
vi.mock("@/lib/engine", async (orig) => {
  const real = await orig<typeof import("@/lib/engine")>();
  return {
    ...real,
    runPipeline: async function* (input: (typeof seen)[number]) {
      seen.push(input);
      yield { type: "token", text: "ok" };
      yield { type: "done", stats: { mode: "simulated", model: input.model, durationMs: 1, usage: { prompt_tokens: 3, completion_tokens: 1, total_tokens: 4 } } };
    },
  };
});

import { get, now, run, uid } from "@/lib/db";
import { hashPassword } from "@/lib/crypto";
import { createApiKey } from "@/lib/auth";
import { licenceBlockSchema, parseStoredLicence } from "@/lib/projects";
import { resetRateLimits } from "@/lib/ratelimit";
import { resetQuotaState } from "@/lib/usage";
import { tickSimulatedPeers } from "@/lib/network";
import { POST as openaiChat } from "@/app/api/v1/chat/completions/route";
import { POST as createProject } from "@/app/api/projects/route";
import { PATCH as patchProject } from "@/app/api/projects/[id]/route";

const hosted = () => get<{ tag: string }>("SELECT m.tag FROM peer_models pm JOIN models m ON m.id=pm.model_id JOIN peers p ON p.id=pm.peer_id WHERE p.admin_status='active' AND p.simulated=1 LIMIT 1")?.tag;
const MODEL = hosted() ?? "llama3.2:1b";
const none = { params: Promise.resolve({}) };
const BLOCK = { required: ["commercial-allowed"], accepted: ["apache-2.0", "mit"], unknown: "stop", on_unresolved: "stop" };

function mkUser() {
  const id = uid();
  run("INSERT INTO users(id,email,name,role,password_hash,created_at,disabled,monthly_token_cap) VALUES(?,?,?,?,?,?,?,?)",
    id, `${id.slice(0, 8)}@fixture.test`, "F", "user", hashPassword(`T-${randomBytes(12).toString("hex")}`), now(), 0, null);
  const { key } = createApiKey(id, "test");
  return { id, auth: { authorization: `Bearer ${key}` } };
}
const call = (path: string, body: unknown, headers: Record<string, string>, method = "POST") =>
  new Request(`http://app.test${path}`, { method, headers: { host: "app.test", "content-type": "application/json", ...headers }, body: JSON.stringify(body) });

beforeEach(() => {
  tickSimulatedPeers();
  seen.length = 0;
  resetRateLimits();
  resetQuotaState();
  process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
});

describe("per-project licence block (LIC-9)", () => {
  it("is saved on create, carried by every run, kept on PATCH, cleared by null", async () => {
    const u = mkUser();
    const c = await createProject(call("/api/projects", { name: "L", licence: BLOCK }, u.auth), none);
    expect(c.status).toBe(201);
    const { id } = (await c.json()) as { id: string };
    const r = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": id }), none);
    expect(r.status).toBe(200);
    expect(seen[0].licence).toEqual(BLOCK);

    // PATCH without `licence` keeps it.
    expect((await patchProject(call(`/api/projects/${id}`, { name: "L2" }, u.auth, "PATCH"), { params: Promise.resolve({ id }) })).status).toBe(200);
    expect(parseStoredLicence(get<{ licence: string }>("SELECT licence FROM projects WHERE id=?", id)!.licence)).toEqual(BLOCK);

    // null clears it; the next run carries no block.
    expect((await patchProject(call(`/api/projects/${id}`, { licence: null }, u.auth, "PATCH"), { params: Promise.resolve({ id }) })).status).toBe(200);
    await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": id }), none);
    expect(seen[1].licence).toBeUndefined();
  });

  it("SECURITY: refuses unknown keys, unknown ids, and oversized lists (CWE-20, CWE-770)", () => {
    expect(licenceBlockSchema.safeParse(BLOCK).success).toBe(true);
    expect(licenceBlockSchema.safeParse({ ...BLOCK, allow_everything: true }).success).toBe(false);
    expect(licenceBlockSchema.safeParse({ ...BLOCK, accepted: ["totally-free"] }).success).toBe(false);
    expect(licenceBlockSchema.safeParse({ ...BLOCK, required: ["unknown"] }).success).toBe(false);
    expect(licenceBlockSchema.safeParse({ ...BLOCK, accepted: Array(40).fill("mit") }).success).toBe(false);
    expect(licenceBlockSchema.safeParse({ ...BLOCK, unknown: "permissive" }).success).toBe(false);
    expect(parseStoredLicence("{not json")).toBeUndefined();
    expect(parseStoredLicence(JSON.stringify({ ...BLOCK, extra: 1 }))).toBeUndefined();
  });

  it("SECURITY: another user cannot change the block (owner-scoped, CWE-639)", async () => {
    const owner = mkUser();
    const attacker = mkUser();
    const c = await createProject(call("/api/projects", { name: "L", licence: BLOCK }, owner.auth), none);
    const { id } = (await c.json()) as { id: string };
    const p = await patchProject(call(`/api/projects/${id}`, { licence: null }, attacker.auth, "PATCH"), { params: Promise.resolve({ id }) });
    expect(p.status).toBe(404);
    expect(parseStoredLicence(get<{ licence: string }>("SELECT licence FROM projects WHERE id=?", id)!.licence)).toEqual(BLOCK);
  });

  it("a malformed block in the request is refused with 400", async () => {
    const u = mkUser();
    const c = await createProject(call("/api/projects", { name: "L", licence: { accepted: ["mit"] } }, u.auth), none);
    expect(c.status).toBe(400);
  });
});

describe("project PATCH keeps fields it does not name (regression, 2026-12-05)", () => {
  it("PATCH {name} does not reset instructions, temperature or output length", async () => {
    const u = mkUser();
    const c = await createProject(call("/api/projects", { name: "K", description: "d", instructions: "keep me", temperature: 1.3, maxOutputTokens: 555 }, u.auth), none);
    const { id } = (await c.json()) as { id: string };
    await patchProject(call(`/api/projects/${id}`, { name: "K2" }, u.auth, "PATCH"), { params: Promise.resolve({ id }) });
    const row = get<{ name: string; description: string; instructions: string; temperature: number; max_output_tokens: number }>("SELECT * FROM projects WHERE id=?", id)!;
    expect(row).toMatchObject({ name: "K2", description: "d", instructions: "keep me", temperature: 1.3, max_output_tokens: 555 });
  });
});
