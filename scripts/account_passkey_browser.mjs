#!/usr/bin/env node
// File: scripts/account_passkey_browser.mjs — browser test of passkey sign-in on the real
// p2p-accounts binary, in headless Chromium with a virtual authenticator (Chrome DevTools
// WebAuthn domain), so the page script, the browser's real WebAuthn encodings and the service's
// verifier are tested together. Docs: docs/commands/account-passkey-browser.md.
//
// What it does: build cmd/p2p-accounts, start it on 127.0.0.1 with issuer http://localhost:<port>
// (an IP address cannot be a WebAuthn RP ID; localhost is a secure context), create an account,
// sign in with the password and add a passkey, sign in again with only the passkey, exchange the
// code for tokens, and check that no Content Security Policy violation was reported.
// Each check prints PASS or FAIL; the exit code is the number of failures (0 = all passed).
//
// Inputs: none from the network; it talks only to the service it starts on loopback.
// Outputs: lines on standard output; a 0700 temporary directory deleted at the end.
// Security notes:
//   - SECURITY-WARNING: the service runs with ACCOUNTS_ALLOW_INSECURE_HTTP=on on 127.0.0.1 only
//     (INSECURE — DEV ONLY); the service refuses that on any other address.
//   - The admin key is random per run, kept in a 0600 file and never printed (CWE-532, CWE-214).
//   - The app's loopback return address is a small HTTP server on 127.0.0.1 that only records the URL.
// Dependencies: Node 22, Go toolchain, Playwright with its Chromium (pre-installed in the cloud
// container; on a PC: npm i playwright@1 and npx playwright install chromium).
import { spawn, execFileSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { mkdtempSync, rmSync, writeFileSync, chmodSync } from "node:fs";
import { createServer } from "node:net";
import { createServer as createHttpServer } from "node:http";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const REPO = dirname(dirname(fileURLToPath(import.meta.url)));
let fails = 0;
const check = (name, ok, detail = "") => {
  console.log(`${ok ? "PASS" : "FAIL"} ${name}${ok || !detail ? "" : `  (${detail})`}`);
  if (!ok) fails++;
};
const b64u = (b) => Buffer.from(b).toString("base64url");
const freePort = () => new Promise((res) => { const s = createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => res(p)); }); });

