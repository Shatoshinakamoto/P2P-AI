// Negative control: under the same CSP, an inline script and a style attribute set from markup must be refused.
const { chromium } = require('playwright');
(async () => {
  const b = await chromium.launch(); const p = await b.newPage(); const v = [];
  p.on('console', m => { if (/Content Security Policy/.test(m.text())) v.push(m.text().slice(0,120)); });
  await p.goto(process.argv[2] + '/#/', { waitUntil: 'networkidle' });
  const r = await p.evaluate(() => { const d = document.createElement('div'); d.innerHTML = '<span style="color:red">x</span>';
    document.body.appendChild(d); const s = document.createElement('script'); s.textContent = 'window.__ran=1'; document.body.appendChild(s);
    return { ran: !!window.__ran, color: getComputedStyle(d.firstChild).color }; });
  console.log('inline script ran:', r.ran, '| markup style color:', r.color, '| csp console messages:', v.length);
  await b.close(); process.exit(!r.ran && r.color !== 'rgb(255, 0, 0)' ? 0 : 1);
})();
