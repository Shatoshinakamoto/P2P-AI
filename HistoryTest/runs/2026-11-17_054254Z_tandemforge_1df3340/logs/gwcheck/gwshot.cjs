const { chromium } = require('playwright');
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 1400, height: 1400 } });
  await p.goto('http://127.0.0.1:8011/#/gateways');
  await p.waitForTimeout(2500);
  await p.screenshot({ path: process.argv[2] + '/gateways-top.png' });
  // Tick nothing; try consent on the public one without acknowledgement: the button must be disabled.
  const btns = p.getByRole('button', { name: 'Allow prompts to be sent to this gateway' });
  console.log('consent buttons', await btns.count());
  const last = btns.last();
  console.log('public consent disabled before ack', await last.isDisabled());
  await p.getByText('I understand that this public gateway').click();
  console.log('public consent disabled after ack', await last.isDisabled());
  await p.evaluate(() => { const m = document.querySelector('main'); if (m) m.scrollTop = m.scrollHeight; });
  await p.waitForTimeout(300);
  await p.screenshot({ path: process.argv[2] + '/gateways-bottom.png' });
  await b.close();
})();
