/*
 * File: site/examples/apps/accounts-and-federation/app.js
 * Purpose: Zero-mock loopback inspection client for P2P-AI's Go Gateway (:8080),
 *          Universal Accounts service p2p-accounts (:8081), and Federation Hub
 *          listener (:8082). Calls verified real Go routes:
 *            - Gateway (:8080):    GET /health, GET /v1/status,
 *                                  GET /v1/admin/federation/{hub,members,clusters}
 *            - Accounts (:8081):   GET /healthz,
 *                                  GET /.well-known/oauth-authorization-server,
 *                                  GET /v1/config, GET /v1/keys,
 *                                  GET /v1/admin/accounts, GET /v1/admin/revocations
 *            - Federation (:8082): GET /health, GET /v1/member/identity
 *          Never fabricates mock responses when a local service is offline.
 *
 * Inputs:
 *   - Loopback base URLs for Gateway, Accounts, and Federation Hub (regex checked).
 *   - Optional Gateway admin/monitor key and Accounts admin key (memory only).
 *
 * Outputs:
 *   - KPI summary cards, OIDC/JWKS metadata table, Federation hub/member/cluster
 *     table, Gateway node reputation & NEXUS parity table, and bounded JSON log.
 *
 * Trust boundaries:
 *   - Operator browser on loopback -> local P2P-AI Go services on loopback only.
 *   - All JSON responses (including peer names, cluster labels, and account emails)
 *     are untrusted data rendered strictly through textContent.
 *
 * Security controls:
 *   - CWE-918 / NIST SC-7: strict loopback regex
 *     `/^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/` + port range 1..65535
 *     enforced before every fetch() call on all three service URLs.
 *   - CWE-79 / OWASP ASVS V5.3: zero innerHTML; DOM built via createElement + textContent.
 *   - CWE-522 / CWE-798 / NIST IA-5: tokens stay in DOM password inputs (memory only),
 *     never written to storage/cookies/URLs/logs, cleared via Clear Keys button.
 *   - CWE-113: bearer tokens allow-listed to printable ASCII without whitespace.
 *   - CWE-601: fetch enforces redirect: 'error' and credentials: 'omit'.
 *   - CWE-400: 15 s AbortController timeout per request and 40,000-char JSON cap.
 *
 * Dependencies: None (browser Fetch API and standard DOM APIs).
 */
'use strict';

/** Strict loopback-only URL allow-list (CWE-918, NIST SC-7). */
const LOOPBACK_RE = /^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/;

/** Printable ASCII bearer token check without spaces/CRLF (CWE-113). */
const HEADER_TOKEN_RE = /^[\x21-\x7e]{8,512}$/;

const FETCH_TIMEOUT_MS = 15000;
const MAX_JSON_CHARS = 40000;

const $ = (id) => document.getElementById(id);

/**
 * Validate a loopback-only base URL.
 * @param {string} raw   User-entered origin.
 * @param {string} name  Friendly label for error messages.
 * @returns {string}     Normalized loopback origin.
 */
function checkedLoopbackBase(raw, name) {
  const trimmed = String(raw || '').trim().replace(/\/+$/, '');
  const match = LOOPBACK_RE.exec(trimmed);
  // SECURITY: enforce exact loopback regex before any fetch() call (CWE-918).
  if (!match) {
    throw new Error(`${name} URL must match http://127.0.0.1:<port> or http://localhost:<port>.`);
  }
  if (match[2]) {
    const port = Number(match[2].slice(1));
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error(`${name} port must be an integer between 1 and 65535.`);
    }
  }
  return trimmed;
}

/** Validate an optional bearer token without logging its value (CWE-113, CWE-532). */
function checkedToken(raw, label) {
  const val = String(raw || '').trim();
  if (!val) return '';
  if (!HEADER_TOKEN_RE.test(val)) {
    throw new Error(`${label} must be 8–512 printable ASCII characters without spaces.`);
  }
  return val;
}

