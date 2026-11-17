#!/usr/bin/env node
/**
 * Browser click-through of TandemForge's "Run on a P2P-AI gateway" panel (ADR-028 client side, phase C4 follow-up).
 *
 * Purpose: started by scripts/tandemforge_gateway_mission_e2e.py --ui once the real gateway, node and sandbox
 * runner are up. It drives TandemForge's own built UI (served by its backend) in Chromium the way an owner would:
 * open the mission, pick the gateway, load its models, run the next step, see the edits proposed for review,
 * then start another step and press Stop.
 *
 * Usage (internal): node tandemforge_gateway_mission_ui.mjs CONFIG.json
 *   CONFIG.json (0600, written by the Python script): {tf, token_file, gateway, key_file, root, model, slow_flag,
 *   shots}. Output: PASS:/FAIL: lines, then one JSON line {"passed": N, "failed": M}. Exit 0 / 1 / 2 (setup).
 *
 * Trust boundary: only loopback URLs chosen by the parent script. The per-launch TandemForge token and the
 * gateway key are read from owner-only files, never from argv (CWE-214) and never printed (CWE-532).
 *
 * Security: the token goes in a SameSite=Strict, HttpOnly cookie on 127.0.0.1 only, as the desktop shell does;
 * no page script is injected; screenshots show the throw-away project only.
 *
 * Dependencies: Playwright (preinstalled Chromium; resolved like apps/desktop/scripts/smoke.mjs), Node.js 22+.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";

const cfg = JSON.parse(readFileSync(process.argv[2], "utf8"));
const token = readFileSync(cfg.token_file, "utf8").trim();
const key = readFileSync(cfg.key_file, "utf8").trim();
let passed = 0;
let failed = 0;

/** Record one check; details are short and never hold a key or token. */
function check(ok, what, detail = "") {
  if (ok) passed++;
  else failed++;
  console.log(`${ok ? "PASS" : "FAIL"}: ${what}${detail ? ` (${String(detail).slice(0, 300)})` : ""}`);
  return ok;
}

let chromium;
try {
  chromium = createRequire(import.meta.url)("playwright").chromium;
} catch {
  console.error("Playwright was not found (npm i -g playwright)");
  process.exit(2);
}

const browser = await chromium.launch();
let current = null; // the page, for a screenshot when a step fails
let step = "set-up";
const shot = async (page, name) => {
  if (cfg.shots) await page.screenshot({ path: path.join(cfg.shots, name), fullPage: true });
};

