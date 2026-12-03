// File: decentralized/web/src/pages/AdminAccounts.tsx
// Purpose: operator view of the gateway's user accounts (Admin tab, only when DGW_ACCOUNTS is on): list, create an account
//   with a one-time password, disable or enable, delete. Like P2P-Web's Users page.
// Inputs: the signed-in Api (admin key; the gateway checks the operator gate on every call, CWE-602). Outputs: rendered text.
// Security controls: the one-time password is shown once from component state and never stored (CWE-922, CWE-312); delete
//   asks first and names the account; emails and names are rendered by React as text (CWE-79). Deleting also erases the
//   account's key and projects on the gateway (NIST SI-12).
import { useEffect, useState } from "react";
import { Api, ApiError, type Account } from "../api";

const msg = (e: unknown) => (e instanceof ApiError ? e.message : "Could not reach the gateway.");

export function AdminAccounts({ api }: { api: Api }) {
  const [on, setOn] = useState(false); const [list, setList] = useState<Account[]>([]); const [signup, setSignup] = useState("closed");
  const [email, setEmail] = useState(""); const [name, setName] = useState(""); const [made, setMade] = useState<{ email: string; password: string } | null>(null);
  const [err, setErr] = useState("");
  const load = () => api.accounts().then((r) => { setOn(true); setList(r.accounts); setSignup(r.signup); }).catch((e) => { if (e instanceof ApiError && e.status === 404) setOn(false); else setErr(msg(e)); });
  useEffect(() => { load(); }, [api]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!on) return err ? <p role="alert" className="error">{err}</p> : null;
  const create = (e: React.FormEvent) => {
    e.preventDefault();
    api.createAccount(email.trim(), name.trim()).then((r) => { setMade({ email: r.account.email, password: r.password }); setEmail(""); setName(""); setErr(""); load(); }).catch((x) => setErr(msg(x)));
  };
  const remove = (a: Account) => {
    if (!window.confirm(`Delete the account ${a.email}? Its projects and usage are erased.`)) return;
    api.deleteAccount(a.id).then(() => { setErr(""); load(); }).catch((x) => setErr(msg(x)));
  };
  return (
    <>
      <h3>Accounts</h3>
      <p className="muted">Sign-up is {signup === "open" ? "open: anyone can create an account" : "closed: you create accounts here"} (DGW_ACCOUNTS_SIGNUP). {list.length} accounts.</p>
      {err && <p role="alert" className="error">{err}</p>}
      {made && <div className="card" role="status"><strong>Give this one-time password to {made.email}; it is shown only once</strong>
        <code className="wrap">{made.password}</code><span className="muted">They sign in with it and change it under More &gt; Account.</span>
        <div className="row"><button onClick={() => navigator.clipboard?.writeText(made.password).catch(() => {})}>Copy</button><button onClick={() => setMade(null)}>Done</button></div></div>}
      <form className="card" onSubmit={create}>
        <label>Email<input type="email" value={email} maxLength={254} onChange={(e) => setEmail(e.target.value)} required /></label>
        <label>Name (optional)<input value={name} maxLength={64} onChange={(e) => setName(e.target.value)} /></label>
        <button className="primary" type="submit">Create account</button>
      </form>
      <ul className="cards">{list.map((a) => <li key={a.id} className="card"><strong className="wrapany">{a.name} · {a.email}</strong>
        <span className="muted">{a.disabled ? "disabled · " : ""}two-step {a.totp ? "on" : "off"} · last sign-in {a.last_login ? new Date(a.last_login * 1000).toLocaleDateString() : "never"} · key {a.key_id}</span>
        <div className="row"><button onClick={() => api.setAccountDisabled(a.id, !a.disabled).then(load).catch((x) => setErr(msg(x)))}>{a.disabled ? "Enable" : "Disable"}</button><button onClick={() => remove(a)}>Delete</button></div>
      </li>)}</ul>
    </>
  );
}
