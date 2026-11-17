#!/usr/bin/env node
/**
 * docs-shots.mjs -- takes the documentation screenshots of the website (landing page, sign-in, chat, projects, keys,
 * usage, join, security and the admin pages) for README.md, tutorial.md and docs/user-guide.md.
 *
 * Run: npx next build && node scripts/docs-shots.mjs [output folder]   (default: ../../docs/images/web)
 * Env: CHROMIUM_PATH (optional) is a Chromium binary to use instead of Playwright's downloaded one.
 *
 * Purpose: keep the pictures in docs/images/web/ reproducible. It starts the production build on 127.0.0.1 with the
 * simulated engine (ENGINE_MODE=simulated, the same mode the e2e suite uses) and a throwaway SQLite file, so no
 * gateway, node or model is needed and no real account or data appears in the pictures.
 * Trust boundary: documentation only; nothing here ships. The admin password and data key are random for each run,
 * held only in this process, and the database is deleted at the end (CWE-798: no fixed credential).
 * Security: cookies are not Secure here (COOKIE_SECURE=false) because the server is plain http on loopback, which is
 * INSECURE — DEV ONLY and never a deployment setting.
 * Dependencies: Playwright with Chromium (preinstalled in the test environment; also a dev dependency through
 * @playwright/test), node:child_process, node:crypto.
 */
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const { chromium } = createRequire(import.meta.url)("playwright");
const here = dirname(fileURLToPath(import.meta.url));
const app = join(here, "..");
const out = process.argv[2] ?? join(app, "..", "..", "docs", "images", "web");
mkdirSync(out, { recursive: true });

const PORT = 3123;
const base = `http://127.0.0.1:${PORT}`;
const db = join(tmpdir(), `p2p-docs-${process.pid}.sqlite`);
const admin = { email: "admin@example.org", password: randomBytes(18).toString("base64url") };

// A server left on this port would answer for a different database; refuse to use it.
if (await fetch(`${base}/api/health`).then(() => true, () => false)) throw new Error(`port ${PORT} is already in use`);

// SECURITY: loopback only; random admin password and data key for this run (never a real secret).
const server = spawn("npx", ["next", "start", "-p", String(PORT), "-H", "127.0.0.1"], {
  cwd: app,
  stdio: "ignore",
  detached: true, // its own process group, so stop() ends next's child processes too
  env: {
    ...process.env, DB_PATH: db, ADMIN_EMAIL: admin.email, ADMIN_PASSWORD: admin.password, ALLOW_REGISTRATION: "true",
    COOKIE_SECURE: "false", ENGINE_MODE: "simulated", SIM_SPEED: "20", NODE_NO_WARNINGS: "1",
    WEB_DATA_KEY: randomBytes(32).toString("base64"),
  },
});
const stop = () => { try { process.kill(-server.pid); } catch { /* already gone */ } rmSync(db, { force: true }); };

try {
  // Wait for /api/health.
  for (let i = 0; ; i++) {
    try { if ((await fetch(`${base}/api/health`)).ok) break; } catch { /* not up yet */ }
    if (i > 120) throw new Error("the website did not start");
    await new Promise((r) => setTimeout(r, 500));
  }
  // CHROMIUM_PATH picks an installed Chromium when the local Playwright's own browser is not downloaded.
  const browser = await chromium.launch(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {});
  const page = await browser.newPage({ viewport: { width: 1280, height: 860 }, deviceScaleFactor: 1 });
  const taken = [];
  const shot = async (name) => { await page.waitForTimeout(800); await page.screenshot({ path: join(out, `${name}.png`) }); taken.push(`${name}.png`); };

  await page.goto(`${base}/`);
  await shot("landing");
  await page.goto(`${base}/login`);
  await shot("sign-in");
  await page.getByLabel("Email").fill(admin.email);
  await page.getByLabel("Password").fill(admin.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL(/\/app/, { timeout: 15_000 }).catch(async () => { await page.screenshot({ path: join(out, "debug-sign-in.png") }); throw new Error("sign-in did not reach /app"); });

  // Chat: one question, answered by the simulated engine.
  await page.goto(`${base}/app`);
  await page.getByLabel("Message").fill("Explain in two sentences how a P2P-AI node lends its computer to the network.");
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByText(/tokens ·/).first().waitFor({ timeout: 60_000 }).catch(() => {});
  await shot("chat");

  // A project with its own instructions.
  await page.goto(`${base}/app/projects`);
  await page.getByRole("button", { name: "New project" }).click().catch(() => {});
  await page.getByLabel("Name").fill("Travel planner").catch(() => {});
  await page.getByLabel("Instructions").fill("Answer as a friendly travel guide. Keep lists short.").catch(() => {});
  await page.getByRole("button", { name: "Save" }).click().catch(() => {});
  await shot("projects");

  for (const [route, name] of [
    // Results, Experimental, Gateway and Decentralized network need gateway mode (GATEWAY_URL), so they are left out.
    ["/app/welcome", "getting-started"], ["/app/keys", "api-keys"], ["/app/usage", "usage"],
    ["/app/join", "join-the-network"], ["/app/security", "account-security"],
    ["/app/admin", "admin-overview"], ["/app/admin/users", "admin-users"], ["/app/admin/peers", "admin-peers"],
    ["/support", "support"],
  ]) {
    await page.goto(`${base}${route}`, { waitUntil: "networkidle" }).catch(() => {});
    await shot(name);
  }
  await browser.close();
  console.log(`${taken.length} screenshots in ${out}:\n${taken.join("\n")}`);
} finally {
  stop();
}
