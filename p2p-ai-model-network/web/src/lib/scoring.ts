// Pure scheduling logic shared by the gateway (server) and the admin UI (client).
import { MAX_MODELS_PER_PEER, type PeerKind, type PeerStatus, type Tier } from "./types";

export type PeerSpec = { kind: PeerKind; vramGb: number; ramGb: number; cpuCores: number; load: number };
export type ModelSpec = { id: string; tag: string; name: string; paramsB: number; vramGb: number; ramGb: number; tier: Tier };
export type ClusterSpec = { id: string; kind: PeerKind; minVramGb: number; minRamGb: number; maxPeers: number };

export const GPU_BASE_TPS = 800;
export const CPU_BASE_TPS = 2.4;
export const DEFAULT_HEAVY_MIN_VRAM = 64;
export const HEARTBEAT_TIMEOUT_MS = 90_000;

export function fitReason(p: PeerSpec, m: ModelSpec, heavyMin = DEFAULT_HEAVY_MIN_VRAM): string | null {
  if (p.kind === "gpu") {
    if (p.vramGb < m.vramGb) return `needs ${m.vramGb} GB VRAM (peer has ${p.vramGb} GB)`;
    if (m.tier === "frontier" && p.vramGb < heavyMin) return `frontier models need a ≥ ${heavyMin} GB heavy cluster`;
    return null;
  }
  if (p.ramGb < m.ramGb) return `needs ${m.ramGb} GB RAM (peer has ${p.ramGb} GB)`;
  if (m.tier === "frontier") return "frontier models need a GPU peer";
  return null;
}

export function peerFitsModel(p: PeerSpec, m: ModelSpec, heavyMin = DEFAULT_HEAVY_MIN_VRAM) {
  return fitReason(p, m, heavyMin) === null;
}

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

export function recommendModels(p: PeerSpec, models: ModelSpec[], heavyMin = DEFAULT_HEAVY_MIN_VRAM): Recommendation[] {
  return models
    .map((m) => {
      const reason = fitReason(p, m, heavyMin);
      const fits = reason === null;
      const tps = fits ? estimateTps(p, m, heavyMin) : 0;
      const quality = Math.log2(m.paramsB + 1) * 40;
      const responsiveness = Math.min(tps, 60);
      const score = fits ? Math.round(quality * 0.6 + responsiveness * 0.8) : -1;
      const label = !fits ? reason ?? "" : tps >= 40 ? `Snappy · ~${tps} tok/s` : `Quality · ~${tps} tok/s`;
      return { model: m, fits, reason: label, tps, score };
    })
    .sort((a, b) => b.score - a.score);
}

export function recommendedPair(recs: Recommendation[]): ModelSpec[] {
  return recs.filter((r) => r.fits).slice(0, MAX_MODELS_PER_PEER).map((r) => r.model);
}

export function pickClusterForPeer(p: PeerSpec, clusters: ClusterSpec[], counts: Map<string, number>): string | null {
  const eligible = clusters.filter((c) => {
    if (c.kind !== p.kind) return false;
    const qualifies = p.kind === "gpu" ? p.vramGb >= c.minVramGb : p.ramGb >= c.minRamGb;
    return qualifies && (counts.get(c.id) ?? 0) < c.maxPeers;
  });
  eligible.sort((a, b) => (p.kind === "gpu" ? b.minVramGb - a.minVramGb : b.minRamGb - a.minRamGb));
  return eligible[0]?.id ?? null;
}

export function derivePeerStatus(input: { adminStatus: string; lastHeartbeatMs: number | null; load: number; temperatureC: number; now?: number }): PeerStatus {
  if (input.adminStatus === "maintenance") return "maintenance";
  if (input.adminStatus === "disabled") return "disabled";
  const now = input.now ?? Date.now();
  if (input.lastHeartbeatMs === null || now - input.lastHeartbeatMs > HEARTBEAT_TIMEOUT_MS) return "offline";
  if (input.temperatureC >= 85 || input.load >= 95) return "degraded";
  return "online";
}

export const isServing = (s: PeerStatus) => s === "online" || s === "degraded";
