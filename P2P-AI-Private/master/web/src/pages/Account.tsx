// File: decentralized/web/src/pages/Account.tsx
// Purpose: the signed-in person's account (More > Account, shown only for email sign-ins): profile, change password and
//   two-step sign-in (TOTP) set-up, like P2P-Web's Security page.
// Inputs: the signed-in Api (session token). Outputs: rendered text.
// Security controls:
//   - Passwords and codes live only in this component's state and are cleared after each request; nothing is written to
//     browser storage (CWE-922). The gateway checks the current password and ends the other sessions on a change (CWE-613).
//   - The TOTP secret is shown only during set-up, as text for manual entry; it is dropped from state once enabled (CWE-312).
//   - Turning two-step sign-in off needs the password and a current code (the gateway enforces it), so a stolen session alone
//     cannot remove it (NIST IA-2(1)). All server text is rendered by React as text (CWE-79).
import { useEffect, useState } from "react";
import { Api, ApiError, type Account as AccountInfo } from "../api";

const msg = (e: unknown) => (e instanceof ApiError ? e.message : "Could not reach the gateway.");

/** Client-side check before sending a new password (the gateway checks again): returns an error text or "". Pure, unit tested. */
export function newPasswordError(next: string, repeat: string): string {
  if ([...next].length < 10) return "Use at least 10 characters.";
  if ([...next].length > 128) return "Use at most 128 characters.";
  if (next !== repeat) return "The two new passwords are not the same.";
  return "";
}

export function Account({ api }: { api: Api }) {
  const [me, setMe] = useState<AccountInfo | null>(null); const [err, setErr] = useState(""); const [ok, setOk] = useState("");
  const [cur, setCur] = useState(""); const [next, setNext] = useState(""); const [rep, setRep] = useState("");
  const [setup, setSetup] = useState<{ secret: string; otpauth_url: string } | null>(null); const [code, setCode] = useState(""); const [offPw, setOffPw] = useState("");
  const load = () => api.me().then(setMe).catch((e) => setErr(msg(e)));
  useEffect(() => { load(); }, [api]); // eslint-disable-line react-hooks/exhaustive-deps
  const done = (text: string) => { setOk(text); setErr(""); };
  const changePw = (e: React.FormEvent) => {
    e.preventDefault(); const bad = newPasswordError(next, rep); if (bad) { setErr(bad); setOk(""); return; }
    api.changePassword(cur, next).then(() => { setCur(""); setNext(""); setRep(""); done("Password changed. Other devices were signed out."); }).catch((x) => { setErr(msg(x)); setOk(""); });
  };
  const enable = (e: React.FormEvent) => {
    e.preventDefault();
    api.totpEnable(code.trim()).then(() => { setSetup(null); setCode(""); done("Two-step sign-in is on."); load(); }).catch((x) => { setErr(msg(x)); setOk(""); });
  };
  const disable = (e: React.FormEvent) => {
    e.preventDefault();
    api.totpDisable(offPw, code.trim()).then(() => { setOffPw(""); setCode(""); done("Two-step sign-in is off."); load(); }).catch((x) => { setErr(msg(x)); setOk(""); });
  };
  if (!me) return err ? <p role="alert" className="error">{err}</p> : <p className="muted">Loading…</p>;
  return (
    <>
      {err && <p role="alert" className="error">{err}</p>}
      {ok && <p role="status" className="muted">{ok}</p>}
      <div className="card"><strong>{me.name}</strong><span className="muted wrapany">{me.email}</span>
        <span className="muted">Member since {new Date(me.created * 1000).toLocaleDateString()} · two-step sign-in {me.totp ? "on" : "off"}</span></div>
      <form className="card" onSubmit={changePw}>
        <strong>Change password</strong>
        <label>Current password<input type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} required /></label>
        <label>New password (at least 10 characters)<input type="password" autoComplete="new-password" value={next} maxLength={128} onChange={(e) => setNext(e.target.value)} required /></label>
        <label>New password again<input type="password" autoComplete="new-password" value={rep} maxLength={128} onChange={(e) => setRep(e.target.value)} required /></label>
        <button className="primary" type="submit">Change password</button>
      </form>
      {!me.totp && !setup && <div className="card"><strong>Two-step sign-in</strong>
        <span className="muted">Ask for a 6-digit code from an authenticator app (for example Aegis, Google Authenticator or 1Password) at every sign-in.</span>
        <button onClick={() => api.totpSetup().then((s) => { setSetup(s); setErr(""); }).catch((x) => setErr(msg(x)))}>Set up</button></div>}
      {setup && <form className="card" onSubmit={enable}>
        <strong>Add this key to your authenticator app</strong>
        <span className="muted">Choose "enter a setup key", account P2P-AI, time based, then type the code it shows.</span>
        <code className="wrap">{setup.secret}</code>
        <label>Code from the app<input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} required /></label>
        <div className="row"><button className="primary" type="submit">Turn on</button><button type="button" onClick={() => { setSetup(null); setCode(""); }}>Cancel</button></div>
      </form>}
      {me.totp && <form className="card" onSubmit={disable}>
        <strong>Turn off two-step sign-in</strong>
        <label>Password<input type="password" autoComplete="current-password" value={offPw} onChange={(e) => setOffPw(e.target.value)} required /></label>
        <label>Code from the app<input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} required /></label>
        <button type="submit">Turn off</button>
      </form>}
    </>
  );
}
