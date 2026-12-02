/*
 * File: site/examples/apps/p2p-web-chat/app.js
 * Purpose: Browser client for the P2P-AI Go Gateway OpenAI-compatible HTTP API.
 *          Loads live catalog models from GET /v1/models and streams multi-turn
 *          chat completions via POST /v1/chat/completions (text/event-stream).
 *          There is no mock or simulated engine; every response comes from a
 *          real running P2P-AI gateway and its attached P2P node(s).
 *
 * Inputs:
 *   - Loopback gateway URL (validated against strict regex).
 *   - User API key from the password input (held in memory only, never saved).
 *   - Model selection, optional X-P2P-Trust header, generation options, prompt.
 *
 * Outputs:
 *   - Streamed assistant responses rendered as plain text nodes.
 *   - Gateway correlation metadata (X-Request-Id, X-P2P-Job-Id) and SSE frames.
 *
 * Trust boundaries:
 *   - Browser (untrusted UI context) -> P2P-AI Go Gateway (loopback HTTP API).
 *   - Model text and SSE payloads are untrusted data coming back from remote
 *     contributor nodes over the P2P network.
 *
 * Security controls:
 *   - CWE-918 / NIST SC-7 (SSRF / egress restriction): strict loopback regex
 *     `/^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/` plus port 1..65535
 *     check refuses remote hosts, HTTPS downgrade tricks, userinfo, and paths.
 *   - CWE-79 / OWASP ASVS V5.3 (XSS prevention): zero raw HTML DOM injection;
 *     all DOM writes use createElement and textContent exclusively.
 *   - CWE-522 / CWE-798 / NIST IA-5 (Credential protection): bearer API key is
 *     read only at send time, never written to localStorage/sessionStorage/logs,
 *     and never placed in URLs; explicit "Clear API Key" wipes the field.
 *   - CWE-113 (Header injection): API key validated against visible ASCII
 *     without CR/LF or whitespace; X-P2P-Trust allow-listed to exact tokens.
 *   - CWE-400 / NIST SC-5 (Resource exhaustion): AbortController Stop button,
 *     hard timeouts (15 s catalog, 300 s stream), bounded conversation history
 *     (MAX_HISTORY), bounded wire log (MAX_WIRE_CHARS), bounded input lengths.
 *   - CWE-601: fetch uses redirect: 'error' to refuse gateway redirects.
 *
 * Dependencies: None (browser Fetch API, ReadableStream, TextDecoder).
 */
'use strict';

/** Strict loopback-only base URL pattern (CWE-918, NIST SC-7). */
const LOOPBACK_RE = /^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/;

/** Visible ASCII API key pattern without whitespace or control chars (CWE-113). */
const HEADER_TOKEN_RE = /^[\x21-\x7e]{8,512}$/;

/** Exact allow-list for optional X-P2P-Trust header (CWE-20). */
const ALLOWED_TRUST = new Set(['', 'public', 'trusted', 'private']);

const MAX_HISTORY = 20;
const MAX_WIRE_CHARS = 24000;
const MAX_PROMPT_CHARS = 4000;
const MAX_SYSTEM_CHARS = 1000;
const CATALOG_TIMEOUT_MS = 15000;
const STREAM_TIMEOUT_MS = 300000;

const $ = (id) => document.getElementById(id);

/** @type {Array<{role: 'user'|'assistant', content: string}>} */
const history = [];

/** @type {AbortController|null} */
let activeController = null;

/**
 * Validate and normalize the P2P-AI Gateway loopback URL.
 *
 * @param {string} raw  User-entered base URL (e.g. "http://127.0.0.1:8080").
 * @returns {string}    Normalized origin with no trailing slash.
 * @throws {Error}      If the address is not plain HTTP on loopback with a valid port.
 *
 * Security: Defends against SSRF and credential leakage to non-local hosts
 * (CWE-918, CWE-522, NIST SC-7).
 */
