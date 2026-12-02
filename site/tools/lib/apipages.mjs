/**
 * File: site/tools/lib/apipages.mjs
 * Purpose: Render the HTTP API reference pages for P2P-AI (`api/gateway.html`,
 *          `api/accounts.html`, `api/federation.html`). Every route extracted
 *          from the Go routers receives a filterable entry, access badge, source
 *          link, and an interactive loopback live-request panel (`data-live`).
 *
 * Inputs:  a service object from `lib/api.mjs` and context (`repoUrl`, `transcripts`,
 *          `learnLinks`, `root`).
 * Outputs: `{ html, toc, text }` for `build.mjs`.
 *
 * Trust boundary: descriptions come from Go source comments already scrubbed by
 *          `scrubText()` in `lib/api.mjs`, and every value is escaped with `esc` /
 *          `escAttr` or rendered via markdown-it with raw HTML disabled.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero inline scripts,
 *     zero inline styles, strict escaping on all dynamic text and attributes.
 *   - CWE-306: admin/management routes clearly display access-control requirements
 *     and never embed real bearer/admin keys in request templates.
 *
 * Dependencies: `./md.mjs` (`esc`, `escAttr`, `renderLive`), `./gen.mjs`.
 */

import { esc, escAttr, renderLive } from './md.mjs';
import { docBlock, snippet, routeAnchor, transcriptBlock } from './gen.mjs';

/** Request body template for write routes (placeholders only, zero credentials). */
function templateFor(route, transcripts) {
  const rec = transcripts && transcripts.byRoute ? transcripts.byRoute.get(route.key) : null;
  if (rec && rec.request_body) return rec.request_body;
  if (route.method !== 'POST' && route.method !== 'PUT' && route.method !== 'PATCH') return null;
  if (route.path === '/v1/chat/completions') {
    return JSON.stringify({ model: 'qwen2.5-coder:7b', messages: [{ role: 'user', content: 'Explain P2P-AI node routing in one sentence.' }], stream: false }, null, 2);
  }
  if (route.path === '/api/chat') {
    return JSON.stringify({ model: 'qwen2.5-coder:7b', messages: [{ role: 'user', content: 'Hello from local loopback.' }], stream: false }, null, 2);
  }
  if (route.path === '/api/generate') {
    return JSON.stringify({ model: 'qwen2.5-coder:7b', prompt: 'Hello from local loopback.', stream: false }, null, 2);
  }
  if (route.path === '/v1/admin/scheduler/explain') {
    return JSON.stringify({ model: 'qwen2.5-coder:7b', min_trust: 'private' }, null, 2);
  }
  return '{}';
}

