/*
 * File: site/examples/apps/peer-mesh-console/app.js
 * Purpose: Operator inspection console for a running P2P-AI Go Gateway on
 *          loopback. Queries real gateway routes:
 *            - GET  /health
 *            - GET  /v1/models
 *            - GET  /v1/status                      (admin key)
 *            - POST /v1/admin/scheduler/explain     (admin key, dry run)
 *          No simulated data or mock peers exist in this client.
 *
 * Inputs:
 *   - Loopback gateway URL (checked via strict regex).
 *   - Optional user API key and admin key (memory only, never persisted).
 *   - Dry-run explain parameters: model name, context_tokens, trust level.
 *
 * Outputs:
 *   - Live KPI cards, model catalog table, per-peer device/VRAM ledger table,
 *     ranked scheduler candidate table, exclusion table, and bounded JSON view.
 *
 * Trust boundaries:
 *   - Local operator browser -> P2P-AI Go Gateway loopback HTTP API.
 *   - Gateway JSON responses (including peer names, model digests, and node
 *     metadata originating from volunteers) are treated as untrusted text.
 *
 * Security controls:
 *   - CWE-918 / NIST SC-7: strict loopback regex
 *     `/^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/` + port range 1..65535.
 *   - CWE-79 / OWASP ASVS V5.3: zero raw HTML DOM injection; every table cell,
 *     badge, and JSON block is built with document.createElement and textContent.
 *   - CWE-522 / CWE-798 / NIST IA-5: admin and user keys are never saved in
 *     localStorage/sessionStorage/cookies, never logged, and cleared on click.
 *   - CWE-113: header tokens allow-listed to printable ASCII without whitespace.
 *   - CWE-20: model name, context_tokens (1..131072), and trust level validated
 *     against strict allow-lists before sending.
 *   - CWE-601: fetch uses redirect: 'error'.
 *   - CWE-400: 15 s request timeouts and 40,000-character raw JSON cap.
 *
 * Dependencies: None (standard browser Fetch API and DOM APIs).
 */
'use strict';

/** Strict loopback-only base URL pattern (CWE-918, NIST SC-7). */
const LOOPBACK_RE = /^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/;

/** Printable ASCII token validation without CR/LF or spaces (CWE-113). */
const HEADER_TOKEN_RE = /^[\x21-\x7e]{8,512}$/;

/** Model name pattern matching P2P-AI gateway allow-list (CWE-20). */
const MODEL_NAME_RE = /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$/;

/** Allowed trust levels for scheduler explain (CWE-20). */
const ALLOWED_TRUST = new Set(['public', 'trusted', 'private']);

const FETCH_TIMEOUT_MS = 15000;
const MAX_JSON_CHARS = 40000;

const $ = (id) => document.getElementById(id);

/**
 * Validate loopback-only gateway address.
 *
 * @param {string} raw  User-supplied base URL.
 * @returns {string}    Normalized loopback origin without trailing slash.
 * @throws {Error}      If non-loopback, wrong scheme, or invalid port.
 *
 * Security: Prevents sending admin credentials off-host (CWE-918, CWE-522).
 */
function checkedLoopbackBase(raw) {
  const trimmed = String(raw || '').trim().replace(/\/+$/, '');
  const match = LOOPBACK_RE.exec(trimmed);
  // SECURITY: enforce exact loopback regex before any fetch call (CWE-918).
  if (!match) {
    throw new Error('Gateway URL must match http://127.0.0.1:<port> or http://localhost:<port>.');
  }
  if (match[2]) {
    const port = Number(match[2].slice(1));
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error('Port must be an integer between 1 and 65535.');
    }
  }
  return trimmed;
}

/**
 * Validate an optional bearer credential from an input field.
 *
 * @param {string} raw  Credential text.
 * @returns {string}    Validated key or empty string.
 * @throws {Error}      If malformed characters are present.
 *
 * Security: Prevents header injection (CWE-113). Never logs the value (CWE-532).
 */
function checkedToken(raw) {
  const val = String(raw || '').trim();
  if (!val) return '';
  if (!HEADER_TOKEN_RE.test(val)) {
    throw new Error('Keys must be 8–512 printable ASCII characters without spaces.');
  }
  return val;
}

