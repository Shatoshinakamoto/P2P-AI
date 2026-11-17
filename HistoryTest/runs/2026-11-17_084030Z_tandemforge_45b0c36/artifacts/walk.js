// Walks every TandemForge desktop route under the backend's CSP and records CSP violations.
const { chromium } = require('playwright');
const base = process.argv[2]; const routes = process.argv.slice(3);
(async () => {
  const b = await chromium.launch(); const p = await b.newPage();
  const violations = []; const errors = [];
  await p.exposeFunction('__cspv', (v) => violations.push(v));
  await p.addInitScript(() => document.addEventListener('securitypolicyviolation', e =>
    window.__cspv(`${location.pathname} ${e.violatedDirective} ${e.blockedURI} ${e.sourceFile}:${e.lineNumber}`)));
  p.on('console', m => { if (m.type()==='error' && /Content Security Policy|Refused/i.test(m.text())) errors.push(m.text().slice(0,200)); });
  let rendered = 0;
  for (const r of routes) {
    await p.goto(base + '/#' + r, { waitUntil: 'networkidle' }).catch(e => errors.push(r+' '+e.message));
    await p.waitForTimeout(800);
    const n = await p.evaluate(() => document.querySelector('#root')?.children.length || 0);
    const styled = await p.evaluate(() => [...document.querySelectorAll('[style]')].length);
    if (n > 0) rendered++;
    console.log(`route ${r}: root children=${n} elements-with-style=${styled}`);
  }
  console.log(`ROUTES ${routes.length} RENDERED ${rendered} CSP_VIOLATIONS ${violations.length} CSP_CONSOLE_ERRORS ${errors.length}`);
  for (const v of violations) console.log('VIOLATION', v);
  for (const e of errors) console.log('ERROR', e);
  await b.close(); process.exit(violations.length || errors.length || rendered !== routes.length ? 1 : 0);
})();
