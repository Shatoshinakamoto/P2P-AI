#!/usr/bin/env node
/**
 * tandemforge_accounts_e2e.mjs -- end-to-end check of "Sign in with a P2P-AI account" (ADR-030 phase A3) in
 * TandemForge, through its real desktop UI.
 *
 * Purpose: TandemForge's unit tests use a fake account service. This script runs the real parts on 127.0.0.1:
 *
 *   Chromium (plays the person) --> TandemForge backend + built UI (Gateways page)
 *        |                               |  loopback PKCE sign-in, gateway token per request
 *        |  signs in on the home's page  v
 *        +-------------------------> p2p-accounts (real Go account service)
 *                                        ^ keys
 *   Go gateway (GATEWAY_ACCOUNTS_ACCEPT=on, home pinned) --> tiny fake model node (this script)
 *
 * In the UI the person: signs in (through the "open this sign-in link" fallback, since no system browser opens in a
 * headless run), replaces the operator's one-time password, links the connection to the account, tests it (the
 * gateway lists models for the account token), sees a wrong gateway id refused, and signs out.
 *
 * Usage: node scripts/tandemforge_accounts_e2e.mjs --bin-dir DIR --tf DIR --python PY [--chromium PATH] [--fail-shot PNG]
 *   DIR  holds `p2p-accounts` and `gateway` built from P2P-AI-Gateways/Go.
 *   --tf the TandemForge checkout, with apps/desktop/dist built (`npx vite build`).
 *   PY   a Python with TandemForge's backend requirements installed.
 * Exit: 0 all passed, 1 a check failed, 2 setup error. Docs: docs/commands/tandemforge-accounts-e2e.md.
 *
 * Security notes:
 *   - SECURITY-WARNING: plain http on 127.0.0.1 only (ACCOUNTS_ALLOW_INSECURE_HTTP=on, INSECURE — DEV ONLY).
 *   - SECURITY: every secret (admin keys, enrollment token, TandemForge API token, passwords) is random per run from
 *     the CSPRNG (node:crypto), goes to children through owner-only files or their environment, never argv, and is
 *     never printed (CWE-214, CWE-532, CWE-798).
 *   - SECURITY: children get argument arrays and an environment built from scratch, never a shell (CWE-78, CWE-526).
 *   - SECURITY: the TandemForge token goes in a SameSite=Strict, HttpOnly cookie on 127.0.0.1, as the desktop shell
 *     hands it to its webview.
 * Dependencies: Node 20+, playwright (the copy installed on the machine), the two Go binaries, TandemForge.
 */
import { spawn } from 'node:child_process';
import { createRequire } from 'node:module';
import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';

const require = createRequire(import.meta.url);
const GATEWAY_ID = 'gw-tf-accounts-e2e';
const EMAIL = 'tf-e2e@example.org';

const args = process.argv.slice(2);
const arg = (k) => { const i = args.indexOf(k); return i >= 0 ? args[i + 1] : undefined; };
const binDir = arg('--bin-dir'), tfDir = arg('--tf'), python = arg('--python'), chromiumPath = arg('--chromium');
if (!binDir || !tfDir || !python) { console.error('usage: --bin-dir DIR --tf DIR --python PY [--chromium PATH]'); process.exit(2); }