/** First sentence of a Go comment, bounded for the collapsed route summary row. */
function firstSentence(text) {
  const line = String(text || '').split('\n').find((l) => l.trim()) || '';
  const cut = /^(.*?[.!?])(\s|$)/.exec(line);
  const s = (cut ? cut[1] : line).replace(/^`(GET|POST|DELETE|PUT|PATCH|HEAD) [^`]+`\s*(\([^)]*\))?\s*[:\-]?\s*/, '');
  return s.length > 190 ? `${s.slice(0, 187)}…` : s;
}

/**
 * Render one P2P-AI service API page (`gateway`, `accounts`, or `federation`).
 * @param {object} svc  service object returned by `extractApi`
 * @param {object} ctx  `{ repoUrl, transcripts, learnLinks, root }`
 * @returns {{ html: string, toc: Array<object>, text: string }}
 */
export function apiServicePage(svc, ctx) {
  const toc = [];
  const text = [];
  const mgmtCount = svc.routes.filter((r) => r.management).length;
  let html = `<h1>${esc(svc.title)} API <span class="count">${svc.routes.length} routes</span></h1>\n` +
    `<p class="lead">${esc(svc.blurb)} Default loopback endpoint: <code>http://127.0.0.1:${svc.port}</code>. ` +
    `Generated directly from the Go router starting at <a class="src-link" rel="noopener noreferrer" href="${escAttr(`${ctx.repoUrl}/blob/main/${svc.file}`)}"><code>${esc(svc.file)}</code></a> so route paths and access boundaries stay synchronized with source code.</p>\n` +
    `<div class="api-tools" data-api-tools>` +
    `<label class="api-filter"><span class="sr">Filter routes</span><input type="search" data-api-filter placeholder="Filter ${svc.routes.length} routes by path, method, or keyword (e.g. scheduler, drafts, POST /v1)" autocomplete="off" spellcheck="false"></label>` +
    `<span class="api-toggles" role="group" aria-label="Access filter"><button type="button" class="btn btn-small is-on" data-api-access="all">All</button>` +
    (mgmtCount
      ? `<button type="button" class="btn btn-small" data-api-access="open">Standard / API key (${svc.routes.length - mgmtCount})</button>` +
        `<button type="button" class="btn btn-small" data-api-access="mgmt">Admin / Management (${mgmtCount})</button>`
      : '') +
    `</span><button type="button" class="btn btn-small" data-api-expand>Expand all</button>` +
    `<span class="api-count" data-api-count role="status" aria-live="polite"></span></div>\n`;

  for (const fam of svc.families) {
    const famId = `family-${fam.key.replace(/[^a-z0-9]+/gi, '-').replace(/^-+|-+$/g, '').toLowerCase() || 'root'}`;
    toc.push({ level: 2, id: famId, text: `${fam.title} (${fam.routes.length})` });
    const learn = ctx.learnLinks && ctx.learnLinks.get(fam.key);
    html += `<section class="api-family" data-api-family><h2 id="${famId}">${esc(fam.title)} <span class="count">${fam.routes.length}</span></h2>\n` +
      `<p class="api-family-meta"><code>${esc(fam.key)}</code>${learn ? ` · explained in <a href="${escAttr(ctx.root + learn.url)}">${esc(learn.title)}</a>` : ''}</p>\n`;

    for (const r of fam.routes) {
      const id = routeAnchor(r.method, r.path);
      const summary = firstSentence(r.doc || r.fallback || r.comment);
      const chips = [
        r.management ? '<span class="chip chip-warn">admin</span>' : '',
        r.path.startsWith('/v1/node/') ? '<span class="chip">node port :8090</span>' : '',
        r.path.startsWith('/v1/member/') ? '<span class="chip">Ed25519 member</span>' : '',
      ].join('');
      const tmpl = templateFor(r, ctx.transcripts);
      const rec = ctx.transcripts && ctx.transcripts.byRoute ? ctx.transcripts.byRoute.get(r.key) : null;

      let body = '';
      if (r.doc) body += `<div class="route-doc">${docBlock(r.doc)}</div>`;
      else if (r.fallback || r.comment) body += `<div class="route-doc"><p>${snippet(r.fallback || r.comment)}</p></div>`;
      else body += '<div class="route-doc"><p class="muted">Extracted from the Go route dispatcher. Inspect the linked handler source for request/response field validation.</p></div>';

      if (r.management) {
        body += '<p class="route-access"><strong>Access:</strong> admin / management route (deny-by-default <code>adminGuard</code> + admin key or hub token check). ' +
          'Supply <code>Authorization: Bearer &lt;admin-key&gt;</code> when testing locally; credentials stay in browser memory only.</p>';
      }
      if (rec) body += `<h4>Recorded example</h4>${transcriptBlock(rec)}`;
      body += `<h4>Try it on your local ${esc(svc.title.toLowerCase())}</h4>` +
        renderLive({
          method: r.method,
          target: svc.id,
          path: r.path,
          id: '',
          stream: false,
          token: r.management || r.path.startsWith('/v1/'),
          body: tmpl,
        }, null);
      body += `<p class="route-src">Handler <code>${esc(r.handler)}</code> in ` +
        `<a class="src-link" rel="noopener noreferrer" href="${escAttr(`${ctx.repoUrl}/blob/main/${r.file}#L${r.line}`)}"><code>${esc(r.file)}:${r.line}</code></a>.</p>`;

      html += `<details class="route" id="${id}" data-route data-method="${r.method}" data-access="${r.management ? 'mgmt' : 'open'}" data-text="${escAttr(`${r.method} ${r.path} ${summary} ${r.handler}`.toLowerCase())}">` +
        `<summary><span class="verb verb-${r.method.toLowerCase()}">${r.method}</span><code class="route-path">${esc(r.path)}</code>` +
        `<span class="route-chips">${chips}</span><span class="route-sum">${snippet(summary)}</span></summary>` +
        `<div class="route-body">${body}</div></details>\n`;
      text.push(`${r.method} ${r.path} ${summary}`);
    }
    html += '</section>\n';
  }
  return { html, toc, text: text.join('\n') };
}
