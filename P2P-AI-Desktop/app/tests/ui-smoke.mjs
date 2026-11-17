/**
 * ui-smoke.mjs -- drives the built React view (dist/) in headless Chromium against a mocked Tauri IPC layer, under
 * the app's real Content-Security-Policy, and saves light and dark screenshots.
 *
 * Purpose: the cloud container cannot build the Tauri window (no webkit2gtk), so this checks the view itself: every
 * page renders, the R1 and R2 flows call the right Rust commands with the right arguments, confirmations default to Cancel,
 * the live log streams, and nothing breaks the CSP (no inline style or script elements, no remote requests).
 * Run: npm run build && node tests/ui-smoke.mjs [screenshot folder]   (needs Playwright with Chromium installed)
 * Trust boundary: test only; the mock answers with fixed sample data. Nothing here ships in the app.
 * Security exercised: CSP `style-src 'self'` and `script-src 'self'` (ASVS V14.4); text rendering of hostile node
 * names (CWE-79); Cancel as the default answer for approve and delete (NIST AC-3); the token never reaching the page.
 * Dependencies: playwright (preinstalled in the build image; not an app dependency), node:http, node:fs.
 */
import { createServer } from "node:http";
import { readFileSync, existsSync, mkdirSync } from "node:fs";
import { join, extname, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

// Playwright is found the way require() finds it (NODE_PATH or a local install), so it never becomes an app dependency.
const { chromium } = createRequire(import.meta.url)("playwright");

const here = dirname(fileURLToPath(import.meta.url));
const dist = join(here, "..", "dist");
const shots = process.argv[2] ?? join(here, "..", "ui-smoke-shots");
mkdirSync(shots, { recursive: true });
const conf = JSON.parse(readFileSync(join(here, "..", "src-tauri", "tauri.conf.json"), "utf8"));
const csp = conf.app.security.csp;
const options = readFileSync(join(here, "..", "..", "..", "deploy", "volunteer", "options.json"), "utf8");

const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".png": "image/png" };
const server = createServer((req, res) => {
  const path = new URL(req.url, "http://x").pathname;
  const file = join(dist, path === "/" ? "index.html" : path);
  // SECURITY (test server): only files under dist/ are served.
  if (!file.startsWith(dist) || !existsSync(file)) { res.writeHead(404); res.end(); return; }
  res.writeHead(200, { "content-type": types[extname(file)] ?? "application/octet-stream", "content-security-policy": csp });
  res.end(readFileSync(file));
});
await new Promise((r) => server.listen(0, "127.0.0.1", r));
const base = `http://127.0.0.1:${server.address().port}/`;

