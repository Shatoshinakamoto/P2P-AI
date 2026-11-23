// tf_master_switch_ui.mjs -- checks the P2P-AI node page's "Serve work from the P2P-AI master gateway" switch in the
// built TandemForge UI: shown, on by default, saved off through the UI, read back from the backend.
// Security: loopback only; the per-launch token is random and passed in the environment and a Strict cookie.
// Usage: node tf_master_switch_ui.mjs <tf checkout> <python>
import { spawn } from 'node:child_process';
import { createRequire } from 'node:module';
import crypto from 'node:crypto'; import fs from 'node:fs'; import os from 'node:os'; import path from 'node:path'; import net from 'node:net';
const require = createRequire(import.meta.url);
const [tfDir, python] = process.argv.slice(2);
let passes = 0, fails = 0;
const check = (n, ok, d = '') => { ok ? passes++ : fails++; console.log(`${ok ? 'PASS' : 'FAIL'} ${n}${!ok && d ? `  (${String(d).slice(0, 300)})` : ''}`); };
const port = await new Promise((r) => { const s = net.createServer(); s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => r(p)); }); });
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tf-master-ui-')); fs.chmodSync(work, 0o700);
const token = [REDACTED:secret]'base64url');
const src = path.join(tfDir, 'packages', 'python', 'src');
const srv = spawn(python, [path.join(path.dirname(src), 'server.py')], { stdio: ['ignore', 'ignore', 'pipe'], env: { PATH: process.env.PATH, HOME: work,
  PYTHONPATH: src + path.delimiter + path.dirname(src), TANDEMFORGE_HOST: '127.0.0.1', TANDEMFORGE_PORT: String(port), TANDEMFORGE_DB: path.join(work, 'tf.sqlite'),
  TANDEMFORGE_SEED_DEMO: '0', TANDEMFORGE_FRONTEND_DIST: path.join(tfDir, 'apps', 'desktop', 'dist'), TANDEMFORGE_API_TOKEN: token,
  TANDEMFORGE_P2PAI_NODE_DIR: path.join(work, 'node'), TANDEMFORGE_P2PAI_CONNECTIONS_DIR: path.join(work, 'conns') } });
let err = ''; srv.stderr.on('data', (d) => { err = (err + d).slice(-3000); });
const tf = `http://127.0.0.1:${port}`;
let browser;
try {
  for (let i = 0; i < 200; i++) { try { if ((await fetch(tf + '/api/health')).ok) break; } catch {} await new Promise((r) => setTimeout(r, 100)); }
  const status = async () => (await (await fetch(tf + '/api/p2pai/node/status', { headers: { 'x-tandemforge-token': token } })).json());
  const s0 = await status();
  check('backend default: serve_master on (no saved settings)', s0.settings?.serve_master === true, JSON.stringify(s0.settings));
  const { chromium } = require('playwright');
  browser = await chromium.launch();
  const ctx = await browser.newContext();
  await ctx.addCookies([{ name: 'tandemforge_token', value: token, domain: '127.0.0.1', path: '/', httpOnly: true, sameSite: 'Strict' }]);
  const page = await ctx.newPage();
  await page.goto(tf + '/');
  await page.getByRole('link', { name: 'P2P-AI node' }).first().click();
  const sw = page.getByRole('switch', { name: 'Serve work from the P2P-AI master gateway' });
  await sw.waitFor({ timeout: 20000 });
  check('switch shown with its hint', await page.getByText(/On by default, as on every P2P-AI node/).isVisible());
  check('switch is on by default', (await sw.getAttribute('aria-checked')) === 'true', await sw.getAttribute('aria-checked'));
  await sw.click();
  await page.getByRole('button', { name: 'Save settings' }).click();
  await page.waitForTimeout(1500);
  const s1 = await status();
  check('saved off through the UI and read back from the backend', s1.settings?.serve_master === false, JSON.stringify(s1.settings));
  await page.screenshot({ path: path.join(process.env.SHOT_DIR || work, 'tf-node-master-switch.png'), fullPage: true });
} catch (e) { check('ran to the end', false, String(e?.message || e).split('\n')[0] + ' ' + err.slice(-300)); }
finally { if (browser) await browser.close(); srv.kill('SIGTERM'); fs.rmSync(work, { recursive: true, force: true }); }
console.log(`SUMMARY: ${passes} passed, ${fails} failed`); process.exit(fails ? 1 : 0);
