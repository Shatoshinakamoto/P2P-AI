// File: master/web/tests/routing.test.ts
// Purpose: the routing studio's math against the generated numbers page (P2P-AI docs/brainstorm/calculations.md
//   section 6 and brainstorm 08 section 4.4) and the strict profile schema against hostile input (CWE-20, CWE-1321).
import { describe, expect, it } from "vitest";
import {
  DEFAULT_MODEL, bestStart, defaultProfile, expectProfile, ladderRungs, posteriorP, roundsFor, sequenceExpectation, updownExpectation, validateProfile,
  type RoutingProfile,
} from "../src/routing";

const P = (over: Partial<RoutingProfile> = {}): RoutingProfile => ({ ...defaultProfile(), ...over });
const all = ladderRungs("edge", "distributed");

describe("expected cost matches calculations.md section 6", () => {
  it("apex only (fixed on the top rung) costs 64, 15 s, 0.900", () => {
    const e = expectProfile(P({ strategy: "fixed", ladder: { ...defaultProfile().ladder, start: "distributed" } }));
    expect(e.cost).toBe(64); expect(e.seconds).toBe(15); expect(e.pSolved).toBeCloseTo(0.9, 10);
  });
  it("climb from tier 0 costs 10.24, 4.52 s, 0.995; from tier 1 costs 16.8", () => {
    const e = expectProfile(P({ strategy: "climb" }));
    expect(e.cost).toBeCloseTo(10.24, 2); expect(e.seconds).toBeCloseTo(4.52, 2); expect(e.pSolved).toBeCloseTo(0.995, 3);
    const e1 = expectProfile(P({ strategy: "climb", ladder: { ...defaultProfile().ladder, start: "mid" } }));
    expect(e1.cost).toBeCloseTo(16.8, 1);
  });
  it("tiered (notes then the top) costs 66.6, more than apex alone", () => {
    expect(expectProfile(P({ strategy: "tiered" })).cost).toBeCloseTo(66.625, 3);
  });
  it("council of 3 on mid (p 0.60) gives 0.936 for 12 units in one round", () => {
    const e = expectProfile(P({ strategy: "council", ladder: { ...defaultProfile().ladder, start: "mid" }, budget: { tokens: 200000, seconds: 1800, max_width: 3 } }));
    expect(e.cost).toBe(12); expect(e.pSolved).toBeCloseTo(0.936, 3); expect(e.seconds).toBe(2.5);
  });
  it("till-solved rounds: p 0.3 to 95 % needs 9 rounds", () => {
    expect(roundsFor(0.3, 0.95)).toBe(9); expect(roundsFor(1, 0.95)).toBe(1); expect(roundsFor(0, 0.95)).toBe(Infinity);
    expect(() => roundsFor(0.5, 1)).toThrow();
  });
});

