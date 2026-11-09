import { describe, expect, it, beforeEach } from "vitest";
import { compressPayload, decompressPayload, savingsPct } from "@/lib/compression";
import { hashPassword, verifyPassword } from "@/lib/crypto";
import { estimateTokens, makeUsage, weightedTokens } from "@/lib/tokens";
import { acquire, rateLimit, resetRateLimits } from "@/lib/ratelimit";
import { peerFitsModel, recommendModels, recommendedPair, type ModelSpec, type PeerSpec } from "@/lib/scoring";
import { all, run, get, uid, now } from "@/lib/db";
import { setPeerModels, listClusters, listModels } from "@/lib/network";
import { getLimits, recordUsage, assertWithinQuota } from "@/lib/usage";

const model = (id: string, vram: number, tier: ModelSpec["tier"] = "edge"): ModelSpec => ({ id, tag: id, name: id, paramsB: 1, vramGb: vram, ramGb: 4, tier });
const gpu = (vramGb: number): PeerSpec => ({ kind: "gpu", vramGb, ramGb: 32, cpuCores: 8, load: 10 });

describe("compression", () => {
  it("round-trips and saves bytes on repetitive payloads", () => {
    const payload = { messages: Array.from({ length: 50 }, () => ({ role: "user", content: "hello world ".repeat(20) })) };
    const c = compressPayload(payload);
    expect(decompressPayload(c.data)).toEqual(payload);
    expect(savingsPct(c.rawBytes, c.compressedBytes)).toBeGreaterThan(50);
  });
  it("rejects decompression bombs", () => {
    const c = compressPayload({ x: "a".repeat(100_000) });
    expect(() => decompressPayload(c.data, 1000)).toThrow();
  });
});

describe("crypto", () => {
  it("verifies only the right password", () => {
    const h = hashPassword("correct horse battery");
    expect(verifyPassword("correct horse battery", h)).toBe(true);
    expect(verifyPassword("wrong", h)).toBe(false);
    expect(h).not.toContain("correct");
  });
});

describe("tokens", () => {
  it("estimates ~4 chars per token and weights completions", () => {
    expect(estimateTokens("abcdefgh")).toBe(2);
    expect(weightedTokens(makeUsage(10, 20), 2)).toBe(50);
  });
});

describe("rate limiting", () => {
  beforeEach(() => resetRateLimits());
  it("blocks over the limit and recovers after the window", () => {
    rateLimit("k", 2, 1000, 0); rateLimit("k", 2, 1000, 10);
    expect(() => rateLimit("k", 2, 1000, 20)).toThrow(/Rate limit/);
    expect(() => rateLimit("k", 2, 1000, 2000)).not.toThrow();
  });
  it("enforces concurrency and releases slots", () => {
    const r = acquire("u", 1);
    expect(() => acquire("u", 1)).toThrow(/concurrent/);
    r(); r();
    expect(() => acquire("u", 1)()).not.toThrow();
  });
});

describe("scoring", () => {
  it("only fits models within hardware", () => {
    expect(peerFitsModel(gpu(8), model("small", 4))).toBe(true);
    expect(peerFitsModel(gpu(8), model("big", 40))).toBe(false);
  });
  it("recommends at most two models", () => {
    const pair = recommendedPair(recommendModels(gpu(24), [model("a", 4), model("b", 8), model("c", 12), model("d", 16)]));
    expect(pair.length).toBeLessThanOrEqual(2);
  });
});

describe("database policies", () => {
  it("seeds exactly 4 clusters", () => { expect(listClusters()).toHaveLength(4); });
  it("never assigns more than 2 models to a peer (service + DB trigger)", () => {
    const peer = all<{ id: string }>("SELECT id FROM peers WHERE simulated=1 ORDER BY vram_gb DESC LIMIT 1")[0];
    const ids = listModels().slice(0, 3).map((m) => m.id);
    expect(() => setPeerModels(peer.id, ids)).toThrow();
    run("DELETE FROM peer_models WHERE peer_id=?", peer.id);
    run("INSERT INTO peer_models(peer_id,model_id,status,created_at) VALUES(?,?,?,?)", peer.id, ids[0], "ready", now());
    run("INSERT INTO peer_models(peer_id,model_id,status,created_at) VALUES(?,?,?,?)", peer.id, ids[1], "ready", now());
    expect(() => run("INSERT INTO peer_models(peer_id,model_id,status,created_at) VALUES(?,?,?,?)", peer.id, ids[2], "ready", now())).toThrow();
  });
});

describe("usage caps", () => {
  it("meters weighted tokens and blocks users over cap but never admins", () => {
    const uidU = uid(); const uidA = uid();
    run("INSERT INTO users(id,email,name,role,password_hash,created_at,monthly_token_cap) VALUES(?,?,?,?,?,?,?)", uidU, "u@x.io", "U", "user", "x", now(), 100);
    run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", uidA, "a@x.io", "A", "admin", "x", now());
    recordUsage({ userId: uidU, model: "m", usage: makeUsage(60, 60), durationMs: 1, source: "test" });
    recordUsage({ userId: uidA, model: "m", usage: makeUsage(600, 600), durationMs: 1, source: "test" });
    expect(get<{ w: number }>("SELECT SUM(weighted_tokens) w FROM usage_events WHERE user_id=?", uidU)!.w).toBe(120);
    expect(() => assertWithinQuota(uidU, 10)).toThrow(/Monthly token cap/);
    expect(getLimits(uidA).unlimited).toBe(true);
    expect(() => assertWithinQuota(uidA, 1e9)).not.toThrow();
  });
});
