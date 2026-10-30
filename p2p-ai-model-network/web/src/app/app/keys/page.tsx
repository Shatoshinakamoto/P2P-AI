"use client";
// API keys + endpoint reference for agentic clients (OpenAI- and Ollama-compatible; tools are executed by the client).
import { useState } from "react";
import { api, useApi } from "@/lib/client";
import { Button, Card, ErrorText, Field, Input } from "@/components/ui";

type Key = { id: string; name: string; prefix: string; created_at: number; last_used_at: number | null };

export default function KeysPage() {
  const keys = useApi<{ keys: Key[] }>("/api/api-keys");
  const [name, setName] = useState("");
  const [fresh, setFresh] = useState("");
  const [error, setError] = useState("");
  const origin = "https://YOUR-GATEWAY";

  async function create(e: React.FormEvent) {
    e.preventDefault(); setError("");
    try { const r = await api<{ key: string }>("/api/api-keys", { method: "POST", body: { name } }); setFresh(r.key); setName(""); await keys.reload(); }
    catch (err) { setError(err instanceof Error ? err.message : "Failed"); }
  }

  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">API keys</h1>
      <Card title="Create key">
        <form onSubmit={create} className="flex items-end gap-2">
          <div className="flex-1"><Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} required maxLength={60} /></Field></div>
          <Button type="submit">Create</Button>
        </form>
        <ErrorText>{error}</ErrorText>
        {fresh && <p className="mt-2 break-all text-sm text-amber-300" data-testid="new-key">Copy now, shown once: <code>{fresh}</code></p>}
      </Card>
      <Card title="Your keys">
        <ul className="space-y-1 text-sm">
          {(keys.data?.keys ?? []).map((k) => (
            <li key={k.id} className="flex items-center justify-between"><span>{k.name} <code className="text-slate-500">{k.prefix}…</code></span>
              <Button variant="danger" onClick={async () => { await api(`/api/api-keys/${k.id}`, { method: "DELETE" }); await keys.reload(); }}>Revoke</Button></li>
          ))}
        </ul>
      </Card>
      <Card title="Endpoints">
        <pre className="overflow-x-auto rounded-lg bg-black/40 p-3 text-xs">{`# OpenAI-compatible
curl ${origin}/api/v1/chat/completions \\
  -H "Authorization: Bearer p2p_sk_..." -H "Content-Type: application/json" \\
  -d '{"model":"llama3.2:1b","messages":[{"role":"user","content":"Hi"}],"stream":false}'

# Ollama-compatible (point any Ollama client at this host; these are the paths)
POST ${origin}/api/chat      POST ${origin}/api/generate      GET ${origin}/api/tags`}</pre>
        <p className="mt-2 text-xs text-slate-500">Tool calling: send <code>tools</code>; the model returns <code>tool_calls</code> and your client executes them, then sends the results back as <code>tool</code> messages. The network never runs tools for you.</p>
      </Card>
    </div>
  );
}
