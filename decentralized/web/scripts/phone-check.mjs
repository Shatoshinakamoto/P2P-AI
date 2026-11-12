// File: decentralized/web/scripts/phone-check.mjs
// Purpose: browser check of the web app at phone width: starts a mock Ollama, the main gateway (serving dist/) and
//   headless Chromium at 390x844, signs in, chats, creates a project and a note, opens Admin, creates and revokes an API key, visits each More section, and verifies: no horizontal
//   scroll, touch targets >= 44px, sign-up and sign-in with an account (password never stored), no console errors or CSP violations, streamed answer visible. Writes screenshots.
// Usage: npm run build (here) and in ../gateway first; node scripts/phone-check.mjs [outDir]. Exit 1 on any failed check.
// Security: everything on 127.0.0.1 with random secrets generated per run; nothing is published.
import { spawn } from "node:child_process";
import http from "node:http";
import net from "node:net";
import { createRequire } from "node:module";
import { randomBytes } from "node:crypto";
import { mkdtempSync, mkdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const here = path.dirname(fileURLToPath(import.meta.url));
const out = process.argv[2] ?? mkdtempSync(path.join(tmpdir(), "phone-"));
mkdirSync(out, { recursive: true });
const free = () => new Promise((ok) => { const s = net.createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => ok(p)); }); });
const failures = [];
const check = (cond, what) => { console.log((cond ? "PASS " : "FAIL ") + what); if (!cond) failures.push(what); };

const ollama = http.createServer((req, res) => {
  if (req.url === "/api/tags") { res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify({ models: [{ name: "llama3.2:1b", model: "llama3.2:1b", digest: "a".repeat(64), size: 1 }] })); return; }
  req.resume(); req.on("end", () => {
    res.writeHead(200, { "Content-Type": "application/x-ndjson" });
    for (const w of ["Hello ", "from ", "the ", "network."]) res.write(JSON.stringify({ message: { role: "assistant", content: w }, done: false }) + "\n");
    res.end(JSON.stringify({ message: { role: "assistant", content: "" }, done: true, prompt_eval_count: 3, eval_count: 4 }) + "\n");
  });
});
await new Promise((ok) => ollama.listen(0, "127.0.0.1", ok));
const gwPort = await free(); const admin = "admin-" + randomBytes(12).toString("hex"); const data = mkdtempSync(path.join(tmpdir(), "phone-data-"));
const gw = spawn("node", [path.join(here, "../../gateway/dist/src/main.js")], { env: { PATH: process.env.PATH, GATEWAY_LISTEN: `127.0.0.1:${gwPort}`, GATEWAY_ADMIN_KEY: admin, GATEWAY_ENROLL_TOKEN: "enroll-" + randomBytes(12).toString("hex"),
  GATEWAY_OLLAMA_URL: `http://127.0.0.1:${ollama.address().port}`, GATEWAY_IP_RATE_RPS: "1000", GATEWAY_IP_RATE_BURST: "1000", DGW_PROJECTS_DIR: path.join(data, "p"), DGW_WEB_DIR: path.join(here, "../dist"),
  DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: path.join(data, "accounts.json"), DGW_ACCOUNTS_SIGNUP: "open" }, stdio: ["ignore", "pipe", "pipe"] });