describe("sequence and ladder helpers", () => {
  it("sequenceExpectation equals the closed form Σ c_i Π (1 − p_j)", () => {
    const e = sequenceExpectation(["edge", "edge"], DEFAULT_MODEL);
    expect(e.cost).toBeCloseTo(1 + 0.55, 12); expect(e.pSolved).toBeCloseTo(1 - 0.55 ** 2, 12);
  });
  it("skipped rungs are left out", () => {
    expect(ladderRungs("edge", "distributed", ["mid"])).toEqual(["edge", "apex", "distributed"]);
  });
  it("till_solved with patience 1 equals climb; more patience costs more but solves more", () => {
    const climb = expectProfile(P({ strategy: "climb" }));
    const t1 = expectProfile(P({ strategy: "till_solved", till_solved: { max_rounds: 50, patience: 1 } }));
    expect(t1.cost).toBeCloseTo(climb.cost, 12);
    const t3 = expectProfile(P({ strategy: "till_solved", till_solved: { max_rounds: 50, patience: 3 } }));
    expect(t3.pSolved).toBeGreaterThan(climb.pSolved);
  });
  it("yo-yo ladder: shares sum to 1; an easy mix settles on the bottom rung, a hard mix climbs", () => {
    const u = updownExpectation(all, DEFAULT_MODEL, 3, 1);
    expect(u.startShare.reduce((a, b) => a + b, 0)).toBeCloseTo(1, 9);
    const easy = updownExpectation(all, { ...DEFAULT_MODEL, edge: { ...DEFAULT_MODEL.edge, p: 0.99 } }, 3, 1);
    expect(easy.startShare[0]).toBeGreaterThan(u.startShare[0]);
    // Hysteresis cost: one edge failure sends the next task to mid, where 3 first-try successes in a row (0.6^3) are
    // needed to come back, so even a 99 % edge model starts only about 2/3 of tasks on edge.
    expect(easy.startShare[0]).toBeGreaterThan(0.6);
    const veryEasy = updownExpectation(all, { ...DEFAULT_MODEL, edge: { ...DEFAULT_MODEL.edge, p: 0.99 }, mid: { ...DEFAULT_MODEL.mid, p: 0.99 } }, 3, 1);
    expect(veryEasy.startShare[0]).toBeGreaterThan(0.95);
    const hard = updownExpectation(all, { ...DEFAULT_MODEL, edge: { ...DEFAULT_MODEL.edge, p: 0.05 }, mid: { ...DEFAULT_MODEL.mid, p: 0.05 } }, 3, 1);
    expect(hard.startShare[0] + hard.startShare[1]).toBeLessThan(0.5);
  });
  it("yo-yo cost sits between climb-from-bottom and apex for the default mix", () => {
    const u = expectProfile(P({ strategy: "ladder_updown" }));
    expect(u.cost).toBeGreaterThan(10.24); expect(u.cost).toBeLessThan(64);
  });
  it("Pass 7: with independent tasks the yo-yo (down after 3) costs about 4x climbing: 40.41 vs 10.24", () => {
    expect(expectProfile(P({ strategy: "ladder_updown" })).cost).toBeCloseTo(40.41, 2);
    expect(updownExpectation(all, DEFAULT_MODEL, 1, 1).cost).toBeCloseTo(19.66, 2);
  });
  it("bestStart: edge for the default model; a big per-attempt overhead moves the start up", () => {
    expect(bestStart(all, DEFAULT_MODEL)).toEqual({ rung: "edge", cost: expect.closeTo(10.24, 2) });
    const hard = { ...DEFAULT_MODEL, edge: { ...DEFAULT_MODEL.edge, p: 0.05 }, mid: { ...DEFAULT_MODEL.mid, p: 0.15 } };
    expect(bestStart(all, hard, 0).rung).toBe("edge");
    expect(bestStart(all, hard, 32).rung).toBe("apex");
  });
  it("overhead adds to every attempt: fixed on edge with overhead 5 costs 6", () => {
    expect(expectProfile(P({ strategy: "fixed" }), DEFAULT_MODEL, 5).cost).toBe(6);
    expect(expectProfile(P({ strategy: "climb" }), DEFAULT_MODEL, 0).cost).toBeCloseTo(10.24, 2);
  });
  it("posterior mean is Laplace's rule", () => {
    expect(posteriorP(0, 0)).toBe(0.5); expect(posteriorP(8, 0)).toBeCloseTo(0.9, 12); expect(() => posteriorP(-1, 0)).toThrow();
  });
});

describe("validateProfile refuses hostile or broken profiles", () => {
  it("accepts the default profile from brainstorm 08 section 4.5", () => {
    expect(validateProfile(defaultProfile()).ok).toBe(true);
    expect(defaultProfile().strategy).toBe("climb"); // proposed ADR-050: climb from the best start is the default
  });
  const bad = (mut: (p: any) => void) => { const p: any = JSON.parse(JSON.stringify(defaultProfile())); mut(p); return validateProfile(p); };
  it("unknown, missing and prototype keys", () => {
    expect(bad((p) => { p.extra = 1; }).ok).toBe(false);
    expect(bad((p) => { delete p.budget; }).ok).toBe(false);
    expect(validateProfile(JSON.parse('{"__proto__":{"x":1}}')).ok).toBe(false);
    // Setting __proto__ swaps the object's prototype; the strict plain-object check refuses it.
    expect(bad((p) => { p.ladder.__proto__ = { polluted: true }; }).ok).toBe(false);
    expect(({} as any).polluted).toBeUndefined();
  });
  it("enumerations, bounds and cross-field rules", () => {
    expect(bad((p) => { p.strategy = "yolo"; }).ok).toBe(false);
    expect(bad((p) => { p.engines.worker = []; }).ok).toBe(false);
    expect(bad((p) => { p.engines.worker = ["ollama", "ollama"]; }).ok).toBe(false);
    expect(bad((p) => { p.engines.worker = ["rm -rf"]; }).ok).toBe(false);
    expect(bad((p) => { p.ladder.start = "distributed"; p.ladder.max = "edge"; }).ok).toBe(false);
    expect(bad((p) => { p.ladder.skip = ["edge"]; }).ok).toBe(false);
    expect(bad((p) => { p.budget.tokens = 1e12; }).ok).toBe(false);
    expect(bad((p) => { p.budget.max_width = 1.5; }).ok).toBe(false);
    expect(bad((p) => { p.escalate_on = ["low_confidence:99"]; }).ok).toBe(false);
    expect(bad((p) => { p.escalate_on = ["low_confidence:2.5", "timeout"]; }).ok).toBe(true);
    expect(bad((p) => { p.strategy = "ladder_updown"; p.verify.mode = "none"; }).ok).toBe(false); // ladder_updown needs a verifier
    expect(bad((p) => { p.name = "<script>"; }).ok).toBe(false);
    expect(validateProfile([]).ok).toBe(false); expect(validateProfile(null).ok).toBe(false);
  });
  it("error texts never echo the offending value", () => {
    const r = bad((p) => { p.name = "SECRET-VALUE-123"; });
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.errors.join(" ")).not.toContain("SECRET-VALUE-123");
  });
});
