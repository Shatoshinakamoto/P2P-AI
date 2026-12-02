/*
 * File: site/assets/live.js
 * Purpose: Interactive loopback API request panels ("Run against local service")
 *          for P2P-AI's Go Gateway (:8080), Accounts (:8081), and Federation
 *          Hub (:8082). Sends real requests only to the reader's own loopback
 *          interface and renders responses as plain text. Nothing is simulated.
 *
 * Inputs:  panel JSON specification in `data-live`, user-edited path/body, and
 *          optional bearer/admin key kept strictly in browser memory.
 * Outputs: one HTTP fetch to `http://127.0.0.1[:port]` or `http://localhost[:port]`
 *          and plain-text response output.
 *
 * Trust boundary: HTTP responses arrive from a local P2P-AI service and may
 *          contain arbitrary model output; every byte is written via
 *          `textContent`, never parsed as HTML.
 *
 * Security controls:
 *   - CWE-918 (SSRF): base URL allow-listed to `http://127.0.0.1[:port]` and
 *     `http://localhost[:port]` (also enforced by the site's CSP `connect-src`).
 *   - CWE-312 / CWE-598: bearer/admin token stays in a module-scoped JS variable
 *     only — never written to `localStorage`, DOM attributes, URLs, or copied curl.
 *   - CWE-79 (XSS): zero `innerHTML`; DOM updated via `createElement` and `textContent`.
 *   - CWE-400: one in-flight request per panel, bounded timeout (180 s), and
 *     response display cap (400,000 chars).
 *
 * Dependencies: `./site.js` (`copyText`, `store`).
 */

import { copyText, store } from './site.js';

const BASE_RE = /^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/;
const DEFAULT_BASE = {
  gateway: 'http://127.0.0.1:8080',
  accounts: 'http://127.0.0.1:8081',
  federation: 'http://127.0.0.1:8082',
};
const MAX_SHOWN = 400_000;
const TIMEOUT_MS = 180_000;
let token = ''; // SECURITY: memory only; never persisted (CWE-312).

const isLocalPage = /^(localhost|127\.0\.0\.1)$/.test(location.hostname);

/** Validated loopback base address for a P2P-AI service target. */
function baseOf(target) {
  const saved = store.get(`p2p.base.${target}`);
  return saved && BASE_RE.test(saved) ? saved : DEFAULT_BASE[target] || DEFAULT_BASE.gateway;
}

/** Update all displayed base addresses on the page. */
function paintBases() {
  for (const el of document.querySelectorAll('[data-live-base]')) {
    el.textContent = baseOf(el.dataset.liveBase);
  }
}

/** POSIX single-quote escaping for the "Copy as curl" helper. */
function shq(s) {
  return `'${String(s).replace(/'/g, `'\\''`)}'`;
}

function setStatus(el, text, cls) {
  el.textContent = text;
  el.classList.remove('is-ok', 'is-err');
  if (cls) el.classList.add(cls);
}

/** Render plain-text guidance when a loopback fetch cannot connect. */
function explainFailure(panel, base) {
  let help = panel.querySelector('.live-help');
  if (!help) {
    help = document.createElement('p');
    help.className = 'live-help';
    panel.appendChild(help);
  }
  help.replaceChildren();
  const add = (t) => help.appendChild(document.createTextNode(t));
  const code = (t) => { const c = document.createElement('code'); c.textContent = t; help.appendChild(c); };
  if (!isLocalPage) {
    add('No answer could be read. You are viewing the public static copy of this site, and local P2P-AI services reject cross-origin requests from remote hosts. Serve the site locally (e.g. ');
    code('python3 -m http.server 8888 --directory site');
    add('), open ');
    code(`http://localhost:8888/${location.pathname.replace(/^\//, '')}`);
    add(', and click Run again. "Copy as curl" works from any terminal.');
  } else {
    add('No answer could be read from ');
    code(base);
    add('. Check that the service is running locally (e.g. ');
    code(`curl -s ${base}/health`);
    add(') and that the loopback port above matches. Click the address to edit the port.');
  }
}

/** Allow editing the loopback base URL in-place with strict allow-list validation. */
function editBase(el) {
  const target = el.dataset.liveBase;
  const input = document.createElement('input');
  input.type = 'text';
  input.value = baseOf(target);
  input.className = 'live-path';
  input.setAttribute('aria-label', 'Local service address');
  el.replaceChildren(input);
  input.focus();
  input.select();
  const done = (save) => {
    const v = input.value.trim().replace(/\/+$/, '');
    // SECURITY: accept loopback addresses only (CWE-918).
    if (save && BASE_RE.test(v)) store.set(`p2p.base.${target}`, v);
    paintBases();
  };
  input.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); done(true); }
    if (ev.key === 'Escape') done(false);
  });
  input.addEventListener('blur', () => done(true));
}

