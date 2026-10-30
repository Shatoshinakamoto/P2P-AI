"use client";

import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Check, Copy, Cpu, Cog, KeyRound, Loader2, Pencil, Plus, Search, Server, Sparkles, Trash2, Wand2, Wrench, Power, Thermometer } from "lucide-react";
import { Badge, Button, Card, EmptyState, Field, Modal, ProgressBar, StatusBadge, cn, inputClass, timeAgo, useToast } from "./ui";
import { estimateTps, recommendModels, type PeerSpec } from "@/lib/scoring";
import { MAX_MODELS_PER_PEER, type ModelRow as Model, type PeerKind, type PeerRow, type PeerStatus } from "@/lib/types";

type PeerDraft = {
  name: string;
  region: string;
  kind: PeerKind;
  gpuName: string;
  vramGb: string;
  cpuName: string;
  cpuCores: string;
  ramGb: string;
  os: string;
  bandwidthMbps: string;
};

const EMPTY: PeerDraft = {
  name: "",
  region: "us-east",
  kind: "gpu",
  gpuName: "NVIDIA RTX 4090 24GB",
  vramGb: "24",
  cpuName: "AMD Ryzen 9 7950X",
  cpuCores: "16",
  ramGb: "64",
  os: "ubuntu-24.04",
  bandwidthMbps: "1000",
};

const STATUS_FILTERS: ("all" | PeerStatus)[] = ["all", "online", "degraded", "offline", "maintenance"];

function specOf(d: PeerDraft): PeerSpec {
  return { kind: d.kind, vramGb: d.kind === "gpu" ? Number(d.vramGb) || 0 : 0, ramGb: Number(d.ramGb) || 0, cpuCores: Number(d.cpuCores) || 1, load: 0 };
}

function draftOf(p: PeerRow): PeerDraft {
  return { name: p.name, region: p.region, kind: p.kind, gpuName: p.gpuName, vramGb: String(p.vramGb), cpuName: p.cpuName, cpuCores: String(p.cpuCores), ramGb: String(p.ramGb), os: p.os, bandwidthMbps: String(p.bandwidthMbps) };
}

