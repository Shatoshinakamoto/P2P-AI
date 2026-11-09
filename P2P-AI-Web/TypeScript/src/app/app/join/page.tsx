"use client";
// Regular-user onboarding: enroll a machine, run the peer agent, see live network + your peers.
import { useState } from "react";
import { api, useApi, fmt } from "@/lib/client";
import { Badge, Button, Card, ErrorText, Field, Input, statusTone } from "@/components/ui";

type Net = { totals: { peers: number; online: number; vramGb: number; cpuCores: number }; clusters: { id: string; name: string; tier: string; description: string; peers: number; online: number; capacity: number }[] };
type Mine = { peers: { id: string; name: string; admin_status: string; last_heartbeat_at: number | null }[] };

export default function JoinPage() {
  const net = useApi<Net>("/api/network");
  const mine = useApi<Mine>("/api/join");
  const [label, setLabel] = useState("");
  const [created, setCreated] = useState<{ token: string; command: string } | null>(null);
  const [error, setError] = useState("");

  async function enroll(e: React.FormEvent) {
    e.preventDefault(); setError("");
    try { setCreated(await api("/api/join", { method: "POST", body: { label } })); setLabel(""); await mine.reload(); }
    catch (err) { setError(err instanceof Error ? err.message : "Failed"); }
  }

  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Join the network &amp; contribute compute</h1>
      {net.data && (
        <div className="grid gap-3 sm:grid-cols-4">
          {[["Peers online", `${net.data.totals.online}/${net.data.totals.peers}`], ["GPU memory", `${fmt(net.data.totals.vramGb)} GB`], ["CPU cores", fmt(net.data.totals.cpuCores)], ["Clusters", String(net.data.clusters.length)]].map(([k, v]) => (
            <Card key={k}><div className="text-xs text-slate-400">{k}</div><div className="text-xl font-semibold">{v}</div></Card>
          ))}
        </div>
      )}
      <Card title="How it works">
        <ol className="list-decimal space-y-1 pl-5 text-sm text-slate-300">
          <li>Name your machine below to get a one-time enrollment command.</li>
          <li>Install <a className="text-indigo-300 underline" href="https://nodejs.org" target="_blank" rel="noreferrer">Node.js 20+</a> and <a className="text-indigo-300 underline" href="https://ollama.com" target="_blank" rel="noreferrer">Ollama</a>, then run the command.</li>
          <li>The agent reports your hardware, joins the best of the four clusters, and (after admin approval) serves up to two models.</li>
        </ol>
      </Card>
      <Card title="Enroll a machine">
        <form onSubmit={enroll} className="flex items-end gap-2">
          <div className="flex-1"><Field label="Machine name"><Input value={label} onChange={(e) => setLabel(e.target.value)} required maxLength={60} placeholder="e.g. Gaming PC" /></Field></div>
          <Button type="submit">Get command</Button>
        </form>
        <ErrorText>{error}</ErrorText>
        {created && (
          <div className="mt-3 space-y-1 text-sm" data-testid="enroll-result">
            <p className="text-amber-300">Copy this now — the token is shown only once.</p>
            <pre className="overflow-x-auto rounded-lg bg-black/40 p-3 text-xs">{created.command}</pre>
          </div>
        )}
      </Card>
      <Card title="Your machines">
        <ul className="space-y-1 text-sm">
          {(mine.data?.peers ?? []).map((p) => (
            <li key={p.id} className="flex items-center justify-between"><span>{p.name}</span><span className="flex items-center gap-2"><Badge tone={statusTone(p.admin_status)}>{p.admin_status}</Badge><span className="text-xs text-slate-500">{p.last_heartbeat_at ? new Date(p.last_heartbeat_at).toLocaleString() : "never connected"}</span></span></li>
          ))}
          {mine.data?.peers.length === 0 && <li className="text-slate-500">None yet.</li>}
        </ul>
      </Card>
      <div className="grid gap-3 sm:grid-cols-2">
        {(net.data?.clusters ?? []).map((c) => <Card key={c.id} title={c.name} right={<Badge>{c.online}/{c.peers} online</Badge>}><p className="text-sm text-slate-400">{c.description}</p></Card>)}
      </div>
    </div>
  );
}
