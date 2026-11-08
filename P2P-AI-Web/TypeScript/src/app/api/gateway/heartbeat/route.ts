import { z } from "zod";
import { get } from "@/lib/db";
import { open, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { sha256 } from "@/lib/crypto";
import { applyHeartbeat } from "@/lib/network";

const num = (max: number) => z.number().min(0).max(max).optional();
const schema = z.object({
  gpuName: z.string().max(120).optional(), vramGb: num(1024), cpuName: z.string().max(120).optional(), cpuCores: num(1024), ramGb: num(8192),
  os: z.string().max(60).optional(), region: z.string().max(60).optional(), bandwidthMbps: num(1e6), load: num(100), temperatureC: num(150),
  activeJobs: num(1e4), loadedModels: z.array(z.string().max(120)).max(20).optional(),
});

// Peer agents authenticate with a bearer peer token (hash lookup); self-reported specs are range-validated.
export const POST = open(async (req) => {
  const m = /^Bearer (p2p_peer_[A-Za-z0-9_-]{20,})$/.exec(req.headers.get("authorization") ?? "");
  if (!m) throw new ApiError(401, "Peer token required", "unauthenticated");
  const peer = get<{ id: string }>("SELECT id FROM peers WHERE token_hash=?", sha256(m[1]));
  if (!peer) throw new ApiError(401, "Invalid peer token", "unauthenticated");
  const hb = await readBody(req, schema);
  return json(applyHeartbeat(peer.id, hb));
}, 120, "heartbeat");
