"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { AlertTriangle, Boxes, Check, ChevronDown, Loader2, MessageSquarePlus, Paperclip, Pencil, Send, Sparkles, Square, Trash2, X, Users, Project, Clock } from "lucide-react";
import { Badge, Button, EmptyState, ProgressBar, cn, timeAgo, useToast } from "./ui";
import { STAGES, type Attachment, type ConversationSummary, type MessageRow, type MessageStats, type ModelRow, type StageId, type StreamEvent, type ProjectRow, type StageLatencies } from "@/lib/types";
import { checkUsageLimits, recordUsage, getCurrentUser } from "@/lib/auth";

type LocalMessage = MessageRow & { streaming?: boolean; error?: string };
type RunState = { stage: StageId; message: string; progress: number; eta: number | null; logs: string[] };

type Props = {
  conversations: ConversationSummary[];
  models: ModelRow[];
  initialModel: string;
  active: { conversation: ConversationSummary; messages: MessageRow[] } | null;
  user: { id: string; email: string; name: string; role: string };
  projects: ProjectRow[];
};

const TEXT_FILE = /\.(txt|md|markdown|json|csv|tsv|ya?ml|xml|html?|css|jsx?|tsx?|py|go|rs|java|kt|c|h|cpp|hpp|cs|rb|php|sh|sql|log|toml|ini|conf)$/i;
const SUGGESTIONS = [
  "Explain how a P2P gateway can shard a 200-page PDF across GPUs without losing context.",
  "Write a Postgres migration that adds soft-delete to conversations, with a rollback.",
  "Draft a status update for a partial outage in the Forge cluster.",
  "Compare running 70B models on one H100 versus two 3090s with tensor parallelism.",
];

function fmtEta(s: number) { return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${s % 60}s`; }

function inline(text: string, keyBase: string): ReactNode[] {
  return text.split(/(\*\*[^*]+\*\*|`[^`]+`|_[^_\s][^_]*_)/g).map((part, i) => {
    const key = `${keyBase}-${i}`;
    if (part.startsWith("**") && part.endsWith("**")) return <strong key={key} className="font-semibold text-slate-900">{part.slice(2, -2)}</strong>;
    if (part.startsWith("`") && part.endsWith("`")) return <code key={key} className="rounded bg-slate-100 px-1 py-0.5 font-mono text-[0.85em] text-indigo-700">{part.slice(1, -1)}</code>;
    if (part.startsWith("_") && part.endsWith("_") && part.length > 2) return <em key={key}>{part.slice(1, -1)}</em>;
    return <span key={key}>{part}</span>;
  });
}

function Rich({ text }: { text: string }) {
  const parts = text.split(/(```[\s\S]*?```)/g);
  return (
    <div className="space-y-1.5 text-[15px] leading-relaxed text-slate-800">
      {parts.map((part, i) => {
        if (part.startsWith("```")) {
          const body = part.replace(/^```[^\n]*\n?/, "").replace(/\n?```$/, "");
          return (<pre key={i} className="overflow-x-auto rounded-xl bg-slate-950 p-4 font-mono text-[12.5px] leading-relaxed text-slate-100"><code>{body}</code></pre>);
        }
        return part.split("\n").map((line, j) => {
          const key = `${i}-${j}`;
          if (!line.trim()) return <div key={key} className="h-1" />;
          const bullet = line.match(/^\s*[-*]\s+(.*)$/);
          const numbered = line.match(/^\s*(\d+)\.\s+(.*)$/);
          if (bullet) return (<div key={key} className="flex gap-2.5 pl-1"><span className="mt-2.5 h-1 w-1 shrink-0 rounded-full bg-indigo-500" /><span>{inline(bullet[1], key)}</span></div>);
          if (numbered) return (<div key={key} className="flex gap-2.5 pl-1"><span className="w-4 shrink-0 text-right font-medium text-indigo-600">{numbered[1]}.</span><span>{inline(numbered[2], key)}</span></div>);
          if (line.startsWith("> ")) return (<p key={key} className="border-l-2 border-indigo-200 pl-3 text-sm text-slate-500">{inline(line.slice(2), key)}</p>);
          return <p key={key}>{inline(line, key)}</p>;
        });
      })}
    </div>
  );
}

function logTone(line: string) {
  if (line.startsWith("✗")) return "text-rose-400";
  if (line.startsWith("↻")) return "text-amber-300";
  if (line.startsWith("✓")) return "text-emerald-400";
  return "text-slate-400";
}

