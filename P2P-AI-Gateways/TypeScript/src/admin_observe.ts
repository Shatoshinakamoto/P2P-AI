/**
 * Admin audit trail and hourly usage history (the same routes and JSON as the Go gateway's admin_observe.go).
 *
 * Routes (admin only): GET /v1/admin/audit, GET /v1/admin/usage/history?hours=1..168.
 *
 * Trust boundary: every request to an admin path (method, path, client address, key id, status).
 *
 * Security controls:
 *  - Every non-GET request to an admin path and every 401/403 on one is recorded (NIST AU-2, AU-3, AU-12; CWE-778).
 *    The trail holds method, path, key id, address and status only: never bodies, key secrets or tokens (CWE-532).
 *  - Two bounded rings (500 changes, 200 refusals) so refused requests cannot push out real changes (CWE-770).
 *  - Usage history keeps counters only, in memory, 7 days of hourly buckets, 64 keys per bucket (CWE-770).
 * Limits: per process, in memory, lost on restart. Ship the access log for long-term records.
 */
export const AUDIT_CHANGES_MAX = 500;
export const AUDIT_DENIED_MAX = 200;
const AUDIT_PATH_MAX = 120; // the path of a refused request is client text
export const USAGE_HOURS = 168;
const USAGE_KEYS_PER_HOUR = 64;

/** Admin-only API paths, as in the Go gateway's isAdminPath (the toolkit stats route does not exist here). */
export function isAdminPath(p: string): boolean {
  return p === "/v1/status" || p === "/v1/admin" || p.startsWith("/v1/admin/") || p === "/api/pull";
}

export interface AuditEvent { at: number; kind: "change" | "denied"; method: string; path: string; key_id: string; ip: string; status: number }

export class AuditLog {
  private changes: AuditEvent[] = [];
  private denied: AuditEvent[] = [];

  /** Note the result of one request when it touched an admin path (a change, or a 401/403 refusal). */
  record(method: string, path: string, ip: string, keyId: string, status: number): void {
    if (!isAdminPath(path)) return;
    let kind: AuditEvent["kind"];
    if (status === 401 || status === 403) kind = "denied";
    else if (method !== "GET" && method !== "HEAD" && method !== "OPTIONS") kind = "change";
    else return;
    const ev: AuditEvent = { at: Math.floor(Date.now() / 1000), kind, method, path: path.slice(0, AUDIT_PATH_MAX), key_id: keyId, ip, status };
    const ring = kind === "denied" ? this.denied : this.changes;
    ring.push(ev);
    const max = kind === "denied" ? AUDIT_DENIED_MAX : AUDIT_CHANGES_MAX;
    if (ring.length > max) ring.splice(0, ring.length - max);
  }

  view(n = 300): AuditEvent[] {
    return [...this.changes, ...this.denied].sort((a, b) => b.at - a.at).slice(0, n);
  }
}

interface Bucket { tokens: number; requests: number; byKey: Map<string, number> }

export class UsageHistory {
  private buckets = new Map<number, Bucket>();

  add(keyId: string, tokens: number): void {
    const hour = Math.floor(Date.now() / 1000 / 3600) * 3600;
    let b = this.buckets.get(hour);
    if (!b) {
      b = { tokens: 0, requests: 0, byKey: new Map() };
      this.buckets.set(hour, b);
      for (const t of [...this.buckets.keys()]) if (t < hour - USAGE_HOURS * 3600) this.buckets.delete(t);
    }
    b.tokens += tokens; b.requests += 1;
    if (!b.byKey.has(keyId) && b.byKey.size >= USAGE_KEYS_PER_HOUR) keyId = "other";
    b.byKey.set(keyId, (b.byKey.get(keyId) ?? 0) + tokens);
  }

  view(hours = USAGE_HOURS): Record<string, unknown> {
    if (hours < 1 || hours > USAGE_HOURS) hours = USAGE_HOURS;
    const now = Math.floor(Date.now() / 1000 / 3600) * 3600;
    const rows: { start: number; tokens: number; requests: number }[] = [];
    const perKey = new Map<string, number>();
    for (let i = hours - 1; i >= 0; i--) {
      const t = now - i * 3600, b = this.buckets.get(t);
      rows.push({ start: t, tokens: b?.tokens ?? 0, requests: b?.requests ?? 0 });
      if (b) for (const [k, v] of b.byKey) perKey.set(k, (perKey.get(k) ?? 0) + v);
    }
    const top = [...perKey].map(([key_id, tokens]) => ({ key_id, tokens })).sort((a, b) => b.tokens - a.tokens).slice(0, 10);
    return { bucket_s: 3600, buckets: rows, top_keys: top, replica_only: true };
  }
}
