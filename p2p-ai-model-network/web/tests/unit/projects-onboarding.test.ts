// Tests for project instructions on the compatible APIs (R-030), the onboarding state (R-031) and the support page's
// contact link (R-036). Includes adversarial cases: another user's project id (BOLA), malformed ids, conflicting
// header/body, and unsafe link schemes. Fixtures use random throwaway values only; nothing here is a real credential.
import { randomBytes } from "node:crypto";
import { beforeEach, describe, expect, it, vi } from "vitest";

// The engine is replaced so each test can see the exact input a route hands to the pipeline. Admission checks
// (rate limit, quota, model catalog) still run for real in startRun().
const seen = vi.hoisted(() => [] as { model: string; messages: { role: string; content: string }[]; temperature?: number; maxTokens?: number }[]);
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

import { all, get, now, run, uid } from "@/lib/db";
import { hashPassword } from "@/lib/crypto";
import { createApiKey } from "@/lib/auth";
import { contactLink } from "@/lib/config";
import { applyProject } from "@/lib/projects";
import { onboardingState } from "@/lib/onboarding";
import { resetRateLimits } from "@/lib/ratelimit";
import { resetQuotaState } from "@/lib/usage";
import { tickSimulatedPeers } from "@/lib/network";
import { POST as openaiChat } from "@/app/api/v1/chat/completions/route";
import { POST as ollamaChat } from "@/app/api/chat/route";
import { POST as ollamaGenerate } from "@/app/api/generate/route";
import { DELETE as deleteProject } from "@/app/api/projects/[id]/route";
import { GET as getOnboarding } from "@/app/api/onboarding/route";

// A model that a seeded simulated peer serves, so planRoute() admits the run (same approach as security.test.ts).
const hosted = () => get<{ tag: string }>("SELECT m.tag FROM peer_models pm JOIN models m ON m.id=pm.model_id JOIN peers p ON p.id=pm.peer_id WHERE p.admin_status='active' AND p.simulated=1 LIMIT 1")?.tag;
const MODEL = hosted() ?? "llama3.2:1b";
const none = { params: Promise.resolve({}) };

function mkUser() {
  const id = uid();
  run("INSERT INTO users(id,email,name,role,password_hash,created_at,disabled,monthly_token_cap) VALUES(?,?,?,?,?,?,?,?)",
    id, `${id.slice(0, 8)}@fixture.test`, "F", "user", hashPassword(`T-${randomBytes(12).toString("hex")}`), now(), 0, null);
  const { key } = createApiKey(id, "test");
  return { id, auth: { authorization: `Bearer ${key}` } };
}

function mkProject(ownerId: string, p: { instructions?: string; temperature?: number; maxOutputTokens?: number } = {}) {
  const id = uid();
  run("INSERT INTO projects(id,owner_id,name,description,instructions,default_model,temperature,max_output_tokens,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)",
    id, ownerId, "P", "", p.instructions ?? "Answer like a pirate.", null, p.temperature ?? 0.2, p.maxOutputTokens ?? 333, now(), now());
  return id;
}

const call = (path: string, body: unknown, headers: Record<string, string>, method = "POST") =>
  new Request(`http://app.test${path}`, { method, headers: { host: "app.test", "content-type": "application/json", ...headers }, body: body === undefined ? undefined : JSON.stringify(body) });

beforeEach(() => {
  tickSimulatedPeers(); // simulated peers need a fresh heartbeat to count as online
  seen.length = 0;
  resetRateLimits();
  resetQuotaState();
  process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
});

