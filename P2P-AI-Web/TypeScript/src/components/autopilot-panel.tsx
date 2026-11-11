"use client";
// Autopilot panels for the Experimental page (ADR-022, slice X4): the start form with acceptance checks, and the
// mission detail (progress, task board, check results, approvals, dossier).
//
// Trust boundary: everything shown here that came from a model, a project or a check runner (task titles, check output,
// the arguments of a waiting write) is untrusted and is rendered as TEXT by React (no dangerouslySetInnerHTML, CWE-79).
// The gateway enforces roles, caps, exec policy and the kill switch; this file only sends the owner's choices through the
// allow-listed /api/experimental proxy and shows what the gateway reports.
// Security: a write by the mission's agent run is shown with its exact arguments and approved against their SHA-256, so
// what is approved is what was shown (TOCTOU, CWE-367). Nothing is approved automatically.
import { useEffect, useState } from "react";
import { api } from "@/lib/client";
import { Badge, Button, Field, Input } from "@/components/ui";

const E = "/api/experimental";
const FRAMEWORKS = ["go", "pytest", "unittest", "npm", "cargo", "make"] as const;

type Check = { id: string; kind: "tests" | "command"; framework?: string; argv?: string[]; cwd?: string };
type CheckResult = { id: string; passed: boolean; exit_code: number; timed_out?: boolean; error?: string; stdout?: string; stderr?: string; evidence_sha256?: string; duration_ms: number; tests?: { passed: number; failed: number; skipped: number; total: number; failures?: string[] } };
type Task = { id: string; title: string; detail?: string; state: string };
export type ApMission = {
  id: string; state: string; reason: string; run_id?: string; waiting_approval?: boolean; tool_calls?: number; verifications?: number; escalations?: number; cycle_limit?: number; assist_model?: string; assist_calls?: number; auto_approve?: boolean; auto_approved?: number; auto_held?: number; environment?: string; other_environments?: string[];
  checks_passed?: number; checks_total?: number; tasks_done?: number; tasks_total?: number; has_dossier?: boolean;
  acceptance?: Check[]; tasks?: Task[]; checks?: CheckResult[];
};
type Approval = { id: string; tool: string; arguments: Record<string, unknown>; arguments_sha256: string; expires_at: number };

type Row = { id: string; kind: "tests" | "command"; framework: string; argv: string; cwd: string };
const blank = (n: number): Row => ({ id: `check${n}`, kind: "tests", framework: "go", argv: "", cwd: "" });

