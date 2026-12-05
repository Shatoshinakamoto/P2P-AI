import { all, run, uid, now } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { projectSchema, type ProjectRow } from "@/lib/projects";

export const GET = authed(async (_req, ctx) =>
  json({
    projects: all<ProjectRow & { chats: number }>(
      "SELECT p.*, (SELECT COUNT(*) FROM conversations c WHERE c.project_id=p.id) chats FROM projects p WHERE owner_id=? ORDER BY updated_at DESC", ctx.id),
  }),
);

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, projectSchema);
  const count = all<{ c: number }>("SELECT COUNT(*) c FROM projects WHERE owner_id=?", ctx.id)[0].c;
  if (ctx.role !== "admin" && count >= 50) throw new ApiError(400, "Project limit reached (50)", "project_limit");
  const id = uid();
  // SECURITY: parameterized insert (CWE-89); the licence block was validated by licenceBlockSchema (CWE-20).
  run("INSERT INTO projects(id,owner_id,name,description,instructions,default_model,temperature,max_output_tokens,licence,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
    id, ctx.id, b.name, b.description, b.instructions, b.defaultModel, b.temperature, b.maxOutputTokens, b.licence ? JSON.stringify(b.licence) : null, now(), now());
  return json({ id }, 201);
});
