"use client";

import Link from "next/link";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Boxes, Cpu, MessageSquare, Pencil, Plus, Search, Trash2, Layers } from "lucide-react";
import { Badge, Button, Card, EmptyState, Field, Modal, cn, inputClass, useToast } from "./ui";
import type { ModelRow, Tier } from "@/lib/types";

const TIERS: Tier[] = ["light", "standard", "large", "frontier"];

const TIER_TONE: Record<Tier, "slate" | "sky" | "indigo" | "violet"> = {
  light: "sky",
  standard: "slate",
  large: "indigo",
  frontier: "violet",
};

type Draft = {
  tag: string;
  name: string;
  family: string;
  paramsB: string;
  quantization: string;
  vramGb: string;
  ramGb: string;
  contextK: string;
  tier: Tier;
  description: string;
};

const EMPTY: Draft = {
  tag: "", name: "", family: "llama", paramsB: "7", quantization: "Q4_K_M", vramGb: "6", ramGb: "8", contextK: "8", tier: "standard", description: "",
};

function toDraft(m: ModelRow): Draft {
  return { tag: m.tag, name: m.name, family: m.family, paramsB: String(m.paramsB), quantization: m.quantization, vramGb: String(m.vramGb), ramGb: String(m.ramGb), contextK: String(m.contextK), tier: m.tier, description: m.description };
}

