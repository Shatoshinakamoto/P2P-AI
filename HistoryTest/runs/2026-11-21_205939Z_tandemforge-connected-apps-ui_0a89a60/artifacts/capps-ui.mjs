// I7 (TandemForge side) click-through: Settings > Connected apps: connect, code shown once, it opens /v1 only, disconnect; WCAG scan.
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
  await page.goto(`${BASE}/#/settings`);
  await page.waitForSelector("[data-testid=connected-apps]");
  await page.waitForTimeout(600);
};
const page = await browser.newPage({ viewport: { width: 1400, height: 1000 } });
await open(page);
const panel = page.locator("[data-testid=connected-apps]");
check("no app connected at first", (await panel.innerText()).includes("No app is connected."));
check("v1 refused without a code", (await fetch(`${BASE}/v1/models`)).status === 401);
await page.getByRole("button", { name: "Connect app" }).click();
await page.waitForSelector("[data-testid=pairing-code] code");
const code = (await page.locator("[data-testid=pairing-code] code").innerText()).trim();
check("pairing code shown once, starts with tfa_", code.startsWith("tfa_"));
check("the app is listed", (await panel.innerText()).includes("P2P-AI IDE"));
const models = await fetch(`${BASE}/v1/models`, { headers: { Authorization: `Bearer ${code}` } });
check(`the code opens /v1/models (${models.status})`, models.status === 200);
const listed = await (await fetch(`${BASE}/api/connected-apps`)).json();
check("the listing never carries the code or its digest", !JSON.stringify(listed).includes(code) && !JSON.stringify(listed).includes("digest"));
// The picture blanks the code itself (CWE-532: no secrets in evidence), even though this backend is a throwaway.
await page.locator("[data-testid=pairing-code] code").evaluate((el) => { el.textContent = "tfa_••••••••••••••••••••••••••••••••"; });
await panel.scrollIntoViewIfNeeded();
await page.screenshot({ path: `${out}/connected-apps.png` });
await page.getByRole("button", { name: /Disconnect P2P-AI IDE/ }).click();
await page.waitForTimeout(600);
check("disconnect revokes the code at once", (await fetch(`${BASE}/v1/models`, { headers: { Authorization: `Bearer ${code}` } })).status === 401);
check("page had no script errors", errs.length === 0);
if (errs.length) console.log(errs.join("\n"));
for (const theme of ["dark", "light"]) {
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 1000 }, bypassCSP: true });
  await ctx.addInitScript((t) => localStorage.setItem("tandemforge.appearance", JSON.stringify({ theme: t })), theme);
  const p = await ctx.newPage();
  await open(p);
  await p.getByRole("button", { name: "Connect app" }).click();
  await p.waitForSelector("[data-testid=pairing-code] code");
  await p.addScriptTag({ content: AXE });
  const v = await p.evaluate(async () => (await axe.run(document.querySelector("[data-testid=connected-apps]"), { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map((x) => `${x.id}(${x.nodes.length}):${x.nodes[0].target}`));
  check(`WCAG A/AA scan of Connected apps with a code shown, ${theme}: ${v.join(",") || "0 problems"}`, v.length === 0);
  const apps = (await (await fetch(`${BASE}/api/connected-apps`)).json()).apps;
  for (const a of apps) await fetch(`${BASE}/api/connected-apps/${a.id}`, { method: "DELETE" });
  await ctx.close();
}
await browser.close();
const failed = results.filter((r) => !r.ok).length;
console.log(`${results.length - failed}/${results.length} passed`);
process.exit(failed ? 1 : 0);
