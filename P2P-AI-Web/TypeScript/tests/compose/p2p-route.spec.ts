// Real-browser test of the root docker-compose.yml stack through the P2P route (MASTER-TODO "Real browser (Playwright)
// test through the P2P route, including that the browser cannot reach Ollama"; NEXT_TODO P0.3, A5).
//
// Purpose: a real Chromium opens the web app through the host-facing ingress, signs in, sends a chat message and gets
// a model answer that travelled web -> gateway -> node (node port) -> the node's own Ollama. It then proves the browser
// has no way to Ollama itself: every request the page made went to the web origin, the app's CSP limits connections
// to that origin, and top-level navigations to every Ollama address a browser could try fail at the network level
// while the same navigation to the web origin loads (so the probe can tell "reachable" from "unreachable").
//
// Inputs (environment, set by `scripts/p2p.py docker-p2p --browser`; docs/commands/p2p-docker-smoke.md):
//   E2E_COMPOSE_WEB_URL  the ingress web URL, http://127.0.0.1:<port> (checked in playwright.config.ts)
//   E2E_MODEL            the model the node serves
//   E2E_WEB_ADMIN_EMAIL / E2E_WEB_ADMIN_PASSWORD  the run's throw-away web admin (random per run)
//   E2E_OLLAMA_PROBES    comma-separated Ollama URLs to probe (the runner adds the default host port and the
//                        Compose service names)
// Trust boundaries: the browser is the untrusted client; only the ingress is published to it.
// Security: the admin password is read from the environment and typed into the page only, never printed
// (CWE-532, CWE-214). Probe URLs are checked to be http URLs before use (CWE-20); the probes are plain GETs of
// Ollama's read-only /api/tags in fresh pages, and only the network error name is printed.
import { test, expect } from "@playwright/test";

const BASE = process.env.E2E_COMPOSE_WEB_URL ?? "";
const MODEL = process.env.E2E_MODEL ?? "";
const EMAIL = process.env.E2E_WEB_ADMIN_EMAIL ?? "";
const PASSWORD = process.env.E2E_WEB_ADMIN_PASSWORD ?? "";
// SECURITY: allow-list the probe URLs' form (http, host, port, path) before any fetch (CWE-20).
const PROBES = (process.env.E2E_OLLAMA_PROBES ?? "").split(",").map((u) => u.trim()).filter(Boolean);
for (const u of PROBES) if (!/^http:\/\/[A-Za-z0-9.-]{1,253}:\d{1,5}\/[A-Za-z0-9/_-]{0,64}$/.test(u)) throw new Error(`bad probe URL ${u}`);

test("browser chat goes web -> gateway -> node -> Ollama, and the browser cannot reach Ollama", async ({ page, context }) => {
  expect(BASE && MODEL && EMAIL && PASSWORD, "the runner must set E2E_COMPOSE_WEB_URL, E2E_MODEL and the web admin").toBeTruthy();
  expect(PROBES.length, "the runner must name the Ollama addresses to probe").toBeGreaterThan(0);
  // Every network request the browser makes while it uses the app (pages, scripts, API calls, streams). Collection
  // stops before the probes of step 4, which go elsewhere on purpose.
  let collecting = true;
  const origins = new Set<string>();
  context.on("request", (r) => {
    if (!collecting) return;
    const u = new URL(r.url());
    if (u.protocol === "http:" || u.protocol === "https:" || u.protocol === "ws:" || u.protocol === "wss:") origins.add(u.origin);
  });

  // 1. The app's own pages carry a CSP that limits connections to the app's origin (defence in depth).
  const login = await page.goto("/login");
  const csp = (await login?.allHeaders())?.["content-security-policy"] ?? "";
  expect(csp, "web CSP").toMatch(/connect-src 'self'(;|$)/);

  // 2. Sign in and chat through the P2P route.
  await page.getByLabel("Email").fill(EMAIL);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/app(\/welcome)?$/);
  if (page.url().endsWith("/welcome")) await page.getByRole("link", { name: "Chat", exact: true }).click();
  await expect(page).toHaveURL(/\/app$/);
  await expect(page.getByLabel("Model")).toContainText(MODEL, { timeout: 30_000 });
  await page.getByLabel("Message").fill("Reply with exactly one short sentence about the ocean.");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText(/tokens ·/)).toBeVisible({ timeout: 200_000 });
  const answer = await page.getByTestId("msg-assistant").last().innerText();
  expect(answer.trim().length, "model answer").toBeGreaterThan(5);
  // The answer's details say the gateway served it (the app's gateway mode, not a local engine).
  await page.getByText(/tokens ·/).click();
  await expect(page.getByText(/· gateway/)).toBeVisible();

  // 3. The browser only ever talked to the web origin.
  expect([...origins], "origins the browser contacted").toEqual([new URL(BASE).origin]);
  collecting = false;

  // 4. Reachability by top-level navigation: a navigation is not limited by the app's CSP or by the browser's rules
  // for page fetches to other local addresses (Chromium refuses those fetches outright, so a fetch probe cannot tell
  // "no route" from "blocked"; found 2026-11-21). A navigation reaches anything with a route, so a network error
  // (connection refused, name not resolved, timeout) means the browser has no way to that address. The control (the
  // web origin) must load with the same probe, or the probe proves nothing.
  const targets = [`${BASE}/api/health`, ...PROBES];
  const results: string[] = [];
  for (const target of targets) {
    const probe = await context.newPage();
    try {
      const r = await probe.goto(target, { timeout: 10_000 });
      results.push(`reachable (HTTP ${r?.status() ?? "?"})`);
    } catch (e) {
      // Only the net:: error name, never page text (nothing from a reached server is echoed; CWE-532).
      results.push(`unreachable (${/net::[A-Z_]+|Timeout/.exec(String(e))?.[0] ?? "error"})`);
    } finally {
      await probe.close();
    }
  }
  console.log("probe results:", JSON.stringify(Object.fromEntries(targets.map((t, i) => [t, results[i]]))));
  expect(results[0], `control ${targets[0]}`).toMatch(/^reachable/);
  for (let i = 1; i < targets.length; i++) expect(results[i], `browser reached ${targets[i]}`).toMatch(/^unreachable/);
});