function setup(panel) {
  let spec;
  try { spec = JSON.parse(panel.dataset.live); } catch { return; }
  const pathInput = panel.querySelector('.live-path');
  const bodyInput = panel.querySelector('.live-body');
  const status = panel.querySelector('.live-status');
  const yours = panel.querySelector('[data-live-pane="yours"]');
  const out = yours.querySelector('code');
  const meta = yours.querySelector('.live-meta');
  const runBtn = panel.querySelector('[data-live-run]');
  let controller = null;

  if (spec.token) {
    const row = document.createElement('label');
    row.className = 'live-token';
    row.append('Bearer API / Admin key (kept in browser memory only): ');
    const inp = document.createElement('input');
    inp.type = 'password';
    inp.autocomplete = 'off';
    inp.placeholder = 'optional bearer token';
    inp.value = token;
    inp.addEventListener('input', () => { token = inp.value; });
    inp.addEventListener('focus', () => { inp.value = token; });
    row.appendChild(inp);
    panel.insertBefore(row, panel.querySelector('.live-actions'));
  }
  if (!isLocalPage) setStatus(status, 'Runs against loopback when served from localhost.');

  const request = () => {
    const path = pathInput.value.trim();
    const base = baseOf(spec.target);
    const headers = {};
    let body;
    if (bodyInput && spec.method !== 'GET' && spec.method !== 'HEAD') {
      body = bodyInput.value;
      headers['Content-Type'] = 'application/json';
    }
    if (spec.token && token) headers.Authorization = `Bearer ${token}`;
    return { base, path, headers, body };
  };

  panel.querySelector('[data-live-curl]').addEventListener('click', (ev) => {
    const r = request();
    let cmd = `curl -s${spec.stream ? 'N' : ''} -X ${spec.method} ${shq(r.base + r.path)}`;
    if (r.body !== undefined) cmd += ` \\\n  -H 'Content-Type: application/json'`;
    // SECURITY: never embed the user's secret token in the copied shell snippet (CWE-312).
    if (spec.token) cmd += ` \\\n  -H "Authorization: Bearer $GATEWAY_API_KEY"`;
    if (r.body !== undefined) cmd += ` \\\n  -d ${shq(r.body)}`;
    copyText(cmd, ev.currentTarget);
  });

  runBtn.addEventListener('click', async () => {
    if (controller) { controller.abort(); return; }
    const r = request();
    if (!r.path.startsWith('/') || /[\s#]/.test(r.path)) {
      setStatus(status, 'Path must start with / and contain no spaces.', 'is-err');
      return;
    }
    if (/\/(?::[a-z_]+|\{[^}]+\})/.test(r.path)) {
      setStatus(status, 'Replace path placeholders ({id}) with a real value first.', 'is-err');
      return;
    }
    if (r.body !== undefined && r.body.trim()) {
      try { JSON.parse(r.body); } catch (e) {
        setStatus(status, `Request body is not valid JSON: ${e.message}`, 'is-err');
        return;
      }
    }
    controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), TIMEOUT_MS);
    runBtn.textContent = 'Stop';
    setStatus(status, `Sending to ${r.base} …`);
    yours.hidden = false;
    out.textContent = '';
    meta.textContent = 'Your local service answered:';
    const started = performance.now();
    try {
      const resp = await fetch(r.base + r.path, {
        method: spec.method,
        headers: r.headers,
        body: r.body,
        signal: controller.signal,
        cache: 'no-store',
        credentials: 'omit',
        redirect: 'error',
      });
      const type = resp.headers.get('content-type') || '';
      let text = '';
      if (resp.body && (spec.stream || type.includes('event-stream') || type.includes('ndjson'))) {
        const reader = resp.body.getReader();
        const dec = new TextDecoder();
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          text += dec.decode(value, { stream: true });
          if (text.length > MAX_SHOWN) {
            text = `${text.slice(0, MAX_SHOWN)}\n… (truncated: response exceeded display cap)`;
            controller.abort();
            break;
          }
          out.textContent = text;
        }
      } else {
        text = await resp.text();
        if (type.includes('json')) {
          try { text = JSON.stringify(JSON.parse(text), null, 2); } catch { /* show raw */ }
        }
        if (text.length > MAX_SHOWN) text = `${text.slice(0, MAX_SHOWN)}\n… (truncated: response exceeded display cap)`;
      }
      out.textContent = text || '(empty body)';
      const ms = Math.round(performance.now() - started);
      const extra = [];
      for (const h of ['x-request-id', 'x-p2p-node', 'x-p2p-job-id', 'x-ratelimit-remaining']) {
        const v = resp.headers.get(h);
        if (v) extra.push(`${h}: ${v}`);
      }
      meta.textContent = `Your local service answered: HTTP ${resp.status} in ${ms} ms${extra.length ? ` · ${extra.join(' · ')}` : ''}`;
      setStatus(status, resp.ok ? `Done: HTTP ${resp.status} in ${ms} ms.` : `Service answered HTTP ${resp.status}. See body below.`, resp.ok ? 'is-ok' : 'is-err');
      const help = panel.querySelector('.live-help');
      if (help) help.remove();
    } catch (err) {
      if (err && err.name === 'AbortError') setStatus(status, 'Stopped.', 'is-err');
      else {
        setStatus(status, 'Browser could not read an answer.', 'is-err');
        yours.hidden = true;
        explainFailure(panel, r.base);
      }
    } finally {
      clearTimeout(timer);
      controller = null;
      runBtn.textContent = 'Run against local service';
    }
  });
}

paintBases();
for (const panel of document.querySelectorAll('.live[data-live]')) setup(panel);
document.addEventListener('click', (ev) => {
  const base = ev.target.closest('code[data-live-base]');
  if (base && !base.querySelector('input')) editBase(base);
});
