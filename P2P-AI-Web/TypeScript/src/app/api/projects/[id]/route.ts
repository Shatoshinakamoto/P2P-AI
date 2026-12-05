import { all, get, run, now } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { projectPatchSchema, type ProjectRow } from "@/lib/projects";

// SECURITY: every query is scoped by owner_id (prevents IDOR / BOLA - OWASP API1:2023, CWE-639).
const own = (id: string, userId: string) => {
  const p = get<ProjectRow>("SELECT * FROM projects WHERE id=? AND owner_id=?", id, userId);
  if (!p) throw new ApiError(404, "Project not found", "not_found");
  return p;
};

export const GET = authed<{ id: string }>(async (_req, ctx, { id }) => {
  const project = own(id, ctx.id);
  const chats = all("SELECT id,title,model,updated_at FROM conversations WHERE project_id=? AND user_id=? ORDER BY updated_at DESC", id, ctx.id);
  return json({ project, chats });
});

export const PATCH = authed<{ id: string }>(async (req, ctx, { id }) => {
  const cur = own(id, ctx.id);
  const b = await readBody(req, projectPatchSchema);
  // licence: undefined keeps the stored block, null clears it, an object replaces it (validated, CWE-20).
  const licence = b.licence === undefined ? (cur.licence ?? null) : b.licence === null ? null : JSON.stringify(b.licence);
  run("UPDATE projects SET name=?,description=?,instructions=?,default_model=?,temperature=?,max_output_tokens=?,licence=?,updated_at=? WHERE id=?",
    b.name ?? cur.name, b.description ?? cur.description, b.instructions ?? cur.instructions,
    b.defaultModel === undefined ? cur.default_model : b.defaultModel, b.temperature ?? cur.temperature, b.maxOutputTokens ?? cur.max_output_tokens, licence, now(), id);
  return json({ ok: true });
});

// Deleting a project keeps its chats (they move to "Chats"), as the Projects page promises. Without the UPDATE,
// ON DELETE CASCADE on conversations.project_id would silently delete them (with foreign_keys = ON).
export const DELETE = authed<{ id: string }>(async (_req, ctx, { id }) => {
  own(id, ctx.id);
  // SECURITY: both statements are scoped to the owner's rows (CWE-639).
  run("UPDATE conversations SET project_id=NULL WHERE project_id=? AND user_id=?", id, ctx.id);
  run("DELETE FROM projects WHERE id=? AND owner_id=?", id, ctx.id);
  return json({ ok: true });
});
