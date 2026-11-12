"use client";
// Experimental: Auto Improve and Autopilot for the user's gateway projects (ADR-022).
// Everything here is OFF until the project owner switches it on; the gateway enforces the roles, caps and the
// administrator's kill switch, this page only shows state and sends the owner's choices through /api/experimental.
// All model-written text (goals, events, proposals) is rendered as text by React (no dangerouslySetInnerHTML, CWE-79).
import { useCallback, useEffect, useState } from "react";
import { api, useApi } from "@/lib/client";
import { Badge, Button, Card, ErrorText, Field, Input } from "@/components/ui";
import { proposalsToMarkdown } from "@/lib/proposals-md";
import { ApMission, AutopilotDetail, AutopilotStart } from "@/components/autopilot-panel";

type GwProject = { id: string; name: string; role: string };
// share_experience (ADR-023 S3b, 2026-11-12): absent on gateways that predate it, which then always record (default on).
type Flags = { auto_improve: boolean; autopilot: boolean; resource_scope: "own" | "public"; share_experience?: boolean };
type Overview = { auto_improve: { available: boolean }; autopilot: { available: boolean }; disabled?: boolean; tokens_today?: number; caps?: Record<string, number> };
type Mission = ApMission & { id: string; kind: string; project_id: string; state: string; reason: string; goal: string; cycle: number; max_cycles: number; tokens: number; proposals_created: number; resource_scope: string; next_at: number; model: string };
type MEvent = { seq: number; at: number; type: string; text?: string };
type Proposal = { id: string; title: string; kind: string; rationale: string; effort: string; steps: string[]; sources: string[]; state: string };
type Stats = { missions: Record<string, number>; cycles: number; tokens: number; tokens_today: number; tokens_per_day_cap: number; proposals: Record<string, number> };
type Model = { tag: string; name: string };

const tone = (s: string) => (s === "running" ? "green" : s === "paused" ? "amber" : s === "stopped" ? "red" : "slate") as "green" | "amber" | "red" | "slate";
const E = "/api/experimental";

// Saves text as a file in the browser; nothing is sent anywhere.
function downloadMd(text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/markdown" }));
  const a = document.createElement("a");
  a.href = url; a.download = "auto-improve-proposals.md"; a.click();
  URL.revokeObjectURL(url);
}

