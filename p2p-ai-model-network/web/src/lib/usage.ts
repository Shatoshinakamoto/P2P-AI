// Usage metering and quota enforcement. Admins are unlimited; regular users are capped by
// weighted tokens per calendar month (UTC), requests per day and concurrent requests.
// Per-user overrides (NULL = use admin default) live on the users row; defaults live in settings.
// SECURITY: every error path fails closed (CWE-754): invalid settings or DB errors throw, they never mean "unlimited".
// Admin unlimited is the ONLY unlimited path besides an explicit "unlimited" default-cap setting.
import { all, get, run, uid, now, getSettings } from "./db";
import { ApiError } from "./errors";
import { weightedTokens } from "./tokens";
import type { LimitsView, Role, Usage } from "./types";

type G = typeof globalThis & { __quotaPending?: Map<string, Tally>; __quotaUnmetered?: Map<string, Tally> };
type Tally = { tokens: number; requests: number };
const g = globalThis as G;
// In-flight reservations (requests admitted but not yet metered) so concurrent requests cannot jointly overshoot a cap.
const pending: Map<string, Tally> = (g.__quotaPending ??= new Map());
// Usage whose DB write failed; still counted against caps until restart rather than silently becoming free.
const unmetered: Map<string, Tally> = (g.__quotaUnmetered ??= new Map());
const tally = (m: Map<string, Tally>, id: string): Tally => m.get(id) ?? { tokens: 0, requests: 0 };

export function resetQuotaState() { pending.clear(); unmetered.clear(); }

/** Default-cap setting: a non-negative integer, or the explicit word "unlimited". Anything else is a config error (fail closed). */
function capSetting(s: Record<string, string>, key: string): number | null {
  const raw = String(s[key] ?? "").trim().toLowerCase();
  if (raw === "unlimited") return null;
  if (/^\d{1,15}$/.test(raw)) return Number(raw);
  throw new ApiError(503, `Quota configuration "${key}" is invalid`, "limit_misconfigured");
}

const monthStart = (t = new Date()) => Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), 1);
const dayStart = (t = new Date()) => Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate());

type UserCaps = { id: string; role: Role; monthly_token_cap: number | null; daily_request_cap: number | null; max_concurrent: number | null };

export function getLimits(userId: string): LimitsView {
  const u = get<UserCaps>("SELECT id, role, monthly_token_cap, daily_request_cap, max_concurrent FROM users WHERE id=?", userId);
  if (!u) throw new ApiError(401, "Unknown user");
  const s = getSettings();
  const used = get<{ t: number }>("SELECT COALESCE(SUM(weighted_tokens),0) t FROM usage_events WHERE user_id=? AND created_at>=?", userId, monthStart())!.t + tally(unmetered, userId).tokens;
  const reqs = get<{ c: number }>("SELECT COUNT(*) c FROM usage_events WHERE user_id=? AND created_at>=?", userId, dayStart())!.c + tally(unmetered, userId).requests;
  if (u.role === "admin") {
    return { unlimited: true, monthlyTokenCap: null, monthlyTokensUsed: used, dailyRequestCap: null, dailyRequestsUsed: reqs, maxConcurrent: null };
  }
  const pick = (own: number | null, key: string) => (own !== null ? own : capSetting(s, key));
  return {
    unlimited: false,
    monthlyTokenCap: pick(u.monthly_token_cap, "default_monthly_token_cap"),
    monthlyTokensUsed: used,
    dailyRequestCap: pick(u.daily_request_cap, "default_daily_request_cap"),
    dailyRequestsUsed: reqs,
    maxConcurrent: pick(u.max_concurrent, "default_max_concurrent"),
  };
}

