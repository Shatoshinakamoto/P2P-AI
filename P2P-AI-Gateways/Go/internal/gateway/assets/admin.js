// Minimal admin GUI. SECURITY: all dynamic text goes through textContent (no innerHTML, CWE-79);
// the admin key lives only in sessionStorage of this tab and is sent only as a Bearer header.
(function () {
  const $ = (id) => document.getElementById(id);
  const key = () => sessionStorage.getItem("gwkey") || "";
  async function api(method, path, body) {
    const r = await fetch(path, {
      method, headers: { Authorization: "Bearer " + key(), "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error((j.error && (j.error.message || j.error)) || r.status);
    return j;
  }
  function fill(id, head, rows) {
    const t = $(id); t.textContent = "";
    const tr = t.insertRow(); head.forEach((h) => { const th = document.createElement("th"); th.textContent = h; tr.appendChild(th); });
    rows.forEach((r) => { const row = t.insertRow(); r.forEach((c) => {
      if (c instanceof Node) row.insertCell().appendChild(c); else row.insertCell().textContent = String(c); }); });
  }
  const bar = (p) => { const d = document.createElement("div"); d.className = "bar"; const i = document.createElement("i"); i.style.width = Math.min(100, p) + "%"; d.appendChild(i); return d; };
  async function refresh() {
    try {
      const s = await api("GET", "/v1/status");
      fill("clusters", ["Tier", "Name", "Min VRAM GB", "Online/Total", "Total VRAM"],
        s.clusters.map((c) => [c.tier, c.name + (c.apex ? " (apex)" : ""), c.min_vram_gb, c.nodes_online + "/" + c.nodes_total, c.total_vram_gb])
          .concat([["–", "distributed", "–", s.distributed.nodes_online + "/" + s.distributed.nodes_total, s.distributed.total_vram_gb]]));
      fill("nodes", ["Name", "Kind", "Cluster", "VRAM", "Online", "In-flight", "Last seen (s)"],
        s.nodes.map((n) => [n.name, n.kind, n.cluster, n.vram_gb, n.online ? "yes" : "no", n.inflight, n.last_seen_s]));
      $("limits").textContent = "Mode: " + s.gateway.routing_mode + " · key rps " + s.limits.key_rate_rps + " · ip rps " + s.limits.ip_rate_rps +
        " · default monthly tokens " + s.limits.default_monthly_tokens;
      const u = await api("GET", "/v1/admin/usage");
      fill("usage", ["Key", "Role", "Tokens", "Requests", "Cap", "Used"],
        u.usage.map((k) => [k.name, k.role, k.total_tokens, k.requests, k.monthly_cap === null ? "unlimited" : k.monthly_cap,
          k.monthly_cap ? bar(100 * k.total_tokens / k.monthly_cap) : ""]));
      const k = await api("GET", "/v1/admin/keys");
      fill("keys", ["ID", "Name", "Role", "Cap", ""], k.keys.map((x) => {
        const b = document.createElement("button"); b.textContent = "Delete"; b.disabled = x.id === "admin-root";
        b.onclick = async () => { await api("DELETE", "/v1/admin/keys/" + x.id); refresh(); };
        return [x.id, x.name, x.role, x.monthly_cap === null ? "unlimited" : x.monthly_cap, b]; }));
      $("msg").textContent = "connected"; $("msg").className = "ok";
    } catch (e) { $("msg").textContent = String(e.message); $("msg").className = "bad"; }
  }
  $("go").onclick = () => { sessionStorage.setItem("gwkey", $("key").value); $("key").value = ""; refresh(); };
  $("rebalance").onclick = async () => { await api("POST", "/v1/admin/rebalance"); refresh(); };
  $("kcreate").onclick = async () => {
    const cap = $("kcap").value;
    try {
      const r = await api("POST", "/v1/admin/keys", { name: $("kname").value, role: $("krole").value, monthly_token_cap: cap === "" ? undefined : Number(cap) });
      $("newkey").textContent = "New key (shown once): " + r.key;
      refresh();
    } catch (e) { $("newkey").textContent = String(e.message); }
  };
  if (key()) refresh();
  setInterval(() => { if (key()) refresh(); }, 5000);
})();