export function ModelsManager({ models, isAdmin }: { models: ModelRow[]; isAdmin: boolean }) {
  const router = useRouter();
  const toast = useToast();
  const [items, setItems] = useState(models);
  const [query, setQuery] = useState("");
  const [tier, setTier] = useState<Tier | "all">("all");
  const [editing, setEditing] = useState<ModelRow | null>(null);
  const [creating, setCreating] = useState(false);
  const [draft, setDraft] = useState<Draft>(EMPTY);
  const [saving, setSaving] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState<ModelRow | null>(null);

  useEffect(() => setItems(models), [models]);

  const visible = useMemo(() => items.filter((m) => { const q = query.trim().toLowerCase(); const matches = !q || m.tag.includes(q) || m.name.toLowerCase().includes(q) || m.family.includes(q); return matches && (tier === "all" || m.tier === tier); }), [items, query, tier]);

  function openCreate() { setDraft(EMPTY); setCreating(true); }

  async function save(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    const payload = { ...draft, paramsB: Number(draft.paramsB), vramGb: Number(draft.vramGb), ramGb: Number(draft.ramGb), contextK: Number(draft.contextK) };
    const previous = items;
    if (editing) {
      const optimistic: ModelRow = { ...editing, ...payload, tag: payload.tag, tier: payload.tier };
      setItems((list) => list.map((m) => (m.id === editing.id ? optimistic : m)));
      setEditing(null);
      const res = await fetch(`/api/models/${editing.id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify(payload) });
      const data = await res.json();
      setSaving(false);
      if (!res.ok) { setItems(previous); toast(data.error ?? "Update failed", "error"); return; }
      toast(`${payload.tag} updated`);
    } else {
      const temp: ModelRow = { id: `tmp-${Date.now()}`, tag: payload.tag, name: payload.name || payload.tag, family: payload.family, paramsB: payload.paramsB, quantization: payload.quantization, vramGb: payload.vramGb, ramGb: payload.ramGb, contextK: payload.contextK, description: payload.description, tier: payload.tier, availablePeers: 0, clusterNames: [], createdAt: new Date().toISOString() };
      setItems((list) => [temp, ...list]);
      setCreating(false);
      const res = await fetch("/api/models", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(payload) });
      const data = await res.json();
      setSaving(false);
      if (!res.ok) { setItems(previous); toast(data.error ?? "Could not create model", "error"); return; }
      toast(`${payload.tag} added to the catalog`);
    }
    router.refresh();
  }

  async function remove(m: ModelRow) {
    setConfirmDelete(null);
    const previous = items;
    setItems((list) => list.filter((x) => x.id !== m.id));
    const res = await fetch(`/api/models/${m.id}`, { method: "DELETE" });
    if (!res.ok) { setItems(previous); toast("Could not delete model", "error"); return; }
    toast(`${m.tag} removed`, "info");
    router.refresh();
  }

  const form = (
    <form id="model-form" onSubmit={save} className="grid gap-4 sm:grid-cols-2">
      <Field label="Ollama tag" hint="Must match `ollama pull` name"><input className={inputClass} required value={draft.tag} onChange={(e) => setDraft({ ...draft, tag: e.target.value })} placeholder="llama3.1:8b" /></Field>
      <Field label="Display name"><input className={inputClass} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} placeholder="Llama 3.1 8B" /></Field>
      <Field label="Family"><input className={inputClass} value={draft.family} onChange={(e) => setDraft({ ...draft, family: e.target.value })} /></Field>
      <Field label="Quantization"><input className={inputClass} value={draft.quantization} onChange={(e) => setDraft({ ...draft, quantization: e.target.value })} /></Field>
      <Field label="Parameters (B)"><input className={inputClass} type="number" step="0.1" min="0.1" required value={draft.paramsB} onChange={(e) => setDraft({ ...draft, paramsB: e.target.value })} /></Field>
      <Field label="Context (K tokens)"><input className={inputClass} type="number" min="1" value={draft.contextK} onChange={(e) => setDraft({ ...draft, contextK: e.target.value })} /></Field>
      <Field label="Min VRAM (GB)" hint="Needed to load on a GPU peer"><input className={inputClass} type="number" min="0" step="0.5" value={draft.vramGb} onChange={(e) => setDraft({ ...draft, vramGb: e.target.value })} /></Field>
      <Field label="Min RAM (GB)" hint="Needed to run on a CPU peer"><input className={inputClass} type="number" min="0" step="0.5" value={draft.ramGb} onChange={(e) => setDraft({ ...draft, ramGb: e.target.value })} /></Field>
      <Field label="Tier" hint="Frontier models need a heavy cluster"><select className={inputClass} value={draft.tier} onChange={(e) => setDraft({ ...draft, tier: e.target.value as Tier })}>{TIERS.map((t) => (<option key={t} value={t}>{t}</option>))}</select></Field>
      <Field label="Description" className="sm:col-span-2"><textarea className={inputClass} rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Field>
    </form>
  );

  return (
    <div className="space-y-6 p-6 md:p-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-slate-500">Catalog</p>
          <h1 className="text-2xl font-semibold tracking-wider text-slate-900">Models</h1>
          <p className="mt-1 text-sm text-slate-500">{items.filter((m) => m.availablePeers > 0).length} of {items.length} models are live on the network.</p>
        </div>
        {isAdmin && (<Button onClick={openCreate}><Plus className="h-4 w-4" /> Add model</Button>)}
      </header>

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-[220px] flex-1 sm:max-w-xs"><Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-slate-400" /><input className={cn(inputClass, "pl-9")} placeholder="Search tags, names, families…" value={query} onChange={(e) => setQuery(e.target.value)} /></div>
        <div className="flex flex-wrap gap-1.5">{(["all", ...TIERS] as const).map((t) => (<button key={t} onClick={() => setTier(t)} className={cn("rounded-full px-3 py-1.5 text-xs font-medium capitalize transition", tier === t ? "bg-slate-900 text-white" : "bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50")}>{t}</button>))}</div>
      </div>

      {visible.length === 0 ? (<EmptyState icon={<Boxes className="h-5 w-5" />} title={items.length ? "No models match your filters" : "The catalog is empty"} description={items.length ? "Try a different search or tier." : "Add an Ollama model so peers can be assigned to run it."} action={isAdmin && !items.length ? <Button onClick={openCreate}><Plus className="h-4 w-4" /> Add the first model</Button> : undefined} />) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">{visible.map((m) => { const live = m.availablePeers > 0; return (<Card key={m.id} className={cn("flex flex-col p-5 transition hover:shadow-md", m.id.startsWith("tmp-") && "opacity-60")}><div className="flex items-start justify-between gap-3"><div className="min-w-0"><p className="truncate text-base font-bold text-slate-900">{m.name}</p><p className="truncate font-mono text-xs text-slate-500">{m.tag}</p></div><Badge tone={TIER_TONE[m.tier]}>{m.tier}</Badge></div><p className="mt-3 line-clamp-2 min-h-[2.5rem] text-sm text-slate-600">{m.description || "No description."}</p><dl className="mt-4 grid grid-cols-3 gap-2 rounded-xl bg-slate-50 p-3 text-center"><div><dt className="text-[11px] uppercase tracking-wider text-slate-400">Params</dt><dd className="text-sm font-semibold text-slate-800">{m.paramsB}B</dd></div><div><dt className="text-[11px] uppercase tracking-wider text-slate-400">VRAM</dt><dd className="text-sm font-semibold text-slate-800">{m.vramGb} GB</dd></div><div><dt className="text-[11px] uppercase tracking-wider text-slate-400">Context</dt><dd className="text-sm font-semibold text-slate-800">{m.contextK}K</dd></div></dl><div className="mt-4 flex items-center gap-2 text-xs text-slate-500"><span className={cn("h-2 w-2 rounded-full", live ? "animate-pulse bg-emerald-500" : "bg-slate-300")} />{live ? (<span>Live on <b className="text-slate-700">{m.availablePeers}</b> peer{m.availablePeers === 1 ? "" : "s"}{m.clusterNames.length ? ` · ${m.clusterNames.join(", ")}` : ""}</span>) : (<span>Not loaded on any peer</span>)}</div><div className="mt-auto flex items-center justify-between pt-5"><Link href={`/chat?model=${encodeURIComponent(m.tag)}`} className={cn("inline-flex items-center gap-1.5 text-sm font-medium", live ? "text-indigo-600 hover:text-indigo-500" : "pointer-events-none text-slate-300")}<MessageSquare className="h-4 w-4" /> Try in chat</Link><div className="flex items-center gap-1 text-slate-400"><span className="mr-2 inline-flex items-center gap-1 text-xs">{m.ramGb > 0 && <Cpu className="h-3 w-3" />}{m.ramGb} GB RAM</span>{isAdmin && (<><button className="rounded-lg p-1.5 hover:bg-slate-100 hover:text-slate-700" aria-label={`Edit ${m.tag}`} onClick={() => { setEditing(m); setDraft(toDraft(m)); }}><Pencil className="h-4 w-4" /></button><button className="rounded-lg p-1.5 hover:bg-rose-50 hover:text-rose-600" aria-label={`Delete ${m.tag}`} onClick={() => setConfirmDelete(m)}><Trash2 className="h-4 w-4" /></button></>)}</div></div></Card>)})</div>
      )}

      <Modal open={creating || !!editing} onClose={() => { setCreating(false); setEditing(null); }} title={editing ? `Edit ${editing.tag}` : "Add a model"} description="Describe the model's footprint so the gateway can match it to peers." wide footer={<><Button variant="secondary" onClick={() => { setCreating(false); setEditing(null); }}>Cancel</Button><Button type="submit" form="model-form" loading={saving}><Layers className="h-4 w-4" /> {editing ? "Save changes" : "Add to catalog"}</Button></>}>{form}</Modal>

      <Modal open={!!confirmDelete} onClose={() => setConfirmDelete(null)} title="Remove model?" description={confirmDelete ? `${confirmDelete.tag} will be unloaded from every peer that runs it.` : undefined} footer={<><Button variant="secondary" onClick={() => setConfirmDelete(null)}>Keep it</Button><Button variant="danger" onClick={() => confirmDelete && remove(confirmDelete)}>Remove model</Button></>}><p className="text-sm text-slate-600">Peers will stop serving this model immediately. You can re-add it later.</p></Modal>
    </div>
  );
}
