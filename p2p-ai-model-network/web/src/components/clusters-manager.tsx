"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { AlertTriangle, Layers, Pencil, Plus, RefreshCw, Save, Shuffle, Trash2, Zap } from "lucide-react";
import { Badge, Button, Card, EmptyState, Field, Modal, ProgressBar, StatusBadge, TONE_DOT, cn, inputClass, useToast } from "./ui";
import type { ClusterRow, PeerKind, SettingsRow } from "@/lib/types";

const COLORS = ["violet", "indigo", "emerald", "amber", "sky", "rose", "slate"];

type Draft = { name: string; description: string; kind: PeerKind; minVramGb: string; minRamGb: string; maxPeers: string; color: string };
const EMPTY: Draft = { name: "", description: "", kind: "gpu", minVramGb: "24", minRamGb: "16", maxPeers: "16", color: "indigo" };

export function ClustersManager({ clusters, settings, unassigned }: { clusters: ClusterRow[]; settings: SettingsRow; unassigned: string[] }) {
  const router = useRouter();
  const toast = useToast();
  const [items, setItems] = useState(clusters);
  const [editing, setEditing] = useState<ClusterRow | null>(null);
  const [creating, setCreating] = useState(false);
  const [draft, setDraft] = useState<Draft>(EMPTY);
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState<ClusterRow | null>(null);
  const [policy, setPolicy] = useState({ maxClustersPerRequest: settings.maxClustersPerRequest, heavyClusterMinVramGb: settings.heavyClusterMinVramGb });
  const [policySaved, setPolicySaved] = useState(settings);
  const [savingPolicy, setSavingPolicy] = useState(false);
  const [rebalancing, setRebalancing] = useState(false);

  useEffect(() => setItems(clusters), [clusters]);
  useEffect(() => {
    setPolicySaved(settings);
    setPolicy({ maxClustersPerRequest: settings.maxClustersPerRequest, heavyClusterMinVramGb: settings.heavyClusterMinVramGb });
  }, [settings]);

  const policyDirty = policy.maxClustersPerRequest !== policySaved.maxClustersPerRequest || policy.heavyClusterMinVramGb !== policySaved.heavyClusterMinVramGb;

  async function savePolicy() {
    setSavingPolicy(true);
    const res = await fetch("/api/settings", { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify(policy) });
    const data = await res.json();
    setSavingPolicy(false);
    if (!res.ok) return toast(data.error ?? "Could not save policy", "error");
    setPolicySaved(data.settings);
    toast("Gateway policy saved. New requests use it immediately.");
    router.refresh();
  }

  async function rebalance() {
    setRebalancing(true);
    const res = await fetch("/api/network/rebalance", { method: "POST" });
    const data = await res.json();
    setRebalancing(false);
    if (!res.ok) return toast(data.error ?? "Rebalance failed", "error");
    toast(data.moved ? `Rebalanced — ${data.moved} peer${data.moved === 1 ? "" : "s"} moved across clusters` : "Already balanced — no peers moved", "info");
    router.refresh();
  }

  function openCreate() {
    setDraft(EMPTY);
    setCreating(true);
  }

  function openEdit(c: ClusterRow) {
    setEditing(c);
    setDraft({
      name: c.name,
      description: c.description,
      kind: c.kind,
      minVramGb: String(c.minVramGb),
      minRamGb: String(c.minRamGb),
      maxPeers: String(c.maxPeers),
      color: c.color,
    });
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    const payload = {
      name: draft.name,
      description: draft.description,
      kind: draft.kind,
      minVramGb: Number(draft.minVramGb),
      minRamGb: Number(draft.minRamGb),
      maxPeers: Number(draft.maxPeers),
      color: draft.color,
    };
    const previous = items;
    if (editing) {
      setItems((list) => list.map((c) => (c.id === editing.id ? { ...c, ...payload } : c)));
      setEditing(null);
      const res = await fetch(`/api/clusters/${editing.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify(payload) });
      setSaving(false);
      if (!res.ok) {
        setItems(previous);
        const data = await res.json();
        return toast(data.error ?? "Update failed", "error");
      }
      toast(`${payload.name} updated — peers rebalanced`);
    } else {
      const temp: ClusterRow = {
        id: `tmp-${Date.now()}`,
        ...payload,
        description: payload.description,
        memberCount: 0,
        onlineCount: 0,
        totalVramGb: 0,
        totalRamGb: 0,
        throughputTps: 0,
        members: [],
        createdAt: new Date().toISOString(),
      };
      setItems((list) => [...list, temp]);
      setCreating(false);
      const res = await fetch("/api/clusters", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(payload) });
      setSaving(false);
      if (!res.ok) {
        setItems(previous);
        const data = await res.json();
        return toast(data.error ?? "Could not create cluster", "error");
      }
      toast(`${payload.name} cluster created`);
    }
    router.refresh();
  }

  async function remove(c: ClusterRow) {
    setConfirmDelete(null);
    const previous = items;
    setItems((list) => list.filter((x) => x.id !== c.id));
    const res = await fetch(`/api/clusters/${c.id}`, { method: "DELETE" });
    if (!res.ok) {
      setItems(previous);
      return toast("Could not delete cluster", "error");
    }
    toast(`${c.name} removed · its peers were rebalanced`, "info");
    router.refresh();
  }

  const requirement = (c: ClusterRow) => (c.kind === "cpu" ? `≥ ${c.minRamGb} GB RAM` : `≥ ${c.minVramGb} GB VRAM`);

  return (
    <div className="space-y-6 p-6 md:p-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-slate-500">Gateway</p>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">Clusters</h1>
          <p className="mt-1 max-w-2xl text-sm text-slate-500">
            Peers are placed into the most specific cluster their hardware qualifies for. Requests fan out across up to{" "}
            <b className="text-slate-700">{policySaved.maxClustersPerRequest}</b> clusters at a time.
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={rebalance} loading={rebalancing}>
            <Shuffle className="h-4 w-4" /> Rebalance
          </Button>
          <Button onClick={openCreate}>
            <Plus className="h-4 w-4" /> New cluster
          </Button>
        </div>
      </header>

      {unassigned.length > 0 && (
        <div className="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <div>
            <p className="font-medium">{unassigned.length} peer{unassigned.length === 1 ? " is" : "s are"} not in any cluster</p>
            <p className="text-amber-800/80">{unassigned.join(", ")} — no cluster matches their hardware. Add a lower-tier cluster or rebalance.</p>
          </div>
        </div>
      )}

      <Card className="p-5">
        <div className="grid gap-6 lg:grid-cols-[1fr_1fr_auto] lg:items-end">
          <div>
            <div className="flex items-center justify-between">
              <label htmlFor="max-clusters" className="text-sm font-medium text-slate-800">Clusters per request</label>
              <span className="text-sm font-semibold tabular-nums text-indigo-600">{policy.maxClustersPerRequest}</span>
            </div>
            <input id="max-clusters" type="range" min={1} max={8} value={policy.maxClustersPerRequest} onChange={(e) => setPolicy({ ...policy, maxClustersPerRequest: Number(e.target.value) })} className="mt-3 w-full accent-indigo-600" />
            <p className="mt-1 text-xs text-slate-500">How many clusters a single prompt may be split across.</p>
          </div>

          <div>
            <div className="flex items-center justify-between">
              <span className="text-sm font-medium text-slate-800">Heavy cluster threshold</span>
              <span className="text-sm font-semibold tabular-nums text-violet-600">≥ {policy.heavyClusterMinVramGb} GB</span>
            </div>
            <div className="mt-3 flex items-center gap-2">
              {[48, 64, 80, 96].map((v) => (
                <button key={v} onClick={() => setPolicy({ ...policy, heavyClusterMinVramGb: v })} className={cn("rounded-lg px-2.5 py-1.5 text-xs font-medium ring-1 transition", policy.heavyClusterMinVramGb === v ? "bg-violet-600 text-white ring-violet-600" : "bg-white text-slate-600 ring-slate-200 hover:bg-slate-50")}>
                  {v} GB
                </button>
              ))}
              <input type="number" min={24} max={192} value={policy.heavyClusterMinVramGb} onChange={(e) => setPolicy({ ...policy, heavyClusterMinVramGb: Number(e.target.value) })} className="ml-auto w-20 rounded-lg border border-slate-300 px-2 py-1.5 text-sm" aria-label="Heavy cluster VRAM threshold in GB" />
            </div>
            <p className="mt-1 text-xs text-slate-500">Frontier models and final synthesis run only on peers at or above this VRAM.</p>
          </div>

          <div className="flex items-center gap-3">
            <Badge tone="slate">2 models / peer · policy</Badge>
            <Button onClick={savePolicy} disabled={!policyDirty} loading={savingPolicy} variant={policyDirty ? "primary" : "secondary"}>
              <Save className="h-4 w-4" /> Save policy
            </Button>
          </div>
        </div>
      </Card>

      {items.length === 0 ? (
        <EmptyState icon={<Layers className="h-5 w-5" />} title="No clusters yet" description="Create a cluster to group peers by hardware tier. The gateway will place matching peers automatically." action={<Button onClick={openCreate}><Plus className="h-4 w-4" /> Create a cluster</Button>} />
      ) : (
        <div className="grid gap-4 md:grid-cols-2 2xl:grid-cols-3">
          {items.map((c) => {
            const pct = c.maxPeers ? (c.memberCount / c.maxPeers) * 100 : 0;
            return (
              <Card key={c.id} className={cn("flex flex-col p-5 transition hover:shadow-md", c.id.startsWith("tmp-") && "opacity-60")}>
                <div className="flex items-start justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span className={cn("h-3 w-3 shrink-0 rounded-full", TONE_DOT[c.color] ?? "bg-indigo-500")} />
                    <div className="min-w-0">
                      <p className="truncate text-base font-semibold text-slate-900">{c.name}</p>
                      <p className="text-xs text-slate-500">{requirement(c)}</p>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <Badge tone={c.kind === "cpu" ? "slate" : "indigo"}>{c.kind === "cpu" ? "CPU" : "GPU"}</Badge>
                    <button className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700" onClick={() => openEdit(c)} aria-label={`Edit ${c.name}`}><Pencil className="h-4 w-4" /></button>
                    <button className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600" onClick={() => setConfirmDelete(c)} aria-label={`Delete ${c.name}`}><Trash2 className="h-4 w-4" /></button>
                  </div>
                </div>
                <p className="mt-3 min-h-[2.5rem] text-sm text-slate-600">{c.description || "No description."}</p>

                <div className="mt-4">
                  <div className="flex justify-between text-xs text-slate-500">
                    <span>{c.memberCount}/{c.maxPeers} peers</span>
                    <span>{c.onlineCount} online</span>
                  </div>
                  <ProgressBar value={pct} tone={c.kind === "cpu" ? "violet" : "indigo"} className="mt-1.5" />
                </div>

                <div className="mt-4 grid grid-cols-2 gap-2 text-center">
                  <div className="rounded-xl bg-slate-50 p-2.5">
                    <p className="text-[11px] uppercase tracking-wider text-slate-400">{c.kind === "cpu" ? "RAM online" : "VRAM online"}</p>
                    <p className="text-sm font-semibold text-slate-800">{c.kind === "cpu" ? `${c.totalRamGb} GB` : `${c.totalVramGb} GB`}</p>
                  </div>
                  <div className="rounded-xl bg-slate-50 p-2.5">
                    <p className="text-[11px] uppercase tracking-wider text-slate-400">Throughput</p>
                    <p className="flex items-center justify-center gap-1 text-sm font-semibold text-slate-800"><Zap className="h-3 w-3 text-amber-500" />~{Math.round(c.throughputTps)} tok/s</p>
                  </div>
                </div>

                <div className="mt-4 space-y-1.5">
                  {c.members.length === 0 && <p className="text-xs text-slate-400">No peers placed here yet.</p>}
                  {c.members.slice(0, 5).map((m) => (
                    <div key={m.id} className="flex items-center gap-2 text-sm">
                      <span className="min-w-0 flex-1 truncate text-slate-700">{m.name}</span>
                      <span className="text-xs text-slate-400">{m.kind === "cpu" ? `${m.ramGb} GB RAM` : `${m.vramGb} GB`}</span>
                      <StatusBadge status={m.status} />
                    </div>
                  ))}
                  {c.members.length > 5 && <p className="text-xs text-slate-400">+{c.members.length - 5} more</p>}
                </div>
              </Card>
            );
          })}
        </div>
      )}

      <Modal open={creating || !!editing} onClose={() => { setCreating(false); setEditing(null); }} title={editing ? `Edit ${editing.name}` : "New cluster"} description="Peers are placed automatically when their hardware meets the minimum." footer={<><Button variant="secondary" onClick={() => { setCreating(false); setEditing(null); }}>Cancel</Button><Button type="submit" form="cluster-form" loading={saving}>{editing ? "Save changes" : "Create cluster"}</Button></>}>
        <form id="cluster-form" onSubmit={save} className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" className="sm:col-span-2"><input className={inputClass} required value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} placeholder="Forge" /></Field>
          <Field label="Kind"><select className={inputClass} value={draft.kind} onChange={(e) => setDraft({ ...draft, kind: e.target.value as PeerKind })}><option value="gpu">GPU cluster</option><option value="cpu">CPU cluster</option></select></Field>
          <Field label="Colour"><select className={inputClass} value={draft.color} onChange={(e) => setDraft({ ...draft, color: e.target.value })}>{COLORS.map((c) => (<option key={c} value={c}>{c}</option>))}</select></Field>
          {draft.kind === "gpu" ? (<Field label="Minimum VRAM (GB)" hint="Peers with at least this much VRAM qualify"><input className={inputClass} type="number" min={0} max={512} value={draft.minVramGb} onChange={(e) => setDraft({ ...draft, minVramGb: e.target.value })} /></Field>) : (<Field label="Minimum RAM (GB)" hint="CPU peers with at least this much RAM qualify"><input className={inputClass} type="number" min={0} max={4096} value={draft.minRamGb} onChange={(e) => setDraft({ ...draft, minRamGb: e.target.value })} /></Field>)}
          <Field label="Max peers" hint="Capacity before peers spill to the next tier"><input className={inputClass} type="number" min={1} max={512} value={draft.maxPeers} onChange={(e) => setDraft({ ...draft, maxPeers: e.target.value })} /></Field>
          <Field label="Description" className="sm:col-span-2"><textarea className={inputClass} rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Field>
        </form>
      </Modal>

      <Modal open={!!confirmDelete} onClose={() => setConfirmDelete(null)} title="Delete cluster?" description={confirmDelete ? `${confirmDelete.name} will be removed and its peers rebalanced into other clusters.` : undefined} footer={<><Button variant="secondary" onClick={() => setConfirmDelete(null)}>Cancel</Button><Button variant="danger" onClick={() => confirmDelete && remove(confirmDelete)}><RefreshCw className="h-4 w-4" /> Delete cluster</Button></>}>
        <p className="text-sm text-slate-600">Peers stay online. Only the grouping changes.</p>
      </Modal>
    </div>
  );
}
