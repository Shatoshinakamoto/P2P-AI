// Control plane: cluster placement, model-slot assignment (max 2 per peer), heartbeats, telemetry.
import { all, get, run, db, uid, now, getSettings, numSetting } from "./db";
import {
  DEFAULT_HEAVY_MIN_VRAM,
  derivePeerStatus,
  fitReason,
  pickClusterForPeer,
  recommendModels,
  recommendedPair,
  type ClusterSpec,
  type ModelSpec,
  type PeerSpec,
} from "./scoring";
import { MAX_MODELS_PER_PEER, type ClusterTier, type PeerStatus, type Tier } from "./types";
import { ApiError } from "./errors";

export type PeerRow = {
  id: string; name: string; owner_id: string | null; region: string; kind: "gpu" | "cpu"; gpu_name: string; vram_gb: number;
  cpu_name: string; cpu_cores: number; ram_gb: number; os: string; bandwidth_mbps: number; admin_status: string;
  cluster_id: string | null; cluster_locked: number; load_pct: number; temperature_c: number; active_jobs: number;
  last_heartbeat_at: number | null; simulated: number; created_at: number;
};
export type ClusterRow = {
  id: string; name: string; tier: ClusterTier; description: string; min_vram_gb: number; min_ram_gb: number;
  max_peers: number; routing: string; rank: number;
};
export type ModelRow = {
  id: string; tag: string; name: string; family: string; params_b: number; quantization: string; vram_gb: number;
  ram_gb: number; context_k: number; tier: Tier; description: string;
};

export const peerSpec = (p: PeerRow): PeerSpec => ({ kind: p.kind, vramGb: p.vram_gb, ramGb: p.ram_gb, cpuCores: p.cpu_cores, load: p.load_pct });
export const modelSpec = (m: ModelRow): ModelSpec => ({ id: m.id, tag: m.tag, name: m.name, paramsB: m.params_b, vramGb: m.vram_gb, ramGb: m.ram_gb, tier: m.tier });

export const listClusters = () => all<ClusterRow>("SELECT * FROM clusters ORDER BY rank");

/**
 * Plain-language minimum hardware for one cluster, for the public landing and support pages (R-036),
 * e.g. "16 GB graphics memory or more". Uses only catalog columns, never peer data.
 */
export function hardwareLine(c: { min_vram_gb: number; min_ram_gb: number }): string {
  const parts = [c.min_vram_gb > 0 ? `${c.min_vram_gb} GB graphics memory or more` : "No graphics card needed"];
  if (c.min_ram_gb > 0) parts.push(`${c.min_ram_gb} GB RAM or more`);
  return parts.join(", ");
}
export const listModels = () => all<ModelRow>("SELECT * FROM models ORDER BY params_b");

export function peerStatus(p: PeerRow, timeoutMs?: number): PeerStatus {
  const t = timeoutMs ?? numSetting(getSettings(), "heartbeat_timeout_sec") * 1000;
  return derivePeerStatus({ adminStatus: p.admin_status, lastHeartbeatMs: p.last_heartbeat_at, load: p.load_pct, temperatureC: p.temperature_c, timeoutMs: t });
}

/** Keeps demo peers "alive": refreshes stale simulated heartbeats with plausible telemetry. */
export function tickSimulatedPeers() {
  const cutoff = now() - 9000;
  const sims = all<PeerRow>("SELECT * FROM peers WHERE simulated = 1 AND admin_status = 'active' AND (last_heartbeat_at IS NULL OR last_heartbeat_at < ?)", cutoff);
  for (const p of sims) {
    const load = Math.min(97, Math.max(4, p.load_pct + Math.floor(Math.random() * 29) - 14));
    const temp = Math.min(92, Math.max(34, Math.round(36 + load * 0.5 + Math.random() * 4 - 2)));
    run("UPDATE peers SET load_pct=?, temperature_c=?, active_jobs=?, last_heartbeat_at=? WHERE id=?", load, temp, load > 55 ? 2 : load > 20 ? 1 : 0, now(), p.id);
  }
}

export function listPeers(): (PeerRow & { status: PeerStatus; models: { id: string; tag: string; status: string }[] })[] {
  tickSimulatedPeers();
  const peers = all<PeerRow>("SELECT * FROM peers ORDER BY created_at, name");
  const pm = all<{ peer_id: string; id: string; tag: string; status: string }>(
    "SELECT pm.peer_id, m.id, m.tag, pm.status FROM peer_models pm JOIN models m ON m.id = pm.model_id",
  );
  const timeout = numSetting(getSettings(), "heartbeat_timeout_sec") * 1000;
  return peers.map((p) => ({ ...p, status: peerStatus(p, timeout), models: pm.filter((x) => x.peer_id === p.id).map(({ id, tag, status }) => ({ id, tag, status })) }));
}

/** Recomputes cluster membership; biggest hardware claims the top clusters first. Locked peers keep their cluster. */
export function rebalanceClusters() {
  const clusters = listClusters();
  const specs: ClusterSpec[] = clusters.map((c) => ({ id: c.id, tier: c.tier, minVramGb: c.min_vram_gb, minRamGb: c.min_ram_gb, maxPeers: c.max_peers }));
  const peers = all<PeerRow>("SELECT * FROM peers WHERE admin_status IN ('active','maintenance')");
  const counts = new Map<string, number>();
  for (const p of peers) if (p.cluster_locked && p.cluster_id) counts.set(p.cluster_id, (counts.get(p.cluster_id) ?? 0) + 1);
  let moved = 0;
  for (const p of [...peers].filter((x) => !x.cluster_locked).sort((a, b) => b.vram_gb + b.ram_gb - (a.vram_gb + a.ram_gb))) {
    const id = pickClusterForPeer(peerSpec(p), specs, counts);
    if (id) counts.set(id, (counts.get(id) ?? 0) + 1);
    if (id !== p.cluster_id) {
      moved++;
      run("UPDATE peers SET cluster_id=? WHERE id=?", id, p.id);
    }
  }
  return { moved, total: peers.length };
}