/** Update the status banner using textContent only (CWE-79). */
function setStatus(text, kind = '') {
  const el = $('statusLine');
  el.textContent = text;
  el.className = kind ? `status ${kind}` : 'status';
}

/** Create a safe table cell (CWE-79). */
function cell(text, cls = '') {
  const td = document.createElement('td');
  if (cls) td.className = cls;
  td.textContent = String(text ?? '');
  return td;
}

/** Create a styled status chip (CWE-79). */
function chip(text, kind = '') {
  const span = document.createElement('span');
  span.className = kind ? `chip chip-${kind}` : 'chip';
  span.textContent = String(text ?? '');
  return span;
}

/** Render KPI summary cards. */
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

/** Render a bounded raw JSON snapshot (CWE-400, CWE-79). */
function showRawJson(obj) {
  const text = typeof obj === 'string' ? obj : JSON.stringify(obj, null, 2);
  $('rawJson').textContent = text.length > MAX_JSON_CHARS
    ? `${text.slice(0, MAX_JSON_CHARS)}\n... (truncated)`
    : text;
}

/**
 * Perform a bounded loopback JSON GET request with redirect refusal.
 * Security: redirect: 'error' (CWE-601), credentials: 'omit', 15 s timeout (CWE-400).
 */
async function getJson(url, token = '') {
  const headers = {};
  if (token) headers.Authorization = `Bearer ${token}`;

  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), FETCH_TIMEOUT_MS);
  try {
    const res = await fetch(url, {
      method: 'GET',
      headers,
      redirect: 'error',
      credentials: 'omit',
      cache: 'no-store',
      signal: ctl.signal,
    });
    const text = await res.text();
    let data = null;
    try { data = JSON.parse(text); } catch { data = null; }
    return { ok: res.ok, status: res.status, data, text, error: null };
  } catch (err) {
    return {
      ok: false,
      status: 0,
      data: null,
      text: '',
      error: err instanceof TypeError
        ? 'unreachable on loopback (service offline or CORS blocked)'
        : String(err.message || err),
    };
  } finally {
    clearTimeout(timer);
  }
}

/** Render key-value rows into the Accounts table. */
function renderAccountsRows(pairs) {
  if (!pairs.length) {
    const tr = document.createElement('tr');
    const td = cell('No Accounts (:8081) data loaded yet.');
    td.colSpan = 2;
    tr.append(td);
    $('accountsBody').replaceChildren(tr);
    return;
  }
  const rows = pairs.map(([k, v]) => {
    const tr = document.createElement('tr');
    tr.append(cell(k), cell(v));
    return tr;
  });
  $('accountsBody').replaceChildren(...rows);
}

/** Render Federation Hub identity, members, and clusters rows. */
function renderFederationRows(rowsData) {
  if (!rowsData.length) {
    const tr = document.createElement('tr');
    const td = cell('No Federation Hub (:8082 / :8080) data loaded yet.');
    td.colSpan = 5;
    tr.append(td);
    $('fedBody').replaceChildren(tr);
    return;
  }
  const rows = rowsData.map((r) => {
    const tr = document.createElement('tr');
    const stTd = document.createElement('td');
    stTd.append(chip(r.statusText, r.statusKind));
    tr.append(
      cell(r.id),
      stTd,
      cell(r.clusterKind),
      cell(r.topology, 'num'),
      cell(r.reliability, 'num'),
    );
    return tr;
  });
  $('fedBody').replaceChildren(...rows);
}

