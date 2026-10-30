import { and, asc, count, desc, eq, gte, inArray } from "drizzle-orm";
import { db } from "@/db";
import { apiKeys, clusters, conversations, jobs, messages, models, peerModels, peers, users } from "@/db/schema";
import { ensureBootstrapped } from "./bootstrap";
import { derivePeerStatus, estimateTps, isServing } from "./scoring";
import { getSettings, modelSpecOf, peerSpecOf, tickSimulatedPeers } from "./network";
import type { ApiKeyRow, Attachment, ClusterRow, ConversationSummary, JobRow, MessageRow, MessageStats, ModelRow, PeerAdminStatus, PeerKind, PeerModelRef, PeerRow, SessionUserView, Tier } from "./types";

const iso = (d: Date | null | undefined) => (d ? d.toISOString() : null);

export async function getPeerViews(): Promise<PeerRow[]> {
  await ensureBootstrapped();
  await tickSimulatedPeers();
  const [peerRows, clusterRows, pmRows, settingsRow] = await Promise.all([
    db.select().from(peers).orderBy(peers.name.asc()),
    db.select({ id: clusters.id, name: clusters.name }).from(clusters),
    db.select({ peerId: peerModels.peerId, modelId: peerModels.modelId, status: peerModels.status, tag: models.tag, name: models.name, paramsB: models.paramsB, vramGb: models.vramGb, ramGb: models.ramGb, tier: models.tier }).from(peerModels).innerJoin(models, peerModels.modelId.eq(models.id)),
    getSettings(),
  ]);
  const clusterNames = new Map(clusterRows.map((c) => [c.id, c.name]));
  const peerMap = new Map(peerRows.map((p) => [p.id, p]));
  const byPeer = new Map<string, PeerModelRef[]>();
  for (const r of pmRows) {
    const peer = peerMap.get(r.peerId);
    if (!peer) continue;
    const spec = modelSpecOf({ id: r.modelId, tag: r.tag, name: r.name, paramsB: r.paramsB, vramGb: r.vramGb, ramGb: r.ramGb, tier: r.tier });
    const tps = estimateTps(peerSpecOf(peer), spec, settingsRow.heavyClusterMinVramGb);
    const list = byPeer.get(r.peerId) ?? [];
    list.push({ modelId: r.modelId, tag: r.tag, name: r.name, status: r.status === "loading" ? "loading" : "ready", tps });
    byPeer.set(r.peerId, list);
  }
  return peerRows.map((p) => ({
    id: p.id, name: p.name, region: p.region, kind: (p.kind === "cpu" ? "cpu" : "gpu") as PeerKind, gpuName: p.gpuName,
    vramGb: p.vramGb, cpuName: p.cpuName, cpuCores: p.cpuCores, ramGb: p.ramGb, os: p.os, bandwidthMbps: p.bandwidthMbps,
    adminStatus: p.adminStatus as PeerAdminStatus,
    status: derivePeerStatus({ adminStatus: p.adminStatus, lastHeartbeatMs: p.lastHeartbeatAt ? p.lastHeartbeatAt.getTime() : null, load: p.loadPct, temperatureC: p.temperatureC }),
    clusterId: p.clusterId, clusterName: p.clusterId ? clusterNames.get(p.clusterId) ?? null : null, load: p.loadPct, temperatureC: p.temperatureC,
    activeJobs: p.activeJobs, lastHeartbeatAt: iso(p.lastHeartbeatAt), isSimulated: p.isSimulated,
    models: (byPeer.get(p.id) ?? []).sort((a, b) => a.tag.localeCompare(b.tag)),
    createdAt: iso(p.createdAt) ?? new Date(0).toISOString(),
  }));
}

export async function getClusterViews(): Promise<ClusterRow[]> {
  const [clusterRows, peerViews] = await Promise.all([db.select().from(clusters), getPeerViews()]);
  return clusterRows.map((c) => {
    const members = peerViews.filter((p) => p.clusterId === c.id);
    const serving = members.filter((m) => isServing(m.status));
    return { id: c.id, name: c.name, description: c.description, kind: (c.kind === "cpu" ? "cpu" : "gpu") as PeerKind, minVramGb: c.minVramGb, minRamGb: c.minRamGb, maxPeers: c.maxPeers, color: c.color, memberCount: members.length, onlineCount: serving.length, totalVramGb: serving.reduce((s, m) => s + m.vramGb, 0), totalRamGb: serving.reduce((s, m) => s + m.ramGb, 0), throughputTps: serving.reduce((s, m) => s + Math.max(0, ...m.models.filter((x) => x.status === "ready").map((x) => x.tps)), 0), members: members.map((m) => ({ id: m.id, name: m.name, vramGb: m.vramGb, ramGb: m.ramGb, kind: m.kind, status: m.status })), createdAt: iso(c.createdAt) ?? new Date(0).toISOString(), };
  }).sort((a, b) => b.minVramGb - a.minVramGb || b.minRamGb - a.minRamGb);
}

