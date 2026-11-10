import { z } from "zod";
import { get, run, uid, now, audit, getSettings } from "@/lib/db";
import { createSession, cookieHeaders } from "@/lib/auth";
import { hashPassword } from "@/lib/crypto";
import { json, open, readBody, assertSameOrigin } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { config } from "@/lib/config";

// NIST SP 800-63B: length over composition rules; 10+ chars, max 256 to bound hashing cost.
const schema = z.object({
  email: z.string().trim().toLowerCase().email().max(255),
  name: z.string().trim().min(1).max(80),
  password: z.string().min(10, "Password must be at least 10 characters").max(256),
});

export const POST = open(async (req) => {
  assertSameOrigin(req);
  if (getSettings().registration_open !== "true") throw new ApiError(403, "Registration is closed", "registration_closed");
  const b = await readBody(req, schema);
  if (get("SELECT 1 FROM users WHERE email=?", b.email)) throw new ApiError(409, "An account with that email already exists", "exists");
  const id = uid();
  run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", id, b.email, b.name, "user", hashPassword(b.password), now());
  audit(id, "register");
  const { token, csrf } = createSession(id);
  return json({ user: { id, email: b.email, name: b.name, role: "user" }, csrf }, 201, { "Set-Cookie": cookieHeaders(token, csrf) });
}, config.registerPerMin, "register");