/** Render Gateway node inventory with reputation and NEXUS parity confirmation. */
function renderGatewayNodes(nodes) {
  if (!nodes.length) {
    const tr = document.createElement('tr');
    const td = cell('No attached nodes loaded (start Gateway on :8080 and enter admin key for /v1/status).');
    td.colSpan = 5;
    tr.append(td);
    $('gwNodesBody').replaceChildren(tr);
    return;
  }
  const rows = nodes.map((n) => {
    const tr = document.createElement('tr');
    const stTd = document.createElement('td');
    const st = String(n.state || 'unknown');
    const kind = st === 'ready' ? 'ok' : (st === 'offline' || st === 'quarantined' ? 'bad' : 'warn');
    stTd.append(chip(`${st} · ${String(n.trust || '-')}`, kind));

    const engine = n.model_engine
      ? `${n.model_engine}${n.nexus_version ? ` (${n.nexus_version})` : ''}`
      : 'ollama';
    const rep = n.reputation && typeof n.reputation.score === 'number'
      ? `${n.reputation.score.toFixed(3)}${n.reputation.quarantined ? ' (quarantined)' : ''}`
      : 'n/a (non-public or off)';
    const parity = Array.isArray(n.nexus_parity_models) && n.nexus_parity_models.length
      ? n.nexus_parity_models.join(', ')
      : 'none confirmed';

    tr.append(
      cell(String(n.name || n.id || 'unnamed')),
      stTd,
      cell(engine),
      cell(rep, 'num'),
      cell(parity),
    );
    return tr;
  });
  $('gwNodesBody').replaceChildren(...rows);
}

/** Probe Universal Accounts p2p-accounts (:8081). */
async function probeAccounts() {
  const base = checkedLoopbackBase($('acctBase').value, 'Accounts');
  const acctKey = checkedToken($('acctKey').value, 'Accounts admin key');

  const [health, meta, cfg, jwks] = await Promise.all([
    getJson(`${base}/healthz`),
    getJson(`${base}/.well-known/oauth-authorization-server`),
    getJson(`${base}/v1/config`),
    getJson(`${base}/v1/keys`),
  ]);

  const rows = [];
  rows.push(['GET /healthz', health.ok ? `HTTP 200 (ok=${String(health.data?.ok ?? true)})` : (health.error || `HTTP ${health.status}`)]);

  if (meta.ok && meta.data) {
    rows.push(['OIDC issuer', String(meta.data.issuer || '-')]);
    rows.push(['PKCE methods', Array.isArray(meta.data.code_challenge_methods_supported) ? meta.data.code_challenge_methods_supported.join(', ') : '-']);
    rows.push(['Scopes supported', Array.isArray(meta.data.scopes_supported) ? meta.data.scopes_supported.join(', ') : '-']);
    rows.push(['Access token lifetime', meta.data.access_token_lifetime ? `${meta.data.access_token_lifetime} s` : '-']);
  }
  if (cfg.ok && cfg.data) {
    rows.push(['Signup mode (/v1/config)', String(cfg.data.signup || '-')]);
  }
  if (jwks.ok && Array.isArray(jwks.data?.keys)) {
    for (const k of jwks.data.keys) {
      rows.push([
        `JWKS key (${String(k.kid || 'unknown')})`,
        `${String(k.kty || '')}/${String(k.crv || '')} alg=${String(k.alg || '')} x=${String(k.x || '').slice(0, 20)}…`,
      ]);
    }
  }

  let adminSummary = null;
  if (acctKey && health.ok) {
    const [accts, revs] = await Promise.all([
      getJson(`${base}/v1/admin/accounts`, acctKey),
      getJson(`${base}/v1/admin/revocations`, acctKey),
    ]);
    const acctCount = Array.isArray(accts.data?.accounts) ? accts.data.accounts.length : (accts.ok ? 0 : `HTTP ${accts.status}`);
    const revCount = Array.isArray(revs.data?.revocations) ? revs.data.revocations.length : (revs.ok ? 0 : `HTTP ${revs.status}`);
    rows.push(['Admin accounts (/v1/admin/accounts)', String(acctCount)]);
    rows.push(['Active revocations (/v1/admin/revocations)', String(revCount)]);
    adminSummary = { accounts: accts.data ?? accts.status, revocations: revs.data ?? revs.status };
  }

  renderAccountsRows(rows);
  return {
    ok: health.ok,
    kpi: { label: 'Accounts (:8081)', value: health.ok ? 'healthy (/healthz)' : 'offline' },
    raw: { health: health.data ?? health.error, metadata: meta.data, config: cfg.data, jwks: jwks.data, admin: adminSummary },
  };
}

