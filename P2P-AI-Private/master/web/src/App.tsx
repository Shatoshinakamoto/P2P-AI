// File: decentralized/web/src/App.tsx
// Purpose: shell of the web app: sign-in with an email and password (when the gateway has accounts, DGW_ACCOUNTS) or an API
//   key, sign-up when the operator opened it, bottom tab bar (Chat, Projects, Experimental, More, and Admin for admin keys). Mobile first:
//   one column, 44px touch targets, no hover-only controls.
// Security controls: the key or session token lives in memory and sessionStorage (gone when the tab closes) unless the person ticks
//   "remember on this device" (localStorage) (CWE-922 limited by choice); sign-out clears both; React renders all text as text,
//   no dangerouslySetInnerHTML anywhere (CWE-79). The password is held only in the form's state and sent once in a JSON body
//   (never stored, never in a URL, CWE-598); signing out of an account also ends the session on the gateway (CWE-613).
import { useEffect, useMemo, useState } from "react";
import { Api, ApiError, accountsConfig, isSessionToken, loginAccount, registerAccount } from "./api";
import { Chat } from "./pages/Chat";
import { Projects } from "./pages/Projects";
import { Admin } from "./pages/Admin";
import { Experimental } from "./pages/Experimental";
import { More } from "./pages/More";
// P2P-AI-Private (2026-12-03): the routing studio dry run (brainstorm 08 section 4, proposed ADR-045); no network calls.
import { RoutingStudio } from "./pages/RoutingStudio";

const KEY = "p2p.key";
const read = (s: Storage): string => { try { return s.getItem(KEY) ?? ""; } catch { return ""; } };
const write = (s: Storage, v: string): void => { try { v ? s.setItem(KEY, v) : s.removeItem(KEY); } catch { /* storage blocked: stay in memory */ } };

type Tab = "chat" | "projects" | "experimental" | "routing" | "more" | "admin";

export function App({ fetcher }: { fetcher?: typeof fetch }) {
  const [key, setKey] = useState<string>(() => read(sessionStorage) || read(localStorage));
  const [tab, setTab] = useState<Tab>("chat");
  const [admin, setAdmin] = useState(false);
  const [err, setErr] = useState("");
  const api = useMemo(() => (key ? new Api(key, fetcher) : null), [key, fetcher]);

  useEffect(() => {
    if (!api) return;
    let live = true;
    api.isAdmin().then((a) => live && setAdmin(a)).catch((e) => { if (live && e instanceof ApiError && e.status === 401) { setKey(""); write(sessionStorage, ""); write(localStorage, ""); setErr(isSessionToken(key) ? "Your session ended. Sign in again." : "That key was not accepted."); } });
    return () => { live = false; };
  }, [api]);

  if (!api) return <SignIn fetcher={fetcher} error={err} onKey={(k, remember) => { write(sessionStorage, k); write(localStorage, remember ? k : ""); setErr(""); setKey(k); }} />;
  const signOut = () => {
    if (isSessionToken(key)) api.logout().catch(() => undefined); // end the session on the gateway too (best effort)
    write(sessionStorage, ""); write(localStorage, ""); setKey(""); setAdmin(false); setTab("chat");
  };
  const tabs: [Tab, string][] = [["chat", "Chat"], ["projects", "Projects"], ["experimental", "Experimental"], ["routing", "Routing"], ["more", "More"], ...(admin ? [["admin", "Admin"] as [Tab, string]] : [])];
  return (
    <div className="app">
      <header className="top"><h1>P2P AI</h1><button className="link" onClick={signOut}>Sign out</button></header>
      <main>{tab === "chat" ? <Chat api={api} /> : tab === "projects" ? <Projects api={api} /> : tab === "experimental" ? <Experimental api={api} /> : tab === "routing" ? <RoutingStudio /> : tab === "more" ? <More api={api} admin={admin} account={isSessionToken(key)} /> : <Admin api={api} />}</main>
      <nav className="tabs" aria-label="Sections">
        {tabs.map(([t, label]) => <button key={t} aria-current={tab === t ? "page" : undefined} onClick={() => setTab(t)}>{label}</button>)}
      </nav>
    </div>
  );
}

