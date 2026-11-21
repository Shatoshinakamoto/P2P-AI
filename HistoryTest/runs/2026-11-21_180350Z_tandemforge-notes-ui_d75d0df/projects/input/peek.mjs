import { createRequire } from "node:module";
const { chromium } = createRequire(import.meta.url)("playwright");
const b = await chromium.launch(); const p = await b.newPage({ viewport: { width: 1280, height: 1600 } });
await p.goto("http://127.0.0.1:8799/"); await p.waitForLoadState("networkidle"); await p.evaluate(() => { history.pushState({}, "", "/projects/proj-1"); dispatchEvent(new PopStateEvent("popstate")); }); await p.waitForTimeout(4000);
await p.screenshot({ path: "peek.png", fullPage: true });
console.log((await p.locator("body").innerText()).slice(0, 1500)); await b.close();