/** Start form: a goal, a model and 1 to 8 acceptance checks. The commands are argv words, never a shell line. */
export function AutopilotStart({ pid, models, onStart }: { pid: string; models: { tag: string; name: string }[]; onStart: (body: unknown) => void }) {
  const [goal, setGoal] = useState("");
  const [model, setModel] = useState("");
  const [assist, setAssist] = useState("");
  const [autoApprove, setAutoApprove] = useState(false);
  const [rows, setRows] = useState<Row[]>([blank(1)]);
  const patch = (i: number, p: Partial<Row>) => setRows(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  function submit() {
    const acceptance: Check[] = rows.map((r) => ({
      id: r.id, kind: r.kind,
      ...(r.kind === "tests" ? { framework: r.framework } : { argv: r.argv.trim().split(/\s+/).filter(Boolean) }),
      ...(r.cwd.trim() ? { cwd: r.cwd.trim() } : {}),
    }));
    onStart({ project_id: pid, kind: "autopilot", goal, model, acceptance, ...(assist ? { assist_model: assist } : {}), ...(autoApprove ? { auto_approve: true } : {}) });
  }
  return (
    <form className="space-y-2" data-testid="ap-start" onSubmit={(e) => { e.preventDefault(); submit(); }}>
      <Field label="Goal" hint="What should the finished project do? Autopilot works until your checks pass."><Input value={goal} onChange={(e) => setGoal(e.target.value)} minLength={3} maxLength={1000} required /></Field>
      <fieldset className="space-y-2">
        <legend className="text-sm text-slate-300">Acceptance checks (the mission is done only when all pass)</legend>
        {rows.map((r, i) => (
          <div key={i} className="grid gap-2 rounded-lg border border-white/10 p-2 sm:grid-cols-5">
            <Input aria-label="Check id" value={r.id} onChange={(e) => patch(i, { id: e.target.value })} pattern="[a-z0-9][a-z0-9_-]{0,31}" required />
            <select aria-label="Check kind" value={r.kind} onChange={(e) => patch(i, { kind: e.target.value as Row["kind"] })} className="rounded-lg border border-white/10 bg-black/30 px-2 py-2 text-sm">
              <option value="tests">run tests</option><option value="command">run a command</option>
            </select>
            {r.kind === "tests"
              ? <select aria-label="Test framework" value={r.framework} onChange={(e) => patch(i, { framework: e.target.value })} className="rounded-lg border border-white/10 bg-black/30 px-2 py-2 text-sm">{FRAMEWORKS.map((f) => <option key={f} value={f}>{f}</option>)}</select>
              : <Input aria-label="Command words" placeholder="python3 -m ruff check ." value={r.argv} onChange={(e) => patch(i, { argv: e.target.value })} required />}
            <Input aria-label="Folder" placeholder="folder (optional)" value={r.cwd} onChange={(e) => patch(i, { cwd: e.target.value })} />
            <Button type="button" variant="ghost" disabled={rows.length === 1} onClick={() => setRows(rows.filter((_, j) => j !== i))}>Remove</Button>
          </div>
        ))}
        <p className="text-xs text-slate-500">A command is words separated by spaces and runs without a shell, in the gateway&apos;s sandbox on a node that holds a copy of the project.</p>
        {rows.length < 8 && <Button type="button" variant="ghost" onClick={() => setRows([...rows, blank(rows.length + 1)])}>Add a check</Button>}
      </fieldset>
      <div className="grid gap-2 sm:grid-cols-3">
        <Field label="Model"><select value={model} onChange={(e) => setModel(e.target.value)} required className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm"><option value="">Choose</option>{models.map((m) => <option key={m.tag} value={m.tag}>{m.name}</option>)}</select></Field>
        {/* EXPERIMENTAL: the gateway accepts only models on its GATEWAY_AUTOPILOT_ASSIST_MODELS allow-list. */}
        <Field label="Assist model (optional, experimental)" hint="Plans every cycle and takes over the edits after the first retry. A cloud model (for example an Ollama cloud model) receives file names, failing test output and the files it reads."><select aria-label="Assist model" value={assist} onChange={(e) => setAssist(e.target.value)} className="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm"><option value="">None</option>{models.map((m) => <option key={m.tag} value={m.tag}>{m.name}</option>)}</select></Field>
        {/* EXPERIMENTAL Auto-approve: the gateway refuses it unless GATEWAY_AUTOPILOT_AUTO_APPROVE is on. */}
        <label className="flex items-start gap-2 text-sm sm:col-span-3">
          <input type="checkbox" aria-label="Auto-approve" checked={autoApprove} onChange={(e) => setAutoApprove(e.target.checked)} className="mt-1" />
          <span><strong>Auto-approve</strong> (experimental): every file write and command of this mission is approved automatically, without you. Use it only for throw-away or fully trusted projects; each auto-approved call is listed in the mission log.</span>
        </label>
        <div className="flex items-end"><Button type="submit">Start Autopilot</Button></div>
      </div>
    </form>
  );
}

const taskTone = (s: string) => (s === "done" ? "green" : s === "working" ? "indigo" : s === "failed" ? "red" : "slate") as "green" | "indigo" | "red" | "slate";

/** Progress, task board, check results, waiting approvals and the dossier of one Autopilot mission. */
export function AutopilotDetail({ summary, onChanged }: { summary: ApMission; onChanged: () => void }) {
  const [d, setD] = useState<ApMission | null>(null);
  const [approval, setApproval] = useState<Approval | null>(null);
  const [dossier, setDossier] = useState("");
  const [err, setErr] = useState("");

  useEffect(() => {
    let live = true;
    const pull = async () => { try { const r = await api<ApMission>(`${E}/missions/${summary.id}`); if (live) setD(r); } catch { /* the list shows errors */ } };
    void pull();
    const t = setInterval(pull, 5000);
    return () => { live = false; clearInterval(t); };
  }, [summary.id, summary.verifications, summary.state]);

  const runId = summary.waiting_approval ? summary.run_id : undefined;
  useEffect(() => {
    if (!runId) { setApproval(null); return; }
    let live = true;
    const pull = async () => { try { const r = await api<{ data: Approval[] }>(`${E}/runs/${runId}/approvals`); if (live) setApproval(r.data[0] ?? null); } catch { /* may have just been decided */ } };
    void pull();
    const t = setInterval(pull, 4000);
    return () => { live = false; clearInterval(t); };
  }, [runId]);

  async function decide(decision: "approve" | "reject") {
    if (!approval || !runId) return;
    setErr("");
    try {
      await api(`${E}/runs/${runId}/approvals`, { method: "POST", body: { approval_id: approval.id, decision, ...(decision === "approve" ? { arguments_sha256: approval.arguments_sha256 } : {}) } });
      setApproval(null); onChanged();
    } catch (e) { setErr(e instanceof Error ? e.message : "Failed"); }
  }
  async function loadDossier() {
    setErr("");
    try { setDossier(JSON.stringify((await api<{ dossier: unknown }>(`${E}/missions/${summary.id}/dossier`)).dossier, null, 2)); } catch (e) { setErr(e instanceof Error ? e.message : "Failed"); }
  }

  const m = d ?? summary;
  return (
    <div className="mt-3 space-y-3" data-testid="ap-detail">
      <div className="grid gap-2 text-sm sm:grid-cols-4">
        <div>Checks <strong>{m.checks_passed ?? 0}/{m.checks_total ?? m.acceptance?.length ?? 0}</strong> passing</div>
        <div>Tasks <strong>{m.tasks_done ?? 0}/{m.tasks_total ?? 0}</strong> done</div>
        <div>Tool calls <strong>{m.tool_calls ?? 0}</strong></div>
        <div>Verifications <strong>{m.verifications ?? 0}</strong></div>
        {m.auto_approve && <div>Auto-approve <strong>on</strong> ({m.auto_approved ?? 0} approved{(m.auto_held ?? 0) > 0 ? `, ${m.auto_held} left for you: protected file or possible secret` : ""})</div>}
        {m.environment && <div>Tested on <strong>{m.environment}</strong>{(m.other_environments?.length ?? 0) > 0 ? ` (not tested on: ${m.other_environments!.join("; ")})` : " (the only environment available)"}</div>}
        {m.assist_model && <div>Assist model <strong>{m.assist_model}</strong> ({m.assist_calls ?? 0} plans)</div>}
        {(m.escalations ?? 0) > 0 && <div>Fail-safe retries <strong>{m.escalations}</strong></div>}
      </div>
      {err && <p role="alert" className="text-sm text-red-300">{err}</p>}
      {summary.waiting_approval && (
        <div role="status" className="rounded-lg border border-amber-400/30 bg-amber-500/10 p-3 text-sm" data-testid="ap-approval">
          <p className="font-medium text-amber-200">A change waits for your approval</p>
          {approval ? (
            <>
              <p className="mt-1 text-slate-300">Tool <code>{approval.tool}</code>. Approve only what you can read here; the approval is bound to these exact arguments.</p>
              <pre className="mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-black/30 p-2 text-xs">{JSON.stringify(approval.arguments, null, 2).slice(0, 6000)}</pre>
              <div className="mt-2 flex gap-2"><Button onClick={() => void decide("approve")}>Approve</Button><Button variant="danger" onClick={() => void decide("reject")}>Reject</Button></div>
            </>
          ) : <p className="mt-1 text-slate-400">Loading the pending change…</p>}
        </div>
      )}
      {(m.tasks?.length ?? 0) > 0 && (
        <ul className="space-y-1" data-testid="ap-tasks">
          {m.tasks!.map((t) => <li key={t.id} className="flex items-start gap-2 text-sm"><Badge tone={taskTone(t.state)}>{t.state}</Badge><span>{t.title}{t.detail ? <span className="text-slate-500"> - {t.detail}</span> : null}</span></li>)}
        </ul>
      )}
      {(m.checks?.length ?? 0) > 0 && (
        <div className="space-y-1" data-testid="ap-checks">
          {m.checks!.map((c) => (
            <details key={c.id} className="rounded-lg border border-white/10 p-2 text-sm">
              <summary className="cursor-pointer"><Badge tone={c.passed ? "green" : "red"}>{c.passed ? "pass" : "fail"}</Badge> {c.id} <span className="text-xs text-slate-500">{c.tests ? `${c.tests.passed}/${c.tests.total} tests pass · ` : ""}exit {c.exit_code}{c.timed_out ? " (timed out)" : ""}{c.error ? ` (${c.error})` : ""} · {c.duration_ms} ms</span></summary>
              {c.tests && c.tests.failed > 0 && <p className="mt-1 text-xs text-red-300">Failing: {(c.tests.failures ?? []).join(", ") || `${c.tests.failed} test(s)`}</p>}
              <p className="mt-1 text-xs text-slate-500">Output is reported by the runner node and shown as text. SHA-256 {c.evidence_sha256?.slice(0, 16)}…</p>
              <pre className="mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-black/30 p-2 text-xs">{(c.stderr ?? "") + (c.stdout ?? "")}</pre>
            </details>
          ))}
        </div>
      )}
      {summary.has_dossier && (
        <div>
          <Button variant="ghost" onClick={() => void loadDossier()}>Show completion dossier</Button>
          {dossier && <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded bg-black/30 p-2 text-xs" data-testid="ap-dossier">{dossier}</pre>}
        </div>
      )}
    </div>
  );
}
