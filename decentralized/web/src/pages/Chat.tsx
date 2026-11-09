// File: decentralized/web/src/pages/Chat.tsx
// Purpose: chat with a model, optionally grounded in a project (instructions + memory). Streams the answer. The draft is
//   kept in localStorage so a dropped connection or a closed tab does not lose what was typed (offline tolerant).
// Security controls: answers are rendered as text only (CWE-79); a Stop button aborts the request; errors show the gateway's
//   message, never a stack trace.
import { useEffect, useRef, useState } from "react";
import { Api, ApiError, type ChatMessage, type Project } from "../api";

const DRAFT = "p2p.draft";
const loadDraft = (): string => { try { return localStorage.getItem(DRAFT) ?? ""; } catch { return ""; } };
const saveDraft = (v: string): void => { try { v ? localStorage.setItem(DRAFT, v) : localStorage.removeItem(DRAFT); } catch { /* ignore */ } };

export function Chat({ api }: { api: Api }) {
  const [models, setModels] = useState<string[]>([]); const [model, setModel] = useState("");
  const [projects, setProjects] = useState<Project[]>([]); const [project, setProject] = useState("");
  const [msgs, setMsgs] = useState<ChatMessage[]>([]); const [draft, setDraft] = useState(loadDraft);
  const [busy, setBusy] = useState(false); const [err, setErr] = useState("");
  const abort = useRef<AbortController | null>(null); const end = useRef<HTMLDivElement>(null);

  useEffect(() => {
    api.models().then((m) => { setModels(m); setModel((cur) => cur || m[0] || ""); }).catch((e) => setErr(msg(e)));
    api.projects().then(setProjects).catch(() => setProjects([])); // projects may be switched off on this gateway
  }, [api]);
  useEffect(() => { end.current?.scrollIntoView?.({ block: "end" }); }, [msgs]);

  async function send() {
    const text = draft.trim(); if (!text || busy || !model) return;
    const history: ChatMessage[] = [...msgs, { role: "user", content: text }];
    setMsgs([...history, { role: "assistant", content: "" }]); setDraft(""); saveDraft(""); setBusy(true); setErr("");
    const ctl = new AbortController(); abort.current = ctl;
    try {
      await api.chat(history, { model, project: project || undefined, signal: ctl.signal,
        onDelta: (t) => setMsgs((m) => { const c = m.slice(); const l = c[c.length - 1]; c[c.length - 1] = { ...l, content: l.content + t }; return c; }) });
    } catch (e) {
      if (!(e instanceof DOMException && e.name === "AbortError")) { setErr(msg(e)); setDraft(text); saveDraft(text); } // give the text back so it is not lost
      setMsgs((m) => (m[m.length - 1]?.content === "" ? m.slice(0, -1) : m));
    } finally { setBusy(false); abort.current = null; }
  }

  return (
    <section className="chat">
      <div className="row">
        <label>Model<select value={model} onChange={(e) => setModel(e.target.value)}>{models.map((m) => <option key={m}>{m}</option>)}</select></label>
        {projects.length > 0 && <label>Project<select value={project} onChange={(e) => setProject(e.target.value)}><option value="">None</option>{projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>}
      </div>
      <div className="log" aria-live="polite">
        {msgs.length === 0 && <p className="muted">Ask anything. Answers come from models on this network.</p>}
        {msgs.map((m, i) => <div key={i} className={"bubble " + m.role}>{m.content || (busy && i === msgs.length - 1 ? "…" : "")}</div>)}
        <div ref={end} />
      </div>
      {err && <p role="alert" className="error">{err}</p>}
      <form className="composer" onSubmit={(e) => { e.preventDefault(); void send(); }}>
        <textarea rows={2} value={draft} placeholder="Message" aria-label="Message" onChange={(e) => { setDraft(e.target.value); saveDraft(e.target.value); }} />
        {busy ? <button type="button" onClick={() => abort.current?.abort()}>Stop</button> : <button className="primary" type="submit" disabled={!draft.trim() || !model}>Send</button>}
      </form>
    </section>
  );
}

const msg = (e: unknown): string => (e instanceof ApiError ? e.message : "Could not reach the gateway.");