/** Probe Federation Hub (:8082) + Gateway federation monitor/admin routes (:8080). */
async function probeFederation() {
  const fedBase = checkedLoopbackBase($('fedBase').value, 'Federation Hub');
  const gwBase = checkedLoopbackBase($('gwBase').value, 'Gateway');
  const gwKey = checkedToken($('gwKey').value, 'Gateway key');

  const [fedHealth, fedIdent] = await Promise.all([
    getJson(`${fedBase}/health`),
    getJson(`${fedBase}/v1/member/identity`),
  ]);

  const rows = [];
  if (fedHealth.ok) {
    rows.push({
      id: `Hub listener (${String(fedIdent.data?.hub_id || 'connected')})`,
      statusText: `online · ${String(fedHealth.data?.members_connected ?? 0)} linked`,
      statusKind: 'ok',
      clusterKind: fedIdent.ok ? `Ed25519 ${String(fedIdent.data?.hub_public_key_hex || '').slice(0, 16)}…` : 'identity unreadable',
      topology: 'listener :8082',
      reliability: '-',
    });
  } else {
    rows.push({
      id: 'Hub listener (:8082)',
      statusText: fedHealth.error || `HTTP ${fedHealth.status}`,
      statusKind: 'warn',
      clusterKind: 'HTTPS-only in production (see note)',
      topology: '-',
      reliability: '-',
    });
  }

  let adminRaw = null;
  let memberCount = 0;
  if (gwKey) {
    const [hubInfo, membersRes, clustersRes] = await Promise.all([
      getJson(`${gwBase}/v1/admin/federation/hub`, gwKey),
      getJson(`${gwBase}/v1/admin/federation/members`, gwKey),
      getJson(`${gwBase}/v1/admin/federation/clusters`, gwKey),
    ]);
    adminRaw = {
      hub: hubInfo.data ?? hubInfo.status,
      members: membersRes.data ?? membersRes.status,
      clusters: clustersRes.data ?? clustersRes.status,
    };
    const members = Array.isArray(membersRes.data?.members) ? membersRes.data.members : [];
    memberCount = members.length;
    for (const m of members) {
      const st = String(m.status || 'unknown');
      const kind = st === 'approved' ? 'ok' : (st === 'revoked' ? 'bad' : 'warn');
      rows.push({
        id: String(m.label || m.member_id || 'member'),
        statusText: `${st} · ${String(m.trust || 'public')}`,
        statusKind: kind,
        clusterKind: `${String(m.cluster || 'unassigned')} (${String(m.kind || 'go')})`,
        topology: `${String(m.gateways ?? 1)} gw · depth ${String(m.depth ?? 0)}`,
        reliability: typeof m.reliability === 'number' ? m.reliability.toFixed(4) : '-',
      });
    }
    const clusters = Array.isArray(clustersRes.data?.clusters) ? clustersRes.data.clusters : [];
    if (clusters.length) {
      rows.push({
        id: `Clusters (${clusters.length})`,
        statusText: 'configured',
        statusKind: 'ok',
        clusterKind: clusters.map((c) => String(c.name || '')).join(', '),
        topology: 'max 64',
        reliability: '-',
      });
    }
  }

  renderFederationRows(rows);
  return {
    ok: fedHealth.ok || Boolean(adminRaw),
    kpi: {
      label: 'Federation (:8082)',
      value: fedHealth.ok
        ? `${String(fedHealth.data?.members_connected ?? 0)} connected`
        : (memberCount ? `${memberCount} via :8080` : 'offline / HTTPS'),
    },
    raw: { listener_health: fedHealth.data ?? fedHealth.error, member_identity: fedIdent.data ?? fedIdent.error, admin: adminRaw },
  };
}

