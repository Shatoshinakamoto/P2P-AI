import { z } from "zod";
import { all, get, run, now } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";

type Conv = { id: string; user_id: string; project_id: string | null; title: string; model: string | null };
const own = (id: string, userId: string) => {
  const c = get<Conv>("SELECT * FROM conversations WHERE id=? AND user_id=?", id, userId);
  if (!c) throw new ApiError(404, "Conversation not found", "not_found"); // scoped by user: no IDOR (CWE-639)
  return c;
};

export const GET = authed<{ id: string }>(async (_req, ctx, { id }) => {
  const conversation = own(id, ctx.id);
  const messages = all<{ id: string; role: string; content: string; stats: string | null; created_at: number }>(
    "SELECT id,role,content,stats,created_at FROM messages WHERE conversation_id=? ORDER BY created_at, rowid", id);
  return json({ conversation, messages: messages.map((m) => ({ ...m, stats: m.stats ? JSON.parse(m.stats) : null })) });
});

const patch = z.object({ title: z.string().trim().min(1).max(120).optional(), model: z.string().max(120).nullable().optional(), projectId: z.string().max(64).nullable().optional() });

export const PATCH = authed<{ id: string }>(async (req, ctx, { id }) => {
  const c = own(id, ctx.id);
  const b = await readBody(req, patch);
  const projectId = b.projectId === undefined ? c.project_id : b.projectId;
  if (projectId && !get("SELECT 1 FROM projects WHERE id=? AND owner_id=?", projectId, ctx.id)) throw new ApiError(404, "Project not found", "not_found");
  run("UPDATE conversations SET title=?, model=?, project_id=?, updated_at=? WHERE id=?", b.title ?? c.title, b.model === undefined ? c.model : b.model, projectId, now(), id);
  return json({ ok: true });
});

export const DELETE = authed<{ id: string }>(async (_req, ctx, { id }) => {
  own(id, ctx.id);
  run("DELETE FROM conversations WHERE id=?", id);
  return json({ ok: true });
});
