// POST /api/auth/mfa/passkey-options {challenge} - sign-in step 2 with a passkey: for the live challenge from
// /api/auth/login, returns the options for navigator.credentials.get (this account's passkeys only). The browser's
// answer then goes to /api/auth/mfa/verify {challenge, passkey}.
// SECURITY: needs a live challenge from a correct password (mfa.ts liveChallenge); per-IP throttle here; same-origin
// check (login CSRF); one generic 401 for every failure (CWE-204); the passkey challenge is bound to this sign-in.
import { z } from "zod";
import { assertSameOrigin, json, open, readBody } from "@/lib/http";
import { liveChallenge } from "@/lib/mfa";
import { loginOptions } from "@/lib/passkeys";

const schema = z.object({ challenge: z.string().max(64) }).strict();

export const POST = open(async (req) => {
  assertSameOrigin(req);
  const b = await readBody(req, schema);
  const c = liveChallenge(b.challenge);
  return json(loginOptions(c.user_id, c.id_hash));
}, 20, "mfa-passkey-options");
