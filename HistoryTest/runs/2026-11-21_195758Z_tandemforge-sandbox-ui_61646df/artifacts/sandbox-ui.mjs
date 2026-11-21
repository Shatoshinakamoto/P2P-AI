// R2 click-through: the mission-check sandbox line on Auto Pilot's Missions list, its switch, and a WCAG scan.
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
const req = createRequire(process.cwd() + "/");
const { chromium } = createRequire(import.meta.url)("playwright");
const AXE = readFileSync(req.resolve("axe-core/axe.min.js"), "utf8");
const BASE = "http://127.0.0.1:8799";
const out = process.argv[2];
const results = [];
const check = (name, ok) => { results.push({ name, ok }); console.log(`${ok ? "ok  " : "FAIL"} ${name}`); };
const api = async (method, body) => (await fetch(`${BASE}/api/autopilot/check-sandbox`, { method, headers: { "Content-Type": "application/json" }, body: body && JSON.stringify(body) })).json();
const browser = await chromium.launch();
const open = async (page) => {
  await page.goto(`${BASE}/#/autopilot`);
  await page.waitForTimeout(1500);
  await page.getByRole("button", { name: /^missions$/i }).first().click();
  await page.waitForSelector("#mission-slots");
  await page.waitForTimeout(500);
};
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
await open(page);
check("says checks run in the OS sandbox", await page.getByText("Mission checks run in the OS sandbox").count() === 1);
const sw = page.getByRole("switch", { name: "Sandbox for mission checks" });
check("switch is on", (await sw.getAttribute("aria-checked")) === "true");
await page.screenshot({ path: `${out}/check-sandbox-on.png` });
await sw.click();
await page.waitForTimeout(600);
check("switching off is saved", (await api("GET")).enabled === false);
check("says process limits only, switched off", await page.getByText("process limits only (switched off in Auto Pilot)").count() === 1);
await page.screenshot({ path: `${out}/check-sandbox-off.png` });
await sw.click();
await page.waitForTimeout(600);
check("switching on again is saved", (await api("GET")).active === true);
for (const theme of ["dark", "light"]) {
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 }, bypassCSP: true });
  await ctx.addInitScript((t) => localStorage.setItem("tandemforge.appearance", JSON.stringify({ theme: t })), theme);
  const p = await ctx.newPage();
  await open(p);
  await p.addScriptTag({ content: AXE });
  const v = await p.evaluate(async () => (await axe.run(document, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map((x) => `${x.id}(${x.nodes.length})`));
  check(`WCAG A/AA scan of the Missions list, ${theme}: ${v.join(",") || "0 problems"}`, v.length === 0);
  await ctx.close();
}
await browser.close();
const failed = results.filter((r) => !r.ok).length;
console.log(`${results.length - failed}/${results.length} passed`);
process.exit(failed ? 1 : 0);
