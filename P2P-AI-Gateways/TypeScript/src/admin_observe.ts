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
 *  - Admin source allow-list (GATEWAY_ADMIN_ALLOW_CIDRS): admin API paths answer 403 to any other TCP peer address before the
 *    key is checked (NIST AC-3(7), SC-7; CWE-284). It narrows access and never widens it.
 *  - Opt-in persistence (GATEWAY_ADMIN_HISTORY_FILE): owner-only file written atomically, read with a size cap, events past
 *    GATEWAY_ADMIN_HISTORY_DAYS dropped, a damaged file ignored (NIST AU-4, AU-11; CWE-732, CWE-770).
 * Limits: per process; without the file, lost on restart. Ship the access log for long-term records.
 */
import { existsSync, renameSync, statSync, readFileSync, writeFileSync } from "node:fs";
import { BlockList, isIP } from "node:net";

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
  changes: AuditEvent[] = [];
  denied: AuditEvent[] = [];
  dirty = false;

  /** Note the result of one request when it touched an admin path (a change, or a 401/403 refusal). */
  record(method: string, path: string, ip: string, keyId: string, status: number): void {
    if (!isAdminPath(path)) return;
    let kind: AuditEvent["kind"];
    if (status === 401 || status === 403) kind = "denied";
    else if (method !== "GET" && method !== "HEAD" && method !== "OPTIONS") kind = "change";
    else return;
    const ev: AuditEvent = { at: Math.floor(Date.now() / 1000), kind, method, path: path.slice(0, AUDIT_PATH_MAX), key_id: keyId, ip, status };
    this.dirty = true;
    const ring = kind === "denied" ? this.denied : this.changes;
    ring.push(ev);
    const max = kind === "denied" ? AUDIT_DENIED_MAX : AUDIT_CHANGES_MAX;
    if (ring.length > max) ring.splice(0, ring.length - max);
  }

  view(n = 300): AuditEvent[] {
    return [...this.changes, ...this.denied].sort((a, b) => b.at - a.at).slice(0, n);
  }
}

export interface Bucket { tokens: number; requests: number; byKey: Map<string, number> }

export class UsageHistory {
  buckets = new Map<number, Bucket>();
  dirty = false;

  add(keyId: string, tokens: number): void {
    this.dirty = true;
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

export const ADMIN_ALLOW_MAX = 32;
const HISTORY_MAX_BYTES = 8 << 20;

/** GATEWAY_ADMIN_ALLOW_CIDRS entries (CIDR blocks or single addresses) as a matcher; throws Error on a bad entry. */
export function parseAdminAllow(entries: string[]): BlockList | null {
  if (entries.length > ADMIN_ALLOW_MAX) throw new Error("GATEWAY_ADMIN_ALLOW_CIDRS lists at most 32 entries");
  if (entries.length === 0) return null;
  const bl = new BlockList();
  const bad = () => new Error("GATEWAY_ADMIN_ALLOW_CIDRS must list CIDR blocks or IP addresses");
  for (const e of entries) {
    if (e.includes("%")) throw bad();
    const [addr, bits, extra] = e.split("/");
    const fam = isIP(addr); // 4, 6 or 0
    if (!fam || extra !== undefined) throw bad();
    const type = fam === 4 ? "ipv4" : "ipv6";
    if (bits === undefined) bl.addAddress(addr, type);
    else {
      const n = Number(bits);
      if (!/^\d{1,3}$/.test(bits) || n > (fam === 4 ? 32 : 128)) throw bad();
      bl.addSubnet(addr, n, type);
    }
  }
  return bl;
}

/** True when no list is set or ip is in it. An address that does not parse is refused when a list is set. */
export function adminSourceAllowed(list: BlockList | null, ip: string): boolean {
  if (!list) return true;
  const m = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(ip);
  if (m) ip = m[1];
  const fam = isIP(ip);
  if (!fam) return false;
  return list.check(ip, fam === 4 ? "ipv4" : "ipv6");
}

/** Write the trail and the history atomically and owner-only (only when something changed). */
export function saveHistory(path: string, audit: AuditLog, usage: UsageHistory, days: number): void {
  if (!path || !(audit.dirty || usage.dirty)) return;
  audit.dirty = usage.dirty = false;
  const oldest = Math.floor(Date.now() / 1000) - days * 86400;
  const body = {
    version: 1, changes: audit.changes.filter((e) => e.at >= oldest), denied: audit.denied.filter((e) => e.at >= oldest),
    usage: Object.fromEntries([...usage.buckets].map(([t, b]) => [String(t), { tokens: b.tokens, requests: b.requests, by_key: Object.fromEntries(b.byKey) }])),
  };
  try {
    const tmp = path + ".tmp";
    writeFileSync(tmp, JSON.stringify(body), { mode: 0o600 }); // SECURITY: owner-only (CWE-732)
    renameSync(tmp, path);
  } catch (e) {
    audit.dirty = true; // retry on the next tick
    console.warn("saving GATEWAY_ADMIN_HISTORY_FILE failed; retrying");
  }
}

/** Restore the trail and the history; problems are logged and the gateway starts with empty history. */
export function loadHistory(path: string, audit: AuditLog, usage: UsageHistory, days: number): void {
  if (!path || !existsSync(path)) return;
  try {
    if (statSync(path).size > HISTORY_MAX_BYTES) { console.warn("GATEWAY_ADMIN_HISTORY_FILE is too large; ignoring it"); return; }
    const d = JSON.parse(readFileSync(path, "utf8"));
    if (d?.version !== 1) throw new Error("version");
    const now = Math.floor(Date.now() / 1000), oldest = now - days * 86400;
    const keep = (l: unknown, cap: number): AuditEvent[] => (Array.isArray(l) ? l : [])
      .filter((e: any) => e && Number.isInteger(e.at) && e.at >= oldest && e.at <= now + 60)
      .map((e: any): AuditEvent => ({ at: e.at, kind: e.kind === "denied" ? "denied" : "change", method: String(e.method ?? "").slice(0, 16),
        path: String(e.path ?? "").slice(0, AUDIT_PATH_MAX), key_id: String(e.key_id ?? "").slice(0, 64), ip: String(e.ip ?? "").slice(0, 64), status: Number(e.status) | 0 }))
      .slice(-cap);
    audit.changes = keep(d.changes, AUDIT_CHANGES_MAX);
    audit.denied = keep(d.denied, AUDIT_DENIED_MAX);
    for (const [ts, b] of Object.entries<any>(d.usage ?? {})) {
      const t = Number(ts);
      if (t % 3600 === 0 && t >= now - USAGE_HOURS * 3600 && t <= now && Object.keys(b.by_key).length <= USAGE_KEYS_PER_HOUR + 1) {
        usage.buckets.set(t, { tokens: Number(b.tokens) || 0, requests: Number(b.requests) || 0,
          byKey: new Map(Object.entries<any>(b.by_key).map(([k, v]) => [k.slice(0, 64), Number(v) || 0])) });
      }
    }
  } catch { console.warn("GATEWAY_ADMIN_HISTORY_FILE is not valid; starting with empty admin history"); }
}
