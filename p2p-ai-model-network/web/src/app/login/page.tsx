"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, setCsrf } from "@/lib/client";
import { Button, Card, ErrorText, Field, Input } from "@/components/ui";

export default function LoginPage() {
  const router = useRouter();
  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // MFA step: set when the password was right and the account has two-factor authentication on.
  const [challenge, setChallenge] = useState("");
  const [code, setCode] = useState("");

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError("");
    try {
      if (challenge) {
        const r = await api<{ csrf: string }>("/api/auth/mfa/verify", { method: "POST", body: { challenge, code } });
        setCsrf(r.csrf);
        router.replace("/app");
        return;
      }
      const r = await api<{ csrf?: string; mfaRequired?: boolean; challenge?: string }>(mode === "login" ? "/api/auth/login" : "/api/auth/register", { method: "POST", body: mode === "login" ? { email, password } : { email, name, password } });
      if (r.mfaRequired && r.challenge) {
        // SECURITY: the challenge only lives in component state (not storage) and expires on the server in 5 minutes.
        setChallenge(r.challenge); setPassword(""); return;
      }
      setCsrf(r.csrf ?? "");
      // A new account starts on the Getting started page (R-031); a returning user goes straight to the chat.
      router.replace(mode === "register" ? "/app/welcome" : "/app");
    } catch (err) { setError(err instanceof Error ? err.message : "Failed"); } finally { setBusy(false); }
  }

  return (
    <div className="grid min-h-screen place-items-center p-4">
      <Card className="w-full max-w-sm" title={challenge ? "Two-factor authentication" : mode === "login" ? "Sign in" : "Create an account"}>
        {challenge ? (
          <form onSubmit={submit} className="space-y-3">
            <Field label="Code" hint="The 6-digit code from your authenticator app, or one of your recovery codes.">
              <Input value={code} onChange={(e) => setCode(e.target.value)} required maxLength={32} autoComplete="one-time-code" inputMode="text" autoFocus />
            </Field>
            <ErrorText>{error}</ErrorText>
            <Button type="submit" disabled={busy} className="w-full">Verify</Button>
            <button type="button" className="text-xs text-indigo-300 hover:underline" onClick={() => { setChallenge(""); setCode(""); setError(""); }}>Start over</button>
          </form>
        ) : (<>
        <form onSubmit={submit} className="space-y-3">
          {mode === "register" && <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} required maxLength={80} autoComplete="name" /></Field>}
          <Field label="Email"><Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="email" /></Field>
          <Field label="Password" hint={mode === "register" ? "At least 10 characters." : undefined}>
            <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete={mode === "login" ? "current-password" : "new-password"} />
          </Field>
          <ErrorText>{error}</ErrorText>
          <Button type="submit" disabled={busy} className="w-full">{mode === "login" ? "Sign in" : "Register"}</Button>
        </form>
        <button type="button" className="mt-3 text-xs text-indigo-300 hover:underline" onClick={() => { setMode(mode === "login" ? "register" : "login"); setError(""); }}>
          {mode === "login" ? "New here? Create an account" : "Have an account? Sign in"}
        </button>
        </>)}
      </Card>
    </div>
  );
}