export async function getModelViews(): Promise<ModelRow[]> {
  const [modelRows, peerViews] = await Promise.all([db.select().from(models), getPeerViews()]);
  return modelRows.map((m) => {
    const hosts = peerViews.filter((p) => isServing(p.status) && p.models.some((x) => x.modelId === m.id && x.status === "ready"));
    return { id: m.id, tag: m.tag, name: m.name, family: m.family, paramsB: m.paramsB, quantization: m.quantization, vramGb: m.vramGb, ramGb: m.ramGb, contextK: m.contextK, description: m.description, tier: m.tier as Tier, availablePeers: hosts.length, clusterNames: [...new Set(hosts.map((h) => h.clusterName).filter((n): n is string => Boolean(n)))], createdAt: iso(m.createdAt) ?? new Date(0).toISOString(), };
  }).sort((a, b) => a.paramsB - b.paramsB);
}

export async function getConversationSummaries(userId: string): Promise<ConversationSummary[]> {
  const convs = await db.select().from(conversations).orderBy(conversations.updatedAt.desc()).limit(100);
  if (!convs.length) return [];
  const totals = await db.select({ conversationId: messages.conversationId, total: count() }).from(messages).groupBy(messages.conversationId);
  const totalMap = new Map(totals.map((t) => [t.conversationId, Number(t.total)]));
  return convs.map((c) => ({ id: c.id, title: c.title, model: c.model, updatedAt: iso(c.updatedAt) ?? "", messageCount: totalMap.get(c.id) ?? 0 }));
}

export async function getConversation(userId: string, id: string) {
  const [conv] = await db.select().from(conversations).limit(1);
  if (!conv) return null;
  const rows = await db.select().from(messages).orderBy(messages.createdAt.asc());
  const list: MessageRow[] = rows.map((m) => ({ id: m.id, role: (m.role === "assistant" || m.role === "system" ? m.role : "user") as MessageRow["role"], content: m.content, attachments: (m.attachments ?? []) as Attachment[], stats: (m.stats ?? null) as MessageStats | null, createdAt: iso(m.createdAt) ?? "" }));
  return { conversation: { id: conv.id, title: conv.title, model: conv.model, updatedAt: iso(conv.updatedAt) ?? "", messageCount: list.length }, messages: list };
}

export async function getApiKeyViews(userId: string): Promise<ApiKeyRow[]> {
  const rows = await db.select().from(apiKeys).orderBy(apiKeys.createdAt.desc());
  return rows.map((k) => ({ id: k.id, name: k.name, prefix: k.prefix, createdAt: iso(k.createdAt) ?? "", lastUsedAt: iso(k.lastUsedAt) ?? "" }));
}

export async function getRecentJobs(userId: string | null, limit = 10): Promise<JobRow[]> {
  const rows = await db.select({ job: jobs, userName: users.name }).from(jobs).innerJoin(users, jobs.userId.eq(users.id)).orderBy(jobs.createdAt.desc()).limit(limit);
  return rows.map(({ job: j, userName }) => ({ id: j.id, model: j.model, status: j.status as JobRow["status"], stage: j.stage, progress: j.progress, shardCount: j.shardCount, clustersUsed: j.clustersUsed, peersUsed: j.peersUsed, tokensOut: j.tokensOut, durationMs: j.durationMs, userName, createdAt: iso(j.createdAt) ?? "" }));
}

export async function getOverview(user: SessionUserView) {
  const [peerViews, clusterViews, modelViews, recentJobs] = await Promise.all([getPeerViews(), getClusterViews(), getModelViews(), getRecentJobs(user.role === "admin" ? null : user.id, 8)]);
  const since = new Date(Date.now() - 24 * 60 * 60 * 1000);
  const scope = user.role === "admin" ? undefined : jobs.userId.eq(user.id);
  const window = await db.select({ status: jobs.status, tokensOut: jobs.tokensOut, durationMs: jobs.durationMs }).from(jobs).where(scope);
  const [totalRow] = await db.select({ total: count() }).from(jobs);
  const [convRow] = await db.select({ total: count() }).from(conversations);
  const completed = window.filter((j) => j.status === "completed" && j.durationMs > 0);
  const avgTps = completed.length ? completed.reduce((s, j) => s + (j.tokensOut / j.durationMs) * 1000, 0) / completed.length : 0;
  const serving = peerViews.filter((p) => isServing(p.status));
  return { network: { onlinePeers: serving.length, totalPeers: peerViews.length, gpuPeers: serving.filter((p) => p.kind === "gpu").length, cpuPeers: serving.filter((p) => p.kind === "cpu").length, totalVramGb: serving.reduce((s, p) => s + p.vramGb, 0), totalRamGb: serving.reduce((s, p) => s + p.ramGb, 0), activeJobs: serving.reduce((s, p) => s + p.activeJobs, 0), modelsOnline: modelViews.filter((m) => m.availablePeers > 0).length, totalModels: modelViews.length, unassignedPeers: peerViews.filter((p) => !p.clusterId && p.adminStatus === "active").length, clusters: clusterViews }, usage: { jobs24h: window.length, tokens24h: window.reduce((s, j) => s + j.tokensOut, 0), failed24h: window.filter((j) => j.status === "failed").length, avgTps: Math.round(avgTps * 10) / 10, totalJobs: Number(totalRow?.total ?? 0), conversations: Number(convRow?.total ?? 0) }, recentJobs, peers: peerViews };
}
