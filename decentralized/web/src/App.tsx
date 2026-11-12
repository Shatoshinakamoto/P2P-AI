// File: decentralized/web/src/App.tsx
// Purpose: shell of the web app: sign-in with an API key, bottom tab bar (Chat, Projects, Experimental, More, and Admin for admin keys). Mobile first:
//   one column, 44px touch targets, no hover-only controls.
// Security controls: the key lives in memory and sessionStorage (gone when the tab closes) unless the person ticks
//   "remember on this device" (localStorage) (CWE-922 limited by choice); sign-out clears both; React renders all text as text,
//   no dangerouslySetInnerHTML anywhere (CWE-79).
import { useEffect, useMemo, useState } from "react";
import { Api, ApiError } from "./api";
import { Chat } from "./pages/Chat";
import { Projects } from "./pages/Projects";
import { Admin } from "./pages/Admin";
import { Experimental } from "./pages/Experimental";
import { More } from "./pages/More";

const KEY = "p2p.key";
const read = (s: Storage): string => { try { return s.getItem(KEY) ?? ""; } catch { return ""; } };
const write = (s: Storage, v: string): void => { try { v ? s.setItem(KEY, v) : s.removeItem(KEY); } catch { /* storage blocked: stay in memory */ } };

type Tab = "chat" | "projects" | "experimental" | "more" | "admin";

export function App({ fetcher }: { fetcher?: typeof fetch }) {
  const [key, setKey] = useState<string>(() => read(sessionStorage) || read(localStorage));
  const [tab, setTab] = useState<Tab>("chat");
  const [admin, setAdmin] = useState(false);
  const [err, setErr] = useState("");
  const api = useMemo(() => (key ? new Api(key, fetcher) : null), [key, fetcher]);

  useEffect(() => {
    if (!api) return;
    let live = true;
    api.isAdmin().then((a) => live && setAdmin(a)).catch((e) => { if (live && e instanceof ApiError && e.status === 401) { setKey(""); write(sessionStorage, ""); write(localStorage, ""); setErr("That key was not accepted."); } });
    return () => { live = false; };
  }, [api]);

  if (!api) return <SignIn error={err} onKey={(k, remember) => { write(sessionStorage, k); write(localStorage, remember ? k : ""); setErr(""); setKey(k); }} />;
  const tabs: [Tab, string][] = [["chat", "Chat"], ["projects", "Projects"], ["experimental", "Experimental"], ["more", "More"], ...(admin ? [["admin", "Admin"] as [Tab, string]] : [])];
  return (
    <div className="app">
      <header className="top"><h1>P2P AI</h1><button className="link" onClick={() => { write(sessionStorage, ""); write(localStorage, ""); setKey(""); setAdmin(false); }}>Sign out</button></header>
      <main>{tab === "chat" ? <Chat api={api} /> : tab === "projects" ? <Projects api={api} /> : tab === "experimental" ? <Experimental api={api} /> : tab === "more" ? <More api={api} admin={admin} /> : <Admin api={api} />}</main>
      <nav className="tabs" aria-label="Sections">
        {tabs.map(([t, label]) => <button key={t} aria-current={tab === t ? "page" : undefined} onClick={() => setTab(t)}>{label}</button>)}
      </nav>
    </div>
  );
}

function SignIn({ onKey, error }: { onKey: (k: string, remember: boolean) => void; error: string }) {
  const [k, setK] = useState(""); const [remember, setRemember] = useState(false);
  return (
    <form className="card signin" onSubmit={(e) => { e.preventDefault(); if (k.trim()) onKey(k.trim(), remember); }}>
      <h1>P2P AI</h1>
      <p>Enter your API key to chat and manage projects.</p>
      <label>API key<input type="password" autoComplete="off" value={k} onChange={(e) => setK(e.target.value)} required /></label>
      <label className="check"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} /> Remember on this device</label>
      {error && <p role="alert" className="error">{error}</p>}
      <button className="primary" type="submit">Sign in</button>
    </form>
  );
}
