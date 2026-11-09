import { run } from "@/lib/db";
import { authed, json } from "@/lib/http";

// Owner-scoped revoke (prevents IDOR: user_id must match the caller).
export const DELETE = authed<{ id: string }>(async (_req, ctx, { id }) => {
  run("UPDATE api_keys SET revoked=1 WHERE id=? AND user_id=?", id, ctx.id);
  return json({ ok: true });
});