describe("project instructions on the compatible APIs (R-030)", () => {
  it("OpenAI route: X-P2P-Project puts the instructions first, fills defaults, and attributes usage", async () => {
    const u = mkUser();
    const pid = mkProject(u.id);
    const r = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "system", content: "Be brief." }, { role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": pid }), none);
    expect(r.status).toBe(200);
    expect(seen[0].messages.map((m) => [m.role, m.content])).toEqual([["system", "Answer like a pirate."], ["system", "Be brief."], ["user", "hi"]]);
    expect(seen[0].temperature).toBe(0.2);
    expect(seen[0].maxTokens).toBe(333);
    const usage = get<{ project_id: string | null; source: string }>("SELECT project_id, source FROM usage_events WHERE user_id=?", u.id);
    expect(usage).toEqual({ project_id: pid, source: "openai" });
  });

  it("request values win over the project's defaults", async () => {
    const u = mkUser();
    const pid = mkProject(u.id);
    const r = await openaiChat(call("/v1/chat/completions", { model: MODEL, temperature: 1.5, max_tokens: 50, messages: [{ role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": pid }), none);
    expect(r.status).toBe(200);
    expect(seen[0].temperature).toBe(1.5);
    expect(seen[0].maxTokens).toBe(50);
  });

  it("without a project nothing is added and usage has no project", async () => {
    const u = mkUser();
    const r = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, u.auth), none);
    expect(r.status).toBe(200);
    expect(seen[0].messages).toHaveLength(1);
    expect(seen[0].temperature).toBeUndefined();
    expect(get<{ project_id: string | null }>("SELECT project_id FROM usage_events WHERE user_id=?", u.id)!.project_id).toBeNull();
  });

  it("Ollama routes accept the p2p_project body field; /api/generate puts project instructions before `system`", async () => {
    const u = mkUser();
    const pid = mkProject(u.id);
    const a = await ollamaChat(call("/api/chat", { model: MODEL, stream: false, p2p_project: pid, messages: [{ role: "user", content: "hi" }] }, u.auth), none);
    expect(a.status).toBe(200);
    expect(seen[0].messages[0]).toEqual({ role: "system", content: "Answer like a pirate." });
    const b = await ollamaGenerate(call("/api/generate", { model: MODEL, stream: false, p2p_project: pid, system: "Own system.", prompt: "hi" }, u.auth), none);
    expect(b.status).toBe(200);
    expect(seen[1].messages.map((m) => m.content)).toEqual(["Answer like a pirate.", "Own system.", "hi"]);
    expect(all<{ project_id: string }>("SELECT project_id FROM usage_events WHERE user_id=?", u.id).map((x) => x.project_id)).toEqual([pid, pid]);
  });

  it("SECURITY: another user's project answers exactly like an unknown one (404) and runs nothing (BOLA, CWE-639)", async () => {
    const owner = mkUser();
    const attacker = mkUser();
    const pid = mkProject(owner.id, { instructions: "secret owner instructions" });
    const other = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, { ...attacker.auth, "x-p2p-project": pid }), none);
    const unknown = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, { ...attacker.auth, "x-p2p-project": uid() }), none);
    expect(other.status).toBe(404);
    expect(unknown.status).toBe(404);
    expect(await other.text()).toBe(await unknown.text());
    const viaBody = await ollamaChat(call("/api/chat", { model: MODEL, stream: false, p2p_project: pid, messages: [{ role: "user", content: "hi" }] }, attacker.auth), none);
    expect(viaBody.status).toBe(404);
    expect(seen).toHaveLength(0);
  });

  it("SECURITY: rejects malformed ids and a header that disagrees with the body (400, CWE-20)", async () => {
    const u = mkUser();
    const pid = mkProject(u.id);
    for (const bad of ["x' OR 1=1 --", "../etc/passwd", "a".repeat(64)]) {
      const r = await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": bad }), none);
      expect(r.status).toBe(400);
    }
    const tooLong = await ollamaChat(call("/api/chat", { model: MODEL, stream: false, p2p_project: "a".repeat(65), messages: [{ role: "user", content: "hi" }] }, u.auth), none);
    expect(tooLong.status).toBe(400);
    const mismatch = await ollamaChat(call("/api/chat", { model: MODEL, stream: false, p2p_project: mkProject(u.id), messages: [{ role: "user", content: "hi" }] }, { ...u.auth, "x-p2p-project": pid }), none);
    expect(mismatch.status).toBe(400);
    expect(seen).toHaveLength(0);
  });

  it("applyProject does not mutate its input and skips empty instructions", () => {
    const input = { messages: [{ role: "user" as const, content: "hi" }] };
    const row = { id: "p", owner_id: "o", name: "n", description: "", instructions: "", default_model: null, temperature: 0.5, max_output_tokens: 99, created_at: 0, updated_at: 0 };
    const out = applyProject(row, input);
    expect(out.messages).toEqual(input.messages);
    expect(out).toMatchObject({ temperature: 0.5, maxTokens: 99 });
    expect(input).toEqual({ messages: [{ role: "user", content: "hi" }] });
    expect(applyProject(undefined, input)).toBe(input);
  });

  it("deleting a project keeps its chats and does not touch other projects", async () => {
    const u = mkUser();
    const keep = mkProject(u.id);
    const gone = mkProject(u.id);
    const c1 = uid();
    const c2 = uid();
    run("INSERT INTO conversations(id,user_id,project_id,title,model,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", c1, u.id, gone, "a", MODEL, now(), now());
    run("INSERT INTO conversations(id,user_id,project_id,title,model,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", c2, u.id, keep, "b", MODEL, now(), now());
    const r = await deleteProject(call(`/api/projects/${gone}`, undefined, u.auth, "DELETE"), { params: Promise.resolve({ id: gone }) });
    expect(r.status).toBe(200);
    expect(get("SELECT 1 x FROM projects WHERE id=?", gone)).toBeUndefined();
    expect(get<{ project_id: string | null }>("SELECT project_id FROM conversations WHERE id=?", c1)).toEqual({ project_id: null });
    expect(get<{ project_id: string | null }>("SELECT project_id FROM conversations WHERE id=?", c2)).toEqual({ project_id: keep });
  });

  it("SECURITY: a user cannot delete someone else's project (404)", async () => {
    const owner = mkUser();
    const attacker = mkUser();
    const pid = mkProject(owner.id);
    const r = await deleteProject(call(`/api/projects/${pid}`, undefined, attacker.auth, "DELETE"), { params: Promise.resolve({ id: pid }) });
    expect(r.status).toBe(404);
    expect(get("SELECT 1 x FROM projects WHERE id=?", pid)).toBeDefined();
  });
});