/**
 * Set a status line with plain text.
 *
 * @param {string} text       Message text.
 * @param {string} [kind]     CSS modifier: '', 'ok', 'bad', 'warn'.
 * @param {HTMLElement} [el]  Target status element.
 *
 * Security: textContent only (CWE-79).
 */
function setStatus(text, kind = '', el = $('connStatus')) {
  el.textContent = text;
  el.className = kind ? `status ${kind}` : 'status';
}

/**
 * Perform a bounded JSON HTTP request to the loopback gateway.
 *
 * @param {string} url     Full loopback URL.
 * @param {object} opts    Fetch options: method, token, body.
 * @returns {Promise<{status: number, ok: boolean, reqId: string, data: any, text: string}>}
 *
 * Security: Enforces timeout (CWE-400) and redirect refusal (CWE-601).
 */
async function requestJson(url, { method = 'GET', token = '', body = null } = {}) {
  const headers = {};
  if (body !== null) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;

  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), FETCH_TIMEOUT_MS);
  try {
    // SECURITY: redirect: 'error' prevents forwarding bearer keys to redirects (CWE-601).
    const res = await fetch(url, {
      method,
      headers,
      body: body !== null ? JSON.stringify(body) : undefined,
      redirect: 'error',
      signal: ctl.signal,
    });
    const text = await res.text();
    let data = null;
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
    return {
      status: res.status,
      ok: res.ok,
      reqId: res.headers.get('X-Request-Id') || 'none',
      data,
      text,
    };
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Create a table cell with optional CSS class and safe plain text.
 *
 * @param {string} text       Cell content.
 * @param {string} [cls]      Optional class name (e.g. 'num').
 * @returns {HTMLTableCellElement}
 *
 * Security: textContent prevents XSS from volunteer-supplied metadata (CWE-79).
 */
function cell(text, cls = '') {
  const td = document.createElement('td');
  if (cls) td.className = cls;
  td.textContent = text;
  return td;
}

/**
 * Create a styled chip span with safe plain text.
 *
 * @param {string} text  Badge text.
 * @param {string} kind  '', 'ok', 'warn', or 'bad'.
 * @returns {HTMLSpanElement}
 */
function chip(text, kind = '') {
  const span = document.createElement('span');
  span.className = kind ? `chip chip-${kind}` : 'chip';
  span.textContent = text;
  return span;
}

/**
 * Render KPI summary cards.
 *
 * @param {Array<{label: string, value: string}>} items
 */
function renderKpis(items) {
  const nodes = items.map(({ label, value }) => {
    const box = document.createElement('div');
    box.className = 'kpi';
    const l = document.createElement('span');
    l.className = 'kpi-label';
    l.textContent = label;
    const v = document.createElement('span');
    v.className = 'kpi-val';
    v.textContent = value;
    box.append(l, v);
    return box;
  });
  $('kpis').replaceChildren(...nodes);
}

/**
 * Render the GET /v1/models table.
 *
 * @param {Array<object>} models  Catalog entries from payload.data.
 */
function renderModels(models) {
  if (!models.length) {
    const tr = document.createElement('tr');
    const td = cell('No models reported (check key, trust level, or attached nodes).');
    td.colSpan = 5;
    tr.append(td);
    $('modelsBody').replaceChildren(tr);
    return;
  }
  const rows = models.map((m) => {
    const tr = document.createElement('tr');
    const p2p = m.p2p || {};
    const clusters = Array.isArray(p2p.clusters) ? p2p.clusters.join(', ') : '-';
    const digests = Array.isArray(p2p.digests)
      ? p2p.digests.map((d) => String(d).slice(0, 19)).join(', ')
      : '-';
    tr.append(
      cell(String(m.id || '')),
      cell(String(p2p.providers ?? '-'), 'num'),
      cell(clusters || '-'),
      cell(p2p.embeddings ? 'yes' : 'no'),
      cell(digests || '-'),
    );
    return tr;
  });
  $('modelsBody').replaceChildren(...rows);
}

/**
 * Map a node state string to a visual status modifier.
 *
 * @param {string} state
 * @returns {string}
 */
function stateKind(state) {
  if (state === 'ready') return 'ok';
  if (state === 'busy' || state === 'provisioning' || state === 'draining') return 'warn';
  if (state === 'offline' || state === 'quarantined') return 'bad';
  return '';
}

/**
 * Format device memory entries for one node.
 *
 * @param {Array<object>} devices
 * @returns {string}
 */
function formatDevices(devices) {
  if (!Array.isArray(devices) || !devices.length) return 'none reported';
  return devices.map((d, idx) => {
    const total = Number(d.total_gb ?? 0).toFixed(1);
    const reserved = Number(d.reserved_gb ?? 0).toFixed(1);
    const free = Number(d.free_gb ?? 0).toFixed(1);
    return `#${idx}: ${total} / ${reserved} / ${free}`;
  }).join(' | ');
}

/**
 * Render the GET /v1/status peer inventory table.
 *
 * @param {Array<object>} nodes  Node entries from gateway status response.
 */
function renderNodes(nodes) {
  if (!nodes.length) {
    const tr = document.createElement('tr');
    const td = cell('No nodes reported by GET /v1/status.');
    td.colSpan = 7;
    tr.append(td);
    $('nodesBody').replaceChildren(tr);
    return;
  }
  const rows = nodes.map((n) => {
    const tr = document.createElement('tr');
    const stateTd = document.createElement('td');
    const stateText = String(n.state || 'unknown');
    stateTd.append(chip(stateText, stateKind(stateText)));

    const engine = n.model_engine
      ? `${n.model_engine}${n.nexus_version ? ` (${n.nexus_version})` : ''}`
      : 'ollama';
    const speed = typeof n.tokens_per_s === 'number' && n.tokens_per_s > 0
      ? n.tokens_per_s.toFixed(1)
      : 'unmeasured';
    const failRate = typeof n.failure_rate === 'number'
      ? `${(n.failure_rate * 100).toFixed(1)}%`
      : '0.0%';

    tr.append(
      cell(String(n.name || n.id || 'unnamed')),
      stateTd,
      cell(String(n.trust || '-')),
      cell(engine),
      cell(formatDevices(n.devices)),
      cell(speed, 'num'),
      cell(failRate, 'num'),
    );
    return tr;
  });
  $('nodesBody').replaceChildren(...rows);
}

/**
 * Render raw JSON into the bounded diagnostics panel.
 *
 * @param {unknown} obj  Object to pretty-print.
 *
 * Security: Enforces MAX_JSON_CHARS cap (CWE-400) and textContent (CWE-79).
 */
function showRawJson(obj) {
  const text = typeof obj === 'string' ? obj : JSON.stringify(obj, null, 2);
  $('rawJson').textContent = text.length > MAX_JSON_CHARS
    ? `${text.slice(0, MAX_JSON_CHARS)}\n... (truncated)`
    : text;
}

/**
 * Check GET /health without credentials.
 */
async function checkHealthOnly() {
  let base;
  try {
    base = checkedLoopbackBase($('base').value);
  } catch (err) {
    setStatus(err.message, 'bad');
    return;
  }
  setStatus('Checking GET /health...');
  try {
    const res = await requestJson(`${base}/health`);
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.text.slice(0, 200)}`);
    renderKpis([
      { label: 'Gateway Health', value: String(res.data?.status || 'ok') },
      { label: 'Request ID', value: res.reqId },
    ]);
    showRawJson(res.data ?? res.text);
    setStatus(`Gateway healthy (HTTP ${res.status}, X-Request-Id: ${res.reqId}).`, 'ok');
  } catch (err) {
    setStatus(
      err instanceof TypeError
        ? 'Could not reach gateway on loopback. Is it running and is this page served from http://127.0.0.1 or http://localhost?'
        : `Health check failed: ${err.message}`,
      'bad',
    );
  }
}

/**
 * Query GET /health, GET /v1/models, and (when admin key is present) GET /v1/status.
 */
async function refreshAll() {
  let base;
  let userKey;
  let adminKey;
  try {
    base = checkedLoopbackBase($('base').value);
    userKey = checkedToken($('userKey').value);
    adminKey = checkedToken($('adminKey').value);
  } catch (err) {
    setStatus(err.message, 'bad');
    return;
  }

  setStatus('Querying /health, /v1/models, and /v1/status...');
  const kpis = [];

  try {
    const health = await requestJson(`${base}/health`);
    if (!health.ok) throw new Error(`/health returned HTTP ${health.status}`);
    kpis.push({ label: 'Gateway Health', value: String(health.data?.status || 'ok') });

    const modelToken = userKey || adminKey;
    if (modelToken) {
      const modelsRes = await requestJson(`${base}/v1/models`, { token: modelToken });
      if (modelsRes.ok && Array.isArray(modelsRes.data?.data)) {
        renderModels(modelsRes.data.data);
        kpis.push({ label: 'Catalog Models', value: String(modelsRes.data.data.length) });
        if (modelsRes.data.data.length > 0 && !$('explainModel').value.trim()) {
          $('explainModel').value = String(modelsRes.data.data[0].id || '');
        }
      } else {
        renderModels([]);
        kpis.push({ label: 'Catalog Models', value: `HTTP ${modelsRes.status}` });
      }
    } else {
      renderModels([]);
      kpis.push({ label: 'Catalog Models', value: 'Key needed' });
    }

    if (adminKey) {
      const statusRes = await requestJson(`${base}/v1/status`, { token: adminKey });
      if (!statusRes.ok) {
        renderNodes([]);
        kpis.push({ label: 'Nodes (/v1/status)', value: `HTTP ${statusRes.status}` });
        showRawJson(statusRes.data ?? statusRes.text);
        setStatus(`/v1/status returned HTTP ${statusRes.status}. Verify GATEWAY_ADMIN_KEY.`, 'warn');
      } else {
        const nodes = Array.isArray(statusRes.data?.nodes) ? statusRes.data.nodes : [];
        const ready = nodes.filter((n) => n.state === 'ready' || n.state === 'busy').length;
        renderNodes(nodes);
        kpis.push({ label: 'Registered Nodes', value: `${ready} active / ${nodes.length}` });
        kpis.push({
          label: 'Default Trust',
          value: String(statusRes.data?.node_trust || statusRes.data?.default_min_trust || 'trusted'),
        });
        showRawJson(statusRes.data);
        setStatus(`Synced health, models, and ${nodes.length} node(s) from /v1/status.`, 'ok');
      }
    } else {
      renderNodes([]);
      kpis.push({ label: 'Registered Nodes', value: 'Admin key needed' });
      showRawJson(health.data ?? health.text);
      setStatus('Health updated. Enter an admin key to load /v1/status and run scheduler explain.', 'warn');
    }

    renderKpis(kpis);
  } catch (err) {
    setStatus(
      err instanceof TypeError
        ? 'Could not reach gateway on loopback. Serve this folder from http://127.0.0.1 and verify the gateway is listening.'
        : `Refresh failed: ${err.message}`,
      'bad',
    );
  }
}

/**
 * Execute dry-run placement scoring via POST /v1/admin/scheduler/explain.
 *
 * Preconditions: Admin key entered in memory; valid model name and context size.
 * Security: Validates model regex, integer bounds, and trust allow-list (CWE-20).
 */
async function runSchedulerExplain() {
  const st = $('explainStatus');
  let base;
  let adminKey;
  try {
    base = checkedLoopbackBase($('base').value);
    adminKey = checkedToken($('adminKey').value);
  } catch (err) {
    setStatus(err.message, 'bad', st);
    return;
  }

  if (!adminKey) {
    setStatus('POST /v1/admin/scheduler/explain requires the gateway admin key.', 'bad', st);
    return;
  }

  const model = $('explainModel').value.trim();
  if (!MODEL_NAME_RE.test(model)) {
    setStatus('Model name contains unsupported characters or is empty.', 'bad', st);
    return;
  }

  const ctxTokens = Math.round(Number($('explainCtx').value));
  if (!Number.isInteger(ctxTokens) || ctxTokens < 1 || ctxTokens > 131072) {
    setStatus('context_tokens must be an integer between 1 and 131072.', 'bad', st);
    return;
  }

  const trust = $('explainTrust').value;
  if (!ALLOWED_TRUST.has(trust)) {
    setStatus('Trust must be public, trusted, or private.', 'bad', st);
    return;
  }

  setStatus('Running dry-run placement explanation...', '', st);
  try {
    const res = await requestJson(`${base}/v1/admin/scheduler/explain`, {
      method: 'POST',
      token: adminKey,
      body: { model, context_tokens: ctxTokens, trust },
    });
    showRawJson(res.data ?? res.text);
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}: ${res.text.slice(0, 260)}`);
    }

    const candidates = Array.isArray(res.data?.candidates) ? res.data.candidates : [];
    const excluded = Array.isArray(res.data?.excluded) ? res.data.excluded : [];

    if (!candidates.length) {
      const tr = document.createElement('tr');
      const td = cell('No eligible candidate nodes for this model, context length, and trust level.');
      td.colSpan = 6;
      tr.append(td);
      $('candidatesBody').replaceChildren(tr);
    } else {
      const cRows = candidates.map((c, idx) => {
        const tr = document.createElement('tr');
        const b = c.breakdown || c.scores || {};
        const breakdownStr = [
          `aff:${Number(b.affinity ?? 0).toFixed(1)}`,
          `head:${Number(b.headroom ?? 0).toFixed(1)}`,
          `q:${Number(b.queue ?? 0).toFixed(1)}`,
          `spd:${Number(b.speed ?? 0).toFixed(1)}`,
          `hlth:${Number(b.health ?? 0).toFixed(1)}`,
          `lat:${Number(b.latency ?? 0).toFixed(1)}`,
        ].join(' · ');
        const freeAfter = typeof c.free_after_gb === 'number'
          ? `${c.free_after_gb.toFixed(2)} GiB free`
          : '-';
        const devLabel = c.device !== undefined ? `dev #${c.device} (${freeAfter})` : freeAfter;
        const evicts = Array.isArray(c.evict) && c.evict.length ? c.evict.join(', ') : 'none';
        tr.append(
          cell(String(idx + 1), 'num'),
          cell(String(c.node || c.name || c.id || 'unknown')),
          cell(typeof c.score === 'number' ? c.score.toFixed(2) : '-', 'num'),
          cell(breakdownStr),
          cell(devLabel),
          cell(evicts),
        );
        return tr;
      });
      $('candidatesBody').replaceChildren(...cRows);
    }

    if (!excluded.length) {
      const tr = document.createElement('tr');
      const td = cell('No excluded nodes.');
      td.colSpan = 2;
      tr.append(td);
      $('excludedBody').replaceChildren(tr);
    } else {
      const eRows = excluded.map((e) => {
        const tr = document.createElement('tr');
        tr.append(
          cell(String(e.node || e.name || e.id || 'unknown')),
          cell(String(e.reason || 'excluded')),
        );
        return tr;
      });
      $('excludedBody').replaceChildren(...eRows);
    }

    const ctxGb = typeof res.data?.context_gb === 'number'
      ? ` · extra KV cache ${res.data.context_gb.toFixed(2)} GiB`
      : '';
    setStatus(
      `Explained placement: ${candidates.length} candidate(s), ${excluded.length} excluded${ctxGb} (dry run, nothing reserved).`,
      candidates.length ? 'ok' : 'warn',
      st,
    );
  } catch (err) {
    setStatus(`Explain failed: ${err.message}`, 'bad', st);
  }
}

$('refreshAll').addEventListener('click', refreshAll);
$('checkHealth').addEventListener('click', checkHealthOnly);
$('runExplain').addEventListener('click', runSchedulerExplain);
$('wipeKeys').addEventListener('click', () => {
  $('userKey').value = '';
  $('adminKey').value = '';
  setStatus('Cleared in-memory user and admin keys.', 'ok');
});

const isLocalLoopback = (location.hostname === '127.0.0.1' || location.hostname === 'localhost')
  && location.protocol === 'http:';
if (!isLocalLoopback) {
  setStatus(
    'Serve this folder over local loopback HTTP (for example: python3 -m http.server 8099 --bind 127.0.0.1) to inspect your running P2P-AI gateway.',
    'warn',
  );
}