export default function ExperimentalPage() {
  const overview = useApi<Overview>(`${E}/overview`);
  const projects = useApi<{ data: GwProject[] }>(`${E}/projects`);
  const stats = useApi<Stats>(`${E}/missions/stats`);
  const missions = useApi<{ data: Mission[] }>(`${E}/missions`);
  const models = useApi<{ models: Model[] }>("/api/models");
  const [pid, setPid] = useState("");
  const [flags, setFlags] = useState<Flags | null>(null);
  const [props, setProps] = useState<Proposal[]>([]);
  const [events, setEvents] = useState<MEvent[]>([]);
  const [open, setOpen] = useState("");
  const [goal, setGoal] = useState("");
  const [model, setModel] = useState("");
  const [error, setError] = useState("");

  const proj = projects.data?.data.find((p) => p.id === pid);
  const mine = (missions.data?.data ?? []).filter((m) => m.project_id === pid);

  const loadProject = useCallback(async () => {
    if (!pid) return;
    try {
      setFlags(await api<Flags>(`${E}/projects/${pid}/experimental`));
      setProps((await api<{ data: Proposal[] }>(`${E}/projects/${pid}/proposals`)).data);
    } catch (e) { setError(e instanceof Error ? e.message : "Failed"); }
  }, [pid]);
  useEffect(() => { void loadProject(); }, [loadProject]);

  // Poll the status log of the open mission and the lists every 5 s while the page is open.
  useEffect(() => {
    const t = setInterval(() => { void missions.reload(); void stats.reload(); void loadProject(); }, 5000);
    return () => clearInterval(t);
  }, [missions, stats, loadProject]);
  useEffect(() => {
    if (!open) { setEvents([]); return; }
    let live = true;
    const pull = async () => { try { const r = await api<{ data: MEvent[] }>(`${E}/missions/${open}/events`); if (live) setEvents(r.data); } catch { /* shown by the list */ } };
    void pull();
    const t = setInterval(pull, 5000);
    return () => { live = false; clearInterval(t); };
  }, [open]);

  async function act(fn: () => Promise<unknown>) {
    setError("");
    try { await fn(); await Promise.all([missions.reload(), stats.reload(), loadProject()]); } catch (e) { setError(e instanceof Error ? e.message : "Failed"); }
  }
  // The gateway merges a change into the stored flags, so only the changed field is sent.
  const setFlag = (patch: Partial<Flags>) => act(() => api(`${E}/projects/${pid}/experimental`, { method: "PUT", body: patch }));

  if (overview.error) return <div className="mx-auto max-w-4xl p-6"><Card title="Experimental"><ErrorText>{overview.error}</ErrorText><p className="mt-2 text-sm text-slate-400">This page needs a gateway with per-user keys (GATEWAY_URL and GATEWAY_PER_USER_KEYS).</p></Card></div>;
  const available = overview.data?.auto_improve.available;
  const apAvailable = overview.data?.autopilot.available;

  return (
    <div className="mx-auto max-w-5xl space-y-4 p-6">
      <div className="flex items-center gap-3"><h1 className="text-2xl font-semibold">Experimental</h1><Badge tone="amber">experimental</Badge></div>
      <p className="text-sm text-slate-400">Auto Improve asks a model, in the background and within fixed limits, for ideas, routes and integrations for a project. It only writes proposals for you to accept or dismiss; it never changes files or runs code. Autopilot keeps working a project until the acceptance checks YOU write pass: the gateway runs them in a sandbox, a model plans and edits, and every change waits for your approval. Both are off until the project owner switches them on, and the gateway administrator can stop them at any time.</p>
      {overview.data?.disabled && <p role="status" className="rounded-lg border border-red-400/30 bg-red-500/10 p-3 text-sm text-red-200">An administrator has switched experimental features off on this gateway.</p>}
      {overview.data && !available && <p role="status" className="rounded-lg border border-white/10 p-3 text-sm text-slate-300">Auto Improve is not enabled on this gateway (GATEWAY_AUTO_IMPROVE).</p>}
      <ErrorText>{error}</ErrorText>

      <div className="grid gap-3 sm:grid-cols-4" data-testid="exp-stats">
        <Card title="Missions"><p className="text-2xl">{Object.entries(stats.data?.missions ?? {}).map(([k, v]) => `${v} ${k}`).join(", ") || "none"}</p></Card>
        <Card title="Cycles run"><p className="text-2xl">{stats.data?.cycles ?? 0}</p></Card>
        <Card title="Tokens today"><p className="text-2xl">{stats.data?.tokens_today ?? 0}<span className="text-sm text-slate-500"> / {stats.data?.tokens_per_day_cap ?? "-"}</span></p></Card>
        <Card title="Proposals"><p className="text-2xl">{Object.entries(stats.data?.proposals ?? {}).map(([k, v]) => `${v} ${k}`).join(", ") || "none"}</p></Card>
      </div>

      <Card title="Project">
        <Field label="Gateway project">
          <select value={pid} onChange={(e) => { setPid(e.target.value); setOpen(""); setFlags(null); setProps([]); }} className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm">
            <option value="">Choose a project</option>
            {(projects.data?.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name} ({p.role})</option>)}
          </select>
        </Field>
        {pid && flags && (
          <div className="mt-3 space-y-3">
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={flags.auto_improve} disabled={!available || proj?.role !== "owner"} onChange={(e) => void setFlag({ auto_improve: e.target.checked })} />
              Auto Improve {proj?.role !== "owner" && <span className="text-slate-500">(only the project owner can change this)</span>}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={flags.autopilot} disabled={!apAvailable || proj?.role !== "owner"} onChange={(e) => void setFlag({ autopilot: e.target.checked })} />
              Autopilot (runs your checks in a sandbox and edits files with your approval) {!apAvailable && <span className="text-slate-500">(not enabled on this gateway: GATEWAY_AUTOPILOT)</span>}
            </label>
            <label className="flex items-center gap-2 text-sm">
              Models may run on
              <select value={flags.resource_scope} disabled={proj?.role !== "owner"} onChange={(e) => void setFlag({ resource_scope: e.target.value as "own" | "public" })} className="rounded-lg border border-white/10 bg-black/30 px-2 py-1 text-sm">
                <option value="own">the gateway&apos;s own and trusted nodes</option>
                <option value="public">also public network nodes (sends the project name and file names)</option>
              </select>
            </label>
            {flags.share_experience !== undefined && (
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={flags.share_experience} disabled={proj?.role !== "owner"} onChange={(e) => void setFlag({ share_experience: e.target.checked })} />
                Let the gateway learn from this project&apos;s runs (task type, tools used and outcome only, never file text or prompts; other gateways see them only if the operator shares experience)
              </label>
            )}
            {flags.autopilot && !mine.some((m) => m.kind === "autopilot" && (m.state === "running" || m.state === "paused")) && (
              <AutopilotStart pid={pid} models={models.data?.models ?? []} onStart={(body) => void act(() => api(`${E}/missions`, { method: "POST", body }))} />
            )}
            {flags.auto_improve && !mine.some((m) => m.kind === "improve" && (m.state === "running" || m.state === "paused")) && (
              <form className="grid gap-2 sm:grid-cols-3" onSubmit={(e) => { e.preventDefault(); void act(() => api(`${E}/missions`, { method: "POST", body: { project_id: pid, kind: "improve", goal, model } })); }}>
                <div className="sm:col-span-3"><Field label="Goal" hint="What should the ideas aim at? For example: grow adoption among self-hosters."><Input value={goal} onChange={(e) => setGoal(e.target.value)} minLength={3} maxLength={1000} required /></Field></div>
                <Field label="Model"><select value={model} onChange={(e) => setModel(e.target.value)} required className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm"><option value="">Choose</option>{(models.data?.models ?? []).map((m) => <option key={m.tag} value={m.tag}>{m.name}</option>)}</select></Field>
                <div className="flex items-end"><Button type="submit">Start Auto Improve</Button></div>
              </form>
            )}
          </div>
        )}
      </Card>

      {mine.map((m) => (
        <Card key={m.id} title={`${m.kind} mission`} right={<Badge tone={tone(m.state)}>{m.state}{m.reason ? `: ${m.reason}` : ""}</Badge>}>
          <p className="text-sm text-slate-300">{m.goal}</p>
          <p className="mt-1 text-xs text-slate-500">cycle {m.cycle}/{m.max_cycles} · {m.tokens} tokens · {m.kind === "improve" ? `${m.proposals_created} proposals · ` : ""}model {m.model} · scope {m.resource_scope}</p>
          {m.kind === "autopilot" && <AutopilotDetail summary={m} onChanged={() => void missions.reload()} />}
          <div className="mt-2 flex flex-wrap gap-2">
            {m.state === "running" && <Button variant="ghost" onClick={() => void act(() => api(`${E}/missions/${m.id}/pause`, { method: "POST", body: {} }))}>Pause</Button>}
            {m.state === "paused" && <Button variant="ghost" onClick={() => void act(() => api(`${E}/missions/${m.id}/resume`, { method: "POST", body: {} }))}>Resume</Button>}
            {(m.state === "running" || m.state === "paused") && <Button variant="danger" onClick={() => void act(() => api(`${E}/missions/${m.id}/stop`, { method: "POST", body: {} }))}>Stop</Button>}
            <Button variant="ghost" onClick={() => setOpen(open === m.id ? "" : m.id)}>{open === m.id ? "Hide status log" : "Status log"}</Button>
          </div>
          {open === m.id && (
            <ol className="mt-3 max-h-56 overflow-auto rounded-lg bg-black/30 p-2 font-mono text-xs text-slate-300" data-testid="exp-events">
              {events.length === 0 && <li>No events yet.</li>}
              {events.map((ev) => <li key={ev.seq}>{new Date(ev.at * 1000).toLocaleTimeString()} {ev.type} {ev.text}</li>)}
            </ol>
          )}
        </Card>
      ))}

      {pid && (
        <Card title="Proposals">
          {props.length === 0 && <p className="text-sm text-slate-500">None yet.</p>}
          {props.length > 0 && <div className="mb-2"><Button variant="ghost" onClick={() => downloadMd(proposalsToMarkdown(props, props.some((x) => x.state === "accepted")))}>Download {props.some((x) => x.state === "accepted") ? "accepted proposals" : "proposals"} (Markdown)</Button></div>}
          <ul className="space-y-3">
            {props.map((p) => (
              <li key={p.id} className="rounded-lg border border-white/10 p-3" data-testid="exp-proposal">
                <div className="flex items-center justify-between gap-2"><strong className="text-sm">{p.title}</strong><span className="flex gap-1"><Badge tone="indigo">{p.kind}</Badge><Badge>{p.effort}</Badge><Badge tone={p.state === "accepted" ? "green" : p.state === "new" ? "amber" : "slate"}>{p.state}</Badge></span></div>
                <p className="mt-1 text-sm text-slate-300">{p.rationale}</p>
                {p.steps.length > 0 && <ol className="mt-1 list-decimal pl-5 text-xs text-slate-400">{p.steps.map((s, i) => <li key={i}>{s}</li>)}</ol>}
                {p.sources.length > 0 && <p className="mt-1 break-all text-xs text-slate-500">Sources (not fetched, check before trusting): {p.sources.join(" · ")}</p>}
                {proj?.role !== "viewer" && (
                  <div className="mt-2 flex gap-2">
                    <Button variant="ghost" onClick={() => void act(() => api(`${E}/projects/${pid}/proposals/${p.id}/accept`, { method: "POST", body: {} }))}>Accept</Button>
                    <Button variant="ghost" onClick={() => void act(() => api(`${E}/projects/${pid}/proposals/${p.id}/snooze`, { method: "POST", body: { days: 7 } }))}>Snooze 7 days</Button>
                    <Button variant="ghost" onClick={() => void act(() => api(`${E}/projects/${pid}/proposals/${p.id}/dismiss`, { method: "POST", body: {} }))}>Dismiss</Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  );
}
