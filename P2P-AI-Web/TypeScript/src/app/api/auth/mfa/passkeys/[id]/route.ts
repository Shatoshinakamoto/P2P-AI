// DELETE /api/auth/mfa/passkeys/{id} {password, code} - removes one of the caller's passkeys. code = a 6-digit
// authenticator code or a recovery code. With no factor left, MFA is off. Other sessions are signed out.
// SECURITY: session only, CSRF checked by authed(), password AND a second factor (a stolen session plus password cannot
// strip MFA, ASVS V2.5), own passkeys only (someone else's id answers 404, CWE-639), audited (src/lib/passkeys.ts).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { removePasskey } from "@/lib/passkeys";
import { sessionHash } from "../../session";

const schema = z.object({ password: z.string().min(1).max(256), code: z.string().trim().max(32).default("") });

export const DELETE = authed<{ id: string }>(async (req, ctx, { id }) => {
  const keep = sessionHash(req, ctx);
  // SECURITY: ids are UUIDs made by this server; anything else is not found (CWE-20).
  if (!/^[0-9a-f-]{36}$/.test(id)) throw new ApiError(404, "Passkey not found", "not_found");
  const b = await readBody(req, schema);
  removePasskey(ctx.id, id, b.password, b.code, keep);
  return json({ removed: true });
}, { limit: { perMin: 10 } });
