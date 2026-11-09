/*
 * Gateway admin GUI behaviour (served as /admin/app.js by admin_ui.go).
 *
 * Talks only to the gateway's documented admin API (docs/features/gateway-admin-gui.md):
 * /v1/status, /v1/admin/{usage,keys,rebalance,jobs,nodes/*,config/schema,config/validate} and the
 * federation routes /v1/admin/federation{,/leave,/hub,/members,/members/approve,/tokens}.
 *
 * Security controls:
 *  - The admin key lives in a closure variable only (no cookies, localStorage or
 *    sessionStorage), is sent only as an Authorization: Bearer header to this origin, and is
 *    cleared on Disconnect, on any 401 and after 15 minutes without user input
 *    (ASVS V3.3, NIST AC-12 session termination, AC-11 inactivity).
 *  - Bearer auth with no cookies means a cross-site page cannot ride the session (CSRF, CWE-352).
 *  - Every dynamic value is written with textContent or SVG text nodes; no HTML string is ever parsed (CWE-79).
 *  - Secrets for the config wizard come from crypto.getRandomValues (CSPRNG, never Math.random)
 *    and are replaced by same-length placeholders before the settings are sent for checking,
 *    so the secrets never leave the browser (CWE-319, CWE-532).
 * No third-party libraries.
 */
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const IDLE_MS = 15 * 60 * 1000;
  let adminKey = ""; // SECURITY: memory only; never persisted
  let lastInput = Date.now();
  let tab = "overview";
  let schema = null;
  const wizard = {}; // setting key (without GATEWAY_) -> current value

  // ---- session ---------------------------------------------------------------------------

  function setMsg(text, cls) { $("msg").textContent = text; $("msg").className = cls || ""; }
  // The confirmation of an action (approved, revoked, ...) stays on the status line for 5 s; the refresh that follows
  // the action must not replace it with the plain "connected" at once. Errors are never held back.
  let flashUntil = 0;
  function flash(text, cls) { setMsg(text, cls); flashUntil = Date.now() + 5000; }

  /** Forget the key and stop talking to the API. */
  function disconnect(reason) {
    adminKey = "";
    $("disconnect").disabled = true;
    $("connect").disabled = false;
    setMsg(reason || "disconnected", reason ? "bad" : "muted");
  }

  ["keydown", "pointerdown", "wheel"].forEach((ev) => document.addEventListener(ev, () => { lastInput = Date.now(); }, { passive: true }));
  setInterval(() => { if (adminKey && Date.now() - lastInput > IDLE_MS) disconnect("signed out after 15 minutes idle"); }, 30000);

  /**
   * Calls the admin API. Throws Error(message) on failure; a 401 also forgets the key.
   * @param {string} method HTTP method
   * @param {string} path same-origin path starting with /v1/
   * @param {object=} body JSON body
   */
  async function api(method, path, body) {
    const { r, j } = await call(method, path, body);
    if (!r.ok) throw new Error((j.error && (j.error.message || j.error)) || ("HTTP " + r.status));
    return j;
  }
  /** Like api, but a 404 (a feature that is off) returns null instead of throwing. */
  async function apiOptional(path) {
    const { r, j } = await call("GET", path);
    if (r.status === 404) return null;
    if (!r.ok) throw new Error((j.error && (j.error.message || j.error)) || ("HTTP " + r.status));
    return j;
  }
  async function call(method, path, body) {
    if (!adminKey) throw new Error("not connected");
    const r = await fetch(path, {
      method, credentials: "omit", cache: "no-store", redirect: "error",
      headers: { Authorization: "Bearer " + adminKey, "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const j = await r.json().catch(() => ({}));
    if (r.status === 401) { disconnect("admin key refused"); throw new Error("admin key refused"); }
    return { r, j };
  }

  // ---- DOM helpers (textContent only) ----------------------------------------------------

  function el(tag, text, cls) { const e = document.createElement(tag); if (text !== undefined) e.textContent = String(text); if (cls) e.className = cls; return e; }
  function button(text, onclick, cls) { const b = el("button", text, cls); b.onclick = onclick; return b; }
  function fill(id, head, rows) {
    const t = $(id); t.textContent = "";
    const tr = t.insertRow();
    head.forEach((h) => tr.appendChild(el("th", h)));
    if (!rows.length) { const c = t.insertRow().insertCell(); c.colSpan = head.length; c.textContent = "none"; c.className = "muted"; }
    rows.forEach((r) => { const row = t.insertRow(); r.forEach((c) => {
      const cell = row.insertCell();
      if (c instanceof Node) cell.appendChild(c); else cell.textContent = c === null || c === undefined ? "" : String(c);
    }); });
  }
  function bar(p) { const d = el("div", undefined, "bar"); const i = el("i"); i.style.width = Math.max(0, Math.min(100, p)) + "%"; d.appendChild(i); return d; }
  const cap = (v) => (v === null || v === undefined ? "unlimited" : v);

  // ---- tabs ------------------------------------------------------------------------------

  document.querySelectorAll("nav [data-tab]").forEach((b) => { b.onclick = () => { tab = b.dataset.tab; showTab(); refresh(); }; });
  function showTab() {
    document.querySelectorAll("nav [data-tab]").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.tab === tab)));
    document.querySelectorAll("[data-panel]").forEach((s) => { s.hidden = s.dataset.panel !== tab; });
  }

  // ---- overview --------------------------------------------------------------------------

  async function loadOverview() {
    const s = await api("GET", "/v1/status");
    fill("clusters", ["Tier", "Name", "Min VRAM GB", "Online/Total", "Total VRAM GB"],
      s.clusters.map((c) => [c.tier, c.name + (c.apex ? " (apex)" : ""), c.min_vram_gb, c.nodes_online + "/" + c.nodes_total, c.total_vram_gb])
        .concat([["-", "distributed", "-", s.distributed.nodes_online + "/" + s.distributed.nodes_total, s.distributed.total_vram_gb]]));
    fill("nodes", ["Name", "Kind", "Cluster", "VRAM", "RAM", "Cores", "Online", "In-flight", "Last seen (s)"],
      s.nodes.map((n) => [n.name, n.kind, n.cluster, n.vram_gb, n.ram_gb, n.cpu_cores, n.online ? "yes" : "no", n.inflight, n.last_seen_s]));
    $("limits").textContent = "Mode " + s.gateway.routing_mode + " · version " + s.gateway.version + " · up " + s.gateway.uptime_s + " s · key rps " +
      s.limits.key_rate_rps + " · ip rps " + s.limits.ip_rate_rps + " · default monthly tokens " + s.limits.default_monthly_tokens;
    const u = await api("GET", "/v1/admin/usage");
    fill("usage", ["Key", "Role", "Tokens", "Requests", "Cap", "Used"],
      u.usage.map((k) => [k.name, k.role, k.total_tokens, k.requests, cap(k.monthly_cap), k.monthly_cap ? bar(100 * k.total_tokens / k.monthly_cap) : ""]));
  }
  $("rebalance").onclick = async () => { try { const r = await api("POST", "/v1/admin/rebalance"); flash("rebalanced, moved " + r.moved, "ok"); refresh(); } catch (e) { setMsg(e.message, "bad"); } };

  // ---- cluster map (SVG built with createElementNS) --------------------------------------

  const SVG = "http://www.w3.org/2000/svg";
  function svg(tag, attrs, text) {
    const e = document.createElementNS(SVG, tag);
    Object.keys(attrs).forEach((k) => e.setAttribute(k, String(attrs[k])));
    if (text !== undefined) e.appendChild(document.createTextNode(String(text)));
    return e;
  }
  function nodeDot(n, x, y) {
    const cls = !n.online ? "node-off" : n.inflight > 0 ? "node-busy" : "node-on";
    const c = svg("circle", { cx: x, cy: y, r: 7, class: cls });
    c.appendChild(svg("title", {}, n.name + " · " + n.kind + " · " + n.vram_gb + " GB VRAM · in-flight " + n.inflight + (n.online ? "" : " · offline")));
    return c;
  }
  async function loadMap() {
    const s = await api("GET", "/v1/status");
    const W = 900, rowH = 70, tiers = s.clusters.slice().sort((a, b) => b.tier - a.tier); // apex first (top)
    const H = Math.max(tiers.length * rowH + 20, 180);
    const root = svg("svg", { viewBox: "0 0 " + W + " " + H, role: "img", "aria-label": "Cluster map" });
    const byCluster = {};
    s.nodes.forEach((n) => { (byCluster[n.cluster] = byCluster[n.cluster] || []).push(n); });
    tiers.forEach((c, i) => {
      const y = 10 + i * rowH;
      root.appendChild(svg("rect", { x: 10, y, width: 640, height: rowH - 12, rx: 8, class: "tier" + (c.apex ? " apex" : "") }));
      root.appendChild(svg("text", { x: 22, y: y + 20 }, "T" + c.tier + " " + c.name + (c.apex ? " (apex)" : "") + " · ≥" + c.min_vram_gb + " GB"));
      root.appendChild(svg("text", { x: 22, y: y + 40 }, c.nodes_online + "/" + c.nodes_total + " online · " + c.total_vram_gb + " GB"));
      (byCluster[c.name] || []).slice(0, 40).forEach((n, k) => root.appendChild(nodeDot(n, 250 + (k % 20) * 19, y + 18 + Math.floor(k / 20) * 20)));
      if (i < tiers.length - 1) root.appendChild(svg("line", { x1: 330, y1: y + rowH - 12, x2: 330, y2: y + rowH, class: "link" }));
    });
    const d = s.distributed, dh = H - 20;
    root.appendChild(svg("rect", { x: 670, y: 10, width: 220, height: dh, rx: 8, class: "tier" }));
    root.appendChild(svg("text", { x: 682, y: 30 }, "distributed"));
    root.appendChild(svg("text", { x: 682, y: 50 }, d.nodes_online + "/" + d.nodes_total + " online · " + d.total_vram_gb + " GB"));
    (byCluster.distributed || []).slice(0, 60).forEach((n, k) => root.appendChild(nodeDot(n, 690 + (k % 10) * 19, 72 + Math.floor(k / 10) * 20)));
    const box = $("mapbox"); box.textContent = ""; box.appendChild(root);
  }

  // ---- live jobs -------------------------------------------------------------------------

  async function loadJobs() {
    const j = await api("GET", "/v1/admin/jobs");
    $("jobsummary").textContent = j.running + " running · showing " + j.jobs.length + " most recent (this replica)";
    fill("jobs", ["Job", "State", "Stage", "Tier", "Model", "Progress", "ETA s", "Age s", "Key"],
      j.jobs.map((x) => [x.id, el("span", x.state, x.state === "failed" ? "bad" : x.state === "done" ? "ok" : "warn"),
        x.stage, x.tier, x.model, bar(100 * x.progress), x.eta_s, x.age_s, x.owner_key_id]));
  }

  // ---- node approvals --------------------------------------------------------------------

  function numInput(value, label) { const i = el("input"); i.type = "number"; i.min = "0"; i.step = "any"; i.value = String(value); i.setAttribute("aria-label", label); return i; }
  async function loadApprovals() {
    let a;
    try { a = await api("GET", "/v1/admin/nodes/attached"); } catch (e) {
      $("approvalstate").textContent = e.message + " (set GATEWAY_NODE_LISTEN to attach nodes)";
      fill("attached", ["Peer"], []); fill("approvals", ["Peer"], []); return;
    }
    $("approvalstate").textContent = a.approval_required ? "Approval is required: new nodes are not routed until approved." :
      "Approval is off (GATEWAY_NODE_REQUIRE_APPROVAL=false): attached nodes are routed on their own claims.";
    fill("attached", ["Peer id", "Name", "Claimed VRAM / RAM / cores", "Models", "Routed", "Approved", "Approve with limits"],
      a.nodes.map((n) => {
        const box = el("div", undefined, "row");
        const v = numInput(n.claimed.vram_gb, "max VRAM GB"), r = numInput(n.claimed.ram_gb, "max RAM GB"), c = numInput(n.claimed.cpu_cores, "max CPU cores");
        c.step = "1";
        const go = button(n.approved ? "Update" : "Approve", async () => {
          try {
            await api("POST", "/v1/admin/nodes/approve", { peer_id: n.peer_id, max_vram_gb: Number(v.value), max_ram_gb: Number(r.value), max_cpu_cores: Number(c.value) });
            flash("approved " + n.node_name, "ok"); refresh();
          } catch (e) { setMsg(e.message, "bad"); }
        });
        go.disabled = !a.approval_required;
        [v, r, c, go].forEach((x) => box.appendChild(x));
        return [n.peer_id, n.node_name, n.claimed.vram_gb + " / " + n.claimed.ram_gb + " / " + n.claimed.cpu_cores,
          (n.models || []).join(", "), n.routed ? "yes" : "no", a.approval_required ? (n.approved ? "yes" : "no") : "-", box];
      }));
    fill("approvals", ["Peer id", "Name", "Max VRAM / RAM / cores", "Approved by", "Approved at", ""],
      (a.approvals || []).map((x) => [x.peer_id, x.node_name, x.max_vram_gb + " / " + x.max_ram_gb + " / " + x.max_cpu_cores, x.approved_by,
        new Date(x.approved_at * 1000).toISOString(),
        button("Revoke", async () => {
          if (!window.confirm("Revoke approval for " + x.peer_id + "? The node stops receiving work.")) return;
          try { await api("DELETE", "/v1/admin/nodes/approved/" + encodeURIComponent(x.peer_id)); flash("revoked", "ok"); refresh(); } catch (e) { setMsg(e.message, "bad"); }
        }, "danger")]));
  }

  // ---- keys ------------------------------------------------------------------------------

  async function loadKeys() {
    const k = await api("GET", "/v1/admin/keys");
    fill("keys", ["ID", "Name", "Role", "Cap", ""], k.keys.map((x) => {
      const b = button("Delete", async () => {
        if (!window.confirm("Delete key " + x.name + "?")) return;
        try { await api("DELETE", "/v1/admin/keys/" + encodeURIComponent(x.id)); refresh(); } catch (e) { setMsg(e.message, "bad"); }
      }, "danger");
      b.disabled = x.id === "admin-root";
      return [x.id, x.name, x.role, cap(x.monthly_cap), b];
    }));
  }
  $("kcreate").onclick = async () => {
    const c = $("kcap").value;
    try {
      const r = await api("POST", "/v1/admin/keys", { name: $("kname").value, role: $("krole").value, monthly_token_cap: c === "" ? undefined : Number(c) });
      $("newkey").textContent = "New key (shown once, copy it now): " + r.key;
      refresh();
    } catch (e) { $("newkey").textContent = e.message; }
  };

  // ---- federation (hub: members and tokens; member: the link) ------------------------------

  const when = (unix) => (unix ? new Date(unix * 1000).toISOString() : "");
  const shortId = (id) => (id ? String(id).slice(0, 12) : "");
  function kv(id, pairs) { fill(id, ["Field", "Value"], pairs.map(([k, v]) => [k, v])); }
  function textInput(placeholder, label, max) { const i = el("input"); i.placeholder = placeholder; i.maxLength = max || 64; i.setAttribute("aria-label", label); i.autocomplete = "off"; i.spellcheck = false; return i; }
  function trustSelect(value) { const sel = el("select"); sel.setAttribute("aria-label", "member level"); ["trusted", "public"].forEach((o) => { const op = el("option", o); op.value = o; sel.appendChild(op); }); sel.value = value === "public" ? "public" : "trusted"; return sel; }

  async function loadFederation() {
    const hub = await apiOptional("/v1/admin/federation/hub");
    $("fedhub").hidden = !hub;
    if (hub) { await loadHub(hub); $("fedmember").hidden = true; return; }
    const link = await apiOptional("/v1/admin/federation");
    $("fedmember").hidden = !link;
    if (link) { loadMemberLink(link); return; }
    $("fedstate").textContent = "Federation is off: this gateway is neither a hub (GATEWAY_FEDERATION_HUB) nor a member (GATEWAY_FEDERATION).";
  }

  async function loadHub(hub) {
    const m = hub.members || {};
    $("fedstate").textContent = "This gateway is a federation hub. Members connected: " + hub.connected + " · pending " + m.pending + " · approved " + m.approved + " · revoked " + m.revoked + " · tokens " + hub.tokens + ".";
    kv("fedhubinfo", [["Hub id (members pin it)", hub.hub_id], ["Hub public key (members pin it)", hub.hub_public_key_hex], ["Member listener", hub.listen]]);
    const list = await api("GET", "/v1/admin/federation/members");
    fill("fedmembers", ["Member", "Label", "Status", "Level", "Entries", "Connected", "In-flight", "Slots free / max", "Quota left", "Requests ok / errors / refused", "Software", "Last seen", "Actions"],
      (list.members || []).map((x) => {
        const row = el("div", undefined, "row");
        if (x.status !== "revoked") {
          const lvl = trustSelect(x.trust), lab = textInput("label", "member label");
          lab.value = x.label || "";
          row.appendChild(lvl); row.appendChild(lab);
          row.appendChild(button(x.status === "pending" ? "Approve" : "Update", async () => {
            try {
              const body = { member_id: x.member_id, trust: lvl.value };
              if (lab.value.trim() !== "") body.label = lab.value.trim();
              const r = await api("POST", "/v1/admin/federation/members/approve", body);
              flash("member " + shortId(r.member_id) + " " + r.status + " as " + r.trust, "ok"); refresh();
            } catch (e) { setMsg(e.message, "bad"); }
          }));
          row.appendChild(button("Revoke", async () => {
            if (!window.confirm("Revoke member " + shortId(x.member_id) + "? It stops receiving work at once and must join again with a new key and token.")) return;
            try { await api("DELETE", "/v1/admin/federation/members/" + encodeURIComponent(x.member_id)); flash("member revoked", "ok"); refresh(); } catch (e) { setMsg(e.message, "bad"); }
          }, "danger"));
        }
        const c = x.capacity || {}, st = x.stats || {};
        const idCell = el("span", shortId(x.member_id)); idCell.title = x.member_id;
        return [idCell, x.label, el("span", x.status, x.status === "approved" ? "ok" : x.status === "revoked" ? "bad" : "warn"), x.trust,
          (x.entries || []).join(", "), x.connected ? "yes" : "no", x.in_flight,
          c.free_slots === undefined ? "" : c.free_slots + " / " + c.max_concurrent,
          c.quota_remaining_tokens === undefined ? "" : (c.usage_unavailable ? "unknown" : c.quota_remaining_tokens),
          st.requests === undefined ? "" : st.ok + " / " + st.errors + " / " + st.refused,
          x.software, x.last_seen || "", row];
      }));
    const t = await api("GET", "/v1/admin/federation/tokens");
    fill("fedtokens", ["Token id", "Label", "Created", "By", "Used by member", "Revoked", ""],
      (t.tokens || []).map((x) => {
        const b = button("Revoke", async () => {
          const used = x.member_id ? " It was used by member " + shortId(x.member_id) + ", which is revoked with it." : "";
          if (!window.confirm("Revoke token " + x.token_id + "?" + used)) return;
          try { await api("DELETE", "/v1/admin/federation/tokens/" + encodeURIComponent(x.token_id)); flash("token revoked", "ok"); refresh(); } catch (e) { setMsg(e.message, "bad"); }
        }, "danger");
        b.disabled = !!x.revoked;
        return [x.token_id, x.label, when(x.created_at), x.created_by, shortId(x.member_id), x.revoked ? "yes" : "no", b];
      }));
  }
  $("ftcreate").onclick = async () => {
    try {
      const label = $("ftlabel").value.trim();
      const r = await api("POST", "/v1/admin/federation/tokens", label === "" ? {} : { label });
      // SECURITY: the token is shown once, in this page only; the hub keeps a digest.
      $("fednewtoken").textContent = "Token " + r.token_id + " (shown once, give it to the member operator over a private channel): " + r.token;
      $("ftlabel").value = "";
      refresh();
    } catch (e) { $("fednewtoken").textContent = e.message; }
  };

  function loadMemberLink(l) {
    $("fedstate").textContent = "This gateway is a federation member. Link state: " + l.state + ".";
    const c = l.counts || {}, lim = l.limits || {}, u = l.usage || {};
    kv("fedlink", [
      ["State", el("span", l.state, l.state === "connected" ? "ok" : l.state === "left" ? "muted" : "warn")],
      ["Hub", l.hub_id + " at " + l.hub_url], ["Member id", l.member_id],
      ["Member public key (give it to the hub operator)", l.member_public_key_hex],
      ["Last error", l.last_error || "none"], ["Last heartbeat", l.last_heartbeat_at || ""], ["In-flight", l.in_flight],
      ["Counts", "accepted " + (c.accepted || 0) + " · completed " + (c.completed || 0) + " · failed " + (c.failed || 0) + " · cancelled " + (c.cancelled || 0) + " · refused " + (c.refused || 0) + " · rejected " + (c.rejected || 0)],
      ["Limits", "max concurrent " + lim.max_concurrent + " · monthly tokens " + lim.monthly_tokens + " · min node level " + lim.min_node_trust],
      ["Usage this month", (u.total_tokens === undefined ? "" : u.total_tokens + " tokens")],
    ]);
    $("fedleave").disabled = l.state === "left";
  }
  $("fedleave").onclick = async () => {
    if (!window.confirm("Leave the hub? Running federated requests are cancelled and the hub stops sending work. Joining again needs a restart after deleting the .left marker.")) return;
    try { await api("POST", "/v1/admin/federation/leave"); flash("left the hub", "ok"); refresh(); } catch (e) { setMsg(e.message, "bad"); }
  };

  // ---- config wizard ---------------------------------------------------------------------

  /** 32 random bytes as hex from the browser CSPRNG. */
  function randomSecret() { const b = new Uint8Array(32); crypto.getRandomValues(b); return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join(""); }

  async function loadWizard() {
    if (schema) return;
    schema = await api("GET", "/v1/admin/config/schema");
    schema.settings.forEach((s) => { wizard[s.key] = s.default; });
    const pbox = $("presets"); pbox.textContent = "";
    schema.presets.forEach((p) => {
      const d = el("div", undefined, "preset");
      d.appendChild(el("b", p.name)); d.appendChild(el("p", p.help));
      d.appendChild(button("Use " + p.name, () => { schema.settings.forEach((s) => { if (s.type !== "secret") wizard[s.key] = s.default; }); Object.assign(wizard, p.values); renderSettings(); }));
      pbox.appendChild(d);
    });
    renderSettings();
  }
  function renderSettings() {
    const box = $("settings"); box.textContent = "";
    let group = "";
    let grid = null;
    schema.settings.forEach((s) => {
      if (s.group !== group) { group = s.group; box.appendChild(el("h3", group)); grid = el("div", undefined, "grid"); box.appendChild(grid); }
      const id = "cfg-" + s.key;
      const label = el("label", "GATEWAY_" + s.key); label.htmlFor = id;
      let input;
      if (s.type === "bool" || s.type === "enum") {
        input = el("select");
        const opts = s.type === "bool" ? ["true", "false"] : s.options;
        opts.forEach((o) => { const op = el("option", o); op.value = o; input.appendChild(op); });
      } else {
        input = el("input");
        input.type = s.type === "secret" ? "password" : (s.type === "number" || s.type === "integer") ? "number" : "text";
        if (s.min !== undefined && input.type === "number") input.min = String(s.min);
        if (s.max !== undefined && input.type === "number") input.max = String(s.max);
        if (s.type === "integer") input.step = "1";
        input.autocomplete = "off"; input.spellcheck = false; input.maxLength = 4096;
        input.placeholder = s.default === "" ? "(empty)" : s.default;
      }
      input.id = id;
      input.value = wizard[s.key] || "";
      input.oninput = input.onchange = () => { wizard[s.key] = input.value; renderEnv(); };
      let help = s.help;
      if (s.type !== "secret" && (s.min !== undefined || s.max !== undefined)) help += " Range " + (s.min !== undefined ? s.min : "") + ".." + (s.max !== undefined ? s.max : "") + ".";
      grid.appendChild(label); grid.appendChild(input); grid.appendChild(el("span", help, "muted"));
    });
    renderEnv();
  }
  function renderEnv() {
    const lines = ["# Generated by the gateway admin config wizard. Keep this file owner-only (chmod 600) and out of git."];
    schema.settings.forEach((s) => {
      const v = (wizard[s.key] || "").trim();
      if (v !== "" && (v !== s.default || s.type === "secret")) lines.push("GATEWAY_" + s.key + "=" + v.replace(/[\r\n]/g, ""));
    });
    $("envout").value = lines.join("\n") + "\n";
  }
  $("genSecrets").onclick = () => {
    schema && schema.settings.forEach((s) => {
      if (s.type !== "secret" || (wizard[s.key] || "") !== "" || s.key === "REDIS_URL") return;
      if (s.key === "ENROLL_TOKEN" && !wizard.NODE_LISTEN) return; // only needed for node attachment
      if (s.key === "METRICS_TOKEN" && wizard.ALLOW_PRIVATE_NODES !== "false") return; // public preset turns metrics on
      wizard[s.key] = randomSecret();
    });
    renderSettings();
  };
  /**
   * Builds the body for /v1/admin/config/validate. SECURITY: each secret is replaced by a
   * placeholder of the same length (equal secrets map to equal placeholders, so the
   * "must differ" rules still work), and the Redis URL loses its user:password part.
   */
  function proposedEnv() {
    const env = {}, seen = new Map();
    schema.settings.forEach((s) => {
      let v = (wizard[s.key] || "").trim();
      if (v === "") return;
      if (s.key === "REDIS_URL") {
        try { const u = new URL(v); u.username = ""; u.password = ""; v = u.toString(); } catch (e) { /* invalid URL: the server reports it */ }
      } else if (s.type === "secret") {
        if (!seen.has(v)) seen.set(v, "placeholder" + seen.size + "-");
        const tag = seen.get(v);
        v = (tag + "x".repeat(Math.max(0, v.length - tag.length))).slice(0, Math.max(v.length, 1));
        if (v.length < tag.length) v = "p".repeat(v.length); // short (invalid) secrets keep their length
      }
      env["GATEWAY_" + s.key] = v;
    });
    return env;
  }
  $("validate").onclick = async () => {
    const out = $("vresult");
    try {
      const r = await api("POST", "/v1/admin/config/validate", { env: proposedEnv() });
      out.textContent = r.valid ? "Settings pass the gateway's rules." + (r.note ? " " + r.note + "." : "") : r.error;
      out.className = r.valid ? "ok" : "bad";
    } catch (e) { out.textContent = e.message; out.className = "bad"; }
  };
  $("copyEnv").onclick = async () => { try { await navigator.clipboard.writeText($("envout").value); setMsg("copied", "ok"); } catch (e) { $("envout").select(); } };
  $("downloadEnv").onclick = () => {
    const url = URL.createObjectURL(new Blob([$("envout").value], { type: "text/plain" }));
    const a = el("a"); a.href = url; a.download = "gateway.env"; document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  // ---- refresh loop ----------------------------------------------------------------------

  const loaders = { overview: loadOverview, map: loadMap, jobs: loadJobs, approvals: loadApprovals, keys: loadKeys, federation: loadFederation, wizard: loadWizard };
  let busy = false, again = false;
  async function refresh() {
    if (!adminKey) return;
    if (busy) { again = true; return; } // run once more when the load in flight is done
    busy = true;
    try { await loaders[tab](); if (adminKey && Date.now() >= flashUntil) setMsg("connected", "ok"); } catch (e) { if (adminKey) setMsg(e.message, "bad"); } finally {
      busy = false;
      if (again) { again = false; refresh(); }
    }
  }
  $("connect").onclick = () => {
    adminKey = $("key").value.trim();
    $("key").value = ""; // SECURITY: do not leave the key in the field
    if (!adminKey) { setMsg("enter the admin key", "bad"); return; }
    $("disconnect").disabled = false; $("connect").disabled = true; lastInput = Date.now();
    refresh();
  };
  $("key").addEventListener("keydown", (e) => { if (e.key === "Enter") $("connect").click(); });
  $("disconnect").onclick = () => disconnect();
  // Live job view refreshes every 2 s, other tabs every 5 s (wizard and keys do not poll).
  setInterval(() => { if (tab === "jobs") refresh(); }, 2000);
  setInterval(() => { if (tab === "overview" || tab === "map" || tab === "approvals" || tab === "federation") refresh(); }, 5000);
  showTab();
})();