function RunPanel({ run }: { run: RunState }) {
  const current = STAGES.findIndex((s) => s.id === run.stage);
  return (
    <div className="w-full max-w-xl rounded-2xl border border-indigo-100 bg-gradient-to-b from-white to-indigo-50/50 p-4 shadow-sm">
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2 text-sm font-medium text-slate-900"><Loader2 className="h-4 w-4 shrink-0 animate-spin text-indigo-600" /><span className="truncate">{run.message}</span></div>
        <span className="shrink-0 tabular-nums text-xs text-slate-500">{Math.round(run.progress)}%{run.eta !== null ? ` · ≈ ${fmtEta(run.eta)} left` : ""}</span>
      </div>
      <ProgressBar value={run.progress} className="mt-3 h-1.5" />
      <ol className="mt-4 grid grid-cols-6 gap-1">
        {STAGES.map((s, i) => { const done = i < current; const active = i === current; return (<li key={s.id} className="min-w-0 text-center"><div className={cn("mx-auto mb-1.5 h-1 rounded-full", done ? "bg-emerald-500" : active ? "animate-pulse bg-indigo-500" : "bg-slate-200")} /><span className={cn("block truncate text-[10px] font-medium sm:text-[11px]", done ? "text-emerald-700" : active ? "text-indigo-700" : "text-slate-400")}>{s.label}</span></li>); })}
      </ol>
      <div className="mt-4 max-h-36 overflow-y-auto rounded-xl bg-slate-950 p-3 font-mono text-[11px] leading-5">{run.logs.length === 0 && <div className="text-slate-500">// waiting for the gateway…</div>}{run.logs.slice(-12).map((line, i) => (<div key={i} className={logTone(line)}>{line}</div>))}<span className="animate-pulse text-indigo-400">▍</span></div>
    </div>
  );
}

function StatsRow({ stats, stageLatencies, totalStageLatency, bandwidthSavingsPct }: { stats: MessageStats; stageLatencies?: StageLatencies; totalStageLatency?: number; bandwidthSavingsPct?: number }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-3 text-xs text-slate-500">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1"><span className="inline-flex items-center gap-1 font-medium text-slate-600"><Sparkles className="h-3 w-3 text-indigo-500" /> {stats.tokensPerSec} tok/s</span><span>{(stats.durationMs / 1000).toFixed(1)}s</span><span>{stats.shards} shard{stats.shards === 1 ? "" : "s"}</span><span>{stats.clusters.length} cluster{stats.clusters.length === 1 ? "" : "s"} · {stats.peers} peers</span><Badge tone={stats.mode === "ollama" ? "emerald" : "slate"}>{stats.mode === "ollama" ? "ollama" : "simulated mesh"}</Badge><button onClick={() => setOpen((o) => !o)} className="inline-flex items-center gap-0.5 text-indigo-600 hover:text-indigo-500">Network trace <ChevronDown className={cn("h-3 w-3 transition", open && "rotate-180")} /></button></div>
      {open && (
        <div className="mt-2 grid gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-[11px] text-slate-600 sm:grid-cols-2">
          <div><span className="text-slate-400">// clusters</span> {stats.clusters.join(", ") || "—"}</div>
          <div><span className="text-slate-400">// model</span> {stats.model}</div>
          <div><span className="text-slate-400">// context in</span> {stats.rawKb} KB</div>
          <div><span className="text-slate-400">// compressed notes</span> {stats.compressedKb} KB</div>
          <div><span className="text-slate-400">// tokens</span> ~{stats.tokens}</div>
          <div><span className="text-slate-400">// job</span> {stats.jobId ?? "—"}</div>
          <div><span className="text-slate-400">// total latency</span> {stats.durationMs}ms</div>
          <div><span className="text-slate-400">// bandwidth savings</span> {bandwidthSavingsPct ?? 0}%</div>
          {totalStageLatency !== undefined && <div><span className="text-slate-400">// stage latencies total</span> {totalStageLatency}ms</div>}
          {stageLatencies && Object.entries(stageLatencies).length > 0 && (
            <div className="col-span-2">
              <span className="text-slate-400">// per-stage:</span>{" "}
              {Object.entries(stageLatencies).map(([stage, data]) => (
                <span key={stage} className="text-xs text-slate-400">{stage}: {data.duration}ms</span>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function MessageBubble({ m, run }: { m: LocalMessage; run: RunState | null }) {
  if (m.role === "user") {
    return (
      <div className="flex justify-end"><div className="max-w-[85%] space-y-2 md:max-w-[70%]">{m.attachments.length > 0 && (<div className="flex flex-wrap justify-end gap-1.5">{m.attachments.map((a, i) => (<span key={i} className="inline-flex items-center gap-1.5 rounded-lg bg-white px-2.5 py-1 text-xs text-slate-600 ring-1 ring-slate-200"><Paperclip className="h-3 w-3" /> {a.name} <span className="text-slate-400">{(a.size / 1024).toFixed(1)} KB</span><button onClick={() => setAttachments((list) => list.filter((_, j) => j !== i))} className="rounded-lg p-0.5 text-slate-400 hover:bg-white hover:text-slate-700" aria-label={`Remove ${a.name}`}><X className="h-3 w-3" /></button></span>))}</div>)} {m.content && <div className="whitespace-pre-wrap rounded-2xl rounded-br-md bg-indigo-600 px-4 py-2.5 text-[15px] leading-relaxed text-white shadow-sm">{m.content}</div>}</div></div>
    );
  }
  return (
    <div className="flex gap-3"><div className="mt-0.5 grid h-8 w-8 shrink-0 place-items-center rounded-xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-sm"><Sparkles className="h-4 w-4" /></div><div className="min-w-0 flex-1"><p className="mb-1 text-xs font-medium text-slate-500">{m.stats?.model ?? "Swarm"}</p>{m.streaming && !m.content && run && <RunPanel run={run} />}{m.error && (<div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-sm text-rose-700"><AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" /> {m.error}</div>)} {m.content && <Rich text={m.content} />}{m.streaming && m.content && <span className="ml-0.5 inline-block h-4 w-1.5 animate-pulse bg-indigo-500 align-middle" />}{m.stats && !m.streaming && <StatsRow stats={m.stats} stageLatencies={m.stats.stageLatencies} totalStageLatency={m.stats.totalStageLatency} bandwidthSavingsPct={m.stats.bandwidthSavingsPct} />}</div></div>
  );
}

export function ChatClient({ conversations: initialConversations, models, initialModel, active, user, projects }: Props) {
  const router = useRouter();
  const toast = useToast();
  const [conversations, setConversations] = useState(initialConversations);
  const [activeId, setActiveId] = useState<string | null>(active?.conversation.id ?? null);
  const [messages, setMessages] = useState<LocalMessage[]>(active?.messages ?? []);
  const [model, setModel] = useState(initialModel);
  const [input, setInput] = useState("");
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  const [run, setRun] = useState<RunState | null>(null);
  const [sending, setSending] = useState(false);
  const [showList, setShowList] = useState(false);
  const [editing, setEditing] = useState<{ id: string; value: string } | null>(null);
  const [selectedProject, setSelectedProject] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const activeModel = models.find((m) => m.tag === model);
  const onlineNetwork = models.reduce((s, m) => s + m.availablePeers, 0);
  const isAdmin = user.role === "admin";

  useEffect(() => { scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight, behavior: "smooth" }); }, [messages, run?.message, run?.progress]);
  useEffect(() => { const el = textRef.current; if (!el) return; el.style.height = "auto"; el.style.height = `${Math.min(el.scrollHeight, 180)}px`; }, [input]);

  // Default to first project if available
  useEffect(() => {
    if (projects.length > 0 && !selectedProject) {
      setSelectedProject(projects[0].id);
    }
  }, [projects, selectedProject]);

  async function onFiles(list: FileList | null) {
    if (!list) return;
    const room = 8 - attachments.length;
    const next: Attachment[] = [];
    for (const file of Array.from(list).slice(0, Math.max(0, room))) {
      if (!(file.type.startsWith("text/") || file.type === "application/json" || TEXT_FILE.test(file.name))) { toast(`${file.name} isn't a text file — attach text, markdown or code.`, "error"); continue; }
      if (file.size > 400_000) { toast(`${file.name} is larger than 400 KB.`, "error"); continue; }
      next.push({ name: file.name, type: file.type || "text/plain", size: file.size, content: await file.text() });
    }
    if (next.length) setAttachments((a) => [...a, ...next]);
    if (fileRef.current) fileRef.current.value = "";
  }

  function bumpConversation(id: string, title: string, msgDelta: number) {
    setConversations((list) => { const existing = list.find((c) => c.id === id); const updated: ConversationSummary = { id, title: existing?.title ?? title, model, projectId: selectedProject, userId: user.id, updatedAt: new Date().toISOString(), messageCount: (existing?.messageCount ?? 0) + msgDelta }; return [updated, ...list.filter((c) => c.id !== id)]; });
  }

  async function send(override?: string) {
    const prompt = (override ?? input).trim();
    if ((!prompt && attachments.length === 0) || sending || !model) return;

    // Check usage limits before sending
    if (!isAdmin) {
      const limitCheck = await checkUsageLimits(user.id, selectedProject, prompt.length + attachments.reduce((s, a) => s + a.content.length, 0));
      if (!limitCheck.allowed) {
        toast(limitCheck.reason || "Usage limit exceeded. Please upgrade your plan or wait for your quota to reset.");
        return;
      }
    }

    const files = attachments;
    const now = new Date().toISOString();
    const userId = `local-u-${Date.now()}`;
    const asstId = `local-a-${Date.now()}`;
    setInput(""); setAttachments([]);
    setMessages((list) => [...list, { id: userId, role: "user", content: prompt || "Summarize the attached files.", attachments: files, stats: null, createdAt: now }, { id: asstId, role: "assistant", content: "", attachments: [], stats: null, createdAt: now, streaming: true }]);
    setRun({ stage: "validate", message: "Connecting to the gateway", progress: 1, eta: null, logs: ["// POST /api/chat"] });
    setSending(true);
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    let conversationId = activeId;
    let content = "";
    let stopped = false;
    try {
      const res = await fetch("/api/chat", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ conversationId: activeId, model, prompt: prompt || "Summarize the attached files.", attachments: files, projectId: selectedProject }), signal: ctrl.signal });
      if (!res.ok || !res.body) { const data = await res.json().catch(() => ({})); throw new Error(data.error ?? `Request failed (${res.status})`); }
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      for (;;) { const { value, done } = await reader.read(); if (done) break; buffer += decoder.decode(value, { stream: true }); let boundary = buffer.indexOf("\n\n"); while (boundary !== -1) { const frame = buffer.slice(0, boundary); buffer = buffer.slice(boundary + 2); boundary = buffer.indexOf("\n\n"); const line = frame.split("\n").find((l) => l.startsWith("data: ")); if (!line) continue; const ev = JSON.parse(line.slice(6)) as StreamEvent; switch (ev.type) { case "conversation": { conversationId = ev.id; if (!activeId) { setActiveId(ev.id); window.history.replaceState(null, "", `/chat?id=${ev.id}`); } bumpConversation(ev.id, ev.title, 0); break; } case "status": setRun((r) => ({ stage: ev.stage, message: ev.message, progress: ev.progress, eta: ev.etaSeconds, logs: ev.log?.length ? [...(r?.logs ?? []), ...ev.log].slice(-40) : (r?.logs ?? []) })); break; case "token": content += ev.text; setMessages((list) => list.map((m) => (m.id === asstId ? { ...m, content } : m))); break; case "done": setMessages((list) => list.map((m) => (m.id === asstId ? { ...m, streaming: false, stats: { ...ev.stats, stageLatencies: ev.stageLatencies, totalStageLatency: ev.totalStageLatency, bandwidthSavingsPct: ev.bandwidthSavingsPct } } : m))); if (conversationId) bumpConversation(conversationId, prompt.slice(0, 60), 2); break; case "error": throw new Error(ev.message); } } }
      // Record usage after successful completion
      if (!isAdmin && ev.stats) {
        await recordUsage(user.id, selectedProject, ev.stats.rawKb * 1024, ev.stats.compressedKb * 1024, ev.stats.durationMs);
      }
    } catch (err) { if (ctrl.signal.aborted) { stopped = true; } else { const message = err instanceof Error ? err.message : "Something went wrong"; setMessages((list) => list.map((m) => (m.id === asstId ? { ...m, streaming: false, error: message } : m))); if (!content) setInput(prompt); toast(message, "error"); } } finally { if (stopped) setMessages((list) => list.map((m) => (m.id === asstId ? { ...m, streaming: false } : m))); setSending(false); setRun(null); abortRef.current = null; router.refresh(); } }
  }

  function stop() { abortRef.current?.abort(); }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) { if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); void send(); } }

  async function saveTitle() { if (!editing) return; const { id, value } = editing; const title = value.trim(); setEditing(null); if (!title) return; setConversations((list) => list.map((c) => (c.id === id ? { ...c, title } : c))); const res = await fetch(`/api/conversations/${id}`, { method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify({ title }) }); if (!res.ok) toast("Could not rename the conversation.", "error"); }

  async function deleteConversation(id: string) { const previous = conversations; setConversations((list) => list.filter((c) => c.id !== id)); if (activeId === id) router.push("/chat"); const res = await fetch(`/api/conversations/${id}`, { method: "DELETE" }); if (!res.ok) { setConversations(previous); toast("Could not delete the conversation.", "error"); } else { toast("Conversation deleted", "info"); } }

  const title = active?.conversation.title ?? "New chat";
  const noModels = models.length === 0;

  return (
    <div className="relative flex h-[calc(100dvh-3.5rem)] md:h-screen">
      <aside className={cn("w-72 shrink-0 flex-col border-r border-slate-200 bg-white", showList ? "absolute inset-y-0 left-0 z-40 flex shadow-2xl" : "hidden md:flex")}>
        <div className="flex items-center justify-between px-4 py-4"><p className="text-sm font-semibold text-slate-900">Conversations</p><div className="flex items-center gap-1"><Link href="/chat" onClick={() => setShowList(false)} className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-2.5 py-1.5 text-xs font-medium text-white shadow-sm hover:bg-indigo-500"><MessageSquarePlus className="h-3.5 w-3.5" /> New</Link><button onClick={() => setShowList(false)} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 md:hidden" aria-label="Close list"><X className="h-4 w-4" /></button></div></div><div className="flex-1 space-y-0.5 overflow-y-auto px-2 pb-4">{conversations.length === 0 && <p className="px-3 py-6 text-center text-xs text-slate-500">Your conversations will appear here.</p>}{conversations.map((c) => { const isActive = c.id === activeId; const isEditing = editing?.id === c.id; return (<div key={c.id} className={cn("group relative rounded-lg px-3 py-2 transition", isActive ? "bg-indigo-50" : "hover:bg-slate-100")}>{isEditing ? (<div className="flex items-center gap-1"><input autoFocus value={editing.value} onChange={(e) => setEditing({ id: c.id, value: e.target.value })} onKeyDown={(e) => { if (e.key === "Enter") void saveTitle(); if (e.key === "Escape") setEditing(null); }} className="w-full rounded-md border border-indigo-300 bg-white px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500/20" /><button onClick={saveTitle} className="rounded p-1 text-emerald-600 hover:bg-emerald-50" aria-label="Save title"><Check className="h-3.5 w-3.5" /></button></div>) : (<><Link href={`/chat?id=${c.id}`} onClick={() => setShowList(false)} className="block"><p className={cn("truncate pr-12 text-sm", isActive ? "font-medium text-indigo-900" : "text-slate-700")}>{c.title}</p><p className="mt-0.5 text-[11px] text-slate-400">{timeAgo(c.updatedAt)} · {c.messageCount} msg{c.messageCount === 1 ? "" : "s"}</p></Link><div className="absolute right-1.5 top-1.5 flex opacity-0 transition group-hover:opacity-100"><button onClick={() => setEditing({ id: c.id, value: c.title })} className="rounded p-1 text-slate-400 hover:bg-white hover:text-slate-700" aria-label="Rename"><Pencil className="h-3.5 w-3.5" /></button><button onClick={() => deleteConversation(c.id)} className="rounded p-1 text-slate-400 hover:bg-white hover:text-rose-600" aria-label="Delete"><Trash2 className="h-4 w-4" /></button></div></>)}</div>); })}
      </aside>

      <section className="flex min-w-0 flex-1 flex-col bg-slate-50/60">
        <header className="flex flex-wrap items-center gap-3 border-b border-slate-200 bg-white/80 px-4 py-3 backdrop-blur md:px-6"><button onClick={() => setShowList(true)} className="rounded-lg p-2 text-slate-500 hover:bg-slate-100 md:hidden" aria-label="Show conversations"><MessageSquarePlus className="h-4 w-4" /></button><div className="min-w-0 flex-1"><p className="truncate text-sm font-semibold text-slate-900">{title}</p><p className="text-xs text-slate-500">{onlineNetwork} peer{onlineNetwork === 1 ? "" : "s"} serving · {models.length} model{models.length === 1 ? "" : "s"} online</p></div>{!noModels && (<label className="relative"><span className="sr-only">Model</span><select value={model} onChange={(e) => setModel(e.target.value)} disabled={sending} className="h-9 appearance-none rounded-lg border border-slate-300 bg-white py-1.5 pl-3 pr-8 text-sm font-medium text-slate-800 shadow-sm focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20 disabled:opacity-60">{models.map((m) => (<option key={m.id} value={m.tag}>{m.name} · {m.availablePeers} peers</option>))}</select><ChevronDown className="pointer-events-none absolute right-2.5 top-2.5 h-4 w-4 text-slate-400" /></label>)} {activeModel && <Badge tone="violet" className="hidden lg:inline-flex">{activeModel.paramsB}B · {activeModel.quantization} · {activeModel.contextK}K ctx</Badge>}</header>

        <div ref={scrollRef} className="flex-1 overflow-y-auto px-4 py-6 md:px-8">{noModels ? (<div className="mx-auto mt-10 max-w-md"><EmptyState icon={<Boxes className="h-5 w-5" />} title="No models are online yet" description="The network has no peers serving a model right now. An admin can load models onto peers, or you can check the peer list." action={<Link href="/models" className="text-sm font-medium text-indigo-600 hover:text-indigo-500">Browse the model catalog →</Link>} /></div>) : messages.length === 0 ? (<div className="mx-auto flex max-w-2xl flex-col items-center pt-8 text-center md:pt-16"><div className="grid h-14 w-14 place-items-center rounded-2xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-lg shadow-indigo-500/30"><Sparkles className="h-6 w-6" /></div><h2 className="mt-5 text-2xl font-semibold tracking-tight text-slate-900">What should the network work on?</h2><p className="mt-2 max-w-md text-sm text-slate-500">Prompts are sharded across clusters of peers and synthesized into one answer. Attach files to split them across the network.</p><div className="mt-8 grid w-full gap-3 sm:grid-cols-2">{SUGGESTIONS.map((s) => (<button key={s} disabled={sending || !model} onClick={() => void send(s)} className="rounded-xl border border-slate-200 bg-white p-4 text-left text-sm text-slate-700 shadow-sm transition hover:border-indigo-300 hover:shadow disabled:opacity-60">{s}</button>))}</div></div>) : (<div className="mx-auto max-w-3xl space-y-7">{messages.map((m) => (<MessageBubble key={m.id} m={m} run={m.streaming ? run : null} />))}</div>)}
        {!noModels && (<div className="border-t border-slate-200 bg-white p-3 md:p-4"><div className="mx-auto max-w-3xl">{attachments.length > 0 && (<div className="mb-2 flex flex-wrap gap-1.5">{attachments.map((a, i) => (<span key={i} className="inline-flex items-center gap-1.5 rounded-lg bg-slate-100 py-1 pl-2.5 pr-1 text-xs text-slate-700"><Paperclip className="h-3 w-3 text-slate-400" /> {a.name}<span className="text-slate-400">{(a.size / 1024).toFixed(1)} KB</span><button onClick={() => setAttachments((list) => list.filter((_, j) => j !== i))} className="rounded-lg p-0.5 text-slate-400 hover:bg-white hover:text-slate-700" aria-label={`Remove ${a.name}`}><X className="h-3 w-3" /></button></span>))}</div>)}<div className="flex items-end gap-2 rounded-2xl border border-slate-300 bg-white p-2 shadow-sm transition focus-within:border-indigo-500 focus-within:ring-2 focus-within:ring-indigo-500/20"><button onClick={() => fileRef.current?.click()} disabled={sending} className="rounded-xl p-2 text-slate-500 hover:bg-slate-100 hover:text-slate-800 disabled:opacity-50" aria-label="Attach text files" title="Attach text, markdown or code files"><Paperclip className="h-4.5 w-4.5" /></button><input ref={fileRef} type="file" multiple className="hidden" onChange={(e) => void onFiles(e.target.files)} accept=".txt,.md,.markdown,.json,.csv,.tsv,.yaml,.yml,.xml,.html,.css,.js,.jsx,.ts,.tsx,.py,.go,.rs,.java,.c,.h,.cpp,.cs,.rb,.php,.sh,.sql,.log,.toml,.ini,text/*" /><textarea ref={textRef} rows={1} value={input} onChange={(e) => setInput(e.target.value)} onKeyDown={onKeyDown} placeholder={model ? `Message ${activeModel?.name ?? "the network"}…` : "Choose a model…"} className="max-h-44 min-h-[40px] flex-1 resize-none bg-transparent px-1 py-2 text-[15px] text-slate-900 placeholder:text-slate-400 focus:outline-none" />{sending ? (<button onClick={stop} className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-slate-900 text-white hover:bg-slate-700" aria-label="Stop generating... (line truncated to 2000 chars)
      </section>
    </div>
  );
}
