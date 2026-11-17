"use client";
import { useUsage } from "@/components/usage-hook";
import { Bar, Card, Columns } from "@/components/ui";
import { fmt } from "@/lib/client";
import { useMe } from "@/components/session";

export default function UsagePage() {
  const { me } = useMe();
  const { data } = useUsage();
  const l = data?.limits ?? me.limits;
  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Usage</h1>
      <p className="text-sm text-slate-400">Usage is metered in standard LLM tokens (prompt + completion, as reported by the model), not wall-clock time.</p>
      <Card title="Your limits">
        <div className="space-y-3">
          <Bar value={l.monthlyTokensUsed} max={l.monthlyTokenCap} label={`Monthly tokens: ${fmt(l.monthlyTokensUsed)}${l.monthlyTokenCap ? ` / ${fmt(l.monthlyTokenCap)}` : ""}`} />
          <Bar value={l.dailyRequestsUsed} max={l.dailyRequestCap} label={`Requests today: ${fmt(l.dailyRequestsUsed)}${l.dailyRequestCap ? ` / ${fmt(l.dailyRequestCap)}` : ""}`} />
          <p className="text-xs text-slate-500">Concurrent requests: {l.maxConcurrent ?? "unlimited"}</p>
        </div>
      </Card>
      <Card title="Last 30 days">
        <div className="mb-3 grid grid-cols-3 gap-3 text-sm">
          <div>Requests<div className="text-xl font-semibold">{fmt(data?.totals.requests ?? 0)}</div></div>
          <div>Prompt tokens<div className="text-xl font-semibold">{fmt(data?.totals.prompt ?? 0)}</div></div>
          <div>Completion tokens<div className="text-xl font-semibold">{fmt(data?.totals.completion ?? 0)}</div></div>
        </div>
        <div className="flex h-24 items-end gap-1" aria-label="Daily tokens">
          {/* SECURITY: SVG attributes instead of style="height:…" so the CSP needs no style-src-attr exception (ASVS V14.4.3). */}
          <Columns values={(data?.daily ?? []).map((d) => d.weighted)} titles={(data?.daily ?? []).map((d) => `${d.day}: ${fmt(d.weighted)}`)} className="fill-indigo-400" />
        </div>
      </Card>
      <Card title="By model">
        <ul className="text-sm">{(data?.byModel ?? []).map((m) => <li key={m.model} className="flex justify-between"><span>{m.model}</span><span>{fmt(m.weighted)} tokens · {m.requests} req</span></li>)}</ul>
      </Card>
    </div>
  );
}
