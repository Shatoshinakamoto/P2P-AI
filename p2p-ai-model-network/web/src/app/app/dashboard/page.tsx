import Link from "next/link";
import { redirect } from "next/navigation";
import { Activity, ArrowRight, Boxes, Clock, Cpu, Gauge, MessageSquare, Network, Server, Zap, Users, Users2, type LucideIcon } from "lucide-react";
import { getCurrentUser } from "@/lib/auth";
import { getModelViews, getOverview } from "@/lib/queries";
import { AutoRefresh, Badge, Card, EmptyState, ProgressBar, StatusBadge } from "@/components/ui";

export const dynamic = "force-dynamic";

function ago(iso: string) {
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.round(s / 60)}m ago`;
  if (s < 86400) return `${Math.round(s / 3600)}h ago`;
  return `${Math.round(s / 86400)}d ago`;
}

const DOT: Record<string, string> = {
  violet: "bg-violet-500",
  indigo: "bg-indigo-500",
  emerald: "bg-emerald-500",
  amber: "bg-amber-500",
  sky: "bg-sky-500",
  rose: "bg-rose-500",
  slate: "bg-slate-500",
};

function Stat({ label, value, sub, icon: Icon, accent }: { label: string; value: string; sub: string; icon: LucideIcon; accent: string }) {
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <p className="text-sm font-medium text-slate-500">{label}</p>
        <div className={`grid h-8 w-8 place-items-center rounded-lg ${accent}`}>
          <Icon className="h-4 w-4" />
        </div>
      </div>
      <p className="mt-3 text-2xl font-semibold tracking-tight text-slate-900">{value}</p>
      <p className="mt-1 text-xs text-slate-500">{sub}</p>
    </Card>
  );
}

const JOB_TONE = { completed: "emerald", failed: "rose", running: "indigo", queued: "slate" } as const;

export default async function DashboardPage() {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  const data = await getOverview(user);
  const { network: n, usage: u, recentJobs } = data;
  const isAdmin = user.role === "admin";

  if (!isAdmin) {
    // Regular user dashboard - show personal usage and available models
    const models = (await getModelViews()).filter((m) => m.availablePeers > 0);
    return (
      <div className="space-y-6 p-6 md:p-8">
        <AutoRefresh />
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-sm text-slate-500">Welcome back</p>
            <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{user.name.split(" ")[0]}, the network is {n.onlinePeers > 0 ? "live" : "quiet"}</h1>
          </div>
          <Link href="/chat" className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-3.5 py-2 text-sm font-medium text-white shadow-sm hover:bg-indigo-500">
            <MessageSquare className="h-4 w-4" /> New chat
          </button>
        </header>

        {/* Usage Stats */}
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <Stat label="Monthly Requests" value={String(u.requestsCount || 0)} sub="This month" icon={Activity} accent="bg-indigo-50 text-indigo-600" />
          <Stat label="Monthly Tokens" value={u.tokens24h.toLocaleString()} sub="Tokens processed" icon={Zap} accent="bg-amber-50 text-amber-600" />
          <Stat label="Avg Speed" value={`${u.avgTps} tok/s`} sub="Across distributed mesh" icon={Gauge} accent="bg-emerald-50 text-emerald-600" />
          <Stat label="Conversations" value={String(u.conversations)} sub="Saved to your account" icon={MessageSquare} accent="bg-sky-50 text-sky-600" />
        </div>

        {/* Models */}
        <div className="grid gap-4 xl:grid-cols-3">
          <Card className="p-5 xl:col-span-2">
            <div className="mb-4 flex items-center justify-between">
              <div>
                <h2 className="text-sm font-semibold text-slate-900">Available Models</h2>
                <p className="text-xs text-slate-500">{models.length} models available on the network</p>
              </div>
            </div>
            {models.length === 0 ? (
              <EmptyState icon={<Boxes className="h-5 w-5" />} title="No models available" description="No models are currently loaded on any peers. Check back later." />
            ) : (
              <div className="grid gap-3 sm:grid-cols-2">
                {models.slice(0, 6).map((m) => (
                  <Link key={m.id} href={`/chat?model=${encodeURIComponent(m.tag)}`} className="group rounded-xl border border-slate-200 p-4 transition hover:border-indigo-300 hover:shadow-sm">
                    <div className="flex items-center justify-between">
                      <p className="text-sm font-medium text-slate-900">{m.name}</p>
                      <Badge tone="emerald">{m.availablePeers} peers</Badge>
                    </div>
                    <p className="mt-1 font-mono text-xs text-slate-500">{m.tag}</p>
                    <p className="mt-2 line-clamp-2 text-xs text-slate-500">{m.description}</p>
                  </Link>
                ))}
              </div>
            )}
          </Card>

          {/* Recent Jobs */}
          <Card className="p-5">
            <h2 className="text-sm font-semibold text-slate-900">Recent Activity</h2>
            <p className="text-xs text-slate-500">Your latest distributed requests</p>
            <div className="mt-4 space-y-3">
              {recentJobs.length === 0 ? (
                <p className="text-sm text-slate-500">No requests yet. Send your first prompt to see sharding in action.</p>
              ) : (
                recentJobs.map((j) => (
                  <div key={j.id} className="flex items-center gap-3 text-sm">
                    <span className={`h-2 w-2 shrink-0 rounded-full ${j.status === "failed" ? "bg-rose-500" : "bg-emerald-500"}`} />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium text-slate-800">{j.model}</p>
                      <p className="text-xs text-slate-500">{j.shardCount} shards · {j.clustersUsed} clusters · {ago(j.createdAt)}</p>
                    </div>
                    <span className="text-xs text-slate-500">{j.tokensOut ? `${j.tokensOut} tok` : j.status}</span>
                  </div>
                ))
              )}
            </div>
          </Card>
        </div>
      </div>
    );
  }

  // Admin dashboard
  const attention = data.peers.filter((p) => p.status === "offline" || p.status === "degraded" || p.status === "maintenance" || (!p.clusterId && p.adminStatus === "active"));

  return (
    <div className="space-y-6 p-6 md:p-8">
      <AutoRefresh />
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-slate-500">Network operations</p>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">Overview</h1>
        </div>
        <div className="flex items-center gap-2 text-xs text-slate-500">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-1 font-medium text-emerald-700 ring-1 ring-emerald-200">
            <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-500" /> Live · refreshes every 15s
          </span>
        </div>
      </header>

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Stat label="Peers online" value={`${n.onlinePeers}/${n.totalPeers}`} sub={`${n.gpuPeers} GPU · ${n.cpuPeers} CPU serving`} icon={Server} accent="bg-indigo-50 text-indigo-600" />
        <Stat label="Pooled VRAM" value={`${n.totalVramGb} GB`} sub={`${n.totalRamGb} GB system RAM online`} icon={Cpu} accent="bg-violet-50 text-violet-600" />
        <Stat label="Models online" value={`${n.modelsOnline}/${n.totalModels}`} sub="Catalog entries with a ready peer" icon={Boxes} accent="bg-emerald-50 text-emerald-600" />
        <Stat label="Requests (24h)" value={String(u.jobs24h)} sub={`${u.tokens24h.toLocaleString()} tokens · ${u.avgTps} tok/s avg · ${u.failed24h} failed`} icon={Activity} accent="bg-amber-50 text-amber-600" />
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <Card className="p-5 xl:col-span-2">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">Cluster capacity</h2>
              <p className="text-xs text-slate-500">{n.clusters.length} clusters · {n.activeJobs} active jobs across the mesh</p>
            </div>
            <Link href="/clusters" className="text-sm font-medium text-indigo-600 hover:text-indigo-500">
              Manage
            </Link>
          </div>
          {n.clusters.length === 0 ? (
            <EmptyState icon={<Network className="h-5 w-5" />} title="No clusters yet" description="Create a cluster to group peers by hardware." />
          ) : (
            <div className="space-y-4">
              {n.clusters.map((c) => {
                const pct = c.maxPeers ? (c.onlineCount / c.maxPeers) * 100 : 0;
                return (
                  <div key={c.id} className="rounded-xl border border-slate-100 p-4">
                    <div className="flex flex-wrap items-center gap-3">
                      <span className={`h-2.5 w-2.5 rounded-full ${DOT[c.color] ?? "bg-indigo-500"}`} />
                      <p className="text-sm font-semibold text-slate-900">{c.name}</p>
                      <Badge tone={c.kind === "cpu" ? "slate" : "indigo"}>{c.kind === "cpu" ? `≥ ${c.minRamGb} GB RAM` : `≥ ${c.minVramGb} GB VRAM`}</Badge>
                      <span className="ml-auto text-xs text-slate-500">{c.onlineCount} online · ~{Math.round(c.throughputTps)} tok/s</span>
                    </div>
                    <ProgressBar value={pct} tone={c.kind === "cpu" ? "violet" : "indigo"} className="mt-3" />
                    <p className="mt-2 text-xs text-slate-500">{c.memberCount}/{c.maxPeers} peers assigned · {c.totalVramGb} GB VRAM online</p>
                  </div>
                )}
              )}
            </div>
          )}
        </Card>

        <Card className="p-5">
          <h2 className="text-sm font-semibold text-slate-900">Needs attention</h2>
          <p className="text-xs text-slate-500">Offline, degraded, in maintenance, or unassigned peers</p>
          <div className="mt-4 space-y-3">
            {attention.length === 0 && <p className="rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-700">All peers healthy and placed in clusters.</p>}
            {attention.slice(0, 7).map((p) => (
              <div key={p.id} className="flex items-center gap-3">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium text-slate-800">{p.name}</p>
                  <p className="text-xs text-slate-500">{p.lastHeartbeatAt ? `last heartbeat ${ago(p.lastHeartbeatAt)}` : "never reported"} {!p.clusterId && p.adminStatus === "active" ? " · unassigned" : ""}</p>
                </div>
                <StatusBadge status={p.status} />
              </div>
            ))}
          </div>
        </Card>
      </div>

      <Card className="overflow-hidden">
        <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">Recent inference jobs</h2>
            <p className="text-xs text-slate-500">Every distributed request, with shard and cluster fan-out</p>
          </div>
          <Clock className="h-4 w-4 text-slate-400" />
        </div>
        {recentJobs.length === 0 ? (
          <div className="p-5"><EmptyState icon={<Zap className="h-5 w-5" />} title="No jobs yet" description="Send a prompt from the chat to see jobs appear here." /></div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="bg-slate-50 text-xs uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-5 py-2.5 font-medium">Model</th>
                  <th className="px-5 py-2.5 font-medium">User</th>
                  <th className="px-5 py-2.5 font-medium">Status</th>
                  <th className="px-5 py-2.5 font-medium">Fan-out</th>
                  <th className="px-5 py-2.5 font-medium">Tokens</th>
                  <th className="px-5 py-2.5 font-medium">When</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {recentJobs.map((j) => (
                  <tr key={j.id} className="hover:bg-slate-50/60">
                    <td className="px-5 py-3 font-mono text-xs text-slate-800">{j.model}</td>
                    <td className="px-5 py-3 text-slate-600">{j.userName}</td>
                    <td className="px-5 py-3"><Badge tone={JOB_TONE[j.status]}>{j.status}</Badge></td>
                    <td className="px-5 py-3 text-slate-600">{j.shardCount} shards · {j.clustersUsed} clusters · {j.peersUsed} peers</td>
                    <td className="px-5 py-3 text-slate-600">{j.tokensOut || "—"}</td>
                    <td className="px-5 py-3 text-slate-500">{ago(j.createdAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
