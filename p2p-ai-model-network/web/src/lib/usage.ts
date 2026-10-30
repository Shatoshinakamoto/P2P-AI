// Usage metering and quota enforcement. Admins are unlimited; regular users are capped by
// weighted tokens per calendar month (UTC), requests per day and concurrent requests.
// Per-user overrides (NULL = use admin default) live on the users row; defaults live in settings.
import { all, get, run, uid, now, getSettings, numSetting } from "./db";
import { ApiError } from "./errors";
import { weightedTokens } from "./tokens";
import type { LimitsView, Role, Usage } from "./types";

const monthStart = (t = new Date()) => Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), 1);
const dayStart = (t = new Date()) => Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate());

type UserCaps = { id: string; role: Role; monthly_token_cap: number | null; daily_request_cap: number | null; max_concurrent: number | null };

export function getLimits(userId: string): LimitsView {
  const u = get<UserCaps>("SELECT id, role, monthly_token_cap, daily_request_cap, max_concurrent FROM users WHERE id=?", userId);
  if (!u) throw new ApiError(401, "Unknown user");
  const s = getSettings();
  const used = get<{ t: number }>("SELECT COALESCE(SUM(weighted_tokens),0) t FROM usage_events WHERE user_id=? AND created_at>=?", userId, monthStart())!.t;
  const reqs = get<{ c: number }>("SELECT COUNT(*) c FROM usage_events WHERE user_id=? AND created_at>=?", userId, dayStart())!.c;
  if (u.role === "admin") {
    return { unlimited: true, monthlyTokenCap: null, monthlyTokensUsed: used, dailyRequestCap: null, dailyRequestsUsed: reqs, maxConcurrent: null };
  }
  const pick = (own: number | null, key: string) => (own !== null ? own : numSetting(s, key) || null);
  return {
    unlimited: false,
    monthlyTokenCap: pick(u.monthly_token_cap, "default_monthly_token_cap"),
    monthlyTokensUsed: used,
    dailyRequestCap: pick(u.daily_request_cap, "default_daily_request_cap"),
    dailyRequestsUsed: reqs,
    maxConcurrent: pick(u.max_concurrent, "default_max_concurrent"),
  };
}

/** Pre-flight check using an estimate (prompt + reserved output). Throws 429 with a clear reason. */
export function assertWithinQuota(userId: string, estimatedWeighted: number): LimitsView {
  const l = getLimits(userId);
  if (l.unlimited) return l;
  if (l.dailyRequestCap !== null && l.dailyRequestsUsed >= l.dailyRequestCap) {
    throw new ApiError(429, `Daily request cap reached (${l.dailyRequestCap}). Resets at 00:00 UTC.`, "daily_request_cap", { "Retry-After": "3600" });
  }
  if (l.monthlyTokenCap !== null && l.monthlyTokensUsed + estimatedWeighted > l.monthlyTokenCap) {
    throw new ApiError(429, `Monthly token cap reached (${l.monthlyTokensUsed}/${l.monthlyTokenCap}). Ask an admin to raise it.`, "monthly_token_cap", { "Retry-After": "86400" });
  }
  return l;
}

export function recordUsage(e: { userId: string; projectId?: string | null; apiKeyId?: string | null; model: string; usage: Usage; durationMs: number; source: string }) {
  const w = weightedTokens(e.usage, Number(getSettings().completion_weight) || 1);
  run(
    "INSERT INTO usage_events(id,user_id,project_id,api_key_id,model,prompt_tokens,completion_tokens,weighted_tokens,duration_ms,source,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
    uid(), e.userId, e.projectId ?? null, e.apiKeyId ?? null, e.model, e.usage.prompt_tokens, e.usage.completion_tokens, w, Math.round(e.durationMs), e.source, now(),
  );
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
