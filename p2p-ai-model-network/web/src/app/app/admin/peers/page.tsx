"use client";
// Admin: approve peers, lock clusters, assign up to 2 models per peer (server enforces limit + hardware fit).
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, useApi } from "@/lib/client";
import { useMe } from "@/components/session";
import { Badge, Button, Card, ErrorText, statusTone } from "@/components/ui";

type Peer = {
  id: string; name: string; status: string; admin_status: string; cluster_id: string | null; simulated: number; kind: string;
  gpu_name: string; vram_gb: number; ram_gb: number; cpu_cores: number; load_pct: number; region: string;
  models: { id: string; tag: string; status: string }[];
};
type Cluster = { id: string; name: string };
type Model = { id: string; tag: string; name: string; vram_gb: number };

export default function PeersPage() {
  const { me } = useMe();
  const router = useRouter();
  useEffect(() => { if (me.user.role !== "admin") router.replace("/app"); }, [me, router]);
  const peers = useApi<{ peers: Peer[] }>("/api/peers");
  const clusters = useApi<{ clusters: Cluster[] }>("/api/clusters");
  const models = useApi<{ models: Model[] }>("/api/models");
  const [sel, setSel] = useState<Record<string, string[]>>({});
  const [error, setError] = useState("");
  if (me.user.role !== "admin") return null;

  const patch = async (id: string, body: unknown) => {
    setError("");
    try { await api(`/api/peers/${id}`, { method: "PATCH", body }); await peers.reload(); }
    catch (e) { setError(e instanceof Error ? e.message : "Failed"); }
  };

  return (
    <div className="mx-auto max-w-5xl space-y-3 p-6">
      <h1 className="text-2xl font-semibold">Peers &amp; model slots</h1>
      <p className="text-sm text-slate-400">Each peer may host at most 2 models, and only models that fit its hardware.</p>
      <ErrorText>{error}</ErrorText>
      {(peers.data?.peers ?? []).map((p) => {
        const current = sel[p.id] ?? p.models.map((m) => m.id);
        return (
          <Card key={p.id} title={p.name} right={<span className="flex gap-1"><Badge tone={statusTone(p.status)}>{p.status}</Badge><Badge tone={statusTone(p.admin_status)}>{p.admin_status}</Badge>{p.simulated ? <Badge>simulated</Badge> : null}</span>}>
            <div className="mb-2 text-xs text-slate-400">{p.gpu_name || p.kind} · {p.vram_gb} GB VRAM · {p.ram_gb} GB RAM · {p.cpu_cores} cores · load {Math.round(p.load_pct)}% · {p.region}</div>
            <div className="flex flex-wrap items-center gap-2 text-sm">
              <select aria-label={`Cluster for ${p.name}`} value={p.cluster_id ?? ""} onChange={(e) => void patch(p.id, { clusterId: e.target.value || null })} className="rounded-lg border border-white/10 bg-black/40 px-2 py-1">
                <option value="">Auto cluster</option>
                {(clusters.data?.clusters ?? []).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </select>
              <select aria-label={`Status for ${p.name}`} value={p.admin_status} onChange={(e) => void patch(p.id, { adminStatus: e.target.value })} className="rounded-lg border border-white/10 bg-black/40 px-2 py-1">
                {["pending", "active", "maintenance", "disabled"].map((s) => <option key={s}>{s}</option>)}
              </select>
              <Button variant="ghost" onClick={() => void patch(p.id, { autoAssign: true })}>Auto-assign recommended</Button>
              {p.simulated === 0 && <Button variant="danger" onClick={async () => { if (confirm(`Remove ${p.name}?`)) { await api(`/api/peers/${p.id}`, { method: "DELETE" }); await peers.reload(); } }}>Remove</Button>}
            </div>
            <fieldset className="mt-3 flex flex-wrap gap-3 text-xs">
              <legend className="mb-1 text-slate-400">Model slots ({current.length}/2)</legend>
              {(models.data?.models ?? []).map((m) => (
                <label key={m.id} className="flex items-center gap-1">
                  <input type="checkbox" checked={current.includes(m.id)} onChange={(e) => setSel({ ...sel, [p.id]: e.target.checked ? [...current, m.id] : current.filter((x) => x !== m.id) })} />
                  {m.tag} <span className="text-slate-500">({m.vram_gb} GB)</span>
                </label>
              ))}
            </fieldset>
            <Button className="mt-2" onClick={() => void patch(p.id, { models: current })} disabled={!sel[p.id]}>Save models</Button>
          </Card>
        );
      })}
    </div>
  );
}
