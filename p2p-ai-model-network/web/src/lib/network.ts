// Gateway control plane: policy, cluster placement, model loading and peer telemetry.
import { db } from "@/db";
import { clusters, models, peerModels, peers, settings } from "@/db/schema";
import { ApiError, clamp, newId, randInt } from "./utils";
import { DEFAULT_HEAVY_MIN_VRAM, peerFitsModel, pickClusterForPeer, type ModelSpec, type PeerSpec } from "./scoring";
import { MAX_MODELS_PER_PEER, type SettingsRow } from "./types";

export async function getSettings(): Promise<SettingsRow> {
  let [row] = await db.select().from(settings).limit(1);
  if (!row) {
    await db.insert(settings).values({ maxClustersPerRequest: 3, heavyClusterMinVramGb: DEFAULT_HEAVY_MIN_VRAM, heartbeatTimeoutSec: 90 });
    [row] = await db.select().from(settings).limit(1);
  }
  return {
    maxClustersPerRequest: row?.maxClustersPerRequest ?? 3,
    heavyClusterMinVramGb: row?.heavyClusterMinVramGb ?? DEFAULT_HEAVY_MIN_VRAM,
    heartbeatTimeoutSec: row?.heartbeatTimeoutSec ?? 90,
  };
}

export function peerSpecOf(p: { kind: string; vramGb: number; ramGb: number; cpuCores: number; loadPct: number }): PeerSpec {
  return { kind: p.kind === "cpu" ? "cpu" : "gpu", vramGb: p.vramGb, ramGb: p.ramGb, cpuCores: p.cpuCores, load: p.loadPct };
}

export function modelSpecOf(m: { id: string; tag: string; name: string; paramsB: number; vramGb: number; ramGb: number; tier: string }): ModelSpec {
  return { id: m.id, tag: m.tag, name: m.name, paramsB: m.paramsB, vramGb: m.vramGb, ramGb: m.ramGb, tier: m.tier as ModelSpec["tier"] };
}

export async function rebalanceClusters() {
  const [clusterRows, allPeers] = await Promise.all([db.select().from(clusters), db.select().from(peers)]);
  const allClusters = clusterRows.map((c) => ({ id: c.id, kind: (c.kind === "cpu" ? "cpu" : "gpu") as "gpu" | "cpu", minVramGb: c.minVramGb, minRamGb: c.minRamGb, maxPeers: c.maxPeers }));
  const counts = new Map<string, number>();
  const ordered = [...allPeers].sort((a, b) => b.vramGb + b.ramGb - (a.vramGb + a.ramGb));
  let moved = 0;
  for (const p of ordered) {
    const clusterId = pickClusterForPeer(peerSpecOf(p), allClusters, counts);
    if (clusterId) counts.set(clusterId, (counts.get(clusterId) ?? 0) + 1);
    if (clusterId !== p.clusterId) { moved++; await db.update(peers).set({ clusterId }); }
  }
  return { moved, total: allPeers.length };
}

export async function tickSimulatedPeers() {
  const sims = await db.select().from(peers);
  const now = Date.now();
  const stale = sims.filter((p) => p.adminStatus === "active" && (!p.lastHeartbeatAt || now - p.lastHeartbeatAt.getTime() > 9000));
  await Promise.all(stale.map((p) => { const load = clamp(p.loadPct + randInt(-14, 14), 4, 97); const temperatureC = clamp(Math.round(36 + load * 0.5 + randInt(-2, 2)), 34, 92); const activeJobs = load > 55 ? randInt(2, 4) : load > 20 ? randInt(0, 2) : randInt(0, 1); return db.update(peers).set({ lastHeartbeatAt: new Date(now), loadPct: load, temperatureC, activeJobs }); }));
}

export async function setPeerModels(peerId: string, modelIds: string[]) {
  const unique = [...new Set(modelIds)];
  if (unique.length > MAX_MODELS_PER_PEER) throw new ApiError(422, `A peer can hold at most ${MAX_MODELS_PER_PEER} models loaded at once.`);
  const [peer] = await db.select().from(peers).limit(1);
  if (!peer) throw new ApiError(404, "Peer not found.");
  const settingsRow = await getSettings();
  const modelRows = unique.length ? await db.select().from(models) : [];
  if (modelRows.length !== unique.length) throw new ApiError(422, "One or more models do not exist.");
  for (const m of modelRows) { const spec = modelSpecOf({ ...m, tier: m.tier }); const peerSpec = peerSpecOf(peer); if (!peerFitsModel(peerSpec, spec, settingsRow.heavyClusterMinVramGb)) throw new ApiError(422, `${m.tag} cannot run on ${peer.name}: ${peer.kind === "gpu" ? `needs ${m.vramGb} GB VRAM` : `needs ${m.ramGb} GB RAM`}.`); }
}
