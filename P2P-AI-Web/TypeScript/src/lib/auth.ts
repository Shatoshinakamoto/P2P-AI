// Authentication: opaque random session tokens (stored only as SHA-256), httpOnly cookie, per-session CSRF
// token (double-submit), and hashed API keys for programmatic access.
// SECURITY: ASVS V3 (session mgmt), V4 (access control); NIST IA-5, SC-23. Revocable server-side sessions.
import { all, get, run, uid, now } from "./db";
import { randomToken, sha256 } from "./crypto";
import { ApiError } from "./errors";
import { config } from "./config";
import type { Role, SessionUser } from "./types";

export const SESSION_COOKIE = "p2p_session";
export const CSRF_COOKIE = "p2p_csrf";

export type AuthContext = SessionUser & { via: "session" | "apikey"; apiKeyId?: string };

const MAX_SESSIONS_PER_USER = 10;

export function createSession(userId: string) {
  const token = randomToken(32); // SECURITY: 256-bit CSPRNG id; only its SHA-256 is stored (CWE-330/CWE-312)
  const csrf = randomToken(24);
  run("INSERT INTO sessions(id_hash,user_id,csrf,expires_at,created_at) VALUES(?,?,?,?,?)", sha256(token), userId, csrf, now() + config.sessionTtlSec * 1000, now());
  run("DELETE FROM sessions WHERE expires_at < ?", now());
  // SECURITY: bound concurrent sessions per user (resource exhaustion, ASVS V3.3).
  run(
    "DELETE FROM sessions WHERE user_id=? AND id_hash NOT IN (SELECT id_hash FROM sessions WHERE user_id=? ORDER BY created_at DESC, rowid DESC LIMIT ?)",
    userId, userId, MAX_SESSIONS_PER_USER,
  );
  return { token, csrf };
}

export function destroySession(token: string) {
  run("DELETE FROM sessions WHERE id_hash=?", sha256(token));
}

/** Revokes every session of a user (disable, password reset, forced logout). */
export function destroyUserSessions(userId: string) {
  run("DELETE FROM sessions WHERE user_id=?", userId);
}

export function cookieHeaders(token: string | null, csrf: string | null): string[] {
  const secure = config.secureCookies ? "; Secure" : "";
  const age = config.sessionTtlSec;
  if (!token) {
    return [`${SESSION_COOKIE}=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0${secure}`, `${CSRF_COOKIE}=; Path=/; SameSite=Lax; Max-Age=0${secure}`];
  }
  return [
    `${SESSION_COOKIE}=${token}; Path=/; HttpOnly; SameSite=Lax; Max-Age=${age}${secure}`,
    `${CSRF_COOKIE}=${csrf}; Path=/; SameSite=Lax; Max-Age=${age}${secure}`,
  ];
}

export function readCookie(req: Request, name: string): string | null {
  const raw = req.headers.get("cookie");
  if (!raw) return null;
  for (const part of raw.split(";")) {
    const i = part.indexOf("=");
    if (i > 0 && part.slice(0, i).trim() === name) return part.slice(i + 1).trim();
  }
  return null;
}

type UserRow = { id: string; email: string; name: string; role: Role; disabled: number };

export function authenticate(req: Request): AuthContext | null {
  const bearer = req.headers.get("authorization");
  if (bearer?.toLowerCase().startsWith("bearer ")) {
    const key = bearer.slice(7).trim();
    if (!key.startsWith("p2p_sk_")) return null;
    const row = get<UserRow & { key_id: string }>(
      "SELECT u.id,u.email,u.name,u.role,u.disabled,k.id key_id FROM api_keys k JOIN users u ON u.id=k.user_id WHERE k.key_hash=? AND k.revoked=0",
      sha256(key),
    );
    if (!row || row.disabled) return null;
    run("UPDATE api_keys SET last_used_at=? WHERE id=?", now(), row.key_id);
    return { id: row.id, email: row.email, name: row.name, role: row.role, csrf: "", via: "apikey", apiKeyId: row.key_id };
  }
  const token = readCookie(req, SESSION_COOKIE);
  if (!token) return null;
  const row = get<UserRow & { csrf: string }>(
    "SELECT u.id,u.email,u.name,u.role,u.disabled,s.csrf FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.id_hash=? AND s.expires_at>?",
    sha256(token), now(),
  );
  if (!row || row.disabled) return null;
  return { id: row.id, email: row.email, name: row.name, role: row.role, csrf: row.csrf, via: "session" };
}

export function createApiKey(userId: string, name: string) {
  const key = `p2p_sk_${randomToken(30)}`;
  const id = uid();
  run("INSERT INTO api_keys(id,user_id,name,prefix,key_hash,created_at) VALUES(?,?,?,?,?,?)", id, userId, name, key.slice(0, 12), sha256(key), now());
  return { id, key }; // the plaintext key is shown exactly once
}

export const listApiKeys = (userId: string) =>
  all<{ id: string; name: string; prefix: string; created_at: number; last_used_at: number | null }>(
    "SELECT id,name,prefix,created_at,last_used_at FROM api_keys WHERE user_id=? AND revoked=0 ORDER BY created_at DESC", userId);

export function requireRole(ctx: AuthContext | null, role?: Role): AuthContext {
  if (!ctx) throw new ApiError(401, "Authentication required", "unauthenticated");
  if (role === "admin" && ctx.role !== "admin") throw new ApiError(403, "Admin access required", "forbidden");
  return ctx;
}
