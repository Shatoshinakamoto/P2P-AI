// File: decentralized/web/src/pages/Admin.tsx
// Purpose: operator overview: a network map from the federation hub down to the nodes (NetworkMap), the hub's gateway clusters (HubClusters) and project placement (HubPlacement), this gateway's own nodes and the other gateways found through discovery (advertised data plus
//   latency this gateway measured), then API keys, usage and the audit log (AdminKeys). Shown only for admin keys; the server enforces the role on every call regardless.
// Security controls: text rendering only (CWE-79); no endpoints or tokens are ever shown because the API does not send them.
import { useEffect, useState } from "react";
import { Api, ApiError, type HubInfo, type Overview, type Recommendation } from "../api";
import { AdminKeys } from "./AdminKeys";
import { AdminAccounts } from "./AdminAccounts";
import { NetworkMap } from "./NetworkMap";
import { HubClusters } from "./HubClusters";
import { HubPlacement } from "./HubPlacement";

/**
 * A one-word hint about another gateway, from what THIS gateway measured (never from the peer's own claims):
 * "unreliable" when under 80% of the last 20 probes were answered, "new" when first seen under a day ago, else "".
 * Advice for the reader only; nothing routes on it.
 */
export function peerLabel(p: { first_seen_unix: number; reliability_recent?: number | null }, nowUnix = Math.floor(Date.now() / 1000)): string {
  if (p.reliability_recent != null && p.reliability_recent < 0.8) return "unreliable";
  if (nowUnix - p.first_seen_unix < 86400) return "new";
  return "";
}

