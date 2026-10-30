import { z } from "zod";
import { all, get, run, uid, now } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";

const schema = z.object({
  projectId: z.string().max(64).nullable().default(null),
  title: z.string().trim().max(120).default("New chat"),
  model: z.string().max(120).nullable().default(null),
});

export const GET = authed(async (req, ctx) => {
  const projectId = new URL(req.url).searchParams.get("projectId");
  const rows = projectId
    ? all("SELECT id,project_id,title,model,updated_at FROM conversations WHERE user_id=? AND project_id=? ORDER BY updated_at DESC LIMIT 200", ctx.id, projectId)
    : all("SELECT id,project_id,title,model,updated_at FROM conversations WHERE user_id=? ORDER BY updated_at DESC LIMIT 200", ctx.id);
  return json({ conversations: rows });
});

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  if (b.projectId && !get("SELECT 1 FROM projects WHERE id=? AND owner_id=?", b.projectId, ctx.id)) throw new ApiError(404, "Project not found", "not_found");
  const id = uid();
  run("INSERT INTO conversations(id,user_id,project_id,title,model,created_at,updated_at) VALUES(?,?,?,?,?,?,?)", id, ctx.id, b.projectId, b.title, b.model, now(), now());
  return json({ id }, 201);
});
