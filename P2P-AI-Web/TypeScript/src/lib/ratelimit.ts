// In-memory sliding-window rate limiter + concurrency gate (per process).
// SECURITY: protects the gateway from flooding (CWE-770, NIST SC-5). For multi-instance deployments
// swap the Map for Redis (documented in docs/SECURITY.md).
import { ApiError } from "./errors";

type G = typeof globalThis & { __rl?: Map<string, number[]>; __conc?: Map<string, number> };
const g = globalThis as G;
const hits: Map<string, number[]> = (g.__rl ??= new Map<string, number[]>());
const inflight: Map<string, number> = (g.__conc ??= new Map<string, number>());

function assertValidLimit(limit: number, windowMs: number) {
  // SECURITY: fail closed. A NaN/negative limit or window would otherwise compare false and disable limiting (CWE-754/CWE-1284).
  if (!Number.isFinite(limit) || limit < 0 || !Number.isFinite(windowMs) || windowMs <= 0) {
    throw new ApiError(503, "Rate limit configuration is invalid", "limit_misconfigured");
  }
}

function blocked(limit: number, windowMs: number, nowMs: number, oldest: number) {
  const retry = Math.max(1, Math.ceil((windowMs - (nowMs - oldest)) / 1000));
  return new ApiError(429, "Rate limit exceeded. Slow down and retry shortly.", "rate_limited", {
    "Retry-After": String(retry),
    "X-RateLimit-Limit": String(limit),
    "X-RateLimit-Remaining": "0",
  });
}

export function rateLimit(key: string, limit: number, windowMs: number, nowMs = Date.now()) {
  assertValidLimit(limit, windowMs);
  const arr = (hits.get(key) ?? []).filter((t) => nowMs - t < windowMs);
  if (arr.length >= limit) {
    hits.set(key, arr);
    throw blocked(limit, windowMs, nowMs, arr[0] ?? nowMs);
  }
  arr.push(nowMs);
  hits.set(key, arr);
  if (hits.size > 50_000) for (const [k, v] of hits) if (!v.some((t) => nowMs - t < windowMs)) hits.delete(k);
  return { remaining: limit - arr.length, limit };
}

/** Throws 429 if `key` already has `limit` recorded failures in the window (does not record a hit). */
export function assertNotThrottled(key: string, limit: number, windowMs: number, nowMs = Date.now()) {
  assertValidLimit(limit, windowMs);
  const arr = (hits.get(key) ?? []).filter((t) => nowMs - t < windowMs);
  if (arr.length >= limit) throw blocked(limit, windowMs, nowMs, arr[0] ?? nowMs);
}

export function recordFailure(key: string, nowMs = Date.now()) {
  const arr = hits.get(key) ?? [];
  arr.push(nowMs);
  if (arr.length > 1000) arr.splice(0, arr.length - 1000); // bound memory per key
  hits.set(key, arr);
}

export function clearKey(key: string) {
  hits.delete(key);
}

/** Acquire a concurrency slot; returns a release function. Check-and-increment is synchronous, hence atomic per process. */
export function acquire(key: string, max: number | null): () => void {
  if (max !== null && (!Number.isFinite(max) || max < 0)) throw new ApiError(503, "Concurrency configuration is invalid", "limit_misconfigured");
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