function checkedLoopbackBase(raw) {
  const trimmed = String(raw || '').trim().replace(/\/+$/, '');
  const match = LOOPBACK_RE.exec(trimmed);
  // SECURITY: enforce exact loopback origin regex before constructing any URL (CWE-918).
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
 * Validate the in-memory API key string for safe HTTP Authorization header use.
 *
 * @param {string} raw  Value from the password input.
 * @returns {string}    Validated token, or empty string if omitted.
 * @throws {Error}      If non-empty token contains whitespace or control chars.
 *
 * Security: Prevents CRLF header injection (CWE-113) and avoids silently
 * sending malformed credentials; key is never persisted or logged (CWE-532).
 */
function checkedApiKey(raw) {
  const key = String(raw || '').trim();
  if (!key) return '';
  // SECURITY: allow-list visible ASCII only so CR/LF cannot enter headers (CWE-113).
  if (!HEADER_TOKEN_RE.test(key)) {
    throw new Error('API key must be 8–512 printable ASCII characters with no spaces.');
  }
  return key;
}

/**
 * Parse and clamp a numeric input to an inclusive [lo, hi] range.
 *
 * @param {string} id        DOM element id.
 * @param {number} lo        Minimum allowed value.
 * @param {number} hi        Maximum allowed value.
 * @param {number} fallback  Default when input is non-finite.
 * @returns {number}
 *
 * Security: Bounds request parameters client-side before gateway validation (CWE-20).
 */
function clampNumber(id, lo, hi, fallback) {
  const val = Number($(id).value);
  return Number.isFinite(val) ? Math.min(hi, Math.max(lo, val)) : fallback;
}

/**
 * Update a status paragraph safely using textContent.
 *
 * @param {string} text  Message to display.
 * @param {string} kind  CSS class modifier: '', 'ok', 'bad', or 'warn'.
 * @param {HTMLElement} [el] Target status element.
 *
 * Security: textContent only prevents DOM XSS (CWE-79).
 */
function setStatus(text, kind = '', el = $('status')) {
  el.textContent = text;
  el.className = kind ? `status ${kind}` : 'status';
}

/**
 * Append a line to the bounded wire log.
 *
 * @param {string} line  Plain-text line (must never contain API keys).
 *
 * Security: Enforces MAX_WIRE_CHARS cap (CWE-400) and textContent (CWE-79).
 */
function appendWire(line) {
  const wire = $('wire');
  if (wire.textContent.length >= MAX_WIRE_CHARS) return;
  const remaining = MAX_WIRE_CHARS - wire.textContent.length;
  wire.textContent += `${line}\n`.slice(0, remaining);
}

/**
 * Append a chat bubble to the conversation log and return its text container.
 *
 * @param {'user'|'assistant'} role  Speaker role.
 * @param {string} text              Initial text content.
 * @returns {HTMLDivElement}         Element whose textContent updates during streaming.
 *
 * Security: Constructs nodes via createElement and assigns textContent only (CWE-79).
 */
function addMessageBubble(role, text) {
  const wrap = document.createElement('div');
  wrap.className = role === 'user' ? 'msg msg-user' : 'msg msg-assistant';

  const label = document.createElement('span');
  label.className = 'msg-role';
  label.textContent = role === 'user' ? 'You' : 'P2P-AI Node';

  const body = document.createElement('div');
  // SECURITY: textContent ensures untrusted model output cannot inject HTML/JS (CWE-79).
  body.textContent = text;

  wrap.append(label, body);
  $('log').append(wrap);
  $('log').scrollTop = $('log').scrollHeight;
  return body;
}

/**
 * Build request headers with optional Bearer key and validated X-P2P-Trust.
 *
 * @param {boolean} withJson  Include Content-Type: application/json.
 * @returns {Record<string, string>}
 *
 * Security: Strict header allow-list; API key stays in memory only (CWE-113, CWE-522).
 */
function buildHeaders(withJson) {
  const headers = {};
  if (withJson) headers['Content-Type'] = 'application/json';
  const key = checkedApiKey($('apiKey').value);
  if (key) headers.Authorization = `Bearer ${key}`;
  const trust = $('trust').value;
  if (!ALLOWED_TRUST.has(trust)) {
    throw new Error('Invalid X-P2P-Trust selection.');
  }
  if (trust) headers['X-P2P-Trust'] = trust;
  return headers;
}

/**
 * Fetch the live model catalog from GET /v1/models and populate the dropdown.
 *
 * Preconditions: Gateway must be reachable on loopback with valid CORS or
 *                same-origin loopback serving, and a valid user API key entered.
 * Security: Enforces loopback URL, redirect refusal, timeout, and safe DOM creation.
 */
async function loadModels() {
  const connEl = $('connStatus');
  let base;
  let headers;
  try {
    base = checkedLoopbackBase($('base').value);
    headers = buildHeaders(false);
  } catch (err) {
    setStatus(err.message, 'bad', connEl);
    return;
  }

  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), CATALOG_TIMEOUT_MS);
  setStatus('Loading live catalog from GET /v1/models...', '', connEl);

  try {
    // SECURITY: redirect: 'error' refuses redirect-based credential forwarding (CWE-601).
    const res = await fetch(`${base}/v1/models`, {
      method: 'GET',
      headers,
      redirect: 'error',
      signal: ctl.signal,
    });
    if (res.status === 401) {
      throw new Error('HTTP 401 Unauthorized — paste a user API key created via POST /v1/admin/keys.');
    }
    if (!res.ok) {
      const text = await res.text();
      throw new Error(`HTTP ${res.status}: ${text.slice(0, 240)}`);
    }
    const payload = await res.json();
    const models = Array.isArray(payload.data) ? payload.data : [];
    const options = models.map((entry) => {
      const opt = document.createElement('option');
      const id = String(entry.id || '');
      const providers = entry.p2p && typeof entry.p2p.providers === 'number'
        ? ` (${entry.p2p.providers} peer${entry.p2p.providers === 1 ? '' : 's'})`
        : '';
      opt.value = id;
      // SECURITY: textContent prevents XSS from untrusted catalog metadata (CWE-79).
      opt.textContent = `${id}${providers}`;
      return opt;
    });
    $('model').replaceChildren(...options);
    if (models.length === 0) {
      setStatus('Gateway answered 200, but zero P2P models are online for this key/trust level.', 'warn', connEl);
    } else {
      const reqId = res.headers.get('X-Request-Id') || 'none';
      setStatus(`Loaded ${models.length} live model(s) from P2P catalog (X-Request-Id: ${reqId}).`, 'ok', connEl);
    }
  } catch (err) {
    if (err.name === 'AbortError') {
      setStatus('Timed out waiting for GET /v1/models.', 'bad', connEl);
    } else if (err instanceof TypeError) {
      setStatus('Could not reach gateway. Start the P2P-AI stack on loopback and serve this page from http://127.0.0.1 or http://localhost.', 'bad', connEl);
    } else {
      setStatus(`Could not load models: ${err.message}`, 'bad', connEl);
    }
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Send the current prompt + conversation history to POST /v1/chat/completions
 * with stream: true and render SSE deltas incrementally.
 *
 * Security: Bounds prompt/system/history lengths (CWE-400), refuses redirects
 * (CWE-601), renders streamed text with textContent only (CWE-79), and wires
 * Stop button to AbortController so the gateway cancels the node job.
 */
async function sendChat() {
  const promptText = $('prompt').value.trim().slice(0, MAX_PROMPT_CHARS);
  if (!promptText) {
    setStatus('Enter a message before sending.', 'warn');
    return;
  }

  let base;
  let headers;
  try {
    base = checkedLoopbackBase($('base').value);
    headers = buildHeaders(true);
  } catch (err) {
    setStatus(err.message, 'bad');
    return;
  }

  const modelId = $('model').value;
  if (!modelId) {
    setStatus('Load models first so a live P2P catalog model is selected.', 'bad');
    return;
  }

  history.push({ role: 'user', content: promptText });
  while (history.length > MAX_HISTORY) history.shift();
  addMessageBubble('user', promptText);
  $('prompt').value = '';

  const assistantBody = addMessageBubble('assistant', '');
  $('wire').textContent = '';

  const systemText = $('system').value.trim().slice(0, MAX_SYSTEM_CHARS);
  const messages = systemText
    ? [{ role: 'system', content: systemText }, ...history]
    : [...history];

  const requestBody = {
    model: modelId,
    stream: true,
    max_tokens: Math.round(clampNumber('maxTokens', 1, 4096, 256)),
    temperature: clampNumber('temp', 0, 2, 0.7),
    messages,
  };

  activeController = new AbortController();
  // SECURITY: hard stream timeout prevents hung sockets from exhausting resources (CWE-400).
  const timer = setTimeout(() => activeController.abort(), STREAM_TIMEOUT_MS);
  $('send').disabled = true;
  $('stop').disabled = false;

  const t0 = performance.now();
  let firstTokenMs = null;
  let sseEvents = 0;
  let answer = '';
  let finishReason = null;
  setStatus('Dispatching signed job to P2P node via gateway...');

  try {
    const res = await fetch(`${base}/v1/chat/completions`, {
      method: 'POST',
      headers,
      body: JSON.stringify(requestBody),
      redirect: 'error',
      signal: activeController.signal,
    });

    const reqId = res.headers.get('X-Request-Id') || 'none';
    const jobId = res.headers.get('X-P2P-Job-Id') || 'none';
    appendWire(`# HTTP ${res.status} | X-Request-Id: ${reqId} | X-P2P-Job-Id: ${jobId}`);

    if (!res.ok || !res.body) {
      const errText = await res.text();
      throw new Error(`HTTP ${res.status}: ${errText.slice(0, 320)}`);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';

    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      let sepIdx;
      while ((sepIdx = buffer.indexOf('\n\n')) >= 0) {
        const block = buffer.slice(0, sepIdx);
        buffer = buffer.slice(sepIdx + 2);
        for (const rawLine of block.split('\n')) {
          const line = rawLine.replace(/\r$/, '');
          if (line.startsWith(': p2p ')) {
            appendWire(line);
            continue;
          }
          if (!line.startsWith('data:')) continue;
          const payload = line.slice(5).trim();
          appendWire(`data: ${payload}`);
          if (payload === '[DONE]') continue;

          let chunk;
          try {
            chunk = JSON.parse(payload);
          } catch {
            continue;
          }
          sseEvents += 1;
          const choice = Array.isArray(chunk.choices) ? chunk.choices[0] || {} : {};
          const delta = choice.delta && typeof choice.delta.content === 'string'
            ? choice.delta.content
            : '';
          if (delta) {
            if (firstTokenMs === null) firstTokenMs = performance.now() - t0;
            answer += delta;
            // SECURITY: textContent neutralizes untrusted model output (CWE-79).
            assistantBody.textContent = answer;
            $('log').scrollTop = $('log').scrollHeight;
          }
          if (choice.finish_reason) finishReason = choice.finish_reason;
        }
      }
    }

    history.push({ role: 'assistant', content: answer });
    const elapsedSec = ((performance.now() - t0) / 1000).toFixed(2);
    const ttft = firstTokenMs === null ? 'n/a' : `${Math.round(firstTokenMs)} ms`;
    setStatus(
      `Done (${finishReason || 'stream closed'}) · TTFT ${ttft} · ${sseEvents} events in ${elapsedSec} s · job ${jobId}.`,
      'ok',
    );
  } catch (err) {
    if (err.name === 'AbortError') {
      if (answer) history.push({ role: 'assistant', content: answer });
      setStatus('Stream stopped. Gateway receives disconnect and issues signed cancel_job to node.', 'warn');
    } else {
      history.pop();
      if (err instanceof TypeError) {
        setStatus('Network error reaching gateway. Verify loopback server and CORS origin.', 'bad');
      } else {
        setStatus(err.message, 'bad');
      }
    }
  } finally {
    clearTimeout(timer);
    activeController = null;
    $('send').disabled = false;
    $('stop').disabled = true;
  }
}

$('loadModels').addEventListener('click', loadModels);
$('send').addEventListener('click', sendChat);
$('stop').addEventListener('click', () => {
  if (activeController) activeController.abort();
});
$('clear').addEventListener('click', () => {
  history.length = 0;
  $('log').replaceChildren();
  $('wire').textContent = '';
  setStatus('Conversation cleared.');
});
$('wipeKey').addEventListener('click', () => {
  $('apiKey').value = '';
  setStatus('In-memory API key cleared.', 'ok', $('connStatus'));
});

// SECURITY: warn when opened from a remote origin or file:// so users serve
// this folder over local loopback HTTP (NIST SC-7).
const isLocalLoopback = (location.hostname === '127.0.0.1' || location.hostname === 'localhost')
  && location.protocol === 'http:';
if (!isLocalLoopback) {
  setStatus(
    'Serve this folder locally (for example: python3 -m http.server 8099 --bind 127.0.0.1) and open http://127.0.0.1:8099/ to talk to your local P2P-AI gateway.',
    'warn',
    $('connStatus'),
  );
}
