// File: decentralized/directory/src/store.ts
// Purpose: in-memory advertisement store for the discovery directory (design section 5.3).
// Security controls: only advertisements that pass verifyAdvert are stored (CWE-345); the higher seq wins and an
//   equal or lower seq is refused (replay, CWE-294); record count is capped and expired records are dropped
//   (CWE-770); nothing here fetches a URL a publisher names (no SSRF, CWE-918). State is rebuilt as gateways
//   re-publish, so the directory needs no disk.
import { Advert, shouldReplace, verifyAdvert, AdvertError } from "../../protocol/src/index.js";

export type PublishResult = { ok: true; id: string } | { ok: false; error: AdvertError | "stale_seq" | "full" };

export class Store {
  private records = new Map<string, { advert: Advert; text: string }>();
  /** @param max maximum number of distinct gateways kept (default 5000). @param allowPrivate INSECURE — DEV ONLY. */
  constructor(private max = 5000, private allowPrivate = false) {}

  /** Verifies and stores advertisement text. @param now unix seconds. */
  publish(text: string, now: number): PublishResult {
    const r = verifyAdvert(text, now, this.allowPrivate);
    if (!r.ok) return r;
    const a = r.advert;
    this.sweep(now);
    const cur = this.records.get(a.gateway_id);
    if (!shouldReplace(cur?.advert, a)) return { ok: false, error: "stale_seq" };
    // SECURITY: refuse a new id when full; existing gateways can still refresh (no eviction by an attacker, CWE-770).
    if (!cur && this.records.size >= this.max) return { ok: false, error: "full" };
    this.records.set(a.gateway_id, { advert: a, text });
    return { ok: true, id: a.gateway_id };
  }

  /** Returns the stored advertisement texts that are still valid at `now`, ordered by gateway id (stable ETag). */
  list(now: number): string[] {
    this.sweep(now);
    return [...this.records.keys()].sort().map((k) => this.records.get(k)!.text);
  }

  private sweep(now: number): void {
    for (const [k, v] of this.records) if (now >= v.advert.expires_at) this.records.delete(k);
  }
}
