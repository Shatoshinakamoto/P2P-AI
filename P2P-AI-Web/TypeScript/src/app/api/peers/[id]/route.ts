import { z } from "zod";
import { audit, get, run } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { autoAssign, rebalanceClusters, setPeerModels } from "@/lib/network";

const schema = z.object({
  adminStatus: z.enum(["active", "pending", "maintenance", "disabled"]).optional(),
  clusterId: z.string().max(64).nullable().optional(),
  models: z.array(z.string().max(64)).max(10).optional(), // validated again: max 2 + hardware fit
  autoAssign: z.boolean().optional(),
});

export const PATCH = authed<{ id: string }>(async (req, ctx, { id }) => {
  const b = await readBody(req, schema);
  if (!get("SELECT 1 FROM peers WHERE id=?", id)) throw new ApiError(404, "Peer not found", "not_found");
  if (b.adminStatus) run("UPDATE peers SET admin_status=? WHERE id=?", b.adminStatus, id);
  if (b.clusterId !== undefined) {
    if (b.clusterId && !get("SELECT 1 FROM clusters WHERE id=?", b.clusterId)) throw new ApiError(400, "Unknown cluster", "bad_cluster");
    run("UPDATE peers SET cluster_id=?, cluster_locked=? WHERE id=?", b.clusterId, b.clusterId ? 1 : 0, id);
  }
  let models: string[] | undefined;
  if (b.models) models = setPeerModels(id, b.models);
  else if (b.autoAssign) models = autoAssign(id);
  if (b.adminStatus === "active" || b.clusterId === null) rebalanceClusters();
  audit(ctx.id, "peer_update", `${id} ${JSON.stringify(b)}`);
  return json({ ok: true, models });
}, { role: "admin" });

export const DELETE = authed<{ id: string }>(async (_req, ctx, { id }) => {
  run("DELETE FROM peers WHERE id=?", id);
  audit(ctx.id, "peer_delete", id);
  return json({ ok: true });
}, { role: "admin" });
