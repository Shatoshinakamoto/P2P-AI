// POST /api/auth/mfa/passkeys {credential, name?} - finishes adding a passkey with the browser's answer to
// navigator.credentials.create. When it is the account's first second factor, MFA turns on and the response carries
// 10 recovery codes (shown once); other sessions are signed out. See src/lib/passkeys.ts.
// SECURITY: session only, CSRF checked by authed(), closed body shape with bounded base64url fields (CWE-20,
// CWE-400); the verifier (webauthn.ts) checks origin, RP ID, challenge, user verification and algorithm.
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { finishRegistration } from "@/lib/passkeys";
import { sessionHash } from "../session";

const b64u = (max: number) => z.string().max(max).regex(/^[A-Za-z0-9_-]*$/);
const schema = z.object({
  name: z.string().max(64).default(""),
  credential: z.object({
    id: b64u(1400), rawId: b64u(1400), type: z.literal("public-key"),
    response: z.object({ clientDataJSON: b64u(6000), attestationObject: b64u(22000) }).strict(),
  }).strict(),
}).strict();

export const POST = authed(async (req, ctx) => {
  const keep = sessionHash(req, ctx);
  const b = await readBody(req, schema);
  return json(finishRegistration(ctx.id, b.credential, b.name, keep), 201);
}, { limit: { perMin: 10 } });
