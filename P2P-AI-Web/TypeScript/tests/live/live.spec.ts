// Live web <-> gateway <-> nodes <-> Ollama end-to-end (run by scripts/tier_routing_e2e.py --web on the Go node port since 2026-11-21; docs/commands/tier-routing-e2e.md). No mocks, no simulation.
import { test, expect, request as pwRequest } from "@playwright/test";

const BASE = "http://127.0.0.1:3111";
const ADMIN = { email: "admin@e2e.test", password: "e2e-admin-password-123" };
const MODEL = process.env.E2E_MODEL || "granite4:3b";
const uniq = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

async function session(path: "login" | "register", body: Record<string, string>) {
  const ctx = await pwRequest.newContext({ baseURL: BASE });
  const r = await ctx.post(`/api/auth/${path}`, { data: body });
  expect(r.ok(), await r.text()).toBeTruthy();
  const { csrf } = await r.json();
  return { ctx, h: { "x-csrf-token": csrf as string } };
}

test("admin sees live gateway tiers, nodes and key usage", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Email").fill(ADMIN.email);
  await page.getByLabel("Password").fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/app$/);
  await page.getByRole("link", { name: "Gateway" }).click();
  await expect(page.getByRole("heading", { name: "Gateway", exact: true })).toBeVisible();
  await expect(page.getByTestId("gw-info")).toContainText(/Gateway v\d/);
  await expect(page.getByTestId("gw-node")).toHaveCount(4, { timeout: 20_000 });
  for (const c of ["edge", "mid", "apex", "distributed"]) await expect(page.getByTestId(`gw-cluster-${c}`)).toHaveText(/^[1-9]/);
  await expect(page.getByTestId("gw-usage").first()).toBeVisible();
});

test("browser chat goes through the gateway tiers with stage/ETA progress and compression stats", async ({ page }) => {
  await page.goto("/login");
  await page.getByRole("button", { name: /Create an account/ }).click();
  await page.getByLabel("Name").fill("Live User");
  await page.getByLabel("Email").fill(`l${uniq()}@e2e.test`);
  await page.getByLabel("Password").fill("browser-password-123");
  await page.getByRole("button", { name: "Register" }).click();
  await expect(page).toHaveURL(/\/app\/welcome$/); // new accounts start on Getting started (R-031)
  await page.getByRole("link", { name: "Chat", exact: true }).click();
  await expect(page).toHaveURL(/\/app$/);
  await expect(page.getByLabel("Model")).toContainText(MODEL, { timeout: 20_000 });
  await page.getByLabel("Message").fill("Reply with exactly one short sentence about the ocean.");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByTestId("live-status")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("live-status")).toContainText(/ETA/);
  await expect(page.getByText(/tokens ·/)).toBeVisible({ timeout: 180_000 });
  const answer = await page.getByTestId("msg-assistant").last().innerText();
  expect(answer.trim().length).toBeGreaterThan(5);
  await page.getByText(/tokens ·/).click();
  await expect(page.getByText(/· gateway/)).toBeVisible();
  await expect(page.getByText(/Compression \(gzip\)/)).toBeVisible();
});

test("OpenAI + Ollama compatible APIs via the gateway, client-executed tool call, usage caps", async () => {
  const u = await session("register", { email: `a${uniq()}@e2e.test`, name: "Api", password: "user-password-12345" });
  const key = (await (await u.ctx.post("/api/api-keys", { data: { name: "live" }, headers: u.h })).json()).key as string;
  const api = await pwRequest.newContext({ baseURL: BASE, extraHTTPHeaders: { Authorization: `Bearer ${key}` } });

  const r = await api.post("/api/v1/chat/completions", { data: { model: MODEL, stream: false, max_tokens: 24, messages: [{ role: "user", content: "Say hello." }] } });
  expect(r.status(), await r.text()).toBe(200);
  const j = await r.json();
  expect(j.choices[0].message.content.length).toBeGreaterThan(0);
  expect(j.usage.total_tokens).toBeGreaterThan(0);

  const tools = [{ type: "function", function: { name: "get_weather", description: "Get the current weather for a city", parameters: { type: "object", properties: { city: { type: "string" } }, required: ["city"] } } }];
  let called = false;
  for (let i = 0; i < 3 && !called; i++) {
    const t = await api.post("/api/v1/chat/completions", { data: { model: MODEL, stream: false, tools, tool_choice: "auto", messages: [{ role: "user", content: "What is the weather in Paris right now? Use the tool." }] } });
    expect(t.status(), await t.text()).toBe(200);
    const tj = await t.json();
    called = tj.choices[0].finish_reason === "tool_calls" && tj.choices[0].message.tool_calls?.[0]?.function?.name === "get_weather";
  }
  expect(called, "model should request the client-executed get_weather tool").toBeTruthy();

  const o = await (await api.post("/api/chat", { data: { model: MODEL, stream: false, messages: [{ role: "user", content: "hi" }], options: { num_predict: 16 } } })).json();
  expect(o.done).toBe(true);

  // Caps: web-side monthly cap returns 429; the gateway's own key usage reflects real metering.
  const a = await session("login", ADMIN);
  const { users } = await (await a.ctx.get("/api/users")).json();
  const me = await (await u.ctx.get("/api/auth/me")).json();
  const id = users.find((x: { email: string }) => x.email === me.user.email).id;
  expect((await a.ctx.patch(`/api/users/${id}`, { data: { monthlyTokenCap: 1 }, headers: a.h })).status()).toBe(200);
  const capped = await u.ctx.post("/api/ui/chat", { data: { model: MODEL, prompt: "hello", conversationId: null, projectId: null }, headers: u.h });
  expect(capped.status()).toBe(429);
  // Real metering on the gateway. With per-user gateway keys (gateway-credentials.ts, the default when the app holds
  // the gateway admin key and WEB_DATA_KEY) this user's calls go out on its own key "web-user-<id>"; only with
  // GATEWAY_PER_USER_KEYS=false do they share the web-service key, capped at 5 M tokens a month.
  const gw = await (await a.ctx.get("/api/gateway/status")).json();
  const own = gw.usage.find((x: { name: string }) => x.name === `web-user-${id}`);
  if (own) {
    expect(own.total_tokens).toBeGreaterThan(0);
  } else {
    const svc = gw.usage.find((x: { name: string }) => x.name === "web-service");
    expect(svc.total_tokens).toBeGreaterThan(0);
    expect(svc.monthly_cap).toBe(5000000);
  }
});
