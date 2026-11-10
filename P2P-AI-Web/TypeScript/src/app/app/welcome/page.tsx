"use client";
// Getting started (R-031): a guided list of first steps for a new account, with live progress from GET /api/onboarding.
// New registrations land here (src/app/login/page.tsx). Admins also get the operator checklist for a new deployment.
// Docs: docs/features/onboarding.md.
//
// Trust boundary: renders only the caller's own step booleans from the server; nothing user-controlled is rendered as
// HTML (React escapes text, CWE-79). Links are fixed in-app paths. No inline scripts (nonce CSP,
// docs/features/content-security-policy.md).
import Link from "next/link";
import { Check, Circle } from "lucide-react";
import { useApi } from "@/lib/client";
import { useMe } from "@/components/session";
import { Card, ErrorText } from "@/components/ui";

type StepId = "chat" | "project" | "apiKey" | "mfa" | "machine";
type Step = { id: StepId; done: boolean; available: boolean; optional: boolean };
type State = { steps: Step[]; done: number; total: number };

/** Text and links for each step id; the server only says which steps are done. */
const COPY: Record<StepId, { title: string; body: string; links: { href: string; label: string }[]; unavailable?: string }> = {
  chat: {
    title: "Ask the network something",
    body: "Pick a model and send a first message. The answer is computed by machines that people contribute to the network.",
    links: [{ href: "/app", label: "Open chat" }],
  },
  project: {
    title: "Make a project with instructions",
    body: "A project's instructions are sent ahead of every message in it: in the web chat, and from the API when you add the X-P2P-Project header.",
    links: [{ href: "/app/projects", label: "Projects" }],
  },
  apiKey: {
    title: "Create an API key",
    body: "Use the network from code and tools that speak the OpenAI or Ollama API. The key is shown once, so store it in a password manager or secrets store.",
    links: [{ href: "/app/keys", label: "API keys" }],
  },
  mfa: {
    title: "Turn on two-factor sign-in",
    body: "After your password, sign-in also asks for a code from an authenticator app, so a leaked password alone cannot open your account.",
    links: [{ href: "/app/security", label: "Security" }],
    unavailable: "This server has no data key yet, so two-factor sign-in cannot be turned on. Ask the operator to set WEB_DATA_KEY.",
  },
  machine: {
    title: "Contribute a machine (optional)",
    body: "Share spare GPU or CPU time with the network. Read what runs on your machine and how it is protected first.",
    links: [{ href: "/support", label: "How to support the network" }, { href: "/app/join", label: "Join the network" }],
  },
};

/** Fixed operator steps for a new deployment (admins only). Each links to the page that does it. */
const ADMIN_STEPS: { text: string; href?: string; label?: string }[] = [
  { text: "Turn on two-factor sign-in for every admin, then set MFA_REQUIRE_ADMIN=true and restart the web app.", href: "/app/security", label: "Security" },
  { text: "Set monthly token caps and roles for users.", href: "/app/admin/users", label: "Users & caps" },
  { text: "Approve machines before they get work, and check which models they serve.", href: "/app/admin/peers", label: "Peers & models" },
  { text: "Check that the gateway is reachable and nodes are online.", href: "/app/admin/gateway", label: "Gateway" },
  { text: "Work through the production checklist in DEPLOYMENT.md (TLS, secrets manager, backups, monitoring)." },
];

export default function WelcomePage() {
  const { me } = useMe();
  const state = useApi<State>("/api/onboarding");
  const s = state.data;
  const pct = s && s.total ? Math.round((s.done / s.total) * 100) : 0;

  return (
    <div className="mx-auto max-w-3xl space-y-4 p-4 sm:p-6">
      <div>
        <h1 className="text-2xl font-semibold">Getting started</h1>
        <p className="break-words text-sm text-slate-400">Welcome, {me.user.name}. These steps take a few minutes and cover what most people need.</p>
      </div>
      <ErrorText>{state.error}</ErrorText>
      {s && (
        <Card>
          <div className="mb-2 flex justify-between text-sm"><span>Your progress</span><span data-testid="onboarding-progress">{s.done} of {s.total} done</span></div>
          <div className="h-2 overflow-hidden rounded bg-white/10" role="progressbar" aria-label="Getting started progress" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
            <div className="h-full bg-emerald-400" style={{ width: `${pct}%` }} />
          </div>
        </Card>
      )}
      <ol className="space-y-3" aria-label="First steps">
        {(s?.steps ?? []).map((step) => {
          const c = COPY[step.id];
          return (
            <li key={step.id} data-testid={`step-${step.id}`} data-done={step.done ? "true" : "false"} className="rounded-xl border border-white/10 bg-white/[0.03] p-4">
              <div className="flex items-start gap-3">
                <span aria-hidden className={`mt-0.5 ${step.done ? "text-emerald-300" : "text-slate-500"}`}>{step.done ? <Check size={18} /> : <Circle size={18} />}</span>
                <div className="min-w-0 flex-1 space-y-1 break-words">
                  <h2 className="font-medium">
                    {c.title} <span className="sr-only">{step.done ? "(done)" : "(to do)"}</span>
                    {step.done && <span className="ml-2 text-xs text-emerald-300">Done</span>}
                  </h2>
                  <p className="text-sm text-slate-400">{step.available ? c.body : c.unavailable}</p>
                  {step.available && (
                    <div className="flex flex-wrap gap-3 pt-1 text-sm">
                      {c.links.map((l) => <Link key={l.href} href={l.href} className="text-indigo-300 underline hover:text-indigo-200">{l.label}</Link>)}
                    </div>
                  )}
                </div>
              </div>
            </li>
          );
        })}
      </ol>
      {me.user.role === "admin" && (
        <Card title="Running this network (admins)">
          <ol className="list-decimal space-y-2 break-words pl-5 text-sm text-slate-300" data-testid="admin-steps">
            {ADMIN_STEPS.map((a) => (
              <li key={a.text}>{a.text} {a.href && <Link href={a.href} className="text-indigo-300 underline">{a.label}</Link>}</li>
            ))}
          </ol>
        </Card>
      )}
    </div>
  );
}
