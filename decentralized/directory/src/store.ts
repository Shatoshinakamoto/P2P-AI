// File: decentralized/directory/src/store.ts
// Purpose: in-memory advertisement store for the discovery directory (design section 5.3).
// Security controls: only advertisements that pass verifyAdvert are stored (CWE-345); the higher seq wins and an
//   equal or lower seq is refused (replay, CWE-294); record count is capped and expired records are dropped
//   (CWE-770); nothing here fetches a URL a publisher names (no SSRF, CWE-918). State is rebuilt as gateways
//   re-publish, so the directory needs no disk.
import { Advert, shouldReplace, verifyAdvert, AdvertError } from "../../protocol/src/index.js";

export type PublishResult = { ok: true; id: string } | { ok: false; error: AdvertError | "stale_seq" | "full" | "source_limit" };

export class Store {
  private records = new Map<string, { advert: Advert; text: string; source: string }>();
  /** Distinct gateway ids each publishing source currently holds (bounded by the record cap). */
  private held = new Map<string, number>();
  /**
   * @param max maximum number of distinct gateways kept (default 5000).
   * @param allowPrivate INSECURE — DEV ONLY.
   * @param maxPerSource most distinct gateway ids one source address may hold at once (default 20; 0 = no limit).
   *   SECURITY: advertisements cost nothing to sign, so without this one source could fill every slot with throw-away
   *   keys and lock honest gateways out (Sybil slot hogging, CWE-770). A source can still refresh the ids it holds.
   */
  constructor(private max = 5000, private allowPrivate = false, private maxPerSource = 20) {}

  /** Verifies and stores advertisement text. @param now unix seconds. @param source publisher address ("" = unknown, not limited). */
  publish(text: string, now: number, source = ""): PublishResult {
    const r = verifyAdvert(text, now, this.allowPrivate);
    if (!r.ok) return r;
    const a = r.advert;
    this.sweep(now);
    const cur = this.records.get(a.gateway_id);
    if (!shouldReplace(cur?.advert, a)) return { ok: false, error: "stale_seq" };
    // SECURITY: refuse a new id when full; existing gateways can still refresh (no eviction by an attacker, CWE-770).
    if (!cur && this.records.size >= this.max) return { ok: false, error: "full" };
    // SECURITY: a new id counts against the source that publishes it; refreshing an id keeps its original source.
    if (!cur && source && this.maxPerSource > 0 && (this.held.get(source) ?? 0) >= this.maxPerSource) return { ok: false, error: "source_limit" };
    if (!cur && source) this.held.set(source, (this.held.get(source) ?? 0) + 1);
    this.records.set(a.gateway_id, { advert: a, text, source: cur ? cur.source : source });
    return { ok: true, id: a.gateway_id };
  }

  /** Returns the stored advertisement texts that are still valid at `now`, ordered by gateway id (stable ETag). */
  list(now: number): string[] {
    this.sweep(now);
    return [...this.records.keys()].sort().map((k) => this.records.get(k)!.text);
  }

  private sweep(now: number): void {
    for (const [k, v] of this.records) if (now >= v.advert.expires_at) { this.records.delete(k); this.release(v.source); }
  }

  private release(source: string): void {
    if (!source) return;
    const n = (this.held.get(source) ?? 0) - 1;
    if (n > 0) this.held.set(source, n); else this.held.delete(source);
  }
}