/** The mocked Rust core: records every call and answers with sample data. Runs in the page before the app. */
function mock(optionsText) {
  const calls = [];
  const callbacks = new Map();
  let next = 1;
  const state = {
    nodes: [
      { peer_id: "p-9f21c0", node_name: "blue-falcon", routed: true, approved: true, claimed: { vram_gb: 24, ram_gb: 64, cpu_cores: 16 }, models: ["qwen2.5:7b"], last_seen_s: 2 },
      { peer_id: "p-c3d812", node_name: "<img src=x onerror=alert(1)>", routed: false, approved: false, claimed: { vram_gb: 16, ram_gb: 32, cpu_cores: 12 }, models: [], last_seen_s: 9 },
    ],
    keys: [
      { id: "k-admin", name: "admin", role: "admin", monthly_cap: null, min_trust: "private", total_tokens: 0, requests: 0 },
      { id: "k-team-01", name: "alice", role: "user", monthly_cap: 5000000, min_trust: "trusted", total_tokens: 1240, requests: 3 },
    ],
  };
  window.__calls = calls;
  window.__TAURI_INTERNALS__ = {
    transformCallback(fn) { const id = next++; callbacks.set(id, fn); return id; },
    unregisterCallback(id) { callbacks.delete(id); },
    convertFileSrc: (p) => p,
    async invoke(cmd, args) {
      calls.push({ cmd, args: JSON.parse(JSON.stringify(args ?? {}, (k, v) => (k === "onLine" ? "channel" : v))) });
      switch (cmd) {
        case "check_host": return { docker: "29.9.2", ollama: "0.40.16" };
        case "load_options": return optionsText;
        case "current_setup": return null;
        case "preview_command": return ["--role", args.request.role, "--web", "docs"];
        case "import_join": return { "gateway-url": "https://gw.example.org:8090", pin: "ab".repeat(32) };
        case "run_setup": {
          const cb = callbacks.get(args.onLine.id);
          ["Checking Docker", "Writing .env", "Setup finished."].forEach((message, index) => cb({ index, message }));
          return { code: 0, output: "Setup finished. Press Start." };
        }
        case "status": return { code: 0, output: "" };
        case "compose": {
          const cb = callbacks.get(args.onLine.id);
          ["Pulling gateway", "Container p2p-volunteer-gateway-1 Healthy"].forEach((message, index) => cb({ index, message }));
          return { code: 0, output: `${args.action} done` };
        }
        case "containers": return [
          { service: "gateway", state: "running", status: "Up 5 minutes (healthy)", health: "healthy", image: "p2p/gateway:1" },
          { service: "node-go", state: "exited", status: "Exited (1) 2 minutes ago", health: "", image: "p2p/node-go:1" },
        ];
        case "container_logs": return `2026-11-16T22:00:01Z ${args.service} listening on :8080\n2026-11-16T22:00:05Z error: upstream answered 429\n2026-11-16T22:00:09Z <script>alert(1)</script> ok`;
        case "gateway_overview": return {
          version: "1.9.0", routing_mode: "auto", uptime_s: 7260, replica_only: true,
          nodes: [{ name: "blue-falcon", kind: "gpu", trust: "trusted", online: true, inflight: 1, models: ["qwen2.5:7b"], last_seen_s: 2 },
                  { name: "<b>bold</b>", kind: "cpu", trust: "public", online: false, inflight: 0, models: [], last_seen_s: 900 }],
          hours: Array.from({ length: 24 }, (_, i) => ({ start: 1794800000 + i * 3600, tokens: i % 5 === 0 ? 0 : (i * 731) % 9000, requests: i % 7 })),
          top_keys: [{ key_id: "k0123456789", tokens: 52000 }],
        };
        case "gateway_jobs": return { running: 1, replica_only: true, jobs: [
          { id: "job-01", state: "running", stage: "generating", progress: 0.42, eta_s: 12, tier: "gpu", model: "qwen2.5:7b", trust: "trusted", owner_key_id: "k0123456789", age_s: 8 },
          { id: "job-00", state: "done", stage: "done", progress: 1, eta_s: 0, tier: "cpu", model: "qwen2.5:3b", trust: "public", owner_key_id: "k0123456789", age_s: 300 },
        ] };
        case "gateway_tools": return { since: 1794800000, calls: 7, tool_errors: 1, refused: 2, tools: [
          { tool: "fs_write", toolkit: "workspace", kind: "write", calls: 4, ok: 2, tool_errors: 1, refused: 1, approved: 1, rejected: 1, expired: 0, avg_ms: 14, max_ms: 40, last_at: 1794850000 },
          { tool: "run_<i>cmd</i>", toolkit: "exec", kind: "exec", calls: 3, ok: 2, tool_errors: 0, refused: 1, approved: 0, rejected: 0, expired: 1, avg_ms: 900, max_ms: 2000, last_at: 1794850100 },
        ], recent: [{ at: 1794850100, tool: "run_<i>cmd</i>", outcome: "refused", ms: 1, source: "agent" }, { at: 1794850000, tool: "fs_write", outcome: "ok", ms: 12, source: "editor" }] };
        case "gateway_models": return { enabled: true, auto_provision: false, allowed_sources: ["ollama"],
          models: [{ name: "qwen2.5:7b", digest: "sha256:" + "ab".repeat(32), source: "ollama", auto_provision: true, vram_gb: 6 }],
          provisioning: [{ peer_id: "p-9f21c0", model: "qwen2.5:7b" }] };
        case "gateway_audit": return { replica_only: true, events: [
          { at: 1794850000, kind: "change", method: "POST", path: "/v1/admin/nodes/approve", key_id: "admin-root", ip: "127.0.0.1", status: 200, subject: "", replica: "" },
          { at: 1794850100, kind: "denied", method: "GET", path: "/v1/admin/keys<img src=x>", key_id: "", ip: "203.0.113.9", status: 401, subject: "", replica: "" },
        ] };
        case "issue_join": return { gateway_id: "volunteer-gw", gateway_url: "https://gw.example.org:8090", expires: "2026-11-17T16:00:00Z", path: args.path };
        case "nodes": return { approval_required: true, nodes: state.nodes };
        case "set_approval": state.nodes = state.nodes.map((n) => n.peer_id === args.peerId ? { ...n, approved: args.approve } : n); return null;
        case "keys": return state.keys;
        case "create_key": { const k = { id: "k-team-02", name: args.name, role: "user", monthly_cap: args.cap, min_trust: args.trust || "public", total_tokens: 0, requests: 0 }; state.keys = [...state.keys, k]; return k; }
        case "update_key": state.keys = state.keys.map((k) => k.id === args.id ? { ...k, monthly_cap: args.cap, min_trust: args.trust || "trusted" } : k); return null;
        case "delete_key": state.keys = state.keys.filter((k) => k.id !== args.id); return null;
        default: throw new Error(`unknown command ${cmd}`);
      }
    },
  };
}

