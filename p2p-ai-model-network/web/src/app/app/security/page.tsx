"use client";
// Account security: turn two-factor authentication (TOTP authenticator app) on or off and manage recovery codes.
// SECURITY: every change needs the password again and a code (server-side, src/lib/mfa.ts). The secret and the
// recovery codes are shown once and kept only in component state; nothing is written to browser storage.
// React escapes all text (CWE-79).
import { useState } from "react";
import { api, useApi } from "@/lib/client";
import { useMe } from "@/components/session";
import { Badge, Button, Card, ErrorText, Field, Input } from "@/components/ui";

type Status = { enabled: boolean; pending: boolean; enabledAt: number | null; recoveryCodesLeft: number; available: boolean };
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
  const regen = () => run(async () => { const r = await api<{ recoveryCodes: string[] }>("/api/auth/mfa/recovery-codes", { method: "POST", body: { password, code } }); setCodes(r.recoveryCodes); setPassword(""); setCode(""); });

  return (
    <div className="mx-auto max-w-2xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Security</h1>
      <Card title="Two-factor authentication" right={s ? <Badge tone={s.enabled ? "green" : "amber"}>{s.enabled ? "on" : "off"}</Badge> : null}>
        <ErrorText>{error || status.error}</ErrorText>
        {s && !s.available && !s.enabled ? <p className="text-sm text-slate-400">Not available on this server yet: the operator has not set a data key (WEB_DATA_KEY).</p> : null}

        {codes.length > 0 ? (
          <div className="mb-3 space-y-2" data-testid="recovery-codes">
            <p className="text-sm text-amber-300">Save these recovery codes somewhere safe. Each works once if you lose your authenticator. They are shown only now.</p>
            <ul className="grid grid-cols-2 gap-1 font-mono text-sm">{codes.map((c) => <li key={c}>{c}</li>)}</ul>
          </div>
        ) : null}

        {s && !s.enabled && s.available && !setup ? (
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); void start(); }}>
            <p className="text-sm text-slate-300">Use an authenticator app (for example Aegis, Google Authenticator, Microsoft Authenticator or 1Password) to protect your account with a second step at sign-in.</p>
            <Field label="Your password"><Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="current-password" /></Field>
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
            <p className="text-sm text-slate-300">On since {s.enabledAt ? new Date(s.enabledAt).toLocaleDateString() : "?"}. Recovery codes left: {s.recoveryCodesLeft}.</p>
            <Field label="Your password"><Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" /></Field>
            <Field label="Code from the app (or a recovery code to turn it off)"><Input value={code} onChange={(e) => setCode(e.target.value)} maxLength={32} autoComplete="one-time-code" /></Field>
            <div className="flex gap-2">
              <Button type="button" variant="ghost" onClick={() => void regen()}>New recovery codes</Button>
              <Button type="button" variant="danger" onClick={() => void disable()}>Turn off</Button>
            </div>
          </form>
        ) : null}
      </Card>
    </div>
  );
}
