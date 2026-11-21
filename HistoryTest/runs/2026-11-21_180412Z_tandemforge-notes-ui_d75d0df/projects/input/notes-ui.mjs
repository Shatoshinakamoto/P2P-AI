// Browser click-through of the Project notes panel (R3) on a demo backend at 127.0.0.1:8799.
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const BASE = "http://127.0.0.1:8799";
const out = process.argv[2] || ".";
let pass = 0, fail = 0;
const check = (ok, name) => { (ok ? pass++ : fail++); console.log(`${ok ? "PASS" : "FAIL"} ${name}`); };

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 1600 } });
const errors = [];
page.on("console", (m) => { if (m.type() === "error") errors.push(m.text()); });
page.on("pageerror", (e) => errors.push(String(e)));
// The app uses a HashRouter.
await page.goto(`${BASE}/#/projects/proj-1`);
const panel = page.locator("section, div").filter({ has: page.getByRole("heading", { name: "Project notes" }) }).last();
await page.getByRole("heading", { name: "Project notes" }).waitFor({ timeout: 15000 });
check(await page.getByText("No notes yet").waitFor({ timeout: 8000 }).then(() => true, () => false), "empty state shown");

await page.getByPlaceholder("New note").fill("We use pnpm, not npm.");
await page.getByRole("button", { name: "Add note" }).click();
await page.locator("li p", { hasText: "We use pnpm, not npm." }).waitFor();
console.log("draft after add:", JSON.stringify(await page.getByPlaceholder("New note").inputValue()));
check(true, "note added and listed");
await page.waitForTimeout(300);
await page.getByPlaceholder("New note").fill("<img src=x onerror=alert(1)> stays text");
await page.getByRole("button", { name: "Add note" }).click();
await page.locator("li p", { hasText: "stays text" }).waitFor();
check((await page.locator("img[src='x']").count()) === 0, "markup in a note is shown as text (XSS)");

await page.getByRole("button", { name: "Edit note" }).last().click();
const editBox = page.getByRole("textbox", { name: "Edit note" });
await editBox.fill("We use pnpm 9, not npm.");
await page.locator("li").filter({ has: editBox }).getByRole("button", { name: "Save" }).click();
await page.locator("li p", { hasText: "We use pnpm 9, not npm." }).waitFor();
check(true, "note edited");

const box = page.locator("li").filter({ has: page.locator("p", { hasText: "We use pnpm 9" }) }).getByRole("checkbox", { name: "Use in prompts" });
await box.uncheck();
await page.waitForTimeout(500);
await page.getByText("Not used in prompts").first().waitFor();
const api = await (await page.request.get(`${BASE}/api/projects/proj-1/notes`)).json();
check(api.notes.some((n) => n.content === "We use pnpm 9, not npm." && n.use_in_prompts === false), "prompt switch saved");

const dl = await page.request.get(`${BASE}/api/projects/proj-1/notes/export?format=markdown`);
check(dl.ok() && (await dl.text()).includes("We use pnpm 9"), "markdown export");
await page.screenshot({ path: `${out}/notes-panel.png`, fullPage: false, clip: await page.getByRole("heading", { name: "Project notes" }).evaluate((h) => { const r = h.closest("section,div.rounded-2xl,div")?.parentElement?.getBoundingClientRect() || h.getBoundingClientRect(); return { x: 0, y: Math.max(0, r.y - 20 + window.scrollY), width: 1280, height: 700 }; }) }).catch(() => page.screenshot({ path: `${out}/notes-panel.png` }));

await page.getByRole("button", { name: "Delete note" }).first().click();
await page.waitForTimeout(500);
await page.getByRole("button", { name: "Delete all notes" }).first().click();
check(await page.getByRole("alertdialog").isVisible(), "delete-all asks first");
await page.getByRole("alertdialog").getByRole("button", { name: "Delete all notes" }).click();
await page.getByText("No notes yet").waitFor();
check(true, "delete one and delete all");
check(errors.length === 0, `no console errors (${errors.join(" | ").slice(0, 200)})`);
void panel;
await browser.close();
console.log(`${pass} passed, ${fail} failed`);
process.exit(fail ? 1 : 0);
