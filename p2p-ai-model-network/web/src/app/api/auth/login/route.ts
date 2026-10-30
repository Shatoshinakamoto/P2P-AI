import { z } from "zod";
import { get, audit } from "@/lib/db";
import { createSession, cookieHeaders } from "@/lib/auth";
import { verifyPassword, hashPassword } from "@/lib/crypto";
import { json, open, readBody, clientIp } from "@/lib/http";
import { rateLimit } from "@/lib/ratelimit";
import { ApiError } from "@/lib/errors";

const schema = z.object({ email: z.string().trim().toLowerCase().email().max(255), password: z.string().min(1).max(256) });
const DUMMY = hashPassword("dummy-password-for-timing");

export const POST = open(async (req) => {
  const body = await readBody(req, schema);
  // SECURITY: throttle per IP and per account to blunt credential stuffing/brute force (CWE-307, ASVS V2.2).
  rateLimit(`login-acct:${body.email}`, 8, 15 * 60_000);
  const u = get<{ id: string; name: string; role: string; password_hash: string; disabled: number }>("SELECT id,name,role,password_hash,disabled FROM users WHERE email=?", body.email);
  const ok = verifyPassword(body.password, u?.password_hash ?? DUMMY); // constant work whether or not user exists
  if (!u || !ok || u.disabled) {
    audit(null, "login_failed", `${body.email} ip=${clientIp(req)}`);
    throw new ApiError(401, "Invalid email or password", "bad_credentials");
  }
  const { token, csrf } = createSession(u.id);
  audit(u.id, "login");
  return json({ user: { id: u.id, email: body.email, name: u.name, role: u.role }, csrf }, 200, { "Set-Cookie": cookieHeaders(token, csrf) });
}, 20, "login");
