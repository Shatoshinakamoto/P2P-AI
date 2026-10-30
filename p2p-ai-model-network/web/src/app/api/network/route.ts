import { all } from "@/lib/db";
import { authed, json } from "@/lib/http";
import { listModels, listClusters, listPeers } from "@/lib/network";
import { isServing } from "@/lib/scoring";
import { servingModelTags } from "@/lib/engine";

// Public-to-signed-in network overview (no peer identifiers, only aggregates) - what regular users may see.
export const GET = authed(async () => {
  const peers = listPeers();
  const clusters = listClusters().map((c) => {
    const members = peers.filter((p) => p.cluster_id === c.id);
    return { id: c.id, name: c.name, tier: c.tier, description: c.description, rank: c.rank, peers: members.length, online: members.filter((p) => isServing(p.status)).length, capacity: c.max_peers, minVramGb: c.min_vram_gb };
  });
  const serving = new Set(servingModelTags());
  return json({
    totals: {
      peers: peers.length,
      online: peers.filter((p) => isServing(p.status)).length,
      vramGb: peers.filter((p) => isServing(p.status)).reduce((n, p) => n + p.vram_gb, 0),
      cpuCores: peers.filter((p) => isServing(p.status)).reduce((n, p) => n + p.cpu_cores, 0),
    },
    clusters,
    models: listModels().map((m) => ({ id: m.id, tag: m.tag, name: m.name, paramsB: m.params_b, tier: m.tier, contextK: m.context_k, description: m.description, available: serving.has(m.tag) })),
    recentJobs: all("SELECT model, source, prompt_tokens+completion_tokens AS tokens, duration_ms, created_at FROM usage_events ORDER BY created_at DESC LIMIT 8"),
  });
});
