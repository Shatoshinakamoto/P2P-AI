/**
 * P2P-AI Node Manager dashboard script (served from /static/app.js).
 *
 * Polls the manager's API (/api/status every 3 s, /api/config every 15 s, /api/logs every 2 s when the manager
 * controls the node) and fills the page. Start/stop, settings and the enrollment token are sent as JSON POSTs.
 *
 * SECURITY:
 * - Every value is written with textContent / value, never innerHTML, so data from the node, its log or node.json
 *   cannot inject markup or script (CWE-79). Inputs are built with createElement.
 * - Requests are same-origin and carry the HttpOnly session cookie automatically; the script never sees it. Each
 *   POST sends the per-session CSRF token from /api/session in the X-P2PM-CSRF header (CWE-352).
 * - The enrollment token is sent once and the field is cleared; nothing is stored in localStorage (CWE-922).
 */
"use strict";

const $ = (id) => document.getElementById(id);
let csrf = "";
let canControl = false;
let logAfter = -1;
let currentSettings = null; // settings as last loaded, to send only what the user changed
let configValid = false;
let formBuilt = false;
let formDirty = false;

/** Set an element's text; null/undefined/"" show as an en dash. */
function setText(id, value) {
  $(id).textContent = value === null || value === undefined || value === "" ? "–" : String(value);
}

/** Replace a list's items with one text item per value. */
function setList(id, values, empty) {
  const ul = $(id);
  ul.replaceChildren();
  for (const v of values.length ? values : [empty]) {
    const li = document.createElement("li");
    li.textContent = v;
    ul.appendChild(li);
  }
}

/** Replace a table body with key/value rows (values are JSON-formatted when they are not strings). */
function setRows(id, obj) {
  const tb = $(id);
  tb.replaceChildren();
  for (const [k, v] of Object.entries(obj)) {
    const tr = document.createElement("tr");
    const a = document.createElement("td");
    const b = document.createElement("td");
    a.textContent = k;
    b.textContent = typeof v === "string" ? v : JSON.stringify(v);
    tr.append(a, b);
    tb.appendChild(tr);
  }
}

function setState(label, cls) {
  const el = $("state");
  el.textContent = label;
  el.className = "pill " + cls;
}

/** Show a short message at the top of the page (bad = error styling). */
function notice(text, bad) {
  const el = $("notice");
  el.hidden = !text;
  el.textContent = text || "";
  el.className = "notice" + (bad ? " bad" : "");
}

/** Fetch JSON from the manager API; a 401 means the session expired and the page says so. */
async function getJSON(path) {
  const r = await fetch(path, { credentials: "same-origin", cache: "no-store" });
  if (r.status === 401) throw new Error("signed out: open the dashboard again from the tray icon");
  if (!r.ok) throw new Error("manager answered HTTP " + r.status);
  return r.json();
}

/** POST a JSON body with the CSRF token; returns the parsed reply or throws with the server's message. */
async function postJSON(path, body) {
  const r = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json", "X-P2PM-CSRF": csrf },
    body: JSON.stringify(body || {}),
  });
  let reply = {};
  try { reply = await r.json(); } catch (e) { /* empty or non-JSON reply */ }
  if (r.status === 401) throw new Error("signed out: open the dashboard again from the tray icon");
  if (!r.ok) throw new Error(reply.error || reply.message || "manager answered HTTP " + r.status);
  return reply;
}

/** Blank every node field so a stopped node never shows stale "registered: yes" data. */
function clearNode() {
  for (const id of ["peer_id", "registered", "mode", "version", "active_jobs", "cpu_cores", "ram_gb"]) setText(id, null);
  for (const id of ["loaded", "gpus", "counters"]) $(id).replaceChildren();
}

/** Show the supervised process state and enable the right button. */
function showProcess(p, reachable) {
  if (!canControl || !p) return;
  let text;
  if (p.running) text = "Started by this app (" + p.command + ", pid " + p.pid + ").";
  else if (reachable) text = "A node is running that this app did not start. Stop it where it was started.";
  else if (p.exit_code !== null && p.exit_code !== undefined) text = "Stopped (last exit code " + p.exit_code + ").";
  else text = "Not started.";
  $("process").textContent = text;
  $("start").disabled = p.running || reachable;
  $("stop").disabled = !p.running;
}

