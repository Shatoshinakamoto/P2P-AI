"use client";
// Admin: users, per-user caps (blank = default), global default caps and token weighting, audit log.
import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, useApi, fmt } from "@/lib/client";
import { useMe } from "@/components/session";
import { Badge, Button, Card, ErrorText, Field, Input } from "@/components/ui";
import type { LimitsView } from "@/lib/types";

type U = { id: string; email: string; name: string; role: "admin" | "user"; disabled: number; limits: LimitsView; mfa: boolean };
const settingLabels: Record<string, string> = {
  default_monthly_token_cap: "Default monthly token cap (0 = unlimited)",
  default_daily_request_cap: "Default daily request cap (0 = unlimited)",
  default_max_concurrent: "Default concurrent requests (0 = unlimited)",
  completion_weight: "Completion token weight (cost multiplier)",
  rate_limit_per_min: "Rate limit (requests per window)",
};

export default function UsersPage() {
  const { me } = useMe();
  const router = useRouter();
  useEffect(() => { if (me.user.role !== "admin") router.replace("/app"); }, [me, router]);
  const users = useApi<{ users: U[] }>("/api/users");
  const settings = useApi<{ settings: Record<string, string> }>("/api/settings");
  const audit = useApi<{ entries: { id: string; actor: string | null; action: string; detail: string; created_at: number }[] }>("/api/admin/audit");
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  if (me.user.role !== "admin") return null;

  const patch = async (id: string, body: unknown) => {
    setError("");
    try { await api(`/api/users/${id}`, { method: "PATCH", body }); await users.reload(); } catch (e) { setError(e instanceof Error ? e.message : "Failed"); }
  };

  return (
    <div className="mx-auto max-w-5xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Users &amp; caps</h1>
      <ErrorText>{error}</ErrorText>
      <Card title="Default limits for regular users">
        <div className="grid gap-3 sm:grid-cols-2">
          {Object.entries(settingLabels).map(([k, label]) => (
            <Field key={k} label={label}><Input type="number" min={0} value={draft[k] ?? settings.data?.settings[k] ?? ""} onChange={(e) => setDraft({ ...draft, [k]: e.target.value })} /></Field>
          ))}
        </div>
        <Button className="mt-3" onClick={async () => { await api("/api/settings", { method: "PATCH", body: draft }); setDraft({}); await settings.reload(); }}>Save defaults</Button>
      </Card>
      <Card title="Users">
        <table className="w-full text-sm">
          <thead className="text-left text-xs text-slate-400"><tr><th>User</th><th>Role</th><th>Monthly used / cap</th><th>Override cap</th><th /></tr></thead>
          <tbody>
            {(users.data?.users ?? []).map((u) => (
              <tr key={u.id} className="border-t border-white/5">
                <td className="py-2">{u.name} {u.mfa ? <Badge tone="green">2FA</Badge> : null}<div className="text-xs text-slate-500">{u.email}</div></td>
                <td><select aria-label={`Role for ${u.email}`} value={u.role} onChange={(e) => void patch(u.id, { role: e.target.value })} className="rounded border border-white/10 bg-black/40 px-1 py-0.5"><option>user</option><option>admin</option></select></td>
                <td>{fmt(u.limits.monthlyTokensUsed)} / {u.limits.monthlyTokenCap === null ? "∞" : fmt(u.limits.monthlyTokenCap)}</td>
                <td><input aria-label={`Token cap for ${u.email}`} type="number" min={0} placeholder="default" className="w-28 rounded border border-white/10 bg-black/40 px-1 py-0.5"
                  onBlur={(e) => { if (e.target.value !== "") void patch(u.id, { monthlyTokenCap: Number(e.target.value) }); }} /></td>
                <td className="text-right">{u.disabled ? <Badge tone="red">disabled</Badge> : null}{" "}
                  {u.mfa && u.id !== me.user.id ? <Button variant="ghost" onClick={() => { if (window.confirm(`Remove two-factor authentication for ${u.email}? They will be signed out and must set it up again.`)) void patch(u.id, { resetMfa: true }); }}>Reset 2FA</Button> : null}{" "}
                  <Button variant="ghost" onClick={() => void patch(u.id, { disabled: !u.disabled })}>{u.disabled ? "Enable" : "Disable"}</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <Card title="Audit log">
        <ul className="max-h-64 space-y-1 overflow-auto text-xs text-slate-400">
          {(audit.data?.entries ?? []).map((a) => <li key={a.id}>{new Date(a.created_at).toLocaleString()} · <b>{a.action}</b> {a.detail.slice(0, 120)}</li>)}
        </ul>
      </Card>
    </div>
  );
}
