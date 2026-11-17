// scripts/admin_phone_check.mjs -- phone-width (390 px) browser check of a gateway's admin page.
//
// Purpose: section D of the admin GUI PC pass (docs/commands/admin-replicas-e2e.md). Started by
// scripts/admin_replicas_e2e.py --browser against gateways it runs itself; it can also be run alone.
// It connects with the admin key, opens every tab, and checks: no horizontal page scroll, no console
// error, the Activity tab draws 168 hourly bars with the busiest-keys and audit tables (the Replica
// column only when ADMIN_EXPECT_REPLICA=1), the Data tab lists projects, and Disconnect clears the key.
// One screenshot per tab (deviceScaleFactor 1) goes to ADMIN_SHOTS.
//
// Inputs (environment only): ADMIN_URL (http://127.0.0.1:<port> or https://...), ADMIN_KEY (secret),
// ADMIN_SHOTS (folder), ADMIN_LABEL (file name prefix), ADMIN_EXPECT_REPLICA ("1" or "0").
// Outputs: PASS:/FAIL: lines on stdout; exit 0 all passed, 1 a check failed, 2 a setup error.
//
// Security: the admin key comes from the environment, never argv (CWE-214), is typed into the
// password field only, and is never printed; screenshots are taken after the key field is cleared
// or masked (type=password) so no secret is in them (CWE-532). ADMIN_URL must be loopback http or
// https (CWE-319, CWE-918). Headless Chromium, no window on the user's desktop.
// Dependencies: Playwright (the copy preinstalled with Chromium, or `npm i playwright` in a scratch
// folder with NODE_PATH pointing at it), or playwright-core with ADMIN_BROWSER_CHANNEL=msedge.
import { createRequire } from "node:module";
import path from "node:path";

const require = createRequire(import.meta.url);
let chromium;
for (const mod of ["playwright", "playwright-core"]) {
  try {
    ({ chromium } = require(mod));
    break;
  } catch { /* try the next one */ }
}
if (!chromium) {
  console.error("Playwright is not installed (set NODE_PATH to a folder with playwright or playwright-core)");
  process.exit(2);
}
// ADMIN_BROWSER_CHANNEL (optional): an installed Chromium-family browser instead of Playwright's own build, e.g.
// "msedge" on Windows (playwright-core ships no browser). Allow-listed names only.
const channel = process.env.ADMIN_BROWSER_CHANNEL || "";
if (channel && !["msedge", "chrome", "chromium"].includes(channel)) {
  console.error("ADMIN_BROWSER_CHANNEL must be msedge, chrome or chromium");
  process.exit(2);
}

const url = process.env.ADMIN_URL || "";
const key = process.env.ADMIN_KEY || "";
const shots = process.env.ADMIN_SHOTS || ".";
const label = (process.env.ADMIN_LABEL || "gw").replace(/[^a-z0-9-]/gi, "");
const expectReplica = process.env.ADMIN_EXPECT_REPLICA === "1";
// SECURITY: allow-list of targets (CWE-918): https anywhere, plain http to loopback only.
if (!/^(https:\/\/[^/\s]+|http:\/\/(127\.0\.0\.1|localhost|\[::1\]):\d{1,5})$/.test(url) || key.length < 16) {
  console.error("ADMIN_URL (loopback http or https) and ADMIN_KEY (16+ characters) are required");
  process.exit(2);
}

let failed = 0;
const check = (ok, text) => {
  console.log((ok ? "PASS: " : "FAIL: ") + text);
  if (!ok) failed++;
};

let browser;
try {
  browser = await chromium.launch(channel ? { channel } : {});
  const page = await browser.newPage({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, isMobile: true, hasTouch: true });
  const errors = [];
  page.on("console", (m) => { if (m.type() === "error") errors.push(m.text().slice(0, 200)); });
  page.on("pageerror", (e) => errors.push(String(e).slice(0, 200)));
  // Which requests failed (path and status only; no headers, so the key never reaches the output).
  const bad = [];
  page.on("response", (r) => { if (r.status() >= 400) bad.push(r.status() + " " + r.request().method() + " " + new URL(r.url()).pathname); });
  await page.goto(url + "/admin", { waitUntil: "networkidle" });
  await page.fill("#key", key);
  await page.click("#connect");
  await page.waitForFunction(() => !document.getElementById("disconnect").disabled, null, { timeout: 15000 });
  check(true, "connected with the admin key");
  const tabs = await page.$$eval("[role=tab][data-tab]", (b) => b.map((x) => x.dataset.tab));
  const wide = [];
  for (const t of tabs) {
    await page.click(`[role=tab][data-tab="${t}"]`);
    await page.waitForTimeout(1200);
    const m = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, iw: window.innerWidth }));
    if (m.sw > m.iw + 1) wide.push(`${t} (${m.sw} > ${m.iw})`);
    await page.screenshot({ path: path.join(shots, `${label}-${t}.png`), fullPage: true });
    if (t === "activity") {
      await page.waitForSelector("#usagechart svg", { timeout: 10000 }).catch(() => {});
      const bars = await page.$$eval("#usagechart rect.chartbar", (r) => r.length);
      check(bars === 168, `Activity tab draws 168 hourly bars (${bars})`);
      const topRows = await page.$$eval("#topkeys tr", (r) => r.length);
      check(topRows >= 2, `busiest keys table has rows (${topRows - 1})`);
      const head = await page.$$eval("#audit th", (h) => h.map((x) => x.textContent.trim()));
      const auditRows = await page.$$eval("#audit tr", (r) => r.length);
      check(auditRows >= 2, `audit table has events (${auditRows - 1})`);
      check(head.includes("Replica") === expectReplica, `Replica column ${expectReplica ? "shown" : "absent"} (${head.join("|")})`);
    }
    if (t === "data") {
      await page.waitForTimeout(800);
      const rows = await page.$$eval("#projects tr", (r) => r.length);
      check(rows >= 2, `Data tab lists projects (${Math.max(0, rows - 1)})`);
    }
  }
  check(wide.length === 0, `no horizontal page scroll at 390 px on ${tabs.length} tabs${wide.length ? ": " + wide.join(", ") : ""}`);
  await page.click("#disconnect");
  const cleared = await page.evaluate(() => document.getElementById("key").value === "" && document.getElementById("connect").disabled === false);
  check(cleared, "Disconnect clears the key field");
  // A feature that is off answers 404 and the page shows it as off (admin.js apiOpt); Chromium still logs
  // "Failed to load resource" for it. Those are expected only for the optional feature endpoints below.
  const OPTIONAL = /^404 GET \/v1\/admin\/(federation(\/hub)?|discovery)$/;
  const unexpected = bad.filter((b) => !OPTIONAL.test(b));
  const expected404 = bad.length - unexpected.length;
  let skip = expected404; // drop at most one logged 404 line per expected optional 404
  const real = errors.filter((e) => !(skip > 0 && e.startsWith("Failed to load resource") && e.includes("404") && skip--));
  check(real.length === 0 && unexpected.length === 0,
    `no console error apart from ${expected404} optional feature 404s (${real.length}${real.length ? ": " + real[0] : ""})`);
  if (bad.length) console.log("INFO: failed requests: " + [...new Set(bad)].join(", "));
} catch (e) {
  check(false, "browser run: " + String(e).replaceAll(key, "[REDACTED]").slice(0, 300));
} finally {
  if (browser) await browser.close();
}
process.exit(failed ? 1 : 0);
