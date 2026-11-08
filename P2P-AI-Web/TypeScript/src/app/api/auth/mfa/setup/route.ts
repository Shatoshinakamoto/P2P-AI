// POST /api/auth/mfa/setup {password} - starts enrollment: returns a new TOTP secret and otpauth URI once.
// SECURITY: session only, password re-entry, rate-limited, secret sealed at rest (see src/lib/mfa.ts).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { setupMfa } from "@/lib/mfa";
import { sessionHash } from "../session";

const schema = z.object({ password: z.string().min(1).max(256) });

export const POST = authed(async (req, ctx) => {
  sessionHash(req, ctx);
  const b = await readBody(req, schema);
  return json(setupMfa(ctx.id, ctx.email, b.password));
}, { limit: { perMin: 10 } });
