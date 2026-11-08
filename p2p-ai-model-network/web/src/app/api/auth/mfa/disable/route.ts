// POST /api/auth/mfa/disable {password, code} - turns MFA off (code = authenticator code or a recovery code).
// SECURITY: session only, password + second factor, signs out other sessions, audited (src/lib/mfa.ts).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { disableMfa } from "@/lib/mfa";
import { sessionHash } from "../session";

const schema = z.object({ password: z.string().min(1).max(256), code: z.string().trim().max(32).default("") });

export const POST = authed(async (req, ctx) => {
  const keep = sessionHash(req, ctx);
  const b = await readBody(req, schema);
  disableMfa(ctx.id, b.password, b.code, keep);
  return json({ enabled: false });
}, { limit: { perMin: 10 } });