const browser = await chromium.launch();
const results = [];
const check = async (name, fn) => {
  try { await fn(); results.push(["pass", name]); } catch (e) { results.push(["FAIL", `${name}: ${e.message.split("\n")[0]}`]); }
};

for (const scheme of ["light", "dark"]) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 }, colorScheme: scheme, deviceScaleFactor: 1 });
  const page = await ctx.newPage();
  const violations = [];
  const errors = [];
  const remote = [];
  page.on("console", (m) => { if (m.type() === "error") errors.push(m.text()); });
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("request", (r) => { if (!r.url().startsWith(base)) remote.push(r.url()); });
  await page.addInitScript(mock, options);
  await page.addInitScript(() => document.addEventListener("securitypolicyviolation", (e) => (window.__csp ??= []).push(`${e.violatedDirective} ${e.blockedURI}`)));
  await page.goto(base);
  const calls = () => page.evaluate(() => window.__calls);
  const notice = () => page.locator('[role="status"], [role="alert"]').first().innerText();

  await check(`${scheme}: opens on Setup with the host line`, async () => {
    await page.getByRole("heading", { level: 1, name: "Setup" }).waitFor();
    await page.getByText("Docker 29.9.2 is running.").waitFor();
  });
  await check(`${scheme}: Open loads the options list and draws the groups`, async () => {
    await page.getByPlaceholder("the deploy/volunteer folder of a release").fill("D:\\P2P-AI\\deploy\\volunteer");
    await page.getByRole("button", { name: "Open" }).click();
    await page.getByText("Options loaded.").waitFor();
    await page.getByText("Models and Ollama").waitFor();
    assert.ok((await calls()).some((c) => c.cmd === "load_options" && c.args.dir === "D:\\P2P-AI\\deploy\\volunteer"));
  });
  if (scheme === "light") await page.screenshot({ path: join(shots, "setup-light.png"), fullPage: true });

  await check(`${scheme}: an option that opens something asks twice; Cancel stops Show command`, async () => {
    await page.getByLabel("Internet tools").selectOption("docs");
    await page.getByText("Opens:").first().waitFor();
    const before = (await calls()).length;
    await page.getByRole("button", { name: "Show command" }).click();
    await page.getByRole("heading", { name: "This choice opens something" }).waitFor();
    await page.getByRole("button", { name: "Cancel" }).click();
    assert.equal((await calls()).length, before, "no command after Cancel");
    await page.getByRole("button", { name: "Show command" }).click();
    await page.getByRole("button", { name: "Continue" }).click();
    await page.getByRole("button", { name: "Yes, open it" }).click();
    await page.getByText("setup.sh --role both --web docs").waitFor();
    const req = (await calls()).find((c) => c.cmd === "preview_command").args.request;
    assert.deepEqual(req.confirmed, ["web"]);
    assert.equal(req.values.web, "docs");
  });
  await check(`${scheme}: Set up streams the live log and shows the result`, async () => {
    await page.getByRole("button", { name: "Set up" }).click();
    await page.getByText("Setup finished. Press Start.").waitFor();
  });
  await check(`${scheme}: Start streams Docker's lines into the live log (R2)`, async () => {
    await page.getByRole("main").getByRole("button", { name: "Start" }).last().click();
    await page.getByText("start done").waitFor();
    const c = (await calls()).filter((x) => x.cmd === "compose").at(-1);
    assert.equal(c.args.action, "start");
    assert.equal(c.args.onLine, "channel", "Start uses the streaming channel");
  });
  await check(`${scheme}: Status with nothing running says so`, async () => {
    await page.getByRole("button", { name: "Status", exact: true }).click();
    await page.getByText("Nothing of this setup is running yet.").waitFor();
  });
  await check(`${scheme}: role Node shows Join and hides the gateway pages`, async () => {
    await page.getByRole("radio", { name: "Node" }).click();
    await page.getByRole("heading", { name: "Join a gateway" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Nodes and join files" }).count(), 0);
    await page.getByPlaceholder("full path of the join file from your gateway").fill("C:\\Users\\v\\gw.p2pjoin");
    await page.getByRole("button", { name: "Import" }).click();
    assert.match(await notice(), /Join file imported/);
    assert.ok(!JSON.stringify(await calls()).includes("token-secret"), "no token in the page");
  });
  await check(`${scheme}: Gateway: join file, nodes with confirm, hostile name as text`, async () => {
    await page.getByRole("radio", { name: "Gateway" }).click();
    await page.getByRole("button", { name: "Nodes and join files" }).click();
    await page.getByPlaceholder("full path of the new join file").fill("C:\\Users\\op\\alice.p2pjoin");
    await page.getByRole("button", { name: "Write join file" }).click();
    assert.match(await notice(), /valid until 2026-11-17T16:00:00Z/);
    await page.getByRole("button", { name: "Refresh" }).click();
    await page.getByText("<img src=x onerror=alert(1)>").waitFor(); // rendered as text (CWE-79)
    assert.equal(await page.locator("img").count(), 0);
    await page.getByRole("button", { name: "Approve" }).click();
    await page.getByRole("button", { name: "Cancel" }).click();
    assert.ok(!(await calls()).some((c) => c.cmd === "set_approval"), "Cancel approves nothing");
    await page.getByRole("button", { name: "Approve" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
    await page.getByText("approved.").waitFor();
  });
  if (scheme === "light") await page.screenshot({ path: join(shots, "nodes-light.png"), fullPage: true });
  else await page.screenshot({ path: join(shots, "nodes-dark.png"), fullPage: true });
  await check(`${scheme}: API keys: bad cap refused, make, delete with confirm`, async () => {
    await page.getByRole("button", { name: "API keys for people" }).click();
    await page.getByLabel("Name").fill("carol");
    await page.getByLabel("Monthly tokens").fill("1e5");
    await page.getByRole("button", { name: "Make key" }).click();
    assert.match(await notice(), /whole number/);
    await page.getByLabel("Monthly tokens").fill("100000");
    await page.getByPlaceholder("full path of the new key file").fill("C:\\Users\\op\\carol.key");
    await page.getByRole("button", { name: "Make key" }).click();
    await page.getByRole("cell", { name: "carol" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Delete" }).count(), 2, "no Delete on the admin key");
    await page.getByRole("button", { name: "Delete" }).last().click();
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
    await page.getByText("The key for carol is deleted.").waitFor();
  });
  await check(`${scheme}: API keys: Edit limits asks before public, then saves cap and trust (R2)`, async () => {
    await page.getByRole("row", { name: /alice/ }).getByRole("button", { name: "Edit limits" }).click();
    await page.getByRole("button", { name: "Save limits" }).waitFor();
    const form = page.locator("tr.bg-well");
    await form.getByLabel("Monthly tokens").fill("2000");
    await form.getByLabel("Nodes allowed").selectOption("public");
    await page.getByRole("button", { name: "Save limits" }).click();
    await page.getByRole("heading", { name: "Let alice's prompts go to public nodes?" }).waitFor();
    await page.getByRole("button", { name: "Cancel" }).last().click();
    assert.ok(!(await calls()).some((c) => c.cmd === "update_key"), "Cancel changes nothing");
    await page.getByRole("button", { name: "Save limits" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Allow public" }).click();
    await page.getByText("The limits of alice's key are changed.").waitFor();
    const u = (await calls()).find((c) => c.cmd === "update_key").args;
    assert.deepEqual({ id: u.id, cap: u.cap, trust: u.trust }, { id: "k-team-01", cap: 2000, trust: "public" });
    assert.equal(await page.getByRole("button", { name: "Edit limits" }).count(), 1, "no Edit on the admin key");
  });
  if (scheme === "dark") await page.screenshot({ path: join(shots, "keys-dark.png"), fullPage: true });
  await check(`${scheme}: Gateway overview, live jobs and audit log render; hostile text stays text (R2)`, async () => {
    await page.getByRole("button", { name: "Gateway overview" }).click();
    await page.getByText("1 of 2").waitFor();
    await page.screenshot({ path: join(shots, `overview-${scheme}.png`), fullPage: true });
    assert.equal(await page.evaluate(() => document.documentElement.scrollHeight <= innerHeight + 1), true, "the hidden table adds no height");
    await page.getByText("<b>bold</b>").waitFor();
    assert.equal(await page.locator("main b").count(), 0);
    assert.equal(await page.locator("svg[aria-label='Tokens per hour, last 24 hours'] rect.fill-accent").count() > 10, true);
    await page.getByRole("button", { name: "Live jobs" }).click();
    await page.getByText("job-01").waitFor();
    await page.getByText("42%, 12 s left").waitFor();
    await page.getByRole("button", { name: "Audit log" }).click();
    await page.getByText("GET /v1/admin/keys<img src=x>").waitFor();
    assert.equal(await page.locator("img").count(), 0);
    await page.getByRole("radio", { name: "Refused" }).click();
    assert.equal(await page.getByText("/v1/admin/nodes/approve").count(), 0, "filter hides changes");
  });
  if (scheme === "dark") await page.screenshot({ path: join(shots, "audit-dark.png"), fullPage: true });
  await check(`${scheme}: Toolkit calls and Model catalog render; hostile tool name stays text (R2)`, async () => {
    await page.getByRole("button", { name: "Toolkit calls" }).click();
    await page.getByRole("cell", { name: "fs_write" }).waitFor();
    await page.getByText("1 yes, 1 no, 0 expired").waitFor();
    assert.ok((await page.getByText("run_<i>cmd</i>").count()) >= 1);
    assert.equal(await page.locator("main i").count(), 0);
    if (scheme === "light") await page.screenshot({ path: join(shots, "tools-light.png"), fullPage: true });
    await page.getByRole("button", { name: "Model catalog" }).click();
    await page.getByText("Automatic pulls are off").waitFor();
    await page.getByText("onto node p-9f21c0").waitFor();
  });
  await check(`${scheme}: Containers and logs: table, log filter, script text stays text (R2)`, async () => {
    await page.getByRole("button", { name: "Containers and logs" }).click();
    await page.getByRole("cell", { name: "node-go", exact: true }).waitFor();
    await page.getByText("listening on :8080").waitFor();
    await page.getByLabel("Filter").fill("429");
    await page.getByText("1 line(s) match").waitFor();
    await page.getByLabel("Filter").fill("");
    await page.getByText("<script>alert(1)</script> ok").waitFor();
    await page.getByRole("row", { name: /node-go/ }).getByRole("button", { name: "Logs" }).click();
    await page.getByText("node-go listening on :8080").waitFor();
    const lc = (await calls()).filter((x) => x.cmd === "container_logs").at(-1);
    assert.deepEqual(lc.args, { dir: "D:\\P2P-AI\\deploy\\volunteer", service: "node-go", lines: 200 });
  });
  if (scheme === "light") await page.screenshot({ path: join(shots, "containers-light.png"), fullPage: true });
  await check(`${scheme}: Home, planned pages and Settings render`, async () => {
    await page.getByRole("button", { name: "Home" }).click();
    await page.getByRole("heading", { name: "Running now" }).waitFor();
    await page.getByText("1 of 2 container(s) running").waitFor(); // its own list, not the Setup log (R2 fix)
    await page.getByRole("button", { name: /Activity/ }).click();
    await page.getByRole("heading", { name: "Coming in a later phase" }).waitFor();
    await page.getByRole("button", { name: "Settings" }).click();
    await page.getByRole("radio", { name: "Follow the system" }).waitFor();
  });
  if (scheme === "light") await page.screenshot({ path: join(shots, "home-light.png"), fullPage: true });
  await check(`${scheme}: no CSP violations, page errors or remote requests`, async () => {
    const csp = await page.evaluate(() => window.__csp ?? []);
    assert.deepEqual(csp, []);
    assert.deepEqual(errors, []);
    assert.deepEqual(remote, []);
  });
  await ctx.close();
}
await browser.close();
server.close();
for (const [r, n] of results) console.log(`${r}  ${n}`);
const failed = results.filter((r) => r[0] !== "pass").length;
console.log(`\n${results.length - failed} passed, ${failed} failed`);
process.exit(failed ? 1 : 0);