async function refreshStatus() {
  try {
    const s = await getJSON("/api/status");
    setText("address", s.address);
    showProcess(s.process, s.reachable);
    const err = $("error");
    if (!s.reachable) {
      setState("Node not running", "pill-bad");
      clearNode();
      err.hidden = false;
      err.textContent = s.error || "node status server is not reachable";
    } else {
      err.hidden = true;
      const st = s.status;
      if (!s.healthy) setState("Unhealthy", "pill-bad");
      else if (st.registered === true) setState("Online", "pill-ok");
      else if (st.registered === false) setState("Running, not registered", "pill-warn");
      else setState("Running (registration not reported)", "pill-warn");
      setText("peer_id", st.peer_id);
      setText("registered", st.registered === null ? null : st.registered ? "yes" : "no");
      setText("mode", st.mode);
      setText("version", st.version);
      setText("active_jobs", st.active_jobs);
      setList("loaded", st.loaded, "none");
      const hw = st.hardware;
      setText("cpu_cores", hw.cpu_cores);
      setText("ram_gb", hw.ram_gb === null ? null : hw.ram_gb.toFixed(1) + " GB");
      const gpuEmpty = hw.gpu_count > 0
        ? hw.gpu_count + " GPU(s); this node does not report GPU details"
        : "no GPU (CPU node)";
      setList("gpus", hw.gpus.map((g) =>
        [g.vendor, g.model, g.vram_gb === null ? "" : g.vram_gb.toFixed(1) + " GB VRAM"].filter(Boolean).join(" · ")),
        gpuEmpty);
      setRows("counters", st.counters);
    }
    setText("updated", new Date().toLocaleTimeString());
  } catch (e) {
    setState("Manager unavailable", "pill-unknown");
    clearNode();
    $("error").hidden = false;
    $("error").textContent = e.message;
  }
}

// ---- settings form ----

/** Build one input for a field definition from /api/config "editable". */
function buildField(f) {
  const wrap = document.createElement("div");
  wrap.className = "field" + (f.type === "bool" ? " check" : "");
  const id = "f_" + f.key;
  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = f.label;
  let input;
  if (f.type === "choice") {
    input = document.createElement("select");
    for (const c of f.choices) {
      const o = document.createElement("option");
      o.value = c;
      o.textContent = c;
      input.appendChild(o);
    }
  } else if (f.type === "models") {
    input = document.createElement("textarea");
    input.placeholder = "one model name per line, e.g. llama3.2:3b";
  } else {
    input = document.createElement("input");
    if (f.type === "bool") input.type = "checkbox";
    else if (f.type === "int" || f.type === "number") {
      input.type = "number";
      input.min = f.min;
      input.max = f.max;
      input.step = f.type === "int" ? "1" : "any";
    } else {
      input.type = f.type === "url" ? "url" : "text";
      input.spellcheck = false;
      if (f.max_len) input.maxLength = f.max_len;
    }
  }
  input.id = id;
  input.dataset.key = f.key;
  input.dataset.type = f.type;
  input.addEventListener("input", () => { formDirty = true; });
  input.addEventListener("change", () => { formDirty = true; });
  if (f.type === "bool") wrap.append(input, label);
  else wrap.append(label, input);
  return wrap;
}

/** Put the loaded settings into the form inputs (node defaults for keys the file does not have yet). */
function fillForm(settings, defaults) {
  for (const input of $("fields").querySelectorAll("[data-key]")) {
    const key = input.dataset.key;
    const v = key in settings ? settings[key] : defaults[key];
    if (input.dataset.type === "bool") input.checked = v === true;
    else if (input.dataset.type === "models") input.value = Array.isArray(v) ? v.join("\n") : "";
    else input.value = v === undefined || v === null ? "" : String(v);
  }
  formDirty = false;
}

/** Read one input back into the JSON value the server expects (or throw with a message). */
function readInput(input) {
  const t = input.dataset.type;
  if (t === "bool") return input.checked;
  if (t === "models") return input.value.split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
  if (t === "int" || t === "number") {
    if (input.value.trim() === "") throw new Error(input.dataset.key + " needs a number");
    return Number(input.value);
  }
  return input.value.trim();
}

