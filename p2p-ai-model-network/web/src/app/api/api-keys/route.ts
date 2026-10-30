import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { createApiKey, listApiKeys } from "@/lib/auth";

export const GET = authed(async (_req, ctx) => json({ keys: listApiKeys(ctx.id) }));

const schema = z.object({ name: z.string().trim().min(1).max(60) });
export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  return json(createApiKey(ctx.id, b.name), 201);
});
