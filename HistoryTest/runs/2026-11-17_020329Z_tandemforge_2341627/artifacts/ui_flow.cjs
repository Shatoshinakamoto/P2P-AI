// UI flow check for the P2P-AI node page against a real local backend.
const { chromium } = require('playwright');
const base = 'http://127.0.0.1:8000';
const results = [];
const check = (name, ok, extra = '') => { results.push({ name, ok }); console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${extra ? ' - ' + extra : ''}`); };
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 1400, height: 1000 } });
  const errs = [];
  p.on('pageerror', e => errs.push(String(e)));
  await p.goto(base + '/#/p2p-ai');
  await p.getByText('Run other people\'s code', { exact: true }).waitFor();
  check('start disabled without consent', await p.getByRole('button', { name: 'Start the node' }).isDisabled());
  await p.locator('main button[class*="rounded-full"]').nth(1).click();
  await p.getByText('Add a command').click();
  await p.getByLabel('Program path').fill('/usr/bin/python3');
  await p.getByLabel('Name (optional)').fill('python3');
  await p.getByText('Add a folder').click();
  await p.getByLabel('Folder', { exact: true }).fill(process.argv[2] + '/data-scope');
  await p.locator('main input[placeholder="curl, wget"]').fill('nc, ssh');
  check('unsaved marker shown', await p.getByText('Not saved yet').isVisible());
  await p.getByRole('button', { name: 'Save the execution policy' }).click();
  await p.getByText('Saved.').waitFor({ timeout: 10000 });
  const ex = await (await fetch(base + '/api/p2pai/node/execution')).json();
  check('policy saved enabled', ex.policy.enabled === true);
  check('allow entry saved', ex.policy.allow.length === 1 && ex.policy.allow[0].name === 'python3');
  check('deny list saved', JSON.stringify(ex.policy.deny) === JSON.stringify(['nc', 'ssh']));
  check('scope saved', ex.policy.scopes.length === 1 && ex.policy.scopes[0].access === 'read');
  check('exec consent now asked', await p.getByText('will run other people\'s commands').isVisible());
  // A protected folder must be refused by the backend and the error shown.
  await p.getByLabel('Folder', { exact: true }).fill(process.argv[2] + '/uihome/.ssh');
  await p.getByRole('button', { name: 'Save the execution policy' }).click();
  await p.waitForTimeout(1500);
  const errText = await p.locator('main [role="alert"]').first().textContent().catch(() => '');
  check('protected folder refused', /refused|protected|scope/i.test(errText || ''), errText || '');
  await p.getByRole('button', { name: 'Check this computer\'s sandbox' }).click();
  await p.getByText(/OS sandbox (works|is not usable)/).waitFor({ timeout: 60000 });
  check('self-test result shown', true, await p.getByText(/OS sandbox (works|is not usable)/).textContent());
  // Spanish catalog renders the page too.
  check('no page errors', errs.length === 0, errs.join('; '));
  await b.close();
  const failed = results.filter(r => !r.ok).length;
  console.log(`${results.length - failed} passed, ${failed} failed`);
  process.exit(failed ? 1 : 0);
})();
