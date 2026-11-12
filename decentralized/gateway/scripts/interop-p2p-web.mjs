// File: decentralized/gateway/scripts/interop-p2p-web.mjs
// Purpose: end-to-end check that the ORIGINAL web app P2P-Web (P2P-AI-Web/TypeScript, Next.js) works with this decentralized
//   gateway as its GATEWAY_URL: the gateway status page loads, and the "Decentralized network" admin page shows this
//   gateway's nodes, recommendations and attach-a-node settings, at phone width (390x844) without horizontal scroll and
//   without the gateway admin key ever reaching the browser.
//   Usage (after `npm run build` here and `npx next build` in P2P-AI-Web/TypeScript):
//     node scripts/interop-p2p-web.mjs [screenshot folder]
//   Exit 0 = every check passed; 1 = a check failed; 2 = a part is not built.
// Security: test data only. Every listener is on 127.0.0.1, all secrets are random per run and the temp folders are removed
//   at the end. SECURITY-WARNING: P2P-Web reads GATEWAY_ADMIN_KEY only from its environment, so this throwaway key is
//   passed that way to the child (CWE-526 accepted for a per-run test key; production uses a secrets manager).
// Dependencies: Playwright's Chromium (pre-installed in the dev environment), Node.js 20+.
import http from "node:http";
import net from "node:net";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const here = path.dirname(fileURLToPath(import.meta.url));
const web = path.resolve(here, "../../../P2P-AI-Web/TypeScript");
const gwMain = path.resolve(here, "../dist/src/main.js");
if (!existsSync(gwMain) || !existsSync(path.join(web, ".next", "BUILD_ID"))) {
  console.error("not built: run `npm run build` in decentralized/gateway and `npx next build` in P2P-AI-Web/TypeScript"); process.exit(2);
}
const { chromium } = createRequire(import.meta.url)("playwright");
const out = process.argv[2] ?? mkdtempSync(path.join(tmpdir(), "p2pweb-shots-")); mkdirSync(out, { recursive: true });
const free = () => new Promise((ok) => { const s = net.createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => ok(p)); }); });
const failures = []; const check = (c, what) => { console.log((c ? "PASS " : "FAIL ") + what); if (!c) failures.push(what); };
const rand = (n) => randomBytes(n).toString("hex");

// Stub Ollama: one model, so the gateway has a local node to show.
const ollama = http.createServer((req, res) => {
  if (req.url === "/api/tags") { res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify({ models: [{ name: "llama3.2:1b", model: "llama3.2:1b", digest: "a".repeat(64), size: 1 }] })); return; }
  res.writeHead(404); res.end();
});
await new Promise((ok) => ollama.listen(0, "127.0.0.1", ok));

const tmp = mkdtempSync(path.join(tmpdir(), "p2pweb-interop-"));
const adminKey = "admin-" + rand(16); const email = `admin@interop.test`; const password = "pw-" + rand(12);
const gwPort = await free(); const nodePort = await free(); const webPort = await free();
const kids = []; let logs = "";
const start = (cmd, args, env, cwd) => { const c = spawn(cmd, args, { cwd, env: { PATH: process.env.PATH, ...env }, stdio: ["ignore", "pipe", "pipe"] }); c.stdout.on("data", (d) => (logs += d)); c.stderr.on("data", (d) => (logs += d)); kids.push(c); return c; };
start(process.execPath, [gwMain], { GATEWAY_LISTEN: `127.0.0.1:${gwPort}`, GATEWAY_ADMIN_KEY: adminKey, GATEWAY_ENROLL_TOKEN: "enroll-" + rand(12),
  GATEWAY_OLLAMA_URL: `http://127.0.0.1:${ollama.address().port}`, DGW_NODE_ATTACH: "on", DGW_NODE_LISTEN: `127.0.0.1:${nodePort}`, DGW_NODE_KEY_FILE: path.join(tmp, "node-attach.key") });
start(process.execPath, [path.join(web, "node_modules", "next", "dist", "bin", "next"), "start", "-p", String(webPort), "-H", "127.0.0.1"], {
  DB_PATH: path.join(tmp, "web.db"), ADMIN_EMAIL: email, ADMIN_PASSWORD: password, COOKIE_SECURE: "false", WEB_DATA_KEY: randomBytes(32).toString("base64"),
  GATEWAY_URL: `http://127.0.0.1:${gwPort}`, GATEWAY_ADMIN_KEY: adminKey, GATEWAY_PER_USER_KEYS: "off", NODE_NO_WARNINGS: "1" }, web);
const up = async (url) => { for (let i = 0; i < 200; i++) { try { if ((await fetch(url)).ok) return true; } catch { /* not yet */ } await new Promise((r) => setTimeout(r, 250)); } return false; };

let browser;
try {
  check(await up(`http://127.0.0.1:${gwPort}/health`), "decentralized gateway started");
  check(await up(`http://127.0.0.1:${webPort}/api/health`), "P2P-Web started");
  browser = await chromium.launch();
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, hasTouch: true, isMobile: true });
  const page = await ctx.newPage(); const problems = [];
  page.on("pageerror", (e) => problems.push(e.message));
  await page.goto(`http://127.0.0.1:${webPort}/login`);
  await page.getByLabel("Email").fill(email); await page.getByLabel("Password").fill(password); await page.getByRole("button", { name: /sign in|log in/i }).click();
  await page.waitForURL(/\/app/);
  const status = await page.evaluate(async () => (await fetch("/api/gateway/status")).json());
  check(status.enabled === true && Array.isArray(status.status?.nodes), "P2P-Web gateway status reads the decentralized gateway");
  await page.goto(`http://127.0.0.1:${webPort}/app/admin/network`);
  await page.getByRole("heading", { name: "Decentralized network" }).waitFor();
  await page.getByText("Attach a node").waitFor({ timeout: 15000 });
  const text = await page.evaluate(() => document.body.textContent ?? "");
  check(text.includes("Nodes online") && text.includes("1/1"), "network page: own nodes shown (1/1)");
  check(text.includes("Recommendations"), "network page: recommendations card shown");
  check(/"gateway_id": "[0-9a-f]{40}"/.test(text), "network page: attach-a-node settings shown");
  check(text.includes("Peer discovery is off"), "network page: other gateways card shown (discovery off)");
  check(!text.includes(adminKey) && !(await page.content()).includes(adminKey), "gateway admin key never reaches the browser");
  check(await page.evaluate(() => document.scrollingElement.scrollWidth <= window.innerWidth), "network page: no horizontal scroll at 390 px");
  await page.screenshot({ path: path.join(out, "p2p-web-network.png"), fullPage: true });
  check(problems.length === 0, "no page errors" + (problems.length ? ": " + problems.join(" | ").slice(0, 300) : ""));
} catch (e) { failures.push("exception: " + e.message); console.error(e); if (logs) console.error(logs.slice(-3000).replaceAll(adminKey, "<redacted>").replaceAll(password, "<redacted>")); } finally {
  await browser?.close(); for (const k of kids) k.kill(); ollama.close(); rmSync(tmp, { recursive: true, force: true });
}
console.log(failures.length ? `FAILED: ${failures.length} check(s)` : "OK: P2P-Web works with the decentralized gateway");
process.exit(failures.length ? 1 : 0);
