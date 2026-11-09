// File: decentralized/web/src/pages/Projects.tsx
// Purpose: projects, files and persistent memory: list and create projects, upload files, add and delete memory notes, search.
// Security controls: all text rendered as text (CWE-79); uploads go through the API's size limits and path rules (the page
//   only sends the file's own name); delete asks for confirmation.
import { useCallback, useEffect, useState } from "react";
import { Api, ApiError, type FileInfo, type Hit, type Note, type Project } from "../api";

const msg = (e: unknown): string => (e instanceof ApiError ? e.message : "Could not reach the gateway.");

export function Projects({ api }: { api: Api }) {
  const [list, setList] = useState<Project[] | null>(null); const [open, setOpen] = useState<Project | null>(null);
  const [name, setName] = useState(""); const [instr, setInstr] = useState(""); const [err, setErr] = useState("");
  const load = useCallback(() => api.projects().then(setList).catch((e) => { setErr(e instanceof ApiError && e.status === 404 ? "Projects are not enabled on this gateway." : msg(e)); setList([]); }), [api]);
  useEffect(() => { void load(); }, [load]);
  if (open) return <Detail api={api} project={open} onBack={() => { setOpen(null); void load(); }} />;
  return (
    <section>
      <h2>Projects</h2>
      {err && <p role="alert" className="error">{err}</p>}
      <form className="card" onSubmit={(e) => { e.preventDefault(); api.createProject(name, instr).then((p) => { setName(""); setInstr(""); setOpen(p); }).catch((x) => setErr(msg(x))); }}>
        <label>New project name<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
        <label>Instructions for the model (optional)<textarea rows={2} value={instr} maxLength={8192} onChange={(e) => setInstr(e.target.value)} /></label>
        <button className="primary" type="submit">Create</button>
      </form>
      {list === null ? <p className="muted">Loading…</p> : list.length === 0 ? <p className="muted">No projects yet.</p> :
        <ul className="cards">{list.map((p) => <li key={p.id}><button className="card item" onClick={() => setOpen(p)}><strong>{p.name}</strong><span className="muted">{p.files} files · {p.notes} notes · {p.role}</span></button></li>)}</ul>}
    </section>
  );
}

function Detail({ api, project, onBack }: { api: Api; project: Project; onBack: () => void }) {
  const [files, setFiles] = useState<FileInfo[]>([]); const [notes, setNotes] = useState<Note[]>([]); const [hits, setHits] = useState<Hit[] | null>(null);
  const [title, setTitle] = useState(""); const [text, setText] = useState(""); const [q, setQ] = useState(""); const [err, setErr] = useState("");
  const reload = useCallback(() => { api.files(project.id).then(setFiles).catch((e) => setErr(msg(e))); api.notes(project.id).then(setNotes).catch((e) => setErr(msg(e))); }, [api, project.id]);
  useEffect(() => { reload(); }, [reload]);
  const canEdit = project.role === "owner" || project.role === "editor";
  const run = (p: Promise<unknown>) => p.then(() => { setErr(""); reload(); }).catch((e) => setErr(msg(e)));
  return (
    <section>
      <button className="link" onClick={onBack}>← Projects</button>
      <h2>{project.name}</h2>
      {project.instructions && <p className="muted">{project.instructions}</p>}
      {err && <p role="alert" className="error">{err}</p>}
      <form className="card" onSubmit={(e) => { e.preventDefault(); api.search(project.id, q).then(setHits).catch((x) => setErr(msg(x))); }}>
        <label>Search files and memory<input value={q} onChange={(e) => setQ(e.target.value)} required /></label><button type="submit">Search</button>
        {hits && (hits.length === 0 ? <p className="muted">Nothing found.</p> : <ul className="hits">{hits.map((h, i) => <li key={i}><code>{h.path}:{h.start_line}-{h.end_line}</code><pre>{h.snippet}</pre></li>)}</ul>)}
      </form>
      <h3>Memory</h3>
      {canEdit && <form className="card" onSubmit={(e) => { e.preventDefault(); run(api.addNote(project.id, title, text).then(() => { setTitle(""); setText(""); })); }}>
        <label>Title (optional)<input value={title} maxLength={80} onChange={(e) => setTitle(e.target.value)} /></label>
        <label>Note<textarea rows={3} value={text} onChange={(e) => setText(e.target.value)} required /></label><button className="primary" type="submit">Remember</button></form>}
      <ul className="cards">{notes.map((n) => <li key={n.id} className="card"><strong>{n.title || "Note"}</strong><p>{n.text}</p>
        {canEdit && <button className="danger" onClick={() => run(api.deleteNote(project.id, n.id))}>Delete note</button>}</li>)}</ul>
      <h3>Files</h3>
      {canEdit && <label className="card">Add a file<input type="file" onChange={(e) => { const f = e.target.files?.[0]; if (f) run(api.putFile(project.id, f.name, f)); e.target.value = ""; }} /></label>}
      <ul className="cards">{files.map((f) => <li key={f.path} className="card row"><span>{f.path} <span className="muted">{f.size} B</span></span>
        {canEdit && <button className="danger" onClick={() => run(api.deleteFile(project.id, f.path))}>Delete</button>}</li>)}</ul>
      {project.role === "owner" && <button className="danger" onClick={() => { if (confirm(`Delete "${project.name}" and everything in it?`)) api.deleteProject(project.id).then(onBack).catch((e) => setErr(msg(e))); }}>Delete project</button>}
    </section>
  );
}
