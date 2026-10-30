"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Key, Lock, RefreshCw, ShieldCheck, Trash2 } from "lucide-react";
import { Badge, Button, Card, EmptyState, Field, Modal, ProgressBar, StatusBadge, cn, inputClass, timeAgo, useToast } from "./ui";

export function SettingsManager({ user, keys }: { user: { id: string; email: string; name: string; role: string }; keys: Array<{ id: string; name: string; prefix: string; createdAt: string | null; lastUsedAt: string | null }> }) {
  const router = useRouter();
  const toast = useToast();
  const [creatingKey, setCreatingKey] = useState(false);
  const [keyName, setKeyName] = useState("");
  const [saving, setSaving] = useState(false);
  const [newToken, setNewToken] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);

  async function createKey() {
    if (!keyName.trim()) return;
    setSaving(true);
    try {
      const res = await fetch("/api/api-keys", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ name: keyName.trim() }) });
      const data = await res.json();
      if (!res.ok) return toast(data.error ?? "Could not create API key", "error");
      setNewToken(data.token ?? null);
      setCreatingKey(false);
      setKeyName("");
      toast("API key created — copy it now, it won't be shown again.");
      router.refresh();
    } catch (err) { toast(err instanceof Error ? err.message : "Something went wrong", "error"); } finally { setSaving(false); }
  }

  async function revoke(id: string) {
    setConfirmDelete(null);
    const res = await fetch(`/api/api-keys/${id}`, { method: "DELETE" });
    if (!res.ok) return toast("Could not revoke key", "error");
    toast("API key revoked.");
    router.refresh();
  }

  return (
    <div className="space-y-6 p-6 md:p-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-slate-500">Account & API</p>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">Settings</h1>
          <p className="mt-1 text-sm text-slate-500">Manage your API keys for programmatic access to the P2P Network GPU gateway.</p>
        </div>
      </div>

      <Card className="p-5">
        <div className="flex items-center justify-between gap-3 mb-4">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">API Keys</h2>
            <p className="text-xs text-slate-500">Create, view, and revoke API keys for CLI and SDK access.</p>
          </div>
          <Button onClick={() => setCreatingKey(true)}><Plus className="h-4 w-4" /> New API key</Button>
        </div>

        {keys.length === 0 ? (<EmptyState icon={<Key className="h-5 w-5" />} title="No API keys" description="Create an API key to authenticate programmatic requests." action={<Button onClick={() => setCreatingKey(true)}><ShieldCheck className="h-4 w-4" /> Create key</Button>} />) : (
          <div className="grid gap-3">
            {keys.map((k) => (
              <div key={k.id} className="rounded-xl border border-slate-200 p-4 flex items-center justify-between">
                <div>
                  <p className="text-sm font-medium text-slate-900">{k.name}</p>
                  <p className="text-xs text-slate-500 font-mono">{k.prefix}…</p>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs text-slate-400">{k.createdAt ? timeAgo(k.createdAt) : "—"} created</span>
                  <button onClick={() => setConfirmDelete(k.id)} className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600" aria-label={`Revoke ${k.name}`}><Trash2 className="h-4 w-4" /></button>
                </div>
              </div>
            ))}
          </div>
        )}

        {newToken && (
          <div className="mt-4 rounded-xl border border-emerald-200 bg-emerald-50 p-4">
            <div className="flex items-center gap-3">
              <ShieldCheck className="h-4 w-4 text-emerald-600" />
              <div className="flex-1">
                <p className="text-sm font-semibold text-slate-900">New API key created</p>
                <p className="text-xs text-slate-500">Copy it now — it won't be shown again.</p>
              </div>
              <button onClick={() => navigator.clipboard.writeText(newToken ?? "")} className="text-xs text-emerald-600 underline hover:text-emerald-700">Copy</button>
            </div>
            <div className="mt-3 rounded-lg bg-emerald-900/20 border border-emerald-200 p-3">
              <p className="text-xs font-medium text-emerald-900 mb-1">Token value</p>
              <code className="block break-all font-mono text-xs text-emerald-400">{newToken}</code>
            </div>
          </div>
        )}
      </Card>

      <Modal open={creatingKey} onClose={() => setCreatingKey(false)} title="Create API Key" description="Give your key a descriptive name so you can identify it later." footer={<><Button variant="secondary" onClick={() => setCreatingKey(false)}>Cancel</Button><Button type="submit" form="key-form" loading={saving} variant="primary">Create key</Button></>}>
        <form id="key-form" onSubmit={createKey} className="grid gap-4">
          <Field label="Key name" hint="A descriptive name for this API key"><input className={inputClass} required value={keyName} onChange={(e) => setKeyName(e.target.value)} placeholder="CLI access" /></Field>
        </form>
      </Modal>

      <Modal open={!!confirmDelete} onClose={() => setConfirmDelete(null)} title="Revoke API Key?" description="This action cannot be undone. Any applications using this key will lose access." footer={<><Button variant="secondary" onClick={() => setConfirmDelete(null)}>Keep</Button><Button variant="danger" onClick={() => revoke(confirmDelete!)}>Revoke key</Button></>}>
        <p className="text-sm text-slate-600">Revoke the selected API key permanently.</p>
      </Modal>
    </div>
  );
}
