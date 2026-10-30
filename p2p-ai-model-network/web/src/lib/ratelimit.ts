// In-memory sliding-window rate limiter + concurrency gate (per process).
// SECURITY: protects the gateway from flooding (CWE-770, NIST SC-5). For multi-instance deployments
// swap the Map for Redis (documented in docs/SECURITY.md).
import { ApiError } from "./errors";

type G = typeof globalThis & { __rl?: Map<string, number[]>; __conc?: Map<string, number> };
const g = globalThis as G;
const hits: Map<string, number[]> = (g.__rl ??= new Map<string, number[]>());
const inflight: Map<string, number> = (g.__conc ??= new Map<string, number>());

export function rateLimit(key: string, limit: number, windowMs: number, nowMs = Date.now()) {
  const arr = (hits.get(key) ?? []).filter((t) => nowMs - t < windowMs);
  if (arr.length >= limit) {
    hits.set(key, arr);
    const retry = Math.max(1, Math.ceil((windowMs - (nowMs - arr[0])) / 1000));
    throw new ApiError(429, "Rate limit exceeded. Slow down and retry shortly.", "rate_limited", {
      "Retry-After": String(retry),
      "X-RateLimit-Limit": String(limit),
      "X-RateLimit-Remaining": "0",
    });
  }
  arr.push(nowMs);
  hits.set(key, arr);
  if (hits.size > 50_000) for (const [k, v] of hits) if (!v.some((t) => nowMs - t < windowMs)) hits.delete(k);
  return { remaining: limit - arr.length, limit };
}

/** Acquire a concurrency slot; returns a release function. */
export function acquire(key: string, max: number | null): () => void {
  const cur = inflight.get(key) ?? 0;
  if (max !== null && cur >= max) {
    throw new ApiError(429, `Too many concurrent requests (max ${max}).`, "too_many_concurrent", { "Retry-After": "2" });
  }
  inflight.set(key, cur + 1);
  let done = false;
  return () => {
    if (done) return;
    done = true;
    const n = (inflight.get(key) ?? 1) - 1;
    if (n <= 0) inflight.delete(key);
    else inflight.set(key, n);
  };
}

export function resetRateLimits() {
  hits.clear();
  inflight.clear();
}
