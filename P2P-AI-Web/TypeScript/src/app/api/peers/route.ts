import { z } from "zod";
import { audit } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { listPeers, rebalanceClusters, tickSimulatedPeers } from "@/lib/network";

export const GET = authed(async () => json({ peers: listPeers() }), { role: "admin" });

const schema = z.object({ action: z.enum(["rebalance", "tick"]) });
export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  if (b.action === "tick") { tickSimulatedPeers(); return json({ ok: true }); }
  const r = rebalanceClusters();
  audit(ctx.id, "rebalance", JSON.stringify(r));
  return json(r);
}, { role: "admin" });
