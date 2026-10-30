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

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError("");
    try {
      const r = await api<{ csrf: string }>(mode === "login" ? "/api/auth/login" : "/api/auth/register", { method: "POST", body: mode === "login" ? { email, password } : { email, name, password } });
      setCsrf(r.csrf);
      router.replace("/app");
    } catch (err) { setError(err instanceof Error ? err.message : "Failed"); } finally { setBusy(false); }
  }

  return (
    <div className="grid min-h-screen place-items-center p-4">
      <Card className="w-full max-w-sm" title={mode === "login" ? "Sign in" : "Create an account"}>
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
      </Card>
    </div>
  );
}
