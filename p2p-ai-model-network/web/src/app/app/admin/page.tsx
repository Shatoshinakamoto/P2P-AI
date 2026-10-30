"use client";
// Admin overview: 4 clusters, routing/capacity controls, network-wide usage. API enforces admin role server-side;
// the redirect here is only UX (SECURITY: never rely on client-side checks, CWE-602).
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, useApi, fmt } from "@/lib/client";
import { useMe } from "@/components/session";
import { useUsage } from "@/components/usage-hook";
import { Badge, Button, Card } from "@/components/ui";

type Cluster = { id: string; name: string; tier: string; description: string; min_vram_gb: number; max_peers: number; routing: string };
type Peer = { id: string; cluster_id: string | null; status: string };
const routings = ["least_loaded", "least_loaded_vram", "lowest_latency", "round_robin", "pipeline_balanced"];

export default function AdminOverview() {
  const { me } = useMe();
  const router = useRouter();
  useEffect(() => { if (me.user.role !== "admin") router.replace("/app"); }, [me, router]);
  const clusters = useApi<{ clusters: Cluster[] }>("/api/clusters");
  const peers = useApi<{ peers: Peer[] }>("/api/peers");
  const usage = useUsage("all");
  const [busy, setBusy] = useState(false);
  if (me.user.role !== "admin") return null;

  return (
    <div className="mx-auto max-w-5xl space-y-4 p-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Network overview</h1>
        <Button disabled={busy} onClick={async () => { setBusy(true); await api("/api/peers", { method: "POST", body: { action: "rebalance" } }); await Promise.all([clusters.reload(), peers.reload()]); setBusy(false); }}>Rebalance clusters</Button>
      </div>
      <div className="grid gap-3 sm:grid-cols-4">
        <Card><div className="text-xs text-slate-400">Peers</div><div className="text-xl font-semibold">{peers.data?.peers.length ?? 0}</div></Card>
        <Card><div className="text-xs text-slate-400">Online</div><div className="text-xl font-semibold">{peers.data?.peers.filter((p) => p.status === "online" || p.status === "degraded").length ?? 0}</div></Card>
        <Card><div className="text-xs text-slate-400">Requests (30d)</div><div className="text-xl font-semibold">{fmt(usage.data?.totals.requests ?? 0)}</div></Card>
        <Card><div className="text-xs text-slate-400">Tokens (30d)</div><div className="text-xl font-semibold">{fmt(usage.data?.totals.weighted ?? 0)}</div></Card>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        {(clusters.data?.clusters ?? []).map((c) => {
          const members = (peers.data?.peers ?? []).filter((p) => p.cluster_id === c.id);
          return (
            <Card key={c.id} title={c.name} right={<Badge tone="indigo">{c.tier}</Badge>}>
              <p className="mb-2 text-sm text-slate-400">{c.description}</p>
              <div className="mb-2 text-xs text-slate-400">{members.length}/{c.max_peers} peers · min VRAM {c.min_vram_gb} GB</div>
              <select aria-label={`Routing for ${c.name}`} value={c.routing} className="rounded-lg border border-white/10 bg-black/40 px-2 py-1 text-sm"
                onChange={async (e) => { await api(`/api/clusters/${c.id}`, { method: "PATCH", body: { routing: e.target.value } }); await clusters.reload(); }}>
                {routings.map((r) => <option key={r} value={r}>{r}</option>)}
              </select>
            </Card>
          );
        })}
      </div>
      <Card title="Top models by tokens">
        <ul className="text-sm">{(usage.data?.byModel ?? []).slice(0, 8).map((m) => <li key={m.model} className="flex justify-between"><span>{m.model}</span><span>{fmt(m.weighted)}</span></li>)}</ul>
      </Card>
    </div>
  );
}
