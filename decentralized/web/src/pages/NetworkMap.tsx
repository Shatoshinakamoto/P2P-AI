// File: decentralized/web/src/pages/NetworkMap.tsx
// Purpose: the Federation Hub network map on the Admin tab: one tree from the top of the network down to the nodes, drawn from
//   live data: the federation hub (when DGW_HUB_ADMIN_URL is set, or the hub this gateway is a member of), its member gateways
//   with trust, link state, models and nodes per trust level, this gateway and its own nodes, and the other gateways found
//   through discovery. A tree list (not a canvas) so it reads on a 320 px phone and with a screen reader.
// Inputs: the admin overview and the hub view (both from the gateway; the hub key stays on the server). Outputs: rendered text.
// Security controls: every label comes from another operator's software and is rendered by React as text (CWE-79); member
//   capacity is marked self-reported as the hub marks it; nothing here can change the network (read-only).
import type { HubInfo, Overview } from "../api";

export interface MapNode { id: string; label: string; detail: string; tag?: string; children: MapNode[] }

const pct = (x: number | null | undefined) => (x == null ? "" : `${Math.round(x * 100)}% answered`);
const trustCounts = (m: Record<string, number>) => ["private", "trusted", "public"].filter((t) => m[t]).map((t) => `${m[t]} ${t}`).join(", ");
const models = (n: number) => `${n} model${n === 1 ? "" : "s"}`;
const join = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(" · ");

/**
 * Builds the network tree. Pure, so it is unit tested.
 * @param o the admin overview of this gateway. @param hub the hub view, or null when not loaded.
 * @returns top-level trees: the hub (or this gateway when there is no hub) and, when discovery is on, other gateways.
 */
export function networkTree(o: Overview, hub: HubInfo | null): MapNode[] {
  const ownNodes: MapNode[] = o.own.nodes.map((n) => ({ id: "node:" + n.id, label: n.name, tag: n.online ? undefined : "offline",
    detail: join(`node, ${n.trust}`, n.kind, models(n.models), n.inflight ? `${n.inflight} running` : ""), children: [] }));
  const self: MapNode = { id: "self", label: "This gateway", tag: "you",
    detail: join(`${o.own.nodes_online}/${o.own.nodes_total} nodes online`, o.own.inflight ? `${o.own.inflight} running` : "", o.gateway.id ? `id ${o.gateway.id.slice(0, 12)}…` : ""), children: ownNodes };
  const roots: MapNode[] = [];
  const selfId = hub?.self_member_id ?? o.federation?.member_id ?? null;
  if (hub?.configured && hub.ok && hub.hub) {
    const members = (hub.members ?? []).map((m): MapNode => {
      const mine = selfId !== null && m.member_id === selfId;
      const nodes: Record<string, number> = {};
      for (const md of m.models) for (const [t, c] of Object.entries(md.nodes)) nodes[t] = Math.max(nodes[t] ?? 0, c); // per model, so a node is counted once per model
      return { id: "member:" + m.member_id, label: (m.label || m.member_id.slice(0, 12) + "…") + (mine ? " (this gateway)" : ""),
        tag: m.status !== "approved" ? m.status : !m.connected ? "offline" : m.reliability !== null && m.reliability < 0.8 ? "unreliable" : undefined,
        detail: join(`member gateway, ${m.trust || "no trust yet"}`, models(m.models.length), trustCounts(nodes) && `nodes ${trustCounts(nodes)} (self-reported)`, m.in_flight ? `${m.in_flight} running` : "", pct(m.reliability)),
        children: mine ? ownNodes : [] };
    });
    roots.push({ id: "hub", label: "Federation hub " + hub.hub.hub_id, detail: join(`${hub.hub.members.approved} approved members`, `${hub.hub.connected} connected`, hub.hub.members.pending ? `${hub.hub.members.pending} waiting for approval` : ""),
      children: selfId && members.some((m) => m.id === "member:" + selfId) ? members : [...members, self] });
  } else if (o.federation?.enabled && o.federation.hub_id) {
    roots.push({ id: "hub", label: "Federation hub " + o.federation.hub_id.slice(0, 12) + "…", detail: o.federation.state === "connected" ? "this gateway is a member" : "membership " + (o.federation.state ?? "starting"), children: [self] });
  } else roots.push(self);
  if (o.peers.enabled) roots.push({ id: "peers", label: "Other gateways (discovery)", detail: `${o.peers.list.length} found`,
    children: o.peers.list.map((p) => ({ id: "peer:" + p.gateway_id, label: p.gateway_id.slice(0, 12) + "…", tag: p.stale ? "last known" : p.reliability_recent != null && p.reliability_recent < 0.8 ? "unreliable" : undefined,
      detail: join("gateway", p.region, p.median_ms === null ? "probe failed" : `${p.median_ms} ms`, `nodes ${p.nodes.private + p.nodes.trusted + p.nodes.public}`, models(p.models.length), pct(p.reliability_recent)), children: [] })) });
  return roots;
}

function Branch({ n }: { n: MapNode }) {
  return (
    <li>
      <span className="maplabel"><strong>{n.label}</strong>{n.tag && <span className="tag"> {n.tag}</span>}</span>
      <span className="muted mapdetail">{n.detail}</span>
      {n.children.length > 0 && <ul>{n.children.map((c) => <Branch key={c.id} n={c} />)}</ul>}
    </li>
  );
}

export function NetworkMap({ o, hub }: { o: Overview; hub: HubInfo | null }) {
  const roots = networkTree(o, hub);
  return (
    <div className="card">
      <ul className="netmap" aria-label="Network map">{roots.map((r) => <Branch key={r.id} n={r} />)}</ul>
      {hub?.configured && !hub.ok && <span className="muted">Hub not readable: {hub.error}</span>}
      {!hub?.configured && <span className="muted">To see every member gateway, set DGW_HUB_ADMIN_URL and DGW_HUB_MONITOR_KEY_FILE (a hub key that can read the member list).</span>}
    </div>
  );
}
