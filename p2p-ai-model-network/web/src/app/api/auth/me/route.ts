import { authed, json } from "@/lib/http";
import { getLimits } from "@/lib/usage";

export const GET = authed(async (_req, ctx) =>
  json({ user: { id: ctx.id, email: ctx.email, name: ctx.name, role: ctx.role }, csrf: ctx.csrf, limits: getLimits(ctx.id) }),
);