export function Admin({ api }: { api: Api }) {
  const [o, setO] = useState<Overview | null>(null); const [err, setErr] = useState(""); const [busy, setBusy] = useState(false);
  const [recs, setRecs] = useState<Recommendation[]>([]); const [hub, setHub] = useState<HubInfo | null>(null);
  const [advice, setAdvice] = useState(""); const [adviceBusy, setAdviceBusy] = useState(false);
  const explain = () => { setAdviceBusy(true); setAdvice(""); api.advice().then((a) => setAdvice(a.text)).catch((e) => setAdvice(e instanceof ApiError ? "Could not get advice: " + e.message : "Could not reach the gateway.")).finally(() => setAdviceBusy(false)); };
  const [needCode, setNeedCode] = useState(false); const [code, setCode] = useState("");
  const load = (refresh: boolean) => { setBusy(true); (refresh ? api.refreshOverview() : api.overview()).then((x) => { setO(x); setErr(""); api.hub().then(setHub).catch(() => setHub(null)); }).catch((e) => { if (e instanceof ApiError && e.code === "second_factor_required") { setNeedCode(true); setErr(""); } else setErr(e instanceof ApiError ? e.message : "Could not reach the gateway."); }).finally(() => setBusy(false)); };
  const login = (ev: React.FormEvent) => { ev.preventDefault(); api.totpLogin(code.trim()).then(() => { setNeedCode(false); setCode(""); setErr(""); api.recommendations().then(setRecs).catch(() => setRecs([])); load(false); }).catch((e) => setErr(e instanceof ApiError ? e.message : "Could not reach the gateway.")); };
  useEffect(() => { api.recommendations().then(setRecs).catch(() => setRecs([])); load(false); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [api]);
  if (needCode) return (
    <section><h2>Admin</h2><form onSubmit={login}><label>Authenticator code
      <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} /></label>
      <button type="submit" disabled={code.trim().length !== 6}>Unlock admin</button>{err && <p role="alert" className="error">{err}</p>}</form></section>);
  if (!o) return <section><h2>Admin</h2>{err ? <p role="alert" className="error">{err}</p> : <p className="muted">Loading…</p>}</section>;
  return (
    <section>
      <h2>Admin</h2>
      {err && <p role="alert" className="error">{err}</p>}
      <div className="stats"><div className="card"><strong>{o.own.nodes_online}/{o.own.nodes_total}</strong><span className="muted">nodes online</span></div>
        <div className="card"><strong>{o.own.inflight}</strong><span className="muted">requests running</span></div>
        <div className="card"><strong>{Math.round(o.gateway.uptime_s / 60)} min</strong><span className="muted">uptime</span></div></div>
      <h3>Network map</h3>
      <NetworkMap o={o} hub={hub} />
      {hub?.configured && hub.ok && <><h3>Gateway clusters</h3><HubClusters api={api} hub={hub} onChanged={() => api.hub().then(setHub).catch(() => setHub(null))} />
        <h3>Project placement</h3><HubPlacement api={api} hub={hub} /></>}
      <h3>Your nodes</h3>
      <ul className="cards">{o.own.nodes.map((n) => <li key={n.id} className="card"><strong>{n.name}</strong> <span className={n.online ? "ok" : "bad"}>{n.online ? "online" : "offline"}</span>
        <span className="muted">{n.kind} · {n.tier} · {n.trust} · {n.models} models · {n.inflight} running · {n.failures} failures</span></li>)}</ul>
      <h3>Recommendations</h3>
      <p className="muted">Advice only. Nothing changes until you run the steps yourself.</p>
      {o.advice?.enabled && recs.some((r) => r.status === "open") && <div className="card">
        <button onClick={explain} disabled={adviceBusy}>{adviceBusy ? "Asking the model…" : `Explain with ${o.advice.model}`}</button>
        {advice && <><p className="pre">{advice}</p><span className="muted">Written by a model and can be wrong. It changes nothing.</span></>}</div>}
      {recs.length === 0 ? <p className="muted">Nothing to suggest right now.</p> : <ul className="cards">{recs.map((r) => <li key={r.id} className="card">
        <strong>{r.title}</strong> <span className={r.severity === "info" ? "muted" : "bad"}>{r.severity}</span>
        <span className="muted">{r.why}</span>
        {r.status === "approved" && <ol>{r.steps.map((st, i) => <li key={i}><code>{st}</code></li>)}</ol>}
        {r.status === "open" ? <span className="row"><button className="primary" onClick={() => api.decide(r.id, "approve").then((x) => setRecs((l) => l.map((y) => (y.id === x.id ? x : y)))).catch(() => {})}>Approve and show steps</button>
          <button onClick={() => api.decide(r.id, "dismiss").then((x) => setRecs((l) => l.map((y) => (y.id === x.id ? x : y)))).catch(() => {})}>Dismiss</button></span> : <span className="muted">{r.status}</span>}
      </li>)}</ul>}
      {o.attach?.enabled && <><h3>Attach a node</h3>
        <div className="card"><span className="muted">Put these in the node's node.json. The enrollment token goes in its own file (enroll_token_file), never here.</span>
          <code className="wrap">{`"gateway_url": "${o.attach.tls ? "https" : "http"}://<this host>:${o.attach.port}",\n"gateway_id": "${o.attach.gateway_id}",\n"gateway_public_key_hex": "${o.attach.gateway_public_key_hex}"`}</code>
          <button onClick={() => navigator.clipboard?.writeText(`"gateway_id": "${o.attach!.gateway_id}",\n"gateway_public_key_hex": "${o.attach!.gateway_public_key_hex}"`).catch(() => {})}>Copy id and key</button></div></>}
      {o.federation?.enabled && <><h3>Federation</h3>
        {/* SECURITY: state and ids only; React escapes the hub's error text (CWE-79). */}
        <div className="card"><strong>{o.federation.state === "connected" ? "Connected to a hub" : o.federation.state === "left" ? "Left the hub" : o.federation.state === "disconnected" ? "Disconnected, retrying" : "Connecting"}</strong>
          <span className="muted">{o.federation.hub_id ? `hub ${o.federation.hub_id.slice(0, 12)}… · ` : ""}{o.federation.running ?? 0} hub requests running{Object.entries(o.federation.counts ?? {}).filter(([, v]) => v > 0).map(([k, v]) => ` · ${v} ${k.replace(/_/g, " ")}`).join("")}</span>
          {o.federation.last_error && <span className="muted wrapany">Last problem: {o.federation.last_error}</span>}</div></>}
      <h3>Other gateways</h3>
      {!o.peers.enabled ? <p className="muted">Peer discovery is off on this gateway.</p> : <>
        <button onClick={() => load(true)} disabled={busy}>{busy ? "Refreshing…" : "Refresh"}</button>
        {Object.keys(o.peers.errors).length > 0 && <p className="muted">{Object.keys(o.peers.errors).length} directory or advert problems (see logs).</p>}
        <ul className="cards">{o.peers.list.map((p) => <li key={p.gateway_id} className="card"><strong>{p.gateway_id.slice(0, 12)}…{peerLabel(p) && <span className="tag"> {peerLabel(p)}</span>}</strong>
          <span>{p.median_ms === null ? "probe failed" : `${p.median_ms} ms`}{p.region ? ` · ${p.region}` : ""} · enrollment {p.enrollment}{p.offers_public ? " · public hub" : ""}</span>
          <span className="muted">nodes private {p.nodes.private} / trusted {p.nodes.trusted} / public {p.nodes.public} · {p.models.length} models · probes {p.probe_ok} ok, {p.probe_fail} failed{p.reliability !== null && ` (${Math.round(p.reliability * 100)}% answered${p.reliability_recent != null ? `, ${Math.round(p.reliability_recent * 100)}% of the last 20` : ""})`} · first seen {new Date(p.first_seen_unix * 1000).toLocaleDateString()}{p.stale && " · directory unreachable, last known record"}</span></li>)}</ul>
        {o.peers.list.length === 0 && <p className="muted">No other gateways found yet.</p>}</>}
      <AdminAccounts api={api} />
      <AdminKeys api={api} />
    </section>
  );
}
