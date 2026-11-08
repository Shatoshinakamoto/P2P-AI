/**
 * P2P-AI Node Manager dashboard script (served from /static/app.js).
 *
 * Polls the manager's own read-only API (/api/status every 3 s, /api/config every 15 s) and fills the page.
 * SECURITY: every value is written with textContent (never innerHTML), so data from the node or node.json cannot
 * inject markup or script (CWE-79). Requests are same-origin and carry the HttpOnly session cookie automatically;
 * the script never sees or stores any credential. Nothing is written to localStorage.
 */
"use strict";

const $ = (id) => document.getElementById(id);

/** Set an element's text; null/undefined show as an en dash. */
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

/** Fetch JSON from the manager API; a 401 means the session expired and the page says so. */
async function getJSON(path) {
  const r = await fetch(path, { credentials: "same-origin", cache: "no-store" });
  if (r.status === 401) throw new Error("signed out: open the dashboard again from the tray icon");
  if (!r.ok) throw new Error("manager answered HTTP " + r.status);
  return r.json();
}

/** Blank every node field so a stopped node never shows stale "registered: yes" data. */
function clearNode() {
  for (const id of ["peer_id", "registered", "mode", "version", "active_jobs", "cpu_cores", "ram_gb"]) setText(id, null);
  for (const id of ["loaded", "gpus", "counters"]) $(id).replaceChildren();
}

async function refreshStatus() {
  try {
    const s = await getJSON("/api/status");
    setText("address", s.address);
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
      setText("cpu_cores", st.hardware.cpu_cores);
      setText("ram_gb", st.hardware.ram_gb === null ? null : st.hardware.ram_gb.toFixed(1) + " GB");
      const hw = st.hardware;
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

async function refreshConfig() {
  try {
    const c = await getJSON("/api/config");
    setText("config_path", c.path);
    const err = $("config_error");
    err.hidden = c.valid;
    err.textContent = c.valid ? "" : "Config problem: " + c.error;
    setRows("config", c.settings);
  } catch (e) {
    /* refreshStatus reports manager errors */
  }
}

async function about() {
  try { setText("manager_version", (await getJSON("/api/about")).manager_version); } catch (e) { /* ignore */ }
}

about();
refreshStatus();
refreshConfig();
setInterval(refreshStatus, 3000);
setInterval(refreshConfig, 15000);
