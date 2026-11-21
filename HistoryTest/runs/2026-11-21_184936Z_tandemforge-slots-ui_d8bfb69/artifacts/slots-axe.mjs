// R4: axe-core WCAG A/AA scan of Auto Pilot's missions list (where the new control lives), both themes.
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
const require = createRequire(process.cwd() + "/");
const { chromium } = createRequire(import.meta.url)("playwright");
const AXE = readFileSync(require.resolve("axe-core/axe.min.js"), "utf8");
const browser = await chromium.launch();
let total = 0;
for (const theme of ["dark", "light"]) {
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 }, bypassCSP: true });
  await ctx.addInitScript((t) => localStorage.setItem("tandemforge.appearance", JSON.stringify({ theme: t })), theme);
  const page = await ctx.newPage();
  await page.goto("http://127.0.0.1:8799/#/autopilot");
  await page.waitForTimeout(1500);
  await page.getByRole("button", { name: /^missions$/i }).first().click();
  await page.waitForSelector("#mission-slots");
  await page.addScriptTag({ content: AXE });
  const v = await page.evaluate(async () => (await axe.run(document, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map((x) => `${x.id}(${x.nodes.length})`));
  console.log(`${theme}: ${v.length ? v.join(",") : "0 violations"}`);
  total += v.length;
  await ctx.close();
}
await browser.close();
process.exit(total ? 1 : 0);