try {
  const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
  // SECURITY: the token as the desktop shell hands it to its webview (cookie, loopback host only).
  await context.addCookies([{ name: "tandemforge_token", value: token, domain: "127.0.0.1", path: "/",
    httpOnly: true, sameSite: "Strict" }]);
  const api = async (method, p, body) => {
    const r = await context.request.fetch(cfg.tf + p, { method, data: body, headers: { "x-tandemforge-token": token } });
    const text = await r.text();
    let json = {};
    try { json = JSON.parse(text); } catch { /* not JSON */ }
    return { status: r.status(), json, text };
  };

  // Set-up through the same API the app uses (the gateway pages are covered by other tests).
  const unauth = await (await browser.newContext()).request.get(cfg.tf + "/api/projects");
  check(unauth.status() === 401, "the backend refuses API calls without the per-launch token", unauth.status());
  const proj = await api("POST", "/api/projects", { name: "gateway-ui", canonical_path: cfg.root });
  const pid = proj.json.id;
  check(proj.status === 200 && pid, "project added", proj.status);
  const conn = await api("POST", "/api/p2pai/connections", { source: "local", name: "UI gateway", url: cfg.gateway, trust: "mine" });
  const cid = conn.json.id || conn.json.connection?.id;
  check(conn.status === 200 && cid, "gateway connection added (trust: mine)", conn.text.slice(0, 200));
  check((await api("PUT", `/api/p2pai/connections/${cid}/key`, { key })).status === 200, "key saved (write-only)");
  check((await api("PATCH", `/api/p2pai/connections/${cid}`, { consent: true })).status === 200, "consent given");
  const mission = await api("POST", "/api/autopilot/missions", {
    project_id: pid, goal: "Fix add() so test_app passes.", model: cfg.model, use_branch: false,
    acceptance: [{ id: "tests", kind: "command", argv: ["python3", "-m", "unittest", "-q"] }],
    scope: { summary: "Fix add()", plan: ["Fix add() in src/app.py"], files: ["src/app.py"] },
  });
  const mid = mission.json.mission_id;
  check(mission.status === 200 && mid, "mission created", mission.text.slice(0, 200));

  const page = await context.newPage();
  current = page;
  const errors = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  const openMission = async () => {
    step = "open the mission";
    // The backend serves the built UI without a deep-link fallback, so start at "/" and use the sidebar.
    await page.goto(cfg.tf + "/");
    await page.getByRole("link", { name: "Auto Pilot" }).first().click();
    await page.getByRole("button", { name: /^Missions/ }).click();
    await page.getByRole("row").filter({ hasText: "Fix add()" }).first().getByRole("button", { name: "Open" }).click();
    await page.getByText("Run on a P2P-AI gateway").waitFor({ timeout: 20000 });
  };

  // 1. This computer only: the panel offers no gateway.
  await openMission();
  check(await page.getByText("No gateway connection this project may use").isVisible(),
    "with the project on 'this computer only' the panel offers no gateway");
  await shot(page, "01-local-only.png");

  // 2. My gateways: preview, models, run, review.
  check((await api("PUT", `/api/projects/${pid}/settings`, { network: "mine" })).status === 200, "project set to my gateways");
  await openMission();
  const preview = page.getByText(/Files sent: 3 \(.*\) from git's tracked files\. Files left out: 1\./);
  check(await preview.isVisible().catch(() => false), "the preview says 3 tracked files are sent",
    await page.getByText(/Files sent:/).textContent().catch(() => ""));
  check(!(await page.getByText("This is a public gateway").isVisible()), "no public-gateway warning for my own gateway");
  await page.getByText("Show what is left out").click();
  check(await page.getByText(".env", { exact: true }).isVisible(), "the left-out list names .env");
  step = "load models";
  await page.getByRole("button", { name: "Load models" }).click();
  const modelSelect = page.locator("select").filter({ has: page.locator(`option[value="${cfg.model}"]`) });
  await modelSelect.waitFor({ timeout: 15000 });
  check(true, "Load models filled the model list from the gateway");
  await shot(page, "02-ready.png");
  step = "run";
  await page.getByRole("button", { name: "Run next step on the gateway" }).click();
  await page.getByText(/Running on UI gateway/).waitFor({ timeout: 15000 });
  check(true, "the panel shows the step running on the gateway");
  await page.getByText(/Edits proposed below: 1\. Nothing is written until you apply them\./).waitFor({ timeout: 240000 });
  check(true, "the run finished and the panel says the edits wait for review");
  check(await page.getByText(/tests passed/).first().isVisible(), "the run summary says the tests passed on the node");
  check(await page.getByText("src/app.py").first().isVisible(), "the proposed edit for src/app.py is shown for review");
  const appNow = readFileSync(path.join(cfg.root, "src", "app.py"), "utf8");
  check(appNow.includes("a - b"), "nothing was written to the project before review");
  await shot(page, "03-done.png");

  // 3. Stop: the scripted model now waits, so the step stays running until Stop.
  step = "stop";
  writeFileSync(cfg.slow_flag, "1");
  await page.getByRole("button", { name: "Run next step on the gateway" }).click();
  const stopBtn = page.getByRole("button", { name: "Stop", exact: true });
  await stopBtn.waitFor({ timeout: 30000 });
  // Press Stop once the run exists on the gateway, so the check below covers cancelling it there.
  // (A Stop before that point is covered by TandemForge's unit tests: nothing is started, nothing to cancel.)
  for (let i = 0; i < 120; i++) {
    const o = await api("GET", `/api/autopilot/missions/${mid}/gateway`);
    if ((o.json.run?.events || []).some((e) => e.kind === "run")) break;
    await page.waitForTimeout(250);
  }
  await shot(page, "04-running.png");
  await stopBtn.click();
  await page.getByText("Stopped", { exact: true }).first().waitFor({ timeout: 30000 });
  check(true, "Stop ended the running step and the panel shows Stopped");
  const ov = await api("GET", `/api/autopilot/missions/${mid}/gateway`);
  check(ov.json.run?.state === "stopped" && ov.json.run.events.some((e) => e.kind === "stopped"),
    "the backend recorded the stop and the gateway cancel", JSON.stringify(ov.json.run?.events?.map((e) => e.kind)));
  // The run on the gateway itself was cancelled (asked with the gateway key, loopback only).
  const rid = [...(ov.json.run?.events || [])].reverse().find((e) => e.kind === "run" && e.run_id)?.run_id;
  let gwState = "";
  for (let i = 0; i < 20 && rid; i++) {
    const r = await context.request.get(`${cfg.gateway}/v1/agents/runs/${encodeURIComponent(rid)}`,
      { headers: { authorization: `Bearer ${key}` } });
    gwState = (await r.json().catch(() => ({}))).state || "";
    if (gwState && gwState !== "running" && gwState !== "queued") break;
    await page.waitForTimeout(500);
  }
  check(gwState === "cancelled", "the run is cancelled on the gateway too", gwState);
  await shot(page, "05-stopped.png");
  check(errors.length === 0, "no page errors", errors.join(" | "));
} catch (e) {
  check(false, "the click-through ran to the end", `${step}: ${String(e?.message || e).split("\n")[0]}`);
  if (current) await shot(current, "99-failed.png").catch(() => {});
} finally {
  await browser.close();
}
console.log(JSON.stringify({ passed, failed }));
process.exit(failed ? 1 : 0);
