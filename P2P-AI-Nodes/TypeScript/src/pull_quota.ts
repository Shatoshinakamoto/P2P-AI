// Model disk quota for load_model pulls (NODE-SPEC section 4.1; shared vectors "pull_quota").
//
// Purpose: with allow_pull a signed load_model for a model that is not installed makes the provider's Ollama download
// it. Without a bound, a gateway (or anyone holding its signing key) could fill the provider's disk. Config
// max_model_disk_gb sets how much disk the installed models may use; PullQuota decides, step by step, whether a pull
// may start, go on, and be kept.
//
// Inputs / trust boundaries: the operator's config (trusted), the node's own Ollama /api/tags sizes and /api/pull
// progress objects (the provider's own backend; every field is type-checked before use).
// Outputs: a verdict string ("" = go on) that node.ts maps to a command result with resultOf().
//
// Security controls:
//   - CWE-400 / CWE-770: no quota refuses every pull (deny by default); a pull is refused when the installed models
//     already fill the quota, stopped as soon as its announced layer sizes would cross it, and checked again against
//     /api/tags afterwards.
//   - CWE-1284 / CWE-20 / CWE-190: only a string digest with a numeric (typeof "number", so never a boolean or a
//     numeric string) total >= 0 counts; totals are floored and capped at 2^51; at most 64 layers; the installed-size
//     sum saturates at 2^53, the largest exactly representable integer, so every comparison against a quota (at most
//     2^50) is exact. NODE-SPEC 4.1 allows a node to stop the sum anywhere at or above 2^51.
//
// Dependencies: none (Node.js standard library only).

/** Config upper bound for max_model_disk_gb (2^50 bytes, far above any disk). */
export const MAX_MODEL_DISK_GB = 1048576;
/** Above every quota; 64 of them plus USED_CAP still compare exactly against any quota. */
export const TOTAL_CAP = 2 ** 51;
/** Where usedBytes stops adding: Number.MAX_SAFE_INTEGER + 1, so the sum below it is exact (CWE-190). */
export const USED_CAP = 2 ** 53;
export const MAX_LAYERS = 64;

export const UNSET = "disk_quota_unset";
export const EXCEEDED = "disk_quota_exceeded";
export const FAILED = "pull_failed";

/** Maps a verdict to the command result [code, message] NODE-SPEC section 4.1 lists. */
export function resultOf(verdict: string): [string, string] {
  if (verdict === UNSET) return ["permission_denied", UNSET];
  if (verdict === EXCEEDED) return ["resource_exhausted", EXCEEDED];
  return ["internal", "pull failed"];
}

/** floor(max_model_disk_gb * 2^30) for a validated config value (0..MAX_MODEL_DISK_GB). */
export function quotaBytes(gb: number): number {
  return gb > 0 ? Math.floor(gb * 2 ** 30) : 0;
}

/**
 * The size the quota counts for one /api/tags `size` value: anything but a positive number is 0; floored; at most 2^51.
 * SECURITY: a boolean, a numeric string, null or a huge value cannot distort the sum (CWE-1287, CWE-190).
 */
export function capSize(v: unknown): number {
  if (typeof v !== "number" || !Number.isFinite(v) || !(v > 0)) return 0;
  return v > TOTAL_CAP ? TOTAL_CAP : Math.floor(v);
}

/** Sum of the installed models' sizes (already capSize'd by OllamaClient.tags), saturating at USED_CAP (CWE-190). */
export function usedBytes(sizes: Iterable<number>): number {
  let total = 0;
  for (const s of sizes) {
    if (!(s > 0)) continue;
    total = Math.min(total + Math.min(s, TOTAL_CAP), USED_CAP);
  }
  return total;
}

/**
 * The quota steps for one pull: start(), then feed() per progress object, then finish() after the stream. Each returns
 * "" to go on, or UNSET, EXCEEDED or FAILED. One instance per pull; node.ts runs one pull at a time under its model lock.
 */
export class PullQuota {
  private layers = new Map<string, number>();
  private success = false;
  /** @param quota bytes (0 = no quota set) @param used bytes the installed models use before the pull */
  constructor(private quota: number, private used: number) {}

  start(): string {
    // SECURITY: deny by default; a pull needs an explicit quota (CWE-770).
    if (this.quota <= 0) return UNSET;
    if (this.used >= this.quota) return EXCEEDED;
    return "";
  }

  feed(ev: unknown): string {
    if (ev === null || typeof ev !== "object" || Array.isArray(ev)) return "";
    const o = ev as Record<string, unknown>;
    if (o.error !== undefined && o.error !== null) return FAILED; // "error": null is not an error
    if (o.status === "success") this.success = true;
    const d = o.digest, t = o.total;
    // SECURITY: typeof "number" excludes booleans and numeric strings (CWE-1287); !(t >= 0) excludes negatives and NaN.
    if (typeof d !== "string" || typeof t !== "number" || !(t >= 0)) return "";
    const ti = t > TOTAL_CAP ? TOTAL_CAP : Math.floor(t);
    if (!this.layers.has(d)) {
      // SECURITY: a bounded layer table (CWE-770).
      if (this.layers.size >= MAX_LAYERS) return FAILED;
      this.layers.set(d, 0);
    }
    this.layers.set(d, Math.max(this.layers.get(d)!, ti)); // a layer keeps the largest total reported for it
    let sum = this.used;
    for (const v of this.layers.values()) sum += v; // exact while below 2^53, and far above any quota beyond it
    // SECURITY: stop the download before it can cross the quota (CWE-400).
    if (sum > this.quota) return EXCEEDED;
    return "";
  }

  finish(usedAfter: number): string {
    if (!this.success) return FAILED;
    if (usedAfter > this.quota) return EXCEEDED;
    return "";
  }
}
