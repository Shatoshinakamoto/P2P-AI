"use client";
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, setCsrf } from "@/lib/client";
import { getPasskey, passkeysSupported } from "@/lib/passkey-client";
import { Button, Card, ErrorText, Field, Input } from "@/components/ui";

// Fixed texts for the account sign-in errors (/api/auth/account/callback sends only these codes).
// SECURITY: the page shows a text from this map, never anything from the URL, so the query cannot inject content
// (CWE-79); an unknown code gets the generic text.
const ACCOUNT_ERRORS: Record<string, string> = {
  accounts_off: "Account sign-in is not set up on this site.",
  account_cancelled: "Sign-in with your account was cancelled.",
  account_state: "That sign-in link has expired or was already used. Try again.",
  account_refused: "The account service did not accept the sign-in. Try again.",
  account_password_change: "Pick your own password at the account service first, then sign in again.",
  account_disabled: "This account is disabled on this site.",
  account_email_taken: "This e-mail already has a password account here. Sign in with your password.",
  accounts_unreachable: "The account service could not be reached. Try again later.",
  accounts_bad_answer: "The account service sent an unexpected answer. Try again later.",
  account_failed: "Sign-in with your account failed. Try again.",
};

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
  // Second steps this account can use (from /api/auth/login): "totp", "passkey", "recovery".
  const [methods, setMethods] = useState<string[]>([]);
  // "Sign in with a P2P-AI account" (ADR-030 A3): shown only when the server has it set up.
  const [account, setAccount] = useState<{ enabled: boolean; host: string | null }>({ enabled: false, host: null });
  useEffect(() => {
    api<{ enabled: boolean; host: string | null }>("/api/auth/account").then(setAccount).catch(() => undefined);
    const c = new URLSearchParams(window.location.search).get("account_error");
    if (c) setError(ACCOUNT_ERRORS[c] ?? ACCOUNT_ERRORS.account_failed);
  }, []);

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
      const r = await api<{ csrf?: string; mfaRequired?: boolean; challenge?: string; methods?: string[] }>(mode === "login" ? "/api/auth/login" : "/api/auth/register", { method: "POST", body: mode === "login" ? { email, password } : { email, name, password } });
      if (r.mfaRequired && r.challenge) {
        // SECURITY: the challenge only lives in component state (not storage) and expires on the server in 5 minutes.
        setChallenge(r.challenge); setMethods(r.methods ?? []); setPassword(""); return;
      }
      setCsrf(r.csrf ?? "");
      // A new account starts on the Getting started page (R-031); a returning user goes straight to the chat.
      router.replace(mode === "register" ? "/app/welcome" : "/app");
    } catch (err) { setError(err instanceof Error ? err.message : "Failed"); } finally { setBusy(false); }
  }

  // Sign-in step 2 with a passkey: options for this sign-in, the browser asks for the passkey, the server checks it.
  async function signInWithPasskey() {
    setBusy(true); setError("");
    try {
      const o = await api<Parameters<typeof getPasskey>[0]>("/api/auth/mfa/passkey-options", { method: "POST", body: { challenge } });
      const passkey = await getPasskey(o);
      const r = await api<{ csrf: string }>("/api/auth/mfa/verify", { method: "POST", body: { challenge, passkey } });
      setCsrf(r.csrf);
      router.replace("/app");
    } catch (err) {
      // A cancelled browser prompt is a DOMException; show one plain sentence, never browser internals.
      setError(err instanceof DOMException ? "The passkey was not used. Try again or enter a code." : err instanceof Error ? err.message : "Failed");
    } finally { setBusy(false); }
  }

  return (
    <div className="grid min-h-screen place-items-center p-4">
      <Card className="w-full max-w-sm" title={challenge ? "Two-factor authentication" : mode === "login" ? "Sign in" : "Create an account"}>
        {challenge ? (
          <form onSubmit={submit} className="space-y-3">
            {methods.includes("passkey") && passkeysSupported() ? (
              <Button type="button" disabled={busy} className="w-full" onClick={() => void signInWithPasskey()} data-testid="use-passkey">Use a passkey</Button>
            ) : null}
            <Field label="Code" hint={methods.includes("totp") ? "The 6-digit code from your authenticator app, or one of your recovery codes." : "One of your recovery codes."}>
              <Input value={code} onChange={(e) => setCode(e.target.value)} required maxLength={32} autoComplete="one-time-code" inputMode="text" autoFocus />
            </Field>
            <ErrorText>{error}</ErrorText>
            <Button type="submit" disabled={busy} className="w-full">Verify</Button>
            <button type="button" className="text-xs text-indigo-300 hover:underline" onClick={() => { setChallenge(""); setCode(""); setMethods([]); setError(""); }}>Start over</button>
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
        {account.enabled && mode === "login" && (
          // A plain link: the server answers with a redirect to the account service (a top-level navigation, so its
          // sign-in page and passkeys work as usual).
          <a href="/api/auth/account/start" className="mt-3 block w-full rounded border border-indigo-400/40 px-3 py-2 text-center text-sm text-indigo-200 hover:bg-indigo-500/10">
            Sign in with a P2P-AI account{account.host ? ` (${account.host})` : ""}
          </a>
        )}
        <button type="button" className="mt-3 text-xs text-indigo-300 hover:underline" onClick={() => { setMode(mode === "login" ? "register" : "login"); setError(""); }}>
          {mode === "login" ? "New here? Create an account" : "Have an account? Sign in"}
        </button>
        </>)}
      </Card>
    </div>
  );
}