describe("onboarding state (R-031)", () => {
  it("starts at zero and counts each step from the user's own rows only", () => {
    const u = mkUser(); // mkUser creates an API key
    const other = mkUser();
    run("UPDATE api_keys SET revoked=1 WHERE user_id=?", u.id);
    const ids = (s: ReturnType<typeof onboardingState>) => Object.fromEntries(s.steps.map((x) => [x.id, x.done]));
    let s = onboardingState(u.id);
    expect(s).toMatchObject({ done: 0, total: 4 });
    expect(ids(s)).toEqual({ chat: false, project: false, apiKey: false, mfa: false, machine: false });

    // Another user's activity never counts for this user.
    mkProject(other.id);
    run("INSERT INTO conversations(id,user_id,title,created_at,updated_at) VALUES(?,?,?,?,?)", uid(), other.id, "x", now(), now());
    expect(onboardingState(u.id).done).toBe(0);

    mkProject(u.id, { instructions: "   " }); // whitespace-only instructions do not count
    expect(ids(onboardingState(u.id)).project).toBe(false);
    mkProject(u.id);
    run("INSERT INTO conversations(id,user_id,title,created_at,updated_at) VALUES(?,?,?,?,?)", uid(), u.id, "x", now(), now());
    createApiKey(u.id, "again");
    run("INSERT INTO user_mfa(user_id,secret_enc,enabled_at,created_at) VALUES(?,?,?,?)", u.id, "v1.sealed", now(), now());
    run("INSERT INTO peers(id,name,owner_id,kind,admin_status,simulated,token_hash,created_at) VALUES(?,?,?,?,?,?,?,?)", uid(), "pc", u.id, "cpu", "pending", 0, "h", now());
    s = onboardingState(u.id);
    expect(ids(s)).toEqual({ chat: true, project: true, apiKey: true, mfa: true, machine: true });
    expect(s).toMatchObject({ done: 4, total: 4 }); // the optional machine step is not counted
  });

  it("an API call counts as a first chat", async () => {
    const u = mkUser();
    await openaiChat(call("/v1/chat/completions", { model: MODEL, messages: [{ role: "user", content: "hi" }] }, u.auth), none);
    expect(onboardingState(u.id).steps.find((x) => x.id === "chat")!.done).toBe(true);
  });

  it("MFA is not counted when the server has no data key", () => {
    delete process.env.WEB_DATA_KEY;
    const s = onboardingState(mkUser().id);
    expect(s.steps.find((x) => x.id === "mfa")).toMatchObject({ available: false, done: false });
    expect(s.total).toBe(3);
  });

  it("SECURITY: GET /api/onboarding needs authentication and returns booleans only (CWE-200)", async () => {
    const anon = await getOnboarding(call("/api/onboarding", undefined, {}, "GET"), none);
    expect(anon.status).toBe(401);
    const u = mkUser();
    mkProject(u.id, { instructions: "do not leak me" });
    const r = await getOnboarding(call("/api/onboarding", undefined, u.auth, "GET"), none);
    expect(r.status).toBe(200);
    const text = await r.text();
    expect(text).not.toContain("do not leak me");
    expect(text).not.toContain(u.id);
    const body = JSON.parse(text) as { steps: Record<string, unknown>[]; done: number; total: number };
    for (const step of body.steps) expect(Object.keys(step).sort()).toEqual(["available", "done", "id", "optional"]);
  });
});

describe("support page contact link (R-036)", () => {
  it("SECURITY: allows only https: and mailto: links (CWE-79)", () => {
    expect(contactLink("https://example.org/contact")).toBe("https://example.org/contact");
    expect(contactLink(" mailto:ops@example.org ")).toBe("mailto:ops@example.org");
    for (const bad of ["javascript:alert(1)", "JAVASCRIPT:alert(1)", "data:text/html,<script>alert(1)</script>", "http://example.org", "//evil.example", "not a url", "", undefined, `https://e.org/${"a".repeat(300)}`]) {
      expect(contactLink(bad)).toBe("");
    }
  });
});