type Mode = "email" | "key" | "register";

/**
 * Sign-in screen. With accounts on the gateway it offers email and password (and sign-up when open), else only the API key.
 * SECURITY: the password lives in this form's state only and is cleared after use; errors are the gateway's fixed texts.
 */
function SignIn({ onKey, error, fetcher }: { onKey: (k: string, remember: boolean) => void; error: string; fetcher?: typeof fetch }) {
  const f = useMemo<typeof fetch>(() => fetcher ?? ((...a) => fetch(...a)), [fetcher]);
  const [cfg, setCfg] = useState<{ enabled: boolean; signup: string } | null>(null);
  const [mode, setMode] = useState<Mode>("key");
  const [k, setK] = useState(""); const [remember, setRemember] = useState(false);
  const [email, setEmail] = useState(""); const [pw, setPw] = useState(""); const [name, setName] = useState(""); const [code, setCode] = useState("");
  const [needCode, setNeedCode] = useState(false); const [msg, setMsg] = useState(""); const [busy, setBusy] = useState(false);
  useEffect(() => { accountsConfig(f).then((c) => { setCfg(c); if (c.enabled) setMode("email"); }); }, [f]);
  const fail = (e: unknown) => setMsg(e instanceof ApiError ? e.message : "Could not reach the gateway.");
  const submit = async (e: React.FormEvent) => {
    e.preventDefault(); setMsg("");
    if (mode === "key") { if (k.trim()) onKey(k.trim(), remember); return; }
    setBusy(true);
    try {
      if (mode === "register") { await registerAccount(f, email.trim(), pw, name.trim()); setMode("email"); }
      const r = await loginAccount(f, email.trim(), pw, needCode ? code.trim() : undefined);
      setPw(""); setCode(""); onKey(r.token, remember);
    } catch (err) {
      if (err instanceof ApiError && err.code === "totp_required") { setNeedCode(true); setMsg("Enter the 6-digit code from your authenticator app."); }
      else fail(err);
    } finally { setBusy(false); }
  };
  const tabs: [Mode, string][] = cfg?.enabled ? [["email", "Email"], ...(cfg.signup === "open" ? [["register", "Create account"] as [Mode, string]] : []), ["key", "API key"]] : [];
  return (
    <form className="card signin" onSubmit={submit}>
      <h1>P2P AI</h1>
      {tabs.length > 0 && <div className="chips" role="tablist" aria-label="Sign-in method">
        {tabs.map(([m, l]) => <button key={m} type="button" role="tab" aria-selected={mode === m} className={mode === m ? "chip on" : "chip"} onClick={() => { setMode(m); setMsg(""); setNeedCode(false); }}>{l}</button>)}
      </div>}
      {mode === "key" ? <>
        <p>Enter your API key to chat and manage projects.</p>
        <label>API key<input type="password" autoComplete="off" value={k} onChange={(e) => setK(e.target.value)} required /></label>
      </> : <>
        <p>{mode === "register" ? "Create an account to chat and keep projects. Use at least 10 characters for the password." : "Sign in with your email and password."}</p>
        {mode === "register" && <label>Name<input value={name} maxLength={64} autoComplete="name" onChange={(e) => setName(e.target.value)} /></label>}
        <label>Email<input type="email" autoComplete="email" value={email} maxLength={254} onChange={(e) => setEmail(e.target.value)} required /></label>
        <label>Password<input type="password" autoComplete={mode === "register" ? "new-password" : "current-password"} value={pw} maxLength={128} onChange={(e) => setPw(e.target.value)} required /></label>
        {needCode && <label>Authenticator code<input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} required /></label>}
      </>}
      <label className="check"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} /> Remember on this device</label>
      {(msg || error) && <p role="alert" className="error">{msg || error}</p>}
      <button className="primary" type="submit" disabled={busy}>{busy ? "Please wait…" : mode === "register" ? "Create account" : "Sign in"}</button>
    </form>
  );
}
