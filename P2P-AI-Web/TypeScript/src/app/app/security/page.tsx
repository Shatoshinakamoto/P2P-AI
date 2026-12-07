"use client";
// Account security: two-factor authentication with an authenticator app (TOTP) and/or passkeys, and recovery codes.
// SECURITY: every change needs the password again and a code (server-side, src/lib/mfa.ts). The secret and the
// recovery codes are shown once and kept only in component state; nothing is written to browser storage.
// React escapes all text (CWE-79).
import { useState } from "react";
import { api, useApi } from "@/lib/client";
import { createPasskey, passkeysSupported } from "@/lib/passkey-client";
import { useMe } from "@/components/session";
import { Badge, Button, Card, ErrorText, Field, Input } from "@/components/ui";

type Passkey = { id: string; name: string; synced: boolean; createdAt: number; lastUsedAt: number | null };
type Status = { enabled: boolean; totp: boolean; pending: boolean; enabledAt: number | null; recoveryCodesLeft: number; available: boolean; passkeys: Passkey[]; passkeysAvailable: boolean };
type Setup = { secret: string; otpauthUri: string; algorithm: string };

export default function SecurityPage() {
  const { refresh } = useMe();
  const status = useApi<Status>("/api/auth/mfa");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [setup, setSetup] = useState<Setup | null>(null);
  const [codes, setCodes] = useState<string[]>([]);
  const [error, setError] = useState("");
  const s = status.data;

  const run = async (fn: () => Promise<void>) => {
    setError("");
    try { await fn(); await status.reload(); await refresh(); } catch (e) { setError(e instanceof Error ? e.message : "Failed"); }
  };
  const start = () => run(async () => { setSetup(await api<Setup>("/api/auth/mfa/setup", { method: "POST", body: { password } })); setPassword(""); });
  const enable = () => run(async () => { const r = await api<{ recoveryCodes: string[] }>("/api/auth/mfa/enable", { method: "POST", body: { code } }); setCodes(r.recoveryCodes); setSetup(null); setCode(""); });
  const disable = () => run(async () => { await api("/api/auth/mfa/disable", { method: "POST", body: { password, code } }); setPassword(""); setCode(""); setCodes([]); });
  // Passkeys: password first (server re-checks it), then the browser's own prompt (PIN, fingerprint, face, security key).
  const [pkName, setPkName] = useState("");
  const addPasskey = () => run(async () => {
    const o = await api<Parameters<typeof createPasskey>[0]>("/api/auth/mfa/passkeys/options", { method: "POST", body: { password } });
    let credential;
    try { credential = await createPasskey(o); } catch { throw new Error("The passkey was not created (cancelled or not supported by this device)."); }
    const r = await api<{ recoveryCodes: string[] }>("/api/auth/mfa/passkeys", { method: "POST", body: { credential, name: pkName } });
    if (r.recoveryCodes.length) setCodes(r.recoveryCodes);
    setPassword(""); setPkName("");
  });
  const removePasskey = (id: string) => run(async () => { await api(`/api/auth/mfa/passkeys/${encodeURIComponent(id)}`, { method: "DELETE", body: { password, code } }); setPassword(""); setCode(""); });
  const regen = () => run(async () => { const r = await api<{ recoveryCodes: string[] }>("/api/auth/mfa/recovery-codes", { method: "POST", body: { password, code } }); setCodes(r.recoveryCodes); setPassword(""); setCode(""); });

  return (
    <div className="mx-auto max-w-2xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Security</h1>
      <Card title="Two-factor authentication" right={s ? <Badge tone={s.enabled ? "green" : "amber"}>{s.enabled ? "on" : "off"}</Badge> : null}>
        <ErrorText>{error || status.error}</ErrorText>
        {s && !s.available && !s.totp ? <p className="text-sm text-slate-400">Not available on this server yet: the operator has not set a data key (WEB_DATA_KEY).</p> : null}

        {codes.length > 0 ? (
          <div className="mb-3 space-y-2" data-testid="recovery-codes">
            <p className="text-sm text-amber-300">Save these recovery codes somewhere safe. Each works once if you lose your authenticator. They are shown only now.</p>
            <ul className="grid grid-cols-2 gap-1 font-mono text-sm">{codes.map((c) => <li key={c}>{c}</li>)}</ul>
          </div>
        ) : null}

        {s && !s.totp && s.available && !setup ? (
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void start(); }}>
            <p className="text-sm font-medium">Authenticator app</p>
            <p className="text-sm text-slate-300">Use an authenticator app (for example Aegis, Google Authenticator, Microsoft Authenticator or 1Password) to protect your account with a second step at sign-in.</p>
            {/* With a passkey already on, the password field of the form below is used (one field per page state). */}
            {!s.enabled ? <Field label="Your password"><Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="current-password" /></Field> : <p className="text-xs text-slate-400">Uses the password typed below.</p>}
            <Button type="submit">Set up</Button>
          </form>
        ) : null}

        {setup ? (
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void enable(); }}>
            <p className="text-sm text-slate-300">Add this key to your authenticator app (choose &quot;enter a setup key&quot;, time-based), or open the link on the device that has the app.</p>
            <p className="break-all rounded-lg bg-black/40 p-3 font-mono text-sm" data-testid="mfa-secret">{setup.secret.match(/.{1,4}/g)?.join(" ")}</p>
            <a className="text-xs text-indigo-300 underline" href={setup.otpauthUri}>Open in authenticator app</a>
            <Field label="6-digit code from the app"><Input value={code} onChange={(e) => setCode(e.target.value)} required inputMode="numeric" pattern="\d{6}" maxLength={6} autoComplete="one-time-code" /></Field>
            <Button type="submit">Turn on</Button>
          </form>
        ) : null}

        {s?.enabled ? (
          <form className="space-y-3" onSubmit={(e) => e.preventDefault()}>
            <p className="text-sm text-slate-300">
              {s.totp ? `Authenticator app on since ${s.enabledAt ? new Date(s.enabledAt).toLocaleDateString() : "?"}. ` : ""}
              {s.passkeys.length ? `Passkeys: ${s.passkeys.length}. ` : ""}Recovery codes left: {s.recoveryCodesLeft}.
            </p>
            <Field label="Your password"><Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" /></Field>
            <Field label="Code from the app (or a recovery code to turn it off)"><Input value={code} onChange={(e) => setCode(e.target.value)} maxLength={32} autoComplete="one-time-code" /></Field>
            <div className="flex gap-2">
              <Button type="button" variant="ghost" onClick={() => void regen()}>New recovery codes</Button>
              {s.totp ? <Button type="button" variant="danger" onClick={() => void disable()}>Turn off the authenticator app</Button> : null}
            </div>
          </form>
        ) : null}
      </Card>

      <Card title="Passkeys" right={s ? <Badge tone={s.passkeys.length ? "green" : "amber"}>{s.passkeys.length}</Badge> : null}>
        <p className="mb-3 text-sm text-slate-300">A passkey (your device&apos;s PIN, fingerprint or face, or a security key) is a second step that phishing sites cannot copy. You can use it instead of a code when you sign in.</p>
        {s && !s.passkeysAvailable ? <p className="text-sm text-slate-400">Not available on this server yet: the operator has not set WEB_WEBAUTHN_ORIGIN.</p> : null}
        {s && s.passkeysAvailable && !passkeysSupported() ? <p className="text-sm text-slate-400">This browser cannot use passkeys here (it needs a secure https page).</p> : null}
        {s?.passkeys.length ? (
          <ul className="mb-3 space-y-2" data-testid="passkey-list">
            {s.passkeys.map((p) => (
              <li key={p.id} className="flex items-center justify-between gap-2 rounded-lg bg-black/30 p-2 text-sm">
                <span>{p.name}{p.synced ? " (synced)" : ""} - added {new Date(p.createdAt).toLocaleDateString()}{p.lastUsedAt ? `, last used ${new Date(p.lastUsedAt).toLocaleDateString()}` : ""}</span>
                <Button type="button" variant="danger" onClick={() => void removePasskey(p.id)}>Remove</Button>
              </li>
            ))}
          </ul>
        ) : null}
        {s?.passkeys.length ? <p className="mb-3 text-xs text-slate-400">To remove a passkey, enter your password and a code (authenticator or recovery code) in the form above.</p> : null}
        {s?.passkeysAvailable && passkeysSupported() ? (
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void addPasskey(); }}>
            <Field label="Name (optional)"><Input value={pkName} onChange={(e) => setPkName(e.target.value)} maxLength={64} placeholder="Laptop, phone, security key" /></Field>
            {!s.enabled ? <Field label="Password to add a passkey"><Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="current-password" /></Field> : <p className="text-xs text-slate-400">Uses the password typed above.</p>}
            <Button type="submit">Add a passkey</Button>
          </form>
        ) : null}
      </Card>
    </div>
  );
}
