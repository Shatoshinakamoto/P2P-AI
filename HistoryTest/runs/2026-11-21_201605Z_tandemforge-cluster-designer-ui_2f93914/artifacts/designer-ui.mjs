// R1a click-through: open the cluster designer, check canvas, boundary, form view, validation, save; axe in both themes.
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
  page.on("console", (m) => { if (m.type() === "error") errs.push(m.text()); });
  await page.goto(`${BASE}/#/clusters`);
  await page.waitForTimeout(1500);
  await page.getByRole("button", { name: "Design steps" }).first().click();
  await page.waitForSelector("[data-testid=cluster-canvas] .react-flow__node");
  await page.waitForTimeout(900);
};
const page = await browser.newPage({ viewport: { width: 1400, height: 1000 } });
await open(page);
const nodes = await page.locator(".react-flow__node").count();
check(`canvas shows 5 steps + project boundary (${nodes} nodes)`, nodes === 6);
check("boundary names the project", (await page.locator("[data-testid=cluster-canvas]").innerText()).includes("TandemForge"));
check("default design has no errors (seed cluster warns about 4 coders)", (await page.locator("[data-testid=cluster-designer] li").allInnerTexts()).every((x) => !x.startsWith("Error")));
check("save disabled before a change", await page.getByRole("button", { name: /Save design/ }).isDisabled());
await page.locator("[data-testid=cluster-designer]").scrollIntoViewIfNeeded();
await page.screenshot({ path: `${out}/designer-canvas.png`, fullPage: false });
await page.getByRole("tab", { name: "Form" }).click();
await page.waitForSelector("[data-testid=cluster-form]");
// Remove the Checks step: an error must appear and Save stay disabled.
const rows = page.locator("[data-testid=cluster-form] table").first().locator("tbody tr");
const n = await rows.count();
let removed = false;
for (let i = 0; i < n; i++) {
  if ((await rows.nth(i).innerText()).startsWith("Checks")) { await rows.nth(i).getByRole("button", { name: /Remove/ }).click(); removed = true; break; }
}
check("checks step removed in form view", removed);
await page.waitForTimeout(1200);
const fText = await page.locator("[data-testid=cluster-designer]").innerText();
check("validation reports a missing checks step", /check/i.test(fText) && (await page.getByText("Error", { exact: false }).count()) > 0);
check("save disabled while errors exist", await page.getByRole("button", { name: /Save design/ }).isDisabled());
await page.screenshot({ path: `${out}/designer-form-error.png` });
// Re-add Checks and link coder/reviewer -> checks -> gate.
await page.locator("select[id^=cd-add-]").selectOption("checks");
await page.getByRole("button", { name: "Add step" }).click();
await page.waitForTimeout(300);
const linkFrom = page.locator("#cd-link-from");
const opts = await linkFrom.locator("option").allTextContents();
console.log("link options:", opts.join(" | "));
for (const [a, b] of [["reviewer", "checks"], ["checks", "gate"]]) {
  await page.locator("#cd-link-from").selectOption(a);
  await page.locator("#cd-link-to").selectOption(b);
  await page.getByRole("button", { name: "Add link" }).click();
  await page.waitForTimeout(200);
}
// Label the planner step.
await page.getByRole("textbox", { name: "Label for planner" }).fill("Plan the work");
await page.waitForTimeout(1200);
const errLines = (await page.locator("[data-testid=cluster-designer] li").allInnerTexts()).filter((x) => x.startsWith("Error"));
check(`re-linked design has no errors (${errLines.join(" / ") || "none"})`, errLines.length === 0);
const saveBtn = page.getByRole("button", { name: /Save design/ });
check("save enabled once the design is valid", !(await saveBtn.isDisabled()));
await saveBtn.click();
await page.waitForTimeout(1200);
const g0 = await (await fetch(`${BASE}/api/clusters/cluster-1/graph`)).json();
const planner = g0.graph.nodes.find((x) => x.kind === "planner");
check("saved design is stored (planner label, checks->gate link)", planner?.label === "Plan the work" && g0.graph.edges.some((e) => e.from === "checks" && e.to === "gate"));
check("save disabled again after saving", await saveBtn.isDisabled());
await page.screenshot({ path: `${out}/designer-form-saved.png` });
await page.getByRole("tab", { name: "Canvas" }).click();
await page.waitForTimeout(800);
await page.locator("[data-testid=cluster-designer]").scrollIntoViewIfNeeded();
await page.screenshot({ path: `${out}/designer-canvas-after.png` });
// Change the label of the planner step and save through the API-backed button once valid.
const after = await page.locator("[data-testid=cluster-designer]").innerText();
console.log("after re-add findings snippet:", after.split("\n").filter((l) => /Error|Warning|good/i.test(l)).slice(0, 5).join(" / "));
check("page had no script errors", errs.filter((e) => !/favicon|401|404/.test(e)).length === 0);
if (errs.length) console.log(errs.join("\n"));
for (const theme of ["dark", "light"]) {
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 1000 }, bypassCSP: true });
  await ctx.addInitScript((t) => localStorage.setItem("tandemforge.appearance", JSON.stringify({ theme: t })), theme);
  for (const view of ["Canvas", "Form"]) {
    const p = await ctx.newPage();
    await open(p);
    if (view === "Form") { await p.getByRole("tab", { name: "Form" }).click(); await p.waitForTimeout(400); }
    await p.addScriptTag({ content: AXE });
    const v = await p.evaluate(async () => (await axe.run(document.querySelector("[data-testid=cluster-designer]"), { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map((x) => `${x.id}(${x.nodes.length}):${x.nodes[0].target}`));
    check(`WCAG A/AA scan of the designer ${view}, ${theme}: ${v.join(",") || "0 problems"}`, v.length === 0);
    if (theme === "light" && view === "Canvas") { await p.locator("[data-testid=cluster-designer]").scrollIntoViewIfNeeded(); await p.screenshot({ path: `${out}/designer-canvas-light.png` }); }
    await p.close();
  }
  await ctx.close();
}
await browser.close();
const failed = results.filter((r) => !r.ok).length;
console.log(`${results.length - failed}/${results.length} passed`);
process.exit(failed ? 1 : 0);
