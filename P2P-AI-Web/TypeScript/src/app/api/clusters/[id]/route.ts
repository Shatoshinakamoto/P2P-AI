import { z } from "zod";
import { audit, get, run } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { rebalanceClusters } from "@/lib/network";

const schema = z.object({
  maxPeers: z.number().int().min(1).max(1000).optional(),
  minVramGb: z.number().int().min(0).max(1024).optional(),
  minRamGb: z.number().int().min(0).max(4096).optional(),
  routing: z.enum(["least_loaded", "least_loaded_vram", "lowest_latency", "round_robin", "pipeline_balanced"]).optional(),
});

export const PATCH = authed<{ id: string }>(async (req, ctx, { id }) => {
  const b = await readBody(req, schema);
  if (!get("SELECT 1 FROM clusters WHERE id=?", id)) throw new ApiError(404, "Cluster not found", "not_found");
  run("UPDATE clusters SET max_peers=COALESCE(?,max_peers), min_vram_gb=COALESCE(?,min_vram_gb), min_ram_gb=COALESCE(?,min_ram_gb), routing=COALESCE(?,routing) WHERE id=?",
    b.maxPeers ?? null, b.minVramGb ?? null, b.minRamGb ?? null, b.routing ?? null, id);
  rebalanceClusters();
  audit(ctx.id, "cluster_update", `${id} ${JSON.stringify(b)}`);
  return json({ ok: true });
}, { role: "admin" });