function checkQuota(userId: string, estimatedWeighted: number): LimitsView {
  const l = getLimits(userId);
  if (l.unlimited) return l;
  const p = tally(pending, userId);
  if (!Number.isFinite(estimatedWeighted) || estimatedWeighted < 0) throw new ApiError(400, "Invalid token estimate", "invalid_request");
  if (l.dailyRequestCap !== null && l.dailyRequestsUsed + p.requests >= l.dailyRequestCap) {
    throw new ApiError(429, `Daily request cap reached (${l.dailyRequestCap}). Resets at 00:00 UTC.`, "daily_request_cap", { "Retry-After": "3600" });
  }
  if (l.monthlyTokenCap !== null && l.monthlyTokensUsed + p.tokens + estimatedWeighted > l.monthlyTokenCap) {
    throw new ApiError(429, `Monthly token cap reached (${l.monthlyTokensUsed}/${l.monthlyTokenCap}). Ask an admin to raise it.`, "monthly_token_cap", { "Retry-After": "86400" });
  }
  return l;
}

/** Pre-flight check using an estimate (prompt + reserved output). Throws 429 with a clear reason. */
export function assertWithinQuota(userId: string, estimatedWeighted: number): LimitsView {
  return checkQuota(userId, estimatedWeighted);
}

/**
 * Check the caps and reserve capacity in one synchronous step (no await between check and reserve, so
 * it is atomic within the process). Call release() once the request is metered or aborted; it is idempotent.
 */
export function reserveQuota(userId: string, estimatedWeighted: number): { limits: LimitsView; release: () => void } {
  const limits = checkQuota(userId, estimatedWeighted);
  if (limits.unlimited) return { limits, release: () => {} };
  const p = tally(pending, userId);
  pending.set(userId, { tokens: p.tokens + estimatedWeighted, requests: p.requests + 1 });
  let done = false;
  return {
    limits,
    release: () => {
      if (done) return;
      done = true;
      const c = tally(pending, userId);
      const n = { tokens: Math.max(0, c.tokens - estimatedWeighted), requests: Math.max(0, c.requests - 1) };
      if (n.requests === 0 && n.tokens === 0) pending.delete(userId);
      else pending.set(userId, n);
    },
  };
}

export function recordUsage(e: { userId: string; projectId?: string | null; apiKeyId?: string | null; model: string; usage: Usage; durationMs: number; source: string }) {
  let w = e.usage.prompt_tokens + e.usage.completion_tokens;
  try {
    w = weightedTokens(e.usage, Number(getSettings().completion_weight) || 1);
    run(
      "INSERT INTO usage_events(id,user_id,project_id,api_key_id,model,prompt_tokens,completion_tokens,weighted_tokens,duration_ms,source,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
      uid(), e.userId, e.projectId ?? null, e.apiKeyId ?? null, e.model, e.usage.prompt_tokens, e.usage.completion_tokens, w, Math.round(e.durationMs), e.source, now(),
    );
  } catch (err) {
    // SECURITY: a failed meter write must not become free usage; keep it counted in memory and surface the error.
    const u = tally(unmetered, e.userId);
    unmetered.set(e.userId, { tokens: u.tokens + w, requests: u.requests + 1 });
    throw err;
  }
}
export function usageSummary(userId: string | null, days = 30) {
  const since = now() - days * 86_400_000;
  const where = userId ? "AND user_id=?" : "";
  const args = userId ? [since, userId] : [since];
  const totals = get<{ requests: number; prompt: number; completion: number; weighted: number }>(
    `SELECT COUNT(*) requests, COALESCE(SUM(prompt_tokens),0) prompt, COALESCE(SUM(completion_tokens),0) completion, COALESCE(SUM(weighted_tokens),0) weighted FROM usage_events WHERE created_at>=? ${where}`,
    ...args,
  )!;
  const daily = all<{ day: string; weighted: number; requests: number }>(
    `SELECT strftime('%Y-%m-%d', created_at/1000, 'unixepoch') day, SUM(weighted_tokens) weighted, COUNT(*) requests FROM usage_events WHERE created_at>=? ${where} GROUP BY day ORDER BY day`,
    ...args,
  );
  const byModel = all<{ model: string; weighted: number; requests: number }>(
    `SELECT model, SUM(weighted_tokens) weighted, COUNT(*) requests FROM usage_events WHERE created_at>=? ${where} GROUP BY model ORDER BY weighted DESC`,
    ...args,
  );
  return { totals, daily, byModel };
}