/** Assigns (replaces) the model set for a peer. Enforces the 2-model policy and hardware fit. */
export function setPeerModels(peerId: string, modelIds: string[]) {
  const unique = [...new Set(modelIds)];
  if (unique.length > MAX_MODELS_PER_PEER) throw new ApiError(400, `A peer can hold at most ${MAX_MODELS_PER_PEER} models`, "too_many_models");
  const peer = get<PeerRow>("SELECT * FROM peers WHERE id=?", peerId);
  if (!peer) throw new ApiError(404, "Peer not found");
  const heavy = numSetting(getSettings(), "heavy_cluster_min_vram_gb") || DEFAULT_HEAVY_MIN_VRAM;
  const models = unique.map((id) => {
    const m = get<ModelRow>("SELECT * FROM models WHERE id=?", id);
    if (!m) throw new ApiError(400, `Unknown model ${id}`);
    const reason = fitReason(peerSpec(peer), modelSpec(m), heavy);
    if (reason) throw new ApiError(400, `${m.tag}: ${reason}`, "model_does_not_fit");
    return m;
  });
  const d = db();
  d.exec("BEGIN");
  try {
    run("DELETE FROM peer_models WHERE peer_id=?", peerId);
    for (const m of models) run("INSERT INTO peer_models(peer_id,model_id,status,created_at) VALUES(?,?,?,?)", peerId, m.id, peer.simulated ? "ready" : "loading", now());
    d.exec("COMMIT");
  } catch (e) {
    d.exec("ROLLBACK");
    throw e;
  }
  return models.map((m) => m.tag);
}

/** Auto-assigns the best fitting pair of models for a peer (hardware-aware). */
export function autoAssign(peerId: string) {
  const peer = get<PeerRow>("SELECT * FROM peers WHERE id=?", peerId);
  if (!peer) throw new ApiError(404, "Peer not found");
  const heavy = numSetting(getSettings(), "heavy_cluster_min_vram_gb");
  const pair = recommendedPair(recommendModels(peerSpec(peer), listModels().map(modelSpec), heavy));
  return setPeerModels(peerId, pair.map((m) => m.id));
}

export type Heartbeat = {
  gpuName?: string; vramGb?: number; cpuName?: string; cpuCores?: number; ramGb?: number; os?: string; region?: string;
  bandwidthMbps?: number; load?: number; temperatureC?: number; activeJobs?: number; loadedModels?: string[];
};

/** Applies an authenticated peer heartbeat; returns the control-plane assignment for the agent. */
export function applyHeartbeat(peerId: string, hb: Heartbeat) {
  const p = get<PeerRow>("SELECT * FROM peers WHERE id=?", peerId);
  if (!p) throw new ApiError(404, "Peer not found");
  const vram = hb.vramGb ?? p.vram_gb;
  const kind = vram > 0 ? "gpu" : "cpu";
  run(
    `UPDATE peers SET gpu_name=?, vram_gb=?, cpu_name=?, cpu_cores=?, ram_gb=?, os=?, region=?, bandwidth_mbps=?, kind=?,
       load_pct=?, temperature_c=?, active_jobs=?, last_heartbeat_at=? WHERE id=?`,
    hb.gpuName ?? p.gpu_name, vram, hb.cpuName ?? p.cpu_name, hb.cpuCores ?? p.cpu_cores, hb.ramGb ?? p.ram_gb, hb.os ?? p.os,
    hb.region ?? p.region, hb.bandwidthMbps ?? p.bandwidth_mbps, kind, hb.load ?? p.load_pct, hb.temperatureC ?? p.temperature_c,
    hb.activeJobs ?? 0, now(), p.id,
  );
  const fresh = get<PeerRow>("SELECT * FROM peers WHERE id=?", p.id)!;
  if (fresh.admin_status === "active") {
    if (!fresh.cluster_id) rebalanceClusters();
    const have = get<{ c: number }>("SELECT COUNT(*) c FROM peer_models WHERE peer_id=?", p.id)!.c;
    if (have === 0) {
      try { autoAssign(p.id); } catch { /* no model fits yet; admin can assign later */ }
    }
  }
  const assigned = all<{ tag: string }>("SELECT m.tag FROM peer_models pm JOIN models m ON m.id=pm.model_id WHERE pm.peer_id=?", p.id);
  if (hb.loadedModels?.length) {
    for (const a of assigned) {
      if (hb.loadedModels.some((l) => l === a.tag || l === `${a.tag}:latest`)) {
        run("UPDATE peer_models SET status='ready' WHERE peer_id=? AND model_id=(SELECT id FROM models WHERE tag=?)", p.id, a.tag);
      }
    }
  }
  const cur = get<PeerRow>("SELECT * FROM peers WHERE id=?", p.id)!;
  return {
    status: peerStatus(cur),
    adminStatus: cur.admin_status,
    clusterId: cur.cluster_id,
    heartbeatIntervalSec: 15,
    // Pending peers serve nothing until an admin approves them.
    assignedModels: cur.admin_status === "active" ? assigned : [],
  };
}

export function createPendingPeer(ownerId: string, label: string, tokenHash: string) {
  const id = uid();
  run(
    "INSERT INTO peers(id,name,owner_id,kind,admin_status,simulated,token_hash,created_at) VALUES(?,?,?,?,?,?,?,?)",
    id, label, ownerId, "cpu", "pending", 0, tokenHash, now(),
  );
  return id;
}