/** Probe Go Gateway (:8080) health and optional /v1/status. */
async function probeGateway() {
  const gwBase = checkedLoopbackBase($('gwBase').value, 'Gateway');
  const gwKey = checkedToken($('gwKey').value, 'Gateway key');

  const health = await getJson(`${gwBase}/health`);
  let statusRes = null;
  let nodes = [];
  if (health.ok && gwKey) {
    statusRes = await getJson(`${gwBase}/v1/status`, gwKey);
    if (statusRes.ok && Array.isArray(statusRes.data?.nodes)) {
      nodes = statusRes.data.nodes;
    }
  }
  renderGatewayNodes(nodes);
  return {
    ok: health.ok,
    kpi: {
      label: 'Gateway (:8080)',
      value: health.ok ? `${String(health.data?.status || 'ok')} (${nodes.length} nodes)` : 'offline',
    },
    raw: { health: health.data ?? health.error, status: statusRes ? (statusRes.data ?? statusRes.status) : 'enter admin key' },
  };
}

async function runAction(kind) {
  try {
    setStatus('Probing local loopback services…');
    if (kind === 'accounts') {
      const a = await probeAccounts();
      renderKpis([a.kpi]);
      showRawJson(a.raw);
      setStatus(a.ok ? 'Accounts (:8081) discovery & JWKS synced.' : 'Accounts (:8081) not reachable on loopback.', a.ok ? 'ok' : 'warn');
      return;
    }
    if (kind === 'federation') {
      const f = await probeFederation();
      renderKpis([f.kpi]);
      showRawJson(f.raw);
      setStatus(f.ok ? 'Federation telemetry synced.' : 'Federation Hub (:8082) not reachable over loopback HTTP.', f.ok ? 'ok' : 'warn');
      return;
    }
    if (kind === 'gateway') {
      const g = await probeGateway();
      renderKpis([g.kpi]);
      showRawJson(g.raw);
      setStatus(g.ok ? 'Gateway (:8080) synced.' : 'Gateway (:8080) not reachable on loopback.', g.ok ? 'ok' : 'warn');
      return;
    }
    const [g, a, f] = await Promise.all([probeGateway(), probeAccounts(), probeFederation()]);
    renderKpis([g.kpi, a.kpi, f.kpi]);
    showRawJson({ gateway: g.raw, accounts: a.raw, federation: f.raw });
    const up = [g.ok, a.ok, f.ok].filter(Boolean).length;
    setStatus(
      up > 0
        ? `Probed all 3 loopback services: ${up}/3 reachable.`
        : 'No local P2P-AI services answered on loopback. Start Gateway (:8080), p2p-accounts (:8081), or Federation Hub (:8082) and serve this folder on http://127.0.0.1.',
      up === 3 ? 'ok' : up > 0 ? 'warn' : 'bad',
    );
  } catch (err) {
    setStatus(err.message, 'bad');
  }
}

$('probeAll').addEventListener('click', () => runAction('all'));
$('probeAccounts').addEventListener('click', () => runAction('accounts'));
$('probeFed').addEventListener('click', () => runAction('federation'));
$('probeGateway').addEventListener('click', () => runAction('gateway'));
$('wipeKeys').addEventListener('click', () => {
  $('gwKey').value = '';
  $('acctKey').value = '';
  setStatus('Cleared in-memory Gateway and Accounts keys.', 'ok');
});

const isLocalLoopback = (location.hostname === '127.0.0.1' || location.hostname === 'localhost')
  && location.protocol === 'http:';
if (!isLocalLoopback) {
  setStatus(
    'Serve this folder over local loopback HTTP (for example: node site/tools/serve.mjs --port 8099) to inspect your live Gateway, Accounts, and Federation Hub.',
    'warn',
  );
}