let log = ""; gw.stdout.on("data", (d) => (log += d)); gw.stderr.on("data", (d) => (log += d));
for (let i = 0; i < 100 && !log.includes("listening"); i++) await new Promise((r) => setTimeout(r, 100));
if (!log.includes("listening")) { console.error("gateway did not start:\n" + log); process.exit(1); }

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, hasTouch: true, isMobile: true });
const page = await ctx.newPage(); const problems = [];
page.on("console", (m) => { if (m.type() === "error" || /content security policy/i.test(m.text())) problems.push(m.text()); });
page.on("pageerror", (e) => problems.push("pageerror: " + e.message));
const noHScroll = async (name) => check(await page.evaluate(() => document.scrollingElement.scrollWidth <= window.innerWidth), `${name}: no horizontal scroll`);
const targets = async (name) => {
  const small = await page.evaluate(() => [...document.querySelectorAll("button, input:not([type=checkbox]):not([type=file]), select, textarea")].filter((e) => e.offsetParent !== null)
    .map((e) => ({ t: e.tagName + (e.textContent ? ":" + e.textContent.slice(0, 20) : ""), h: e.getBoundingClientRect().height })).filter((x) => x.h < 43.5));
  check(small.length === 0, `${name}: touch targets >= 44px` + (small.length ? " " + JSON.stringify(small) : ""));
};
try {
  await page.goto(`http://127.0.0.1:${gwPort}/`);
  await page.getByRole("tab", { name: "Email" }).waitFor(); await page.screenshot({ path: path.join(out, "0-signin-email.png") }); await noHScroll("sign-in"); await targets("sign-in");
  await page.getByRole("tab", { name: "API key" }).click();
  await page.getByLabel("API key").fill(admin); await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: "Projects" }).waitFor();
  await page.screenshot({ path: path.join(out, "1-chat.png") }); await noHScroll("chat"); await targets("chat");
  await page.getByLabel("Message").fill("hi there"); await page.getByRole("button", { name: "Send" }).click();
  await page.getByText("Hello from the network.").waitFor({ timeout: 10000 });
  check(true, "chat: streamed answer visible"); await page.screenshot({ path: path.join(out, "2-chat-answer.png") }); await noHScroll("chat answer");
  await page.getByRole("button", { name: "Projects" }).click();
  await page.getByLabel("New project name").fill("Phone demo"); await page.getByRole("button", { name: "Create" }).click();
  await page.getByRole("heading", { name: "Phone demo" }).waitFor();
  await page.getByLabel("Note").fill("The deploy window is Tuesday at 03:00 UTC."); await page.getByRole("button", { name: "Remember" }).click();
  await page.getByText("The deploy window is Tuesday").waitFor();
  await page.screenshot({ path: path.join(out, "3-project.png"), fullPage: true }); await noHScroll("project"); await targets("project");
  await page.getByLabel("Search files and memory").fill("deploy window"); await page.getByRole("button", { name: "Search" }).click();
  await page.locator("pre").first().waitFor(); check(true, "project: search shows a hit");
  await page.getByRole("button", { name: "Admin" }).click();
  await page.getByText("Your nodes").waitFor(); await page.getByText("local-ollama", { exact: true }).first().waitFor();
  await page.screenshot({ path: path.join(out, "4-admin.png"), fullPage: true }); await noHScroll("admin"); await targets("admin");
  // Admin > Network map: the tree from the top of the network down to this gateway's node.
  check(await page.locator("ul.netmap").getByText("This gateway").isVisible() && await page.locator("ul.netmap").getByText("local-ollama").isVisible(), "admin: network map shows this gateway and its node");
  // Admin > API keys: create one, the secret is shown once and never lands in browser storage (CWE-922), then revoke it.
  await page.getByLabel("Name", { exact: true }).fill("phone-key"); await page.getByRole("button", { name: "Create key" }).click();
  const secret = (await page.locator(".card[role=status] code").textContent()) ?? "";
  const stored = await page.evaluate(() => JSON.stringify({ ...sessionStorage }) + JSON.stringify({ ...localStorage }));
  check(secret.length > 20 && !stored.includes(secret), "admin keys: new secret shown once, not in browser storage");
  await page.screenshot({ path: path.join(out, "4b-admin-keys.png"), fullPage: true }); await noHScroll("admin keys"); await targets("admin keys");
  await page.getByRole("button", { name: "Done" }).click();
  page.once("dialog", (d) => d.accept()); const card = page.locator("li.card", { hasText: "phone-key" });
  await card.getByRole("button", { name: "Revoke" }).click(); await card.waitFor({ state: "detached" }); check(true, "admin keys: revoke after confirm");
  // More tab: every section fits the phone; the tab bar shows all five tabs whole.
  await page.getByRole("button", { name: "More" }).click();
  for (const t of ["Getting started", "Usage", "Connect an app", "Lend your computer", "About"]) {
    await page.getByRole("tab", { name: t }).click(); await noHScroll(`more ${t}`); await targets(`more ${t}`);
  }
  await page.getByRole("tab", { name: "Connect an app" }).click(); await page.screenshot({ path: path.join(out, "4c-more-connect.png"), fullPage: true });
  check(!(await page.evaluate((k) => document.body.textContent.includes(k), admin)), "more: the signed-in key is never shown");
  check(await page.evaluate(() => [...document.querySelectorAll(".tabs button")].every((b) => b.scrollWidth <= b.clientWidth && b.getBoundingClientRect().right <= window.innerWidth)), "tab bar: all tabs fit");
  // Admin > Accounts card is there (accounts on)
  await page.getByRole("button", { name: "Admin" }).click(); await page.getByRole("heading", { name: "Accounts" }).waitFor(); check(true, "admin: accounts card shown");
  // A new person signs up on a fresh phone, chats, and opens More > Account; the password never lands in browser storage.
  const ctx2 = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, hasTouch: true, isMobile: true });
  const p2 = await ctx2.newPage(); p2.on("pageerror", (e) => problems.push("pageerror: " + e.message));
  const pw = "mobile test " + randomBytes(6).toString("hex"); // must not contain the email name (password rule)
  await p2.goto(`http://127.0.0.1:${gwPort}/`); await p2.getByRole("tab", { name: "Create account" }).click();
  await p2.getByLabel("Name").fill("Phone Person"); await p2.getByLabel("Email").fill("phone@example.org"); await p2.getByLabel("Password").fill(pw);
  await p2.screenshot({ path: path.join(out, "0b-signup.png") });
  await p2.getByRole("button", { name: "Create account" }).click();
  await p2.getByRole("button", { name: "Projects" }).waitFor({ timeout: 15000 }).catch(async (e) => { console.error("sign-up page says: " + (await p2.locator("[role=alert]").textContent().catch(() => "")) ); throw e; });
  check(true, "accounts: sign-up then signed in");
  const st2 = await p2.evaluate(() => JSON.stringify({ ...sessionStorage }) + JSON.stringify({ ...localStorage }));
  check(!st2.includes(pw) && st2.includes("dgs_"), "accounts: only the session token is stored, never the password");
  await p2.getByLabel("Message").fill("hi there"); await p2.getByRole("button", { name: "Send" }).click();
  await p2.getByText("Hello from the network.").waitFor({ timeout: 10000 }); check(true, "accounts: a signed-in person can chat");
  await p2.getByRole("button", { name: "More" }).click(); await p2.getByRole("tab", { name: "Account" }).click(); await p2.getByText("phone@example.org").waitFor();
  check(await p2.evaluate(() => document.scrollingElement.scrollWidth <= window.innerWidth), "account page: no horizontal scroll");
  await p2.screenshot({ path: path.join(out, "6-account.png"), fullPage: true });
  await p2.getByRole("button", { name: "Sign out" }).click(); await p2.getByRole("tab", { name: "Email" }).waitFor(); check(true, "accounts: sign out");
  await ctx2.close();
  // dark mode renders too
  await page.emulateMedia({ colorScheme: "dark" }); await page.screenshot({ path: path.join(out, "5-admin-dark.png") });
  check(problems.length === 0, "no console errors or CSP violations" + (problems.length ? ": " + problems.join(" | ").slice(0, 300) : ""));
} catch (e) { failures.push("exception: " + e.message); console.error(e); } finally {
  await browser.close(); gw.kill(); ollama.close(); rmSync(data, { recursive: true, force: true });
}
console.log("screenshots:", out);
process.exit(failures.length ? 1 : 0);