let fails = 0, passes = 0;
/** Record one check; details are short and never hold a key, token or password. */
function check(name, ok, detail = '') {
  if (ok) passes++; else fails++;
  console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${!ok && detail ? `  (${String(detail).slice(0, 300)})` : ''}`);
}
const rnd = (n = 32) => crypto.randomBytes(n).toString('base64url');
const freePort = () => new Promise((res) => { const s = net.createServer(); s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => res(p)); }); });
// SECURITY: secrets for children in owner-only files, created fresh (wx) so nothing else's file is reused.
function secretFile(p, v) { fs.writeFileSync(p, v + '\n', { mode: 0o600, flag: 'wx' }); }

async function waitUp(url, tries = 200, headers = {}) {
  for (let i = 0; i < tries; i++) {
    try { const r = await fetch(url, { headers }); if (r.status < 500) return true; } catch { /* not yet */ }
    await new Promise((r) => setTimeout(r, 100));
  }
  return false;
}
async function api(base, method, p, key, body, extra = {}) {
  const r = await fetch(base + p, { method, headers: { ...(key ? { Authorization: `Bearer ${key}` } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}), ...extra }, body: body ? JSON.stringify(body) : undefined });
  let j = {}; try { j = await r.json(); } catch { /* empty */ }
  return [r.status, j];
}

// A tiny Ollama-shaped node: /api/tags and /api/chat with a fixed answer (NDJSON when streaming).
const model = http.createServer((req, res) => {
  const chunks = []; let n = 0;
  req.on('data', (c) => { n += c.length; if (n > 1 << 20) req.destroy(); else chunks.push(c); });
  req.on('end', () => {
    if (req.method === 'GET') { res.writeHead(200, { 'Content-Type': 'application/json' }); res.end(JSON.stringify({ models: [{ name: 'm', model: 'm' }] })); return; }
    let stream = false; try { stream = JSON.parse(Buffer.concat(chunks).toString()).stream === true; } catch { /* not JSON */ }
    const text = { model: 'm', message: { role: 'assistant', content: 'hello from the fake model' }, done: !stream };
    const last = { model: 'm', message: { role: 'assistant', content: '' }, done: true, done_reason: 'stop', prompt_eval_count: 7, eval_count: 5 };
    res.writeHead(200, { 'Content-Type': stream ? 'application/x-ndjson' : 'application/json' });
    res.end(stream ? `${JSON.stringify(text)}\n${JSON.stringify(last)}\n` : JSON.stringify({ ...text, prompt_eval_count: 7, eval_count: 5 }));
  });
});

const procs = [];
/** Starts a child with an environment built from scratch (CWE-526) and keeps the tail of its stderr. */
function start(bin, env, extra = {}) {
  const p = spawn(bin, extra.args || [], { env: { PATH: process.env.PATH, HOME: extra.home || process.env.HOME, ...env }, stdio: ['ignore', 'ignore', 'pipe'], cwd: extra.cwd });
  p.stderrText = ''; p.stderr?.on('data', (d) => { p.stderrText = (p.stderrText + d).slice(-4000); });
  procs.push(p); return p;
}

async function main() {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tf-acct-e2e-'));
  fs.chmodSync(work, 0o700);
  let browser, page, step = 'setup';
  try {
    await new Promise((r) => model.listen(0, '127.0.0.1', r));
    // ---- account service ----
    const aPort = await freePort();
    const issuer = `http://127.0.0.1:${aPort}`;
    const aAdmin = rnd();
    secretFile(path.join(work, 'acct-admin.key'), aAdmin);
    start(path.join(binDir, 'p2p-accounts'), { ACCOUNTS_LISTEN: `127.0.0.1:${aPort}`, ACCOUNTS_ISSUER: issuer, ACCOUNTS_DATA_DIR: path.join(work, 'acct-data'), ACCOUNTS_ADMIN_KEY_FILE: path.join(work, 'acct-admin.key'), ACCOUNTS_ALLOW_INSECURE_HTTP: 'on' });
    check('account service up', await waitUp(`${issuer}/healthz`));
    const [, keys] = await api(issuer, 'GET', '/v1/keys');
    const homeKey = keys?.keys?.[0]?.x || '';

    // ---- gateway with accounts on, home pinned ----
    const gPort = await freePort();
    const gw = `http://127.0.0.1:${gPort}`;
    const enroll = rnd(24);
    secretFile(path.join(work, 'gw-accounts.key'), rnd());
    start(path.join(binDir, 'gateway'), { GATEWAY_LISTEN: `127.0.0.1:${gPort}`, GATEWAY_ID, GATEWAY_ADMIN_KEY: rnd(24), GATEWAY_ENROLL_TOKEN: enroll, GATEWAY_SIGNING_KEY: crypto.randomBytes(32).toString('hex'), GATEWAY_ATTACHMENT_DIR: path.join(work, 'att'), GATEWAY_WORKSPACE_DIR: path.join(work, 'ws'), GATEWAY_ACCOUNTS_ACCEPT: 'on', GATEWAY_ACCOUNTS_HOMES: `${issuer}|${homeKey}`, GATEWAY_ACCOUNTS_KEY_FILE: path.join(work, 'gw-accounts.key') });
    check('gateway up with accounts on', await waitUp(`${gw}/healthz`));
    const [rs, ro] = await api(gw, 'POST', '/v1/nodes/register', enroll, { name: 'fake', kind: 'gpu', vram_gb: 8, endpoint: `http://127.0.0.1:${model.address().port}`, models: ['m'] });
    check('fake model node registered', rs === 201, JSON.stringify(ro));

    // ---- operator makes the account (one-time password) ----
    const [cs, co] = await api(issuer, 'POST', '/v1/admin/accounts', aAdmin, { email: EMAIL });
    const otp = co.one_time_password || '';
    check('account created by the operator', cs === 201 && otp.length > 0, String(cs));

    // ---- TandemForge backend with its built UI ----
    const tPort = await freePort();
    const tf = `http://127.0.0.1:${tPort}`;
    const token = rnd();
    const src = path.join(tfDir, 'packages', 'python', 'src');
    const home = path.join(work, 'home'); fs.mkdirSync(home, { mode: 0o700 });
    const srv = start(python, {
      PYTHONPATH: src + path.delimiter + path.dirname(src), TANDEMFORGE_HOST: '127.0.0.1', TANDEMFORGE_PORT: String(tPort),
      TANDEMFORGE_DB: path.join(work, 'tf.sqlite'), TANDEMFORGE_SEED_DEMO: '0',
      TANDEMFORGE_FRONTEND_DIST: path.join(tfDir, 'apps', 'desktop', 'dist'), TANDEMFORGE_API_TOKEN: token,
      TANDEMFORGE_P2PAI_CONNECTIONS_DIR: path.join(work, 'conns'),
      // No system browser in a headless run: webbrowser.open finds nothing, so the UI shows its link fallback.
      BROWSER: 'true',
    }, { args: [path.join(path.dirname(src), 'server.py')], home });
    check('TandemForge backend up', await waitUp(`${tf}/api/health`));
    const tfApi = (method, p, body) => api(tf, method, p, '', body, { 'x-tandemforge-token': token });
    const [s1, conn] = await tfApi('POST', '/api/p2pai/connections', { source: 'local', name: 'Account gateway', url: gw, trust: 'mine' });
    const [s1b, conn2] = await tfApi('POST', '/api/p2pai/connections', { source: 'local', name: 'Wrong id gateway', url: gw, trust: 'mine' });
    const cid = conn?.id, cid2 = conn2?.id;
    check('two connections added through the API', s1 === 200 && s1b === 200 && !!cid && !!cid2, `${s1} ${s1b}`);
    for (const c of [cid, cid2]) await tfApi('PATCH', `/api/p2pai/connections/${c}`, { consent: true });

    // ---- the person, in Chromium ----
    const { chromium } = require('playwright');
    browser = await chromium.launch(chromiumPath ? { executablePath: chromiumPath } : {});
    const context = await browser.newContext();
    await context.addCookies([{ name: 'tandemforge_token', value: token, domain: '127.0.0.1', path: '/', httpOnly: true, sameSite: 'Strict' }]);
    page = await context.newPage();
    step = 'open Gateways';
    // The backend serves the UI at / only (no deep-link fallback), so go there and use the side bar.
    await page.goto(tf + '/');
    await page.getByRole('link', { name: 'P2P-AI gateways' }).first().click();
    const panel = page.getByTestId('accounts-panel');
    await panel.waitFor({ timeout: 20000 });
    check('Gateways page shows the P2P-AI accounts panel', await panel.getByText('No account service yet.').isVisible());

    step = 'sign in';
    await panel.getByLabel('Account service address').fill(issuer);
    await panel.getByRole('button', { name: 'Sign in' }).click();
    const fallback = panel.getByRole('link', { name: 'If no browser opened, open this sign-in link' });
    await fallback.waitFor({ timeout: 15000 });
    const href = await fallback.getAttribute('href');
    const u = new URL(href);
    check('sign-in link is the home\'s page with PKCE S256 and a 127.0.0.1 return',
      u.origin === issuer && u.pathname === '/authorize' && u.searchParams.get('client_id') === 'tandemforge'
        && u.searchParams.get('code_challenge_method') === 'S256' && /^http:\/\/127\.0\.0\.1:\d+\/cb$/.test(u.searchParams.get('redirect_uri') || ''));
    check('link opens without a referrer', (await fallback.getAttribute('rel'))?.includes('noreferrer'));
    const [signPage] = await Promise.all([context.waitForEvent('page'), fallback.click()]);
    await signPage.waitForLoadState();
    await signPage.fill('input[name=email]', EMAIL);
    await signPage.fill('input[name=password]', otp);
    await signPage.fill('input[name=device]', 'TandemForge e2e');
    await Promise.all([signPage.waitForURL(/127\.0\.0\.1:\d+\/cb/), signPage.click('button[type=submit]')]);
    const h1 = await signPage.textContent('h1');
    check('browser lands on TandemForge\'s "Signed in" page', /signed in/i.test(h1 || ''), h1);
    await signPage.close();
    await panel.getByText(EMAIL).waitFor({ timeout: 15000 });
    check('the panel shows the account, signed in, with "choose your own password"',
      await panel.getByText('Signed in', { exact: true }).isVisible() && await panel.getByText('Choose your own password to use gateways').isVisible());
    const files = fs.readdirSync(path.join(work, 'conns', 'accounts'));
    const listed = JSON.stringify(await tfApi('GET', '/api/p2pai/accounts'));
    check('refresh token kept in an owner-only file and never sent to the page',
      files.some((f) => f.endsWith('.rt')) && !listed.includes('p2prt_')
        && files.filter((f) => f.endsWith('.rt')).every((f) => (fs.statSync(path.join(work, 'conns', 'accounts', f)).mode & 0o077) === 0));

    step = 'link before password change';
    const card = page.locator('div').filter({ has: page.getByText('Account gateway', { exact: true }) }).filter({ has: page.getByRole('button', { name: 'Test' }) }).last();
    await card.getByRole('button', { name: 'Use a P2P-AI account' }).click();
    await card.getByLabel("Gateway's account id").fill(GATEWAY_ID);
    await card.getByRole('button', { name: 'Link account' }).click();
    await card.getByText(/Signs in with the account at/).waitFor({ timeout: 10000 });
    check('connection linked to the account; the key field is hidden', (await card.getByLabel('API key').count()) === 0);
    const [ts0, tr0] = await tfApi('GET', `/api/p2pai/connections/${cid}/models`);
    check('no gateway token until the one-time password is replaced', ts0 !== 200 || tr0.ok === false, JSON.stringify(tr0).slice(0, 200));

    step = 'change password';
    const pwForm = panel.locator('form').filter({ has: page.getByLabel('New password (15+ characters)') });
    if (!(await pwForm.isVisible())) await panel.getByRole('button', { name: 'Change password' }).click();
    await pwForm.getByLabel('Current (or one-time) password').fill(otp);
    await pwForm.getByLabel('New password (15+ characters)').fill('short');
    await pwForm.getByRole('button', { name: 'Change password' }).click();
    await panel.locator('p[role=status]').waitFor({ timeout: 10000 });
    const shortMsg = await panel.locator('p[role=status]').textContent();
    check('too-short new password refused', /15|short|characters/i.test(shortMsg || ''), shortMsg);
    if (!(await pwForm.isVisible())) await panel.getByRole('button', { name: 'Change password' }).click();
    await pwForm.getByLabel('Current (or one-time) password').fill(otp);
    await pwForm.getByLabel('New password (15+ characters)').fill(`${rnd(18)} long passphrase`);
    await pwForm.getByRole('button', { name: 'Change password' }).click();
    await panel.getByText('Password changed.', { exact: false }).waitFor({ timeout: 15000 });
    check('password changed from the UI; the "choose your own password" badge is gone',
      !(await panel.getByText('Choose your own password to use gateways').isVisible()));

    step = 'test the linked connection';
    await card.getByRole('button', { name: 'Test' }).click();
    // Only this card has been tested, so the answer line on the page is its own.
    const ok = page.getByText(/Answered in [\d.]+ ms with 1 models\./);
    await ok.waitFor({ timeout: 20000 }).catch(() => {});
    const [ms, mr] = await tfApi('GET', `/api/p2pai/connections/${cid}/models`);
    check('Test: the gateway lists models for the account token', await ok.isVisible() && ms === 200 && mr.ok === true && mr.models.length === 1,
      `${ms} ${JSON.stringify(mr).slice(0, 200)}`);

    step = 'wrong gateway id';
    const [ls] = await tfApi('PUT', `/api/p2pai/connections/${cid2}/account`, { home: issuer, audience: 'gw-not-this-one' });
    const [ws, wr] = await tfApi('GET', `/api/p2pai/connections/${cid2}/models`);
    check('a connection linked with another gateway id is refused by this gateway', ls === 200 && (ws !== 200 || wr.ok === false), `${ls} ${ws} ${JSON.stringify(wr).slice(0, 200)}`);
    const [bs] = await tfApi('PUT', `/api/p2pai/connections/${cid2}/account`, { home: 'http://example.org', audience: GATEWAY_ID });
    check('plain-http account service on a non-loopback host refused', bs === 400 || bs === 422, String(bs));

    step = 'unlink and relink';
    await card.getByRole('button', { name: 'Use the key instead' }).click();
    await card.getByRole('button', { name: 'Use a P2P-AI account' }).waitFor({ timeout: 10000 });
    check('Use the key instead unlinks the connection', true);

    step = 'sign out';
    await panel.getByRole('button', { name: 'Sign out' }).click();
    await panel.getByText('No account service yet.').waitFor({ timeout: 15000 });
    check('sign out forgets the account and deletes its refresh token',
      !fs.readdirSync(path.join(work, 'conns', 'accounts')).some((f) => f.endsWith('.rt')));
    const [as, ar] = await tfApi('GET', `/api/p2pai/connections/${cid2}/models`);
    check('no gateway token after sign-out', as !== 200 || ar.ok === false, JSON.stringify(ar).slice(0, 200));
    check('TandemForge backend still running', srv.exitCode === null, srv.stderrText.slice(-300));
    step = 'done';
  } catch (e) {
    check('the click-through ran to the end', false, `${step}: ${String(e?.message || e).split('\n')[0]}`);
    // A picture of the page at the failure, for the run record (holds no secret: tokens never reach the page).
    const shot = arg('--fail-shot');
    if (page && shot) await page.screenshot({ path: shot, fullPage: true }).catch(() => {});
  } finally {
    if (browser) await browser.close();
    for (const p of procs) { try { p.kill('SIGTERM'); } catch { /* gone */ } }
    model.close();
    fs.rmSync(work, { recursive: true, force: true });
  }
  console.log(`SUMMARY: ${passes} passed, ${fails} failed`);
  process.exit(fails ? 1 : 0);
}
main();