function ModelPicker({ spec, models, selected, onToggle, heavyMin }: { spec: PeerSpec; models: Model[]; selected: string[]; onToggle: (id: string) => void; heavyMin: number }) {
  const recs = useMemo(() => recommendModels(spec, models, heavyMin), [spec, models, heavyMin]);
  const recommended = new Set(recommendedPair(recs).map((m) => m.id));
  const full = selected.length >= MAX_MODELS_PER_PEER;
  return (
    <div className="space-y-2">
      {recs.map((r) => {
        const isSel = selected.includes(r.model.id);
        const blocked = !isSel && (!r.fits || full);
        return (
          <button type="button" key={r.model.id} disabled={blocked} onClick={() => onToggle(r.model.id)} className={cn("flex w-full items-center gap-3 rounded-xl border p-3 text-left transition", isSel ? "border-indigo-400 bg-indigo-50/70 ring-1 ring-indigo-400/40" : "border-slate-200 bg-white hover:border-slate-300", blocked && "cursor-not-allowed opacity-50 hover:border-slate-200")}>
            <span className={cn("grid h-5 w-5 shrink-0 place-items-center rounded-md border", isSel ? "border-indigo-600 bg-indigo-600 text-white" : "border-slate-300 bg-white")}>{isSel && <Check className="h-3.5 w-3.5" />}</span>
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2"><span className="truncate text-sm font-bold text-slate-900">{r.model.name}</span><span className="font-mono text-[11px] text-slate-500">{r.model.tag}</span>{recommended.has(r.model.id) && !isSel && (<Badge tone="emerald"><Sparkles className="h-3 w-3" /> Recommended</Badge>)}</div>
              <p className="mt-0.5 text-xs text-slate-500">{!r.fits ? r.reason : full && !isSel ? "Slot limit reached — unload a model first" : `${r.model.paramsB}B · needs ${spec.kind === "gpu" ? `${r.model.vramGb} GB VRAM` : `${r.model.ramGb} GB RAM`} · ${r.tps ? `~${r.tps} tok/s` : "fit"}`}</p>
            </div>
            <Badge tone={r.model.tier === "frontier" ? "violet" : r.model.tier === "large" ? "indigo" : "slate"} className="hidden sm:inline-flex">{r.model.tier}</Badge>
          </button>
        ))}
    </div>
  );
}

function TokenReveal({ token, name, origin, onClose }: { token: string; name: string; origin: string; onClose: () => void }) {
  const toast = useToast();
  const cmd = `node peer-agent/agent.mjs --gateway ${origin} --token ${token}`;
  async function copy(text: string, label: string) { await navigator.clipboard.writeText(text); toast(`${label} copied`); }
  return (
    <Modal open onClose={onClose} title={`${name} is provisioned`} description="Copy this token now — it is shown once and stored only as a hash.">
      <div className="space-y-4">
        <div>
          <p className="mb-1.5 text-xs font-medium text-slate-700">Peer token</p>
          <div className="flex items-center gap-2 rounded-lg bg-slate-950 p-3"><KeyRound className="h-4 w-4 shrink-0 text-amber-300" /><code className="min-w-0 flex-1 truncate font-mono text-xs text-amber-200">{token}</code><button onClick={() => copy(token, "Token")} className="rounded-md p-1.5 text-slate-300 hover:bg-white/10" aria-label="Copy token"><Copy className="h-4 w-4" /></button></div>
        </div>
        <div>
          <p className="mb-1.5 text-xs font-medium text-slate-700">Start the peer agent on the machine</p>
          <div className="flex items-start gap-2 rounded-lg bg-slate-950 p-3"><code className="min-w-0 flex-1 break-all font-mono text-xs text-emerald-300">{cmd}</code><button onClick={() => copy(cmd, "Command")} className="rounded-md p-1.5 text-slate-300 hover:bg-white/10" aria-label="Copy command"><Copy className="h-4 w-4" /></button></div>
          <p className="mt-2 text-xs text-slate-500">The agent reports hardware and loaded Ollama models every 15 seconds and follows the model assignment you set here.</p>
        </div>
      </div>
    </Modal>
  );
}

export function PeersManager({ peers, models, heavyMin }: { peers: PeerRow[]; models: Model[]; heavyMin: number }) {
  const router = useRouter();
  const toast = useToast();
  const [items, setItems] = useState(peers);
  const [status, setStatus] = useState<"all" | PeerStatus>("all");
  const [kind, setKind] = useState<"all" | PeerKind>("all");
  const [query, setQuery] = useState("");
  const [form, setForm] = useState<{ mode: "create" | "edit"; peer?: PeerRow } | null>(null);
  const [draft, setDraft] = useState<PeerDraft>(EMPTY);
  const [pickIds, setPickIds] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [slotPeer, setSlotPeer] = useState<PeerRow | null>(null);
  const [slotIds, setSlotIds] = useState<string[]>([]);
  const [tokenInfo, setTokenInfo] = useState<{ name: string; token: string } | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<PeerRow | null>(null);
  const [origin, setOrigin] = useState("http://localhost:3000");

  useEffect(() => setItems(peers), [peers]);
  useEffect(() => setOrigin(window.location.origin), []);

  const counts = useMemo(() => { const c: Record<string, number> = { all: items.length }; for (const p of items) c[p.status] = (c[p.status] ?? 0) + 1; return c; }, [items]);

  const visible = items.filter((p) => { const q = query.trim().toLowerCase(); return (status === "all" || p.status === status) && (kind === "all" || p.kind === kind) && (!q || p.name.toLowerCase().includes(q) || p.region.includes(q) || p.gpuName.toLowerCase().includes(q)); });

  function openCreate() { const d = EMPTY; setDraft(d); const recs = recommendModels(specOf(d), models, heavyMin); setPickIds(recommendedPair(recs).map((m) => m.id)); setForm({ mode: "create" }); }
  function openEdit(p: PeerRow) { setDraft(draftOf(p)); setForm({ mode: "edit", peer: p }); }
  function openSlots(p: PeerRow) { setSlotPeer(p); setSlotIds(p.models.map((m) => m.modelId)); }
  function toggleCreatePick(id: string) { setPickIds((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : ids.length < MAX_MODELS_PER_PEER ? [...ids, id] : ids)); }
  function toggleSlot(id: string) { setSlotIds((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : ids.length < MAX_MODELS_PER_PEER ? [...ids, id] : ids)); }
  function buildBody(d: PeerDraft) { return { name: d.name, region: d.region, kind: d.kind, gpuName: d.gpuName, vramGb: d.kind === "gpu" ? Number(d.vramGb) : 0, cpuName: d.cpuName, cpuCores: Number(d.cpuCores), ramGb: Number(d.ramGb), os: d.os, bandwidthMbps: Number(d.bandwidthMbps) }; }

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    try {
      if (form.mode === "create") {
        const res = await fetch("/api/peers", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ ...buildBody(draft), modelIds: pickIds }) });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error ?? "Could not add peer");
        if (data.peer) setItems((list) => [data.peer, ...list]);
        setForm(null);
        setTokenInfo({ name: draft.name, token: data.token });
        toast(`${draft.name} added to the network`);
      } else if (form.peer) {
        const res = await fetch(`/api/peers/${form.peer.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify(buildBody(draft)) });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error ?? "Could not save peer");
        if (data.peer) setItems((list) => list.map((p) => (p.id === form.peer!.id ? data.peer : p)));
        setForm(null);
        toast(`${draft.name} updated — clusters rebalanced`);
      }
      router.refresh();
    } catch (err) { toast(err instanceof Error ? err.message : "Something went wrong", "error"); } finally { setSaving(false); }
  }

  async function saveSlots() {
    if (!slotPeer) return;
    const peer = slotPeer;
    const previous = items;
    const nextModels = slotIds.map((id) => { const m = models.find((x) => x.id === id); return { modelId: id, tag: m?.tag ?? id, name: m?.name ?? id, status: (peer.isSimulated ? "ready" : "loading") as "ready" | "loading", tps: m ? estimateTps(specOf(draftOf(peer)), m, heavyMin) : 0 }; });
    setItems((list) => list.map((p) => (p.id === peer.id ? { ...p, models: nextModels } : p)));
    setSlotPeer(null);
    const res = await fetch(`/api/peers/${peer.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify({ modelIds: slotIds }) });
    const data = await res.json();
    if (!res.ok) { setItems(previous); toast(data.error ?? "Could not update models", "error"); return; }
    if (data.peer) setItems((list) => list.map((p) => (p.id === peer.id ? data.peer : p)));
    toast(slotIds.length ? `${peer.name} now serves ${slotIds.length} model${slotIds.length === 1 ? "" : "s"}` : `${peer.name} unloaded all models`);
    router.refresh();
  }

  async function toggleMaintenance(p: PeerRow) { const next = p.adminStatus === "active" ? "maintenance" : "active"; const previous = items; setItems((list) => list.map((x) => (x.id === p.id ? { ...x, adminStatus: next, status: next === "maintenance" ? "maintenance" : "online" } : x))); const res = await fetch(`/api/peers/${p.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify({ adminStatus: next }) }); if (!res.ok) { setItems(previous); return toast("Could not change peer status", "error"); } toast(next === "maintenance" ? `${p.name} drained for maintenance` : `${p.name} is back in rotation`, "info"); router.refresh(); }

  async function rotate(p: PeerRow) { const res = await fetch(`/api/peers/${p.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify({ rotateToken: true }) }); const data = await res.json(); if (!res.ok) return toast(data.error ?? "Could not rotate token", "error"); setForm(null); setTokenInfo({ name: p.name, token: data.token }); }

  async function remove(p: PeerRow) { setConfirmDelete(null); const previous = items; setItems((list) => list.filter((x) => x.id !== p.id)); const res = await fetch(`/api/peers/${p.id}`, { method: "DELETE" }); if (!res.ok) { setItems(previous); return toast("Could not remove peer", "error"); } toast(`${p.name} removed from the network`, "info"); router.refresh(); }

  const formSpec = specOf(draft);
  const formIsGpu = draft.kind === "gpu";

  return (
    <div className="space-y-6 p-6 md:p-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-slate-500">Network</p>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">Peers</h1>
          <p className="mt-1 text-sm text-slate-500">Each peer holds up to <b className="text-slate-700">{MAX_MODELS_PER_PEER} models</b> at once. Slots are sized to the hardware so responses stay fast.</p>
        </div>
        <Button onClick={openCreate}><Plus className="h-4 w-4" /> Add peer</Button>
      </header>

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-[220px] flex-1 sm:max-w-xs"><Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-slate-400" /><input className={cn(inputClass, "pl-9")} placeholder="Search name, region, GPU…" value={query} onChange={(e) => setQuery(e.target.value)} /></div>
        <div className="flex flex-wrap gap-1.5">{STATUS_FILTERS.map((s) => (<button key={s} onClick={() => setStatus(s)} className={cn("rounded-full px-3 py-1.5 text-xs font-medium capitalize transition", status === s ? "bg-slate-900 text-white" : "bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50")}>{s} <span className="opacity-60">{counts[s] ?? 0}</span></button>))}</div>
        <select className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm" value={kind} onChange={(e) => setKind(e.target.value as "all" | PeerKind)}><option value="all">All hardware</option><option value="gpu">GPU peers</option><option value="cpu">CPU peers</option></select>
      </div>

      {visible.length === 0 ? (<EmptyState icon={<Server className="h-5 w-5" />} title={items.length ? "No peers match these filters" : "No peers yet"} description={items.length ? "Clear the filters to see the rest of the network." : "Add a peer, then run the agent on its machine to bring it online."} action={!items.length ? <Button onClick={openCreate}><Plus className="h-4 w-4" /> Add the first peer</Button> : undefined} />) : (
        <div className="grid gap-4 md:grid-cols-2 2xl:grid-cols-3">{visible.map((p) => { const isGpu = p.kind === "gpu"; const slots = [...p.models, ...Array.from({ length: Math.max(0, MAX_MODELS_PER_PEER - p.models.length) }, () => null)]; return (<Card key={p.id} className={cn("flex flex-col p-5 transition hover:shadow-md", p.id.startsWith("tmp-") && "opacity-60")}><div className="flex items-start justify-between gap-3"><div className="flex min-w-0 items-center gap-3"><div className={cn("grid h-10 w-10 shrink-0 place-items-center rounded-xl", isGpu ? "bg-indigo-50 text-indigo-600" : "bg-slate-100 text-slate-600")}>{isGpu ? <Cpu className="h-5 w-5" /> : <Server className="h-5 w-5" />}</div><div className="min-w-0"><p className="truncate text-sm font-bold text-slate-900">{p.name}</p><p className="truncate text-xs text-slate-500">{p.region} · {p.os}{p.isSimulated ? " · demo" : ""}</p></div></div><StatusBadge status={p.status} /></div><div className="mt-3 space-y-1 text-xs text-slate-600"><p className="truncate"><span className="font-medium text-slate-800">{isGpu ? p.gpuName || "GPU" : p.cpuName}</span>{isGpu ? ` · ${p.vramGb} GB VRAM` : ""}</p><p className="text-slate-500">{p.cpuCores} cores · {p.ramGb} GB RAM · {p.bandwidthMbps >= 1000 ? `${p.bandwidthMbps / 1000} Gbps` : `${p.bandwidthMbps} Mbps`}</p></div><div className="mt-4 grid grid-cols-3 gap-2 text-xs"><div className="col-span-1"><div className="mb-1 flex justify-between text-slate-500"><span>Load</span><span className="font-medium text-slate-700">{p.load}%</span></div><ProgressBar value={p.load} tone={p.load > 85 ? "rose" : p.load > 60 ? "amber" : "indigo"} /></div><div className="flex items-end justify-center gap-1 text-slate-500"><Thermometer className="h-3.5 w-3.5" /><span className={cn("font-medium", p.temperatureC >= 80 ? "text-rose-600" : "text-slate-700")}>{p.temperatureC}°C</span></div><div className="flex items-end justify-end gap-1 text-slate-500"><Cog className="h-3.5 w-3.5" /><span className="font-medium text-slate-700">{p.activeJobs} jobs</span></div></div><div className="mt-4 rounded-xl border border-slate-100 bg-slate-50/60 p-3"><div className="mb-2 flex items-center justify-between"><span className="text-[11px] font-semibold uppercase tracking-wider text-slate-500">Loaded models · {p.models.length}/{MAX_MODELS_PER_PEER}</span><span className="text-[11px] text-slate-400">{p.clusterName ? `in ${p.clusterName}` : "unassigned"}</span></div><div className="space-y-1.5">{slots.map((m, i) => m ? (<div key={m.modelId} className="flex items-center gap-2 rounded-lg bg-white px-2.5 py-1.5 text-xs ring-1 ring-slate-200">{m.status === "loading" ? <Loader2 className="h-3.5 w-3.5 animate-spin text-amber-500" /> : <span className="h-2 w-2 rounded-full bg-emerald-500" />}<span className="min-w-0 flex-1 truncate font-mono text-slate-800">{m.tag}</span><span className="text-slate-400">{m.status === "loading" ? "loading…" : `~${m.tps} tok/s`}</span></div>) : (<button key={`free-${i}`} onClick={() => openSlots(p)} className="flex w-full items-center justify-center gap-1.5 rounded-lg border border-dashed border-slate-300 px-2.5 py-1.5 text-xs text-slate-500 hover:border-indigo-400 hover:bg-white hover:text-indigo-600"><Plus className="h-3 w-3" /> Free slot — assign a model</button>))}</div></div><p className="mt-3 text-[11px] text-slate-400">Last heartbeat {timeAgo(p.lastHeartbeatAt)}</p><div className="mt-auto flex flex-wrap items-center gap-2 pt-4"><Button size="sm" variant="secondary" onClick={() => openSlots(p)} className="flex-1"><Wand2 className="h-3.5 w-3.5" /> Manage models</Button><Button size="sm" variant="ghost" onClick={() => toggleMaintenance(p)} aria-label={p.adminStatus === "active" ? "Put in maintenance" : "Return to rotation"} title={p.adminStatus === "active" ? "Drain for maintenance" : "Return to rotation"}>{p.adminStatus === "active" ? <Wrench className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}</Button><Button size="sm" variant="ghost" onClick={() => openEdit(p)} aria-label={`Edit ${p.name}`}><Pencil className="h-3.5 w-3.5" /></Button><Button size="sm" variant="ghost" onClick={() => setConfirmDelete(p)} aria-label={`Remove ${p.name}`} className="hover:text-rose-600"><Trash2 className="h-4 w-4" /></Button></div></Card>)})</div>
      )}

      <Modal open={!!form} onClose={() => setForm(null)} wide title={form?.mode === "edit" ? `Edit ${form.peer?.name}` : "Add a peer"} description={form?.mode === "edit" ? "Hardware changes re-run cluster placement automatically." : "Describe the machine, then pick up to two models it should serve."} footer={<>{form?.mode === "edit" && form.peer && (<Button variant="secondary" className="mr-auto" onClick={() => rotate(form.peer!)}><KeyRound className="h-4 w-4" /> Rotate token</Button>)}<Button variant="secondary" onClick={() => setForm(null)}>Cancel</Button><Button type="submit" form="peer-form" loading={saving}>{form?.mode === "edit" ? "Save peer" : "Add peer"}</Button></>}><form id="peer-form" onSubmit={save} className="grid gap-5 lg:grid-cols-[1fr_1fr]"><div className="grid gap-4 sm:grid-cols-2"><Field label="Name" className="sm:col-span-2"><input className={inputClass} required value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} placeholder="rig-4090-zulu" /></Field><Field label="Kind"><select className={inputClass} value={draft.kind} onChange={(e) => setDraft({ ...draft, kind: e.target.value as PeerKind })}><option value="gpu">GPU</option><option value="cpu">CPU only</option></select></Field><Field label="Region"><input className={inputClass} value={draft.region} onChange={(e) => setDraft({ ...draft, region: e.target.value })} /></Field>{formIsGpu && (<><Field label="GPU" className="sm:col-span-2"><input className={inputClass} value={draft.gpuName} onChange={(e) => setDraft({ ...draft, gpuName: e.target.value })} /></Field><Field label="VRAM (GB)"><input className={inputClass} type="number" min={1} value={draft.vramGb} onChange={(e) => setDraft({ ...draft, vramGb: e.target.value })} /></Field></>)}</div><Field label="CPU" className="sm:col-span-2"><input className={inputClass} value={draft.cpuName} onChange={(e) => setDraft({ ...draft, cpuName: e.target.value })} /></Field><Field label="Cores"><input className={inputClass} type="number" min={1} value={draft.cpuCores} onChange={(e) => setDraft({ ...draft, cpuCores: e.target.value })} /></Field><Field label="System RAM (GB)"><input className={inputClass} type="number" min={1} value={draft.ramGb} onChange={(e) => setDraft({ ...draft, ramGb: e.target.value })} /></Field><Field label="OS"><input className={inputClass} value={draft.os} onChange={(e) => setDraft({ ...draft, os: e.target.value })} /></Field><Field label="Bandwidth (Mbps)"><input className={inputClass} type="number" min={1} value={draft.bandwidthMbps} onChange={(e) => setDraft({ ...draft, bandwidthMbps: e.target.value })} /></Field>{form?.mode === "create" ? (<div><div className="mb-2 flex items-center justify-between"><p className="text-xs font-medium text-slate-700">Models to load · {pickIds.length}/{MAX_MODELS_PER_PEER}</p><button type="button" className="text-xs font-medium text-indigo-600 hover:text-indigo-500" onClick={() => setPickIds(recommendedPair(recommendModels(formSpec, models, heavyMin)).map((m) => m.id))}>Auto-pick best fit</button></div><ModelPicker spec={formSpec} models={models} selected={pickIds} onToggle={toggleCreatePick} heavyMin={heavyMin} /></div>) : (<div className="rounded-xl bg-slate-50 p-4 text-sm text-slate-600"><p className="font-medium text-slate-800">Model slots</p><p className="mt-1 text-xs text-slate-500">Use “Manage models” on the card to change what this peer serves.</p></div>)}</form></Modal>

      <Modal open={!!slotPeer} onClose={() => setSlotPeer(null)} wide title={`Models on ${slotPeer?.name ?? ""}`} description={slotPeer ? `${slotPeer.kind === "gpu" ? `${slotPeer.vramGb} GB VRAM` : `${slotPeer.ramGb} GB RAM`} · ${slotPeer.cpuCores} cores · ${slotIds.length}/${MAX_MODELS_PER_PEER} slots used` : undefined} footer={<><Button variant="ghost" className="mr-auto" onClick={() => setSlotIds([])}>Unload all</Button><Button variant="secondary" onClick={() => setSlotPeer(null)}>Cancel</Button><Button onClick={saveSlots}>Apply to peer</Button></>}>{slotPeer && (<div className="space-y-3"><p className="text-xs text-slate-500">Models that do not fit this hardware are disabled with the reason. Recommended picks favour quality while keeping first-token latency low.</p><ModelPicker spec={specOf(draftOf(slotPeer))} models={models} selected={slotIds} onToggle={toggleSlot} heavyMin={heavyMin} /></div>)}</Modal>

      <Modal open={!!confirmDelete} onClose={() => setConfirmDelete(null)} title="Remove peer?" description={confirmDelete ? `${confirmDelete.name} will leave the network and its token will stop working.` : undefined} footer={<><Button variant="secondary" onClick={() => setConfirmDelete(null)}>Keep peer</Button><Button variant="danger" onClick={() => confirmDelete && remove(confirmDelete)}>Remove peer</Button></>}><p className="text-sm text-slate-600">In-flight shards on this peer will be re-dispatched to siblings in the same cluster.</p></Modal>

      {tokenInfo && <TokenReveal token={tokenInfo.token} name={tokenInfo.name} origin={origin} onClose={() => setTokenInfo(null)} />}
    </div>
  );
}
