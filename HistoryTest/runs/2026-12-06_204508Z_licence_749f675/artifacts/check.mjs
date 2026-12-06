// Focused browser check of the desktop LicencePanel's per-project store (built harness in /tmp/panelh/dist).
import { createServer } from "node:http";
import { readFileSync, existsSync, writeFileSync } from "node:fs";
import { join, extname } from "node:path";
import { createRequire } from "node:module";
const { chromium } = createRequire(import.meta.url)("playwright");
const dist = "/tmp/panelh/dist";
const srv = createServer((req, res) => {
  const p = new URL(req.url, "http://x").pathname;
  const f = join(dist, p === "/" ? "index.html" : p);
  if (!f.startsWith(dist) || !existsSync(f)) { res.writeHead(404); res.end(); return; }
  res.writeHead(200, { "content-type": { ".html": "text/html", ".js": "text/javascript" }[extname(f)] ?? "application/octet-stream" });
  res.end(readFileSync(f));
}).listen(0, "127.0.0.1");
await new Promise((r) => srv.once("listening", r));
const url = `http://127.0.0.1:${srv.address().port}/`;
const lic = "/tmp/panelh/check/LICENSE";
writeFileSync(lic, "MIT License\n\nPermission is hereby granted, free of charge, to any person obtaining a copy\n");
const browser = await chromium.launch();
const page = await browser.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(String(e)));
let pass = 0, fail = 0;
const ok = (c, m) => { if (c) { pass++; console.log("PASS", m); } else { fail++; console.log("FAIL", m); } };
await page.goto(url);
const name = page.getByLabel("Licence profile name");
const box = (id) => page.getByRole("checkbox", { name: new RegExp(`^${id} \\(`) });
await name.waitFor();
ok((await name.inputValue()) === "proj-a", "starts on proj-a");
ok(await box("mit").isChecked(), "default accepts mit");
await box("mit").uncheck();
await page.getByLabel("Pick project licence files").setInputFiles(lic);
await page.getByText("Project licence:").waitFor();
ok(await page.getByText(/Project licence:\s*mit/).isVisible(), "detection shows mit");
// Switch to a new project: defaults, no detected line, and proj-a is not overwritten.
await name.fill("proj-b");
await page.waitForTimeout(200);
ok(await box("mit").isChecked(), "proj-b starts from defaults (mit ticked)");
ok((await page.getByText("Last detected for this project").count()) === 0, "proj-b has no detected licence");
const stored = await page.evaluate(() => JSON.parse(localStorage.getItem("p2p-ai.licence-profile.proj-a") || "null"));
ok(stored && !stored.accepted.includes("mit") && stored.project_licence?.id === "mit", "proj-a record kept its own choices and licence");
// Back to proj-a: its choices and detected licence come back.
await name.fill("proj-a");
await page.waitForTimeout(200);
ok(!(await box("mit").isChecked()), "proj-a keeps mit unticked");
ok(await page.getByText(/Last detected for this project:\s*mit/).isVisible(), "proj-a shows its last detected licence");
const opts = await page.evaluate(() => [...document.querySelectorAll("#licence-profiles option")].map((o) => o.value));
ok(JSON.stringify(opts) === JSON.stringify(["proj-a"]), `only changed projects are saved (proj-b untouched): ${opts}`);
// Typing a name letter by letter saves nothing for the partial names.
await name.fill("");
await name.pressSequentially("proj-c", { delay: 20 });
await page.waitForTimeout(200);
await box("mit").uncheck();
await name.fill("proj-a");
await page.waitForTimeout(200);
const keys = await page.evaluate(() => Object.keys(localStorage).sort());
ok(JSON.stringify(keys) === JSON.stringify(["p2p-ai.licence-profile.proj-a", "p2p-ai.licence-profile.proj-c"]), `no partial-name records: ${keys}`);
// Reload: still there.
await page.reload();
await name.waitFor();
await page.waitForTimeout(200);
ok(!(await box("mit").isChecked()) && (await page.getByText(/Last detected for this project:\s*mit/).isVisible()), "survives a reload");
// A planted hostile record fails closed to defaults and shows as text only.
await page.evaluate(() => localStorage.setItem("p2p-ai.licence-profile.evil", JSON.stringify({ accepted: ["<img src=x onerror=alert(1)>"], project_licence: { id: "<b>x</b>" } })));
await name.fill("evil");
await page.waitForTimeout(200);
ok((await page.locator("img").count()) === 0 && (await page.getByText("Last detected for this project").count()) === 0, "planted record ignored (no markup, no licence)");
ok(errors.length === 0, `no page errors ${errors.join(";")}`);
await page.screenshot({ path: "/tmp/panelh/check/panel.png", fullPage: true });
await browser.close();
srv.close();
console.log(`passed ${pass} failed ${fail}`);
process.exit(fail ? 1 : 0);
