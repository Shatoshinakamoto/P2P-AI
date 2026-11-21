// R1b click-through: the designer's dry run (order, models and why, checks line, notes) and a WCAG scan in both themes.
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
const req = createRequire(process.cwd() + "/");
const { chromium } = createRequire(import.meta.url)("playwright");
const AXE = readFileSync(req.resolve("axe-core/axe.min.js"), "utf8");
const BASE = "http://127.0.0.1:8799";
const out = process.argv[2];
const results = [];
const check = (name, ok) => { results.push({ name, ok }); console.log(`${ok ? "ok  " : "FAIL"} ${name}`); };
const browser = await chromium.launch();
const errs = [];
const open = async (page) => {
  page.on("pageerror", (e) => errs.push(String(e)));
  await page.goto(`${BASE}/#/clusters`);
  await page.waitForTimeout(1500);
  await page.getByRole("button", { name: "Design steps" }).first().click();
  await page.waitForSelector("[data-testid=cluster-canvas] .react-flow__node");
  await page.waitForTimeout(900);
  await page.getByRole("button", { name: "Dry run" }).click();
  await page.waitForSelector("[data-testid=cluster-dry-run] ol li");
  await page.waitForTimeout(300);
};
const page = await browser.newPage({ viewport: { width: 1400, height: 1000 } });
await open(page);
const panel = page.locator("[data-testid=cluster-dry-run]");
const items = await panel.locator("ol > li").allInnerTexts();
check(`five steps in order (${items.map((x) => x.split("\n")[0]).join(" > ")})`, items.length === 5 && /Planner/.test(items[0]) && /Approval gate/.test(items[4]));
const text = await panel.innerText();
check("checks step names the sample command", text.includes("python -m pytest -q"));
check("role steps explain the model choice", (text.match(/Why this model/g) || []).length === 3);
check("says nothing was called or written", text.includes("no model was called"));
await panel.scrollIntoViewIfNeeded();
await page.screenshot({ path: `${out}/dry-run.png` });
// A design with errors cannot be dry-run.
await page.getByRole("tab", { name: "Form" }).click();
await page.waitForSelector("[data-testid=cluster-form]");
const rows = page.locator("[data-testid=cluster-form] table").first().locator("tbody tr");
for (let i = 0; i < (await rows.count()); i++) {
  if ((await rows.nth(i).innerText()).startsWith("Checks")) { await rows.nth(i).getByRole("button", { name: /Remove/ }).click(); break; }
}
await page.waitForTimeout(1200);
check("dry run disabled while the design has errors", await page.getByRole("button", { name: "Dry run" }).isDisabled());
check("page had no script errors", errs.length === 0);
if (errs.length) console.log(errs.join("\n"));
for (const theme of ["dark", "light"]) {
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 1000 }, bypassCSP: true });
  await ctx.addInitScript((t) => localStorage.setItem("tandemforge.appearance", JSON.stringify({ theme: t })), theme);
  const p = await ctx.newPage();
  await open(p);
  await p.addScriptTag({ content: AXE });
  const v = await p.evaluate(async () => (await axe.run(document.querySelector("[data-testid=cluster-designer]"), { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map((x) => `${x.id}(${x.nodes.length}):${x.nodes[0].target}`));
  check(`WCAG A/AA scan of the designer with the dry run open, ${theme}: ${v.join(",") || "0 problems"}`, v.length === 0);
  await ctx.close();
}
await browser.close();
const failed = results.filter((r) => !r.ok).length;
console.log(`${results.length - failed}/${results.length} passed`);
process.exit(failed ? 1 : 0);
