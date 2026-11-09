// Pure placement + scoring logic shared by the gateway (server) and admin UI (client).
// Ported from the distributed-p2p-gpu-network demo and extended for the 4-cluster ladder:
//   cpu_edge -> gpu_standard -> apex   (3-way climb)   +   distributed (pooled pipeline cluster)
import { MAX_MODELS_PER_PEER, type ClusterTier, type PeerKind, type PeerStatus, type Tier } from "./types";

export type PeerSpec = { kind: PeerKind; vramGb: number; ramGb: number; cpuCores: number; load: number };
export type ModelSpec = { id: string; tag: string; name: string; paramsB: number; vramGb: number; ramGb: number; tier: Tier };
export type ClusterSpec = { id: string; tier: ClusterTier; minVramGb: number; minRamGb: number; maxPeers: number };

/** Rough tokens/sec baselines. Estimates only; real numbers come from peer telemetry. */
export const GPU_BASE_TPS = 800;
export const CPU_BASE_TPS = 2.4;
export const DEFAULT_HEAVY_MIN_VRAM = 64;
export const HEARTBEAT_TIMEOUT_MS = 90_000;

/** Returns null when the peer can host the model alone, otherwise a human-readable reason. */
export function fitReason(p: PeerSpec, m: ModelSpec, heavyMin = DEFAULT_HEAVY_MIN_VRAM): string | null {
  if (p.kind === "gpu") {
    if (p.vramGb < m.vramGb) return `needs ${m.vramGb} GB VRAM (peer has ${p.vramGb} GB)`;
    if (m.tier === "frontier" && p.vramGb < heavyMin) return `frontier models need a >= ${heavyMin} GB apex peer`;
    return null;
  }
  if (p.ramGb < m.ramGb) return `needs ${m.ramGb} GB RAM (peer has ${p.ramGb} GB)`;
  if (m.tier === "frontier" || m.tier === "heavy") return `${m.tier} models need a GPU peer`;
  return null;
}

export const peerFitsModel = (p: PeerSpec, m: ModelSpec, heavyMin = DEFAULT_HEAVY_MIN_VRAM) => fitReason(p, m, heavyMin) === null;

/** Estimated tokens/sec for a model on a peer. Returns 0 when the model does not fit. */
export function estimateTps(p: PeerSpec, m: ModelSpec, heavyMin = DEFAULT_HEAVY_MIN_VRAM): number {
  if (!peerFitsModel(p, m, heavyMin)) return 0;
  const busy = 1 - Math.min(Math.max(p.load, 0), 95) / 200;
  const params = Math.max(m.paramsB, 1);
  if (p.kind === "gpu") {
    const speed = Math.min(2.2, 0.6 + Math.log2(Math.max(p.vramGb, 8)) / 8);
    return Math.max(1, Math.round((GPU_BASE_TPS / params) * speed * busy));
  }
  return Math.max(1, Math.round(((CPU_BASE_TPS * Math.max(p.cpuCores, 1)) / params) * busy));
}

export type Recommendation = { model: ModelSpec; fits: boolean; reason: string; tps: number; score: number };

/** Ranks every catalog model for a peer: quality weighted against responsiveness. */
export function recommendModels(p: PeerSpec, models: ModelSpec[], heavyMin = DEFAULT_HEAVY_MIN_VRAM): Recommendation[] {
  return models
    .map((m) => {
      const reason = fitReason(p, m, heavyMin);
      const fits = reason === null;
      const tps = fits ? estimateTps(p, m, heavyMin) : 0;
      const quality = Math.log2(m.paramsB + 1) * 40;
      const score = fits ? Math.round(quality * 0.6 + Math.min(tps, 60) * 0.8) : -1;
      const label = !fits ? (reason ?? "") : tps >= 40 ? `Snappy - ~${tps} tok/s` : `Quality - ~${tps} tok/s`;
      return { model: m, fits, reason: label, tps, score };
    })
    .sort((a, b) => b.score - a.score);
}

/** The best fitting models for a peer, capped at the 2-model policy. */
export function recommendedPair(recs: Recommendation[]): ModelSpec[] {
  return recs.filter((r) => r.fits).slice(0, MAX_MODELS_PER_PEER).map((r) => r.model);
}

/**
 * Picks the most specific cluster a peer qualifies for that still has room.
 * apex/gpu_standard require VRAM, cpu_edge takes CPU peers, distributed is the pooled
 * overflow tier for hardware too small for a dedicated GPU cluster (>= its min, often 8 GB).
 */
export function pickClusterForPeer(p: PeerSpec, clusters: ClusterSpec[], counts: Map<string, number>): string | null {
  const open = (c: ClusterSpec) => (counts.get(c.id) ?? 0) < c.maxPeers;
  const tierOrder: ClusterTier[] = p.kind === "gpu" ? ["apex", "gpu_standard", "distributed"] : ["cpu_edge", "distributed"];
  for (const tier of tierOrder) {
    const c = clusters.find((x) => x.tier === tier);
    if (!c || !open(c)) continue;
    const ok = p.kind === "gpu" ? p.vramGb >= c.minVramGb : p.ramGb >= c.minRamGb;
    if (ok) return c.id;
  }
  return null;
}

export function derivePeerStatus(input: {
  adminStatus: string;
  lastHeartbeatMs: number | null;
  load: number;
  temperatureC: number;
  now?: number;
  timeoutMs?: number;
}): PeerStatus {
  if (input.adminStatus === "pending") return "pending";
  if (input.adminStatus === "maintenance") return "maintenance";
  if (input.adminStatus === "disabled") return "disabled";
  const now = input.now ?? Date.now();
  if (input.lastHeartbeatMs === null || now - input.lastHeartbeatMs > (input.timeoutMs ?? HEARTBEAT_TIMEOUT_MS)) return "offline";
  if (input.temperatureC >= 85 || input.load >= 95) return "degraded";
  return "online";
}

export const isServing = (s: PeerStatus) => s === "online" || s === "degraded";
