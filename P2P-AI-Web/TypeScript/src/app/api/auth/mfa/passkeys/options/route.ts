// POST /api/auth/mfa/passkeys/options {password} - starts adding a passkey: returns the options for
// navigator.credentials.create (binary fields base64url). See src/lib/passkeys.ts.
// SECURITY: session only (never an API key, ../../session.ts), password re-entry, rate-limited, CSRF checked by
// authed() (ASVS V2.5, V3.7.1, V4.2.2); 503 while WEB_WEBAUTHN_ORIGIN is unset.
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { registerOptions } from "@/lib/passkeys";
import { sessionHash } from "../../session";

const schema = z.object({ password: z.string().min(1).max(256) });

export const POST = authed(async (req, ctx) => {
  sessionHash(req, ctx);
  const b = await readBody(req, schema);
  return json(registerOptions(ctx.id, ctx.email, ctx.name, b.password));
}, { limit: { perMin: 10 } });
