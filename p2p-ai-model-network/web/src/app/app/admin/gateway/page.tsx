"use client";
// Admin view of the live P2P-AI gateway: tiers (edge/mid/apex + distributed), enrolled nodes, per-key usage caps.
// API enforces admin; the redirect is UX only (CWE-602).
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useApi, fmt } from "@/lib/client";
import { useMe } from "@/components/session";
import { Badge, Card } from "@/components/ui";

type Node = { id: string; name: string; kind: string; cluster: string; vram_gb: number; online: boolean; inflight: number; models: string[] };
type Data = {
  enabled: boolean;
  status?: { gateway: { version: string; routing_mode: string };   clusters: { name: string; nodes_online: number }[]; distributed?: { nodes_online: number }; nodes: Node[] };
  usage?: { key_id: string; name: string; role: string; total_tokens: number; monthly_cap: number | null; remaining: number | null }[];
};

export default function GatewayPage() {
  const { me } = useMe();
  const router = useRouter();
  useEffect(() => { if (me.user.role !== "admin") router.replace("/app"); }, [me, router]);
  const d = useApi<Data>("/api/gateway/status");
  if (me.user.role !== "admin") return null;
  const s = d.data;
  return (
    <div className="mx-auto max-w-5xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Gateway</h1>
      {d.error && <p role="alert" className="text-sm text-red-300">{d.error}</p>}
      {s && !s.enabled && <p className="text-slate-400">Gateway mode is off. Set GATEWAY_URL, GATEWAY_API_KEY and GATEWAY_ADMIN_KEY.</p>}
      {s?.enabled && s.status && (
        <>
          <p className="text-sm text-slate-400" data-testid="gw-info">Gateway v{s.status.gateway.version} · routing {s.status.gateway.routing_mode}</p>
          <div className="grid gap-3 sm:grid-cols-4">
            {s.status.clusters.map((c) => <Card key={c.name} title={c.name}><div className="text-xl font-semibold" data-testid={`gw-cluster-${c.name}`}>{c.nodes_online}</div><div className="text-xs text-slate-400">nodes online</div></Card>)}
            <Card title="distributed"><div className="text-xl font-semibold" data-testid="gw-cluster-distributed">{s.status.distributed?.nodes_online ?? 0}</div><div className="text-xs text-slate-400">nodes online (4th cluster)</div></Card>
          </div>
          <Card title="Nodes (peers)">
            <table className="w-full text-sm"><thead className="text-left text-slate-400"><tr><th>Name</th><th>Kind</th><th>Cluster</th><th>GPU/VRAM GB</th><th>State</th><th>Models</th></tr></thead>
              <tbody>{s.status.nodes.map((n) => <tr key={n.id} data-testid="gw-node"><td>{n.name}</td><td>{n.kind}</td><td>{n.cluster}</td><td>{n.vram_gb}</td><td><Badge tone={n.online ? "green" : "slate"}>{n.online ? "online" : "offline"}</Badge></td><td>{n.models.join(", ")}</td></tr>)}</tbody></table>
          </Card>
          <Card title="Usage caps (per gateway key)">
            <table className="w-full text-sm"><thead className="text-left text-slate-400"><tr><th>Key</th><th>Role</th><th>Tokens</th><th>Cap</th><th>Remaining</th></tr></thead>
              <tbody>{(s.usage ?? []).map((u) => <tr key={u.key_id} data-testid="gw-usage"><td>{u.name}</td><td>{u.role}</td><td>{fmt(u.total_tokens)}</td><td>{u.monthly_cap === null ? "∞" : fmt(u.monthly_cap)}</td><td>{u.remaining === null ? "∞" : fmt(u.remaining)}</td></tr>)}</tbody></table>
          </Card>
        </>
      )}
    </div>
  );
}
