"use client";
// Projects: shared instructions/model/temperature for a group of chats (like ChatGPT/Claude Projects).
// The same project can be used from the OpenAI- and Ollama-compatible APIs with the X-P2P-Project header (R-030,
// docs/features/project-instructions.md); each card shows the id to use.
// Also carries the licence-acceptance producer (ADR-046, brainstorm page 12): operators can produce the
// `licence` block a project/flow must satisfy; the Go gateway is still the enforcer (fail-closed, narrow-only).
import { useCallback, useState } from "react";
import { api, useApi } from "@/lib/client";
import { Button, Card, ErrorText, Field, Input } from "@/components/ui";
import { useRouter } from "next/navigation";
import { LicencePanel } from "@/components/licence-panel";
import type { LicenceBlock } from "@/lib/licence";

type Project = { id: string; name: string; description: string; instructions: string; default_model: string | null; temperature: number; max_output_tokens: number; chats: number; licence?: string | null };
type Model = { tag: string; name: string };
const blank = { name: "", description: "", instructions: "", defaultModel: "", temperature: 0.7, maxOutputTokens: 1024, licence: null as LicenceBlock | null, useLicence: false };

/** The stored licence column, parsed; anything unreadable is shown as "no licence block" (the server validated it). */
function storedLicence(text: string | null | undefined): LicenceBlock | null {
  if (!text) return null;
  try { return JSON.parse(text) as LicenceBlock; } catch { return null; }
}

export default function ProjectsPage() {
  const projects = useApi<{ projects: Project[] }>("/api/projects");
  const models = useApi<{ models: Model[] }>("/api/models");
  const [editId, setEditId] = useState<string | null>(null);
  const [form, setForm] = useState(blank);
  const [error, setError] = useState("");
  const router = useRouter();

  const edit = (p: Project) => { const lic = storedLicence(p.licence); setEditId(p.id); setForm({ name: p.name, description: p.description, instructions: p.instructions, defaultModel: p.default_model ?? "", temperature: p.temperature, maxOutputTokens: p.max_output_tokens, licence: lic, useLicence: lic !== null }); };
  // Stable callback so the panel's effect does not loop (LIC-9).
  const onLicence = useCallback((b: LicenceBlock) => setForm((f) => ({ ...f, licence: b })), []);

  async function save(e: React.FormEvent) {
    e.preventDefault(); setError("");
    // LIC-9: the licence block is saved only when the owner ticked "Apply a licence block"; null clears it.
    const { useLicence, ...rest } = form;
    const body = { ...rest, defaultModel: form.defaultModel || null, licence: useLicence ? form.licence : null };
    try {
      if (editId && editId !== "new") await api(`/api/projects/${editId}`, { method: "PATCH", body }); else await api("/api/projects", { method: "POST", body });
      setEditId(null); setForm(blank); await projects.reload();
    } catch (err) { setError(err instanceof Error ? err.message : "Failed"); }
  }

  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <div className="flex items-center justify-between"><h1 className="text-2xl font-semibold">Projects</h1><Button onClick={() => { setEditId("new"); setForm(blank); }}>New project</Button></div>
      {editId && (
        <Card title={editId === "new" ? "New project" : "Project settings"}>
          <form onSubmit={save} className="grid gap-3 sm:grid-cols-2">
            <Field label="Name"><Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required maxLength={80} /></Field>
            <Field label="Default model">
              <select value={form.defaultModel} onChange={(e) => setForm({ ...form, defaultModel: e.target.value })} className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm">
                <option value="">Auto</option>
                {(models.data?.models ?? []).map((m) => <option key={m.tag} value={m.tag}>{m.name}</option>)}
              </select>
            </Field>
            <div className="sm:col-span-2"><Field label="Description"><Input value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} maxLength={500} /></Field></div>
            <div className="sm:col-span-2">
              <Field label="Instructions" hint="Sent as the system prompt for every chat in this project.">
                <textarea value={form.instructions} onChange={(e) => setForm({ ...form, instructions: e.target.value })} rows={5} maxLength={8000} className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm" />
              </Field>
            </div>
            <Field label={`Temperature (${form.temperature})`}><input type="range" min={0} max={2} step={0.1} value={form.temperature} onChange={(e) => setForm({ ...form, temperature: Number(e.target.value) })} className="w-full" /></Field>
            <Field label="Max output tokens"><Input type="number" min={16} max={8192} value={form.maxOutputTokens} onChange={(e) => setForm({ ...form, maxOutputTokens: Number(e.target.value) })} /></Field>
            <div className="sm:col-span-2">
              <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={form.useLicence} onChange={(e) => setForm({ ...form, useLicence: e.target.checked })} /> Apply a licence block to every chat in this project (the gateway refuses models outside it)</label>
              {form.useLicence && <div className="mt-2"><LicencePanel key={editId} profile={`project-${editId}`} initial={form.licence} onBlockChange={onLicence} /></div>}
            </div>
            <div className="flex gap-2 sm:col-span-2"><Button type="submit">Save</Button><Button type="button" variant="ghost" onClick={() => setEditId(null)}>Cancel</Button></div>
            <div className="sm:col-span-2"><ErrorText>{error}</ErrorText></div>
          </form>
        </Card>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        {(projects.data?.projects ?? []).map((p) => (
          <Card key={p.id} title={p.name} right={<span className="text-xs text-slate-500">{p.chats} chats</span>}>
            <p className="mb-2 text-sm text-slate-400">{p.description || "No description"}</p>
            {p.licence && <p className="mb-1 text-xs text-slate-500">Licence block: on (enforced by the gateway)</p>}
            <p className="mb-3 text-xs text-slate-500">API header: <code data-testid="project-header" className="select-all break-all text-slate-300">X-P2P-Project: {p.id}</code></p>
            <div className="flex gap-2">
              <Button variant="ghost" onClick={() => edit(p)}>Settings</Button>
              <Button variant="ghost" onClick={() => router.push(`/app?project=${encodeURIComponent(p.id)}`)}>Open chat</Button>
              <Button variant="danger" onClick={async () => { if (confirm(`Delete project "${p.name}"? Its chats are kept.`)) { await api(`/api/projects/${p.id}`, { method: "DELETE" }); await projects.reload(); } }}>Delete</Button>
            </div>
          </Card>
        ))}
        {projects.data?.projects.length === 0 && <p className="text-sm text-slate-500">No projects yet. Create one to group chats and share instructions.</p>}
      </div>

      {/* Licence acceptance producer (ADR-046 / brainstorm page 12). Stored locally per profile name
          (operator choices only, no secrets). The Go gateway enforces the block fail-closed; this UI
          never grants access (CWE-863 / NIST AC-3). */}
      <LicencePanel profile="default" />
    </div>
  );
}