async function saveSettings(ev) {
  ev.preventDefault();
  const changes = {};
  try {
    for (const input of $("fields").querySelectorAll("[data-key]")) {
      const key = input.dataset.key;
      const value = readInput(input);
      const before = currentSettings ? currentSettings[key] : undefined;
      // Send only what changed, unless the file is new or invalid (then send everything for a complete file).
      if (!configValid || JSON.stringify(value) !== JSON.stringify(before)) changes[key] = value;
    }
  } catch (e) {
    return notice(e.message, true);
  }
  if (!Object.keys(changes).length) return notice("Nothing changed.");
  try {
    const r = await postJSON("/api/config", { changes });
    formDirty = false;
    notice("Saved: " + r.changed.join(", ") + (r.restart_needed ? ". Restart the node to use the new settings." : "."));
    await refreshConfig(true);
  } catch (e) {
    notice("Not saved: " + e.message, true);
  }
}

async function saveToken(ev) {
  ev.preventDefault();
  const field = $("token");
  const token = field.value;
  field.value = ""; // SECURITY: do not keep the secret in the page longer than needed
  try {
    const r = await postJSON("/api/enroll-token", { token });
    notice("Token saved to " + r.enroll_token_file + (r.restart_needed ? ". Restart the node to use it." : "."));
    await refreshConfig(true);
  } catch (e) {
    notice("Token not saved: " + e.message, true);
  }
}

async function refreshConfig(force) {
  try {
    const c = await getJSON("/api/config");
    setText("config_path", c.path);
    const err = $("config_error");
    err.hidden = c.valid;
    err.textContent = c.valid ? "" : "Config problem: " + c.error;
    setRows("config", c.settings);
    if (!formBuilt) {
      for (const f of c.editable) $("fields").appendChild(buildField(f));
      formBuilt = true;
      force = true;
    }
    currentSettings = c.settings;
    configValid = c.valid;
    const defaults = Object.fromEntries(c.editable.map((f) => [f.key, f.default]));
    // Do not overwrite what the user is typing.
    if (force || !formDirty) fillForm(c.settings, defaults);
  } catch (e) {
    /* refreshStatus reports manager errors */
  }
}

// ---- node control and log ----

async function nodeAction(action) {
  $("start").disabled = true;
  $("stop").disabled = true;
  try {
    const r = await postJSON("/api/node/" + action, {});
    notice(r.message === "started" ? "Node started." : "Node stopped.");
  } catch (e) {
    notice("Could not " + action + " the node: " + e.message, true);
  }
  await refreshStatus();
}

async function refreshLogs() {
  try {
    const r = await getJSON("/api/logs?after=" + logAfter);
    if (!r.lines.length) return;
    const pre = $("logs");
    const atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 4;
    pre.textContent += r.lines.join("\n") + "\n";
    // Keep the page light: at most ~1000 lines in the viewer.
    const all = pre.textContent.split("\n");
    if (all.length > 1000) pre.textContent = all.slice(-1000).join("\n");
    logAfter = r.next;
    if (atBottom) pre.scrollTop = pre.scrollHeight;
  } catch (e) {
    /* refreshStatus reports manager errors */
  }
}

async function init() {
  try {
    const s = await getJSON("/api/session");
    csrf = s.csrf;
    canControl = s.can_control_node;
  } catch (e) {
    /* refreshStatus shows the sign-in problem */
  }
  $("control").hidden = !canControl;
  $("logs_card").hidden = !canControl;
  $("start").addEventListener("click", () => nodeAction("start"));
  $("stop").addEventListener("click", () => nodeAction("stop"));
  $("edit").addEventListener("submit", saveSettings);
  $("token_form").addEventListener("submit", saveToken);
  try { setText("manager_version", (await getJSON("/api/about")).manager_version); } catch (e) { /* ignore */ }
  refreshStatus();
  refreshConfig(true);
  setInterval(refreshStatus, 3000);
  setInterval(() => refreshConfig(false), 15000);
  if (canControl) {
    refreshLogs();
    setInterval(refreshLogs, 2000);
  }
}

init();