const work = mkdtempSync(join(tmpdir(), "acct-passkey-"));
chmodSync(work, 0o700);
let proc;
let browser;
let appServer;
try {
  const bin = join(work, "p2p-accounts");
  execFileSync("go", ["build", "-trimpath", "-o", bin, "./cmd/p2p-accounts"], { cwd: join(REPO, "P2P-AI-Gateways", "Go"), stdio: "inherit" });
  const admin = randomBytes(32).toString("base64url");
  const keyfile = join(work, "admin.key");
  writeFileSync(keyfile, admin + "\n", { mode: 0o600, flag: "wx" });
  const port = await freePort();
  const issuer = `http://localhost:${port}`;
  proc = spawn(bin, [], { env: { PATH: process.env.PATH, ACCOUNTS_LISTEN: `127.0.0.1:${port}`, ACCOUNTS_ISSUER: issuer,
    ACCOUNTS_DATA_DIR: join(work, "data"), ACCOUNTS_ADMIN_KEY_FILE: keyfile, ACCOUNTS_ALLOW_INSECURE_HTTP: "on" }, stdio: ["ignore", "pipe", "pipe"] });
  let up = false;
  for (let i = 0; i < 100 && !up; i++) {
    try { up = (await fetch(`${issuer}/healthz`)).ok; } catch { await new Promise((r) => setTimeout(r, 100)); }
  }
  check("service starts", up);

  const api = async (method, path, body, auth = admin) => {
    const r = await fetch(issuer + path, { method, headers: { Authorization: `Bearer ${auth}`, "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined });
    return [r.status, await r.json().catch(() => ({}))];
  };
  const [st, created] = await api("POST", "/v1/admin/accounts", { email: "passkey@example.org", name: "Passkey Test" });
  check("admin creates an account", st === 201);
  const otp = created.one_time_password;

  const verifier = b64u(randomBytes(48));
  // The app's loopback return address: a tiny local server records where the browser lands.
  let landed = null;
  const appPort = await freePort();
  const app = createHttpServer((req, res) => { landed = new URL(req.url, `http://127.0.0.1:${appPort}`); res.end("ok"); });
  await new Promise((r) => app.listen(appPort, "127.0.0.1", r));
  appServer = app;
  const redirect = `http://127.0.0.1:${appPort}/callback`;
  const q = new URLSearchParams({ response_type: "code", client_id: "p2p-ai-ide", redirect_uri: redirect, state: "s1",
    code_challenge: b64u(createHash("sha256").update(verifier).digest()), code_challenge_method: "S256" });

  browser = await chromium.launch();
  const page = await browser.newPage();
  const cspErrors = [];
  page.on("console", (m) => { if (/Content Security Policy|Refused to/.test(m.text())) cspErrors.push(m.text()); });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  // A platform authenticator with a PIN/biometric that always verifies the user.
  const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", { options: { protocol: "ctap2", transport: "internal",
    hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });

  // 1. Password sign-in with "Add a passkey on this device".
  await page.goto(`${issuer}/authorize?${q}`);
  check("passkey button and offer are shown when the browser supports passkeys",
    await page.isVisible("#pk-signin") && await page.isVisible("#pk-offer"));
  await page.fill("input[name=email]", "passkey@example.org");
  await page.fill("input[name=password]", otp);
  await page.fill("input[name=device]", "browser test");
  await page.check("input[name=add_passkey]");
  await Promise.all([page.waitForURL(`${issuer}/authorize`), page.click("button[type=submit]")]);
  const addShown = await page.isVisible("#pk-create");
  check("add-a-passkey page shown after the password", addShown, addShown ? "" : (await page.textContent("main"))?.replace(/\s+/g, " ").slice(0, 400));
  await page.click("#pk-create");
  for (let i = 0; i < 100 && !landed; i++) await page.waitForTimeout(100);
  check("passkey created and the app receives a code", landed?.searchParams.get("code")?.startsWith("p2pac_") && landed?.searchParams.get("state") === "s1", String(landed));
  const { credentials } = await cdp.send("WebAuthn.getCredentials", { authenticatorId });
  check("the authenticator holds one discoverable credential", credentials.length === 1 && credentials[0].isResidentCredential);
  const [, list] = await api("GET", "/v1/admin/accounts");
  check("the account shows one passkey", list.accounts?.[0]?.passkeys === 1, JSON.stringify(list.accounts?.[0] ?? {}));

  // 2. Passkey-only sign-in: no email, no password.
  landed = null;
  await page.goto(`${issuer}/authorize?${q}`);
  await page.click("#pk-signin");
  for (let i = 0; i < 100 && !landed; i++) await page.waitForTimeout(100);
  const code = landed?.searchParams.get("code") ?? "";
  check("passkey sign-in reaches the app with a code", code.startsWith("p2pac_"), landed ? String(landed) : (await page.textContent("main").catch(() => ""))?.replace(/\s+/g, " ").slice(0, 300));
  const tr = await fetch(`${issuer}/token`, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "authorization_code", code, client_id: "p2p-ai-ide", redirect_uri: redirect, code_verifier: verifier, resource: issuer }) });
  const tok = await tr.json().catch(() => ({}));
  check("the code exchanges for tokens", tr.status === 200 && tok.refresh_token?.startsWith("p2prt_"));
  const [mst, me] = await api("GET", "/v1/me/passkeys", null, tok.access_token);
  check("the account API lists the passkey without key material", mst === 200 && me.passkeys?.length === 1 && me.passkeys[0].name === "browser test" && !("public_key" in me.passkeys[0]));

  // 3. A passkey from another authenticator is not accepted.
  await cdp.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
  await cdp.send("WebAuthn.addVirtualAuthenticator", { options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  landed = null;
  await page.goto(`${issuer}/authorize?${q}`);
  await page.click("#pk-signin");
  await page.waitForTimeout(1500);
  check("no passkey on the device: no sign-in, a message instead", landed === null && await page.isVisible("#pk-msg"));
  check("no Content Security Policy violations", cspErrors.length === 0, cspErrors.join(" | "));
} catch (e) {
  check("run finished", false, e?.message ?? String(e));
} finally {
  await browser?.close();
  appServer?.close();
  proc?.kill("SIGTERM");
  if (fails && proc) console.log(String(proc.stdout.read() ?? "").split("\n").filter((l) => l.includes("passkey")).join("\n"));
  rmSync(work, { recursive: true, force: true });
}
console.log(fails === 0 ? "all checks passed" : `${fails} check(s) failed`);
process.exit(fails);
