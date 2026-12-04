// File: master/web/src/routing.ts (new in P2P-AI-Private, 2026-12-03, Pass 7)
// Purpose: the math and the strict schema behind the routing studio (P2P-AI docs/brainstorm/08 section 4, proposed
//   ADR-045). It answers "what will this routing profile cost, how long will it take and how often will it solve the
//   task?" BEFORE the profile is saved (a dry run), and it validates a profile with fixed key sets and bounded numbers.
//   Pure functions only: no network, no storage, so every number is unit tested and matches the generated numbers page
//   (P2P-AI docs/brainstorm/calculations.md section 6: apex 64 / 15 s / 0.900, climb 10.24 / 4.52 s / 0.995).
// Inputs / trust boundaries: a profile object typed or pasted by an operator (untrusted until validateProfile says yes);
//   per-rung success rates typed in the studio (bounded to [0, 1]).
// Security controls:
//   - validateProfile: exact key sets, enumerations, bounded integers, size caps on arrays and strings, no prototype
//     keys accepted, so a pasted profile cannot smuggle fields or huge values to the gateway later (CWE-20, CWE-1321,
//     CWE-770). The gateway must re-validate on save (the browser is never the authority, CWE-602).
//   - Budgets are mandatory in the schema (docs/brainstorm/08 section 5: "misconfigured profile spends a fortune").
// Model assumptions (shown in the UI): attempts are independent given the rung, which is optimistic for retries at the
//   same rung (the ladder log measures the real correlation); costs are relative GPU-seconds of one answer.
// Dependencies: none.

/** Rungs of the ladder: today's GATEWAY_CLUSTERS tiers plus `distributed` (tier 4: split or sharded models). */
export const RUNGS = ["edge", "mid", "apex", "distributed"] as const;
export type Rung = (typeof RUNGS)[number];
/** Engine lanes a role may use (08 section 4.1). */
export const LANES = ["ollama", "nexus-proxy", "nexus-native", "nexus-native-dynamic", "tools-node"] as const;
export type Lane = (typeof LANES)[number];
export const ROLES = ["planner", "worker", "verifier", "summariser"] as const;
export type Role = (typeof ROLES)[number];
export const STRATEGIES = ["fixed", "tiered", "climb", "till_solved", "ladder_up", "ladder_updown", "council", "search"] as const;
export type Strategy = (typeof STRATEGIES)[number];
export const SIGNALS = ["verifier_fail", "tool_error_loop", "timeout", "no_capacity"] as const;
export const VERIFY_MODES = ["tests-first", "judge", "schema", "none"] as const;
export const COMMIT_POINTS = ["after_verify", "immediate"] as const;

/** Engine presets of 08 section 4.1, as lanes per role. */
export const PRESETS: Record<string, Record<Role, Lane[]>> = {
  "ollama": { planner: ["ollama"], worker: ["ollama"], verifier: ["tools-node"], summariser: ["ollama"] },
  "nexus-proxy": { planner: ["nexus-proxy"], worker: ["nexus-proxy"], verifier: ["tools-node"], summariser: ["ollama"] },
  "nexus-native": { planner: ["nexus-native"], worker: ["nexus-native"], verifier: ["tools-node"], summariser: ["nexus-native"] },
  "nexus-native+dynamic": { planner: ["nexus-native-dynamic"], worker: ["nexus-native-dynamic"], verifier: ["tools-node"], summariser: ["ollama"] },
  "nexus+proxy": { planner: ["nexus-native", "nexus-proxy"], worker: ["nexus-native", "nexus-proxy"], verifier: ["tools-node"], summariser: ["ollama"] },
  "multi-ollama+nexus": { planner: ["nexus-native", "nexus-proxy"], worker: ["ollama", "nexus-proxy"], verifier: ["tools-node"], summariser: ["ollama"] },
};

export interface RoutingProfile {
  routing_profile: 1;
  name: string;
  engines: Record<Role, Lane[]>;
  strategy: Strategy;
  ladder: { start: Rung; max: Rung; up_after_failures: number; down_after_successes: number; skip: Rung[] };
  till_solved: { max_rounds: number; patience: number };
  escalate_on: string[];
  budget: { tokens: number; seconds: number; max_width: number };
  verify: { mode: (typeof VERIFY_MODES)[number]; commit_point: (typeof COMMIT_POINTS)[number] };
  steer: { allow_inject: boolean; boundary_default: boolean };
}

/**
 * The example profile of 08 section 4.5; the studio starts from it. Strategy `climb`, not `ladder_updown`: climbing
 * from the best start beats the yo-yo except with a large per-attempt overhead and long runs of one task kind
 * (P2P-AI brainstorm 12 section 4, calculations.md section 17, proposed ADR-050).
 */
export function defaultProfile(): RoutingProfile {
  return {
    routing_profile: 1, name: "coding-default",
    engines: { planner: ["nexus-native", "nexus-proxy"], worker: ["ollama", "nexus-proxy"], verifier: ["tools-node"], summariser: ["ollama"] },
    strategy: "climb",
    ladder: { start: "edge", max: "distributed", up_after_failures: 1, down_after_successes: 3, skip: [] },
    till_solved: { max_rounds: 9, patience: 3 },
    escalate_on: ["verifier_fail", "tool_error_loop", "low_confidence:2.5", "timeout"],
    budget: { tokens: 200000, seconds: 1800, max_width: 4 },
    verify: { mode: "tests-first", commit_point: "after_verify" },
    steer: { allow_inject: true, boundary_default: true },
  };
}

// ---------------------------------------------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------------------------------------------

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v) && Object.getPrototypeOf(v) === Object.prototype;
const keysAre = (o: Record<string, unknown>, want: readonly string[]) => Object.keys(o).sort().join(",") === [...want].sort().join(",");
const intIn = (v: unknown, lo: number, hi: number) => Number.isInteger(v) && (v as number) >= lo && (v as number) <= hi;
const oneOf = <T extends string>(v: unknown, list: readonly T[]): v is T => typeof v === "string" && (list as readonly string[]).includes(v);

/**
 * Strictly validates a routing profile (08 section 4.5).
 * @param v anything (parsed JSON from the operator).
 * @returns the typed profile, or every problem found (paths and fixed texts only; values are never echoed back).
 * SECURITY: exact key sets refuse unknown or prototype keys (CWE-1321); enumerations and bounds (CWE-20, CWE-770).
 */
export function validateProfile(v: unknown): { ok: true; profile: RoutingProfile } | { ok: false; errors: string[] } {
  const e: string[] = [];
  if (!isObj(v)) return { ok: false, errors: ["profile must be a JSON object"] };
  const top = ["routing_profile", "name", "engines", "strategy", "ladder", "till_solved", "escalate_on", "budget", "verify", "steer"];
  if (!keysAre(v, top)) e.push(`profile must have exactly these keys: ${top.join(", ")}`);
  if (v.routing_profile !== 1) e.push("routing_profile must be 1");
  if (typeof v.name !== "string" || !/^[a-z0-9][a-z0-9-]{0,47}$/.test(v.name)) e.push("name: 1-48 lower-case letters, digits or '-'");
  const en = v.engines;
  if (!isObj(en) || !keysAre(en, ROLES)) e.push(`engines must name exactly: ${ROLES.join(", ")}`);
  else for (const r of ROLES) {
    const l = en[r];
    if (!Array.isArray(l) || l.length < 1 || l.length > LANES.length || !l.every((x) => oneOf(x, LANES)) || new Set(l).size !== l.length) e.push(`engines.${r}: 1-${LANES.length} distinct lanes from ${LANES.join(", ")}`);
  }
  if (!oneOf(v.strategy, STRATEGIES)) e.push(`strategy must be one of ${STRATEGIES.join(", ")}`);
  const ld = v.ladder;
  if (!isObj(ld) || !keysAre(ld, ["start", "max", "up_after_failures", "down_after_successes", "skip"])) e.push("ladder must have start, max, up_after_failures, down_after_successes, skip");
  else {
    if (!oneOf(ld.start, RUNGS) || !oneOf(ld.max, RUNGS)) e.push(`ladder.start and ladder.max must be rungs: ${RUNGS.join(", ")}`);
    else if (RUNGS.indexOf(ld.start) > RUNGS.indexOf(ld.max)) e.push("ladder.start must not be above ladder.max");
    if (!intIn(ld.up_after_failures, 1, 3)) e.push("ladder.up_after_failures: integer 1-3");
    if (!intIn(ld.down_after_successes, 1, 10)) e.push("ladder.down_after_successes: integer 1-10");
    if (!Array.isArray(ld.skip) || ld.skip.length > 2 || !ld.skip.every((x) => oneOf(x, RUNGS)) || new Set(ld.skip).size !== ld.skip.length) e.push("ladder.skip: at most 2 distinct rungs");
    else if ((ld.skip as string[]).includes(ld.start as string) || (ld.skip as string[]).includes(ld.max as string)) e.push("ladder.skip must not contain the start or max rung");
  }
  const ts = v.till_solved;
  if (!isObj(ts) || !keysAre(ts, ["max_rounds", "patience"]) || !intIn(ts.max_rounds, 1, 50) || !intIn(ts.patience, 1, 10)) e.push("till_solved: max_rounds 1-50 and patience 1-10 (integers)");
  const es = v.escalate_on;
  if (!Array.isArray(es) || es.length > 8 || new Set(es).size !== es.length || !es.every((x) => oneOf(x, SIGNALS) || (typeof x === "string" && /^low_confidence:(?:10(?:\.0)?|[0-9](?:\.[0-9])?)$/.test(x)))) e.push(`escalate_on: up to 8 distinct of ${SIGNALS.join(", ")} or low_confidence:<0-10>`);
  const b = v.budget;
  // SECURITY: budgets are mandatory and bounded, so no profile can run without a ceiling (CWE-770).
  if (!isObj(b) || !keysAre(b, ["tokens", "seconds", "max_width"]) || !intIn(b.tokens, 1000, 10_000_000) || !intIn(b.seconds, 10, 86_400) || !intIn(b.max_width, 1, 16)) e.push("budget: tokens 1,000-10,000,000, seconds 10-86,400, max_width 1-16 (integers)");
  const vf = v.verify;
  if (!isObj(vf) || !keysAre(vf, ["mode", "commit_point"]) || !oneOf(vf.mode, VERIFY_MODES) || !oneOf(vf.commit_point, COMMIT_POINTS)) e.push(`verify: mode ${VERIFY_MODES.join("|")}, commit_point ${COMMIT_POINTS.join("|")}`);
  else if (vf.mode === "none" && (v.strategy === "till_solved" || v.strategy === "ladder_up" || v.strategy === "ladder_updown")) e.push("verify.mode none cannot drive till_solved or ladder strategies (they need a verifier to know a task is solved)");
  const st = v.steer;
  if (!isObj(st) || !keysAre(st, ["allow_inject", "boundary_default"]) || typeof st.allow_inject !== "boolean" || typeof st.boundary_default !== "boolean") e.push("steer: allow_inject and boundary_default (booleans)");
  return e.length ? { ok: false, errors: e } : { ok: true, profile: v as unknown as RoutingProfile };
}

// ---------------------------------------------------------------------------------------------------------------
// Expected cost, latency and success (08 section 4.4)
// ---------------------------------------------------------------------------------------------------------------

/** Per-rung model: relative cost of one answer, seconds per answer, chance the verifier accepts it. */
export interface RungModel { cost: number; seconds: number; p: number }
/** The illustrative defaults of calculations.md section 6 (edge, mid, apex, distributed). */
export const DEFAULT_MODEL: Record<Rung, RungModel> = {
  edge: { cost: 1, seconds: 1.0, p: 0.45 },
  mid: { cost: 4, seconds: 2.5, p: 0.60 },
  apex: { cost: 16, seconds: 6.0, p: 0.75 },
  distributed: { cost: 64, seconds: 15.0, p: 0.90 },
};

export interface Expectation { cost: number; seconds: number; pSolved: number; note: string }

/**
 * Expectation over a fixed sequence of attempts that stops at the first accepted answer:
 * E[cost] = Σ_i c_i · Π_{j<i} (1 − p_j); P(solved) = 1 − Π_i (1 − p_i).
 * @param seq rungs tried in order; @param m per-rung model; @param overhead fixed cost added to every attempt.
 */
export function sequenceExpectation(seq: Rung[], m: Record<Rung, RungModel>, overhead = 0): { cost: number; seconds: number; pSolved: number } {
  let cost = 0, seconds = 0, reach = 1;
  // `overhead`: fixed cost of every attempt on top of the answer (re-reading a long prompt, running the tests), in the
  // same units as RungModel.cost. Pass 7 finding: it decides whether starting high pays (calculations.md section 17).
  for (const r of seq) { cost += reach * (m[r].cost + overhead); seconds += reach * m[r].seconds; reach *= 1 - m[r].p; }
  return { cost, seconds, pSolved: 1 - reach };
}

/** The rungs from start to max, without the skipped ones. */
export function ladderRungs(start: Rung, max: Rung, skip: Rung[] = []): Rung[] {
  return RUNGS.slice(RUNGS.indexOf(start), RUNGS.indexOf(max) + 1).filter((r) => !skip.includes(r));
}

/**
 * Smallest number of independent tries that reaches `target` success at per-try success p:
 * ceil(ln(1 − target) / ln(1 − p)). 08 section 4.4: p = 0.3, target 0.95 -> 9.
 * @returns Infinity when p is 0; 1 when p is 1.
 */
export function roundsFor(p: number, target: number): number {
  if (!(p >= 0 && p <= 1) || !(target > 0 && target < 1)) throw new Error("p in [0,1], target in (0,1)");
  if (p === 0) return Infinity;
  if (p === 1) return 1;
  return Math.ceil(Math.log(1 - target) / Math.log(1 - p) - 1e-12);
}

/**
 * Stationary expectation of the yo-yo ladder (ladder_updown, AIMD with hysteresis), as a Markov chain over
 * (start rung, success streak). Each task climbs from its start rung until solved or the top fails. If the first try
 * at the start rung is accepted the streak grows; `down` first-try successes in a row move the next task one rung down.
 * Any first-try failure moves the next task `up` rungs up (capped at the top) and resets the streak.
 * @param rungs ordered rungs (ladderRungs); @param m per-rung model; @param down successes before stepping down;
 *   @param up rungs to jump after a failure.
 * @returns per-task expected cost, seconds and P(solved) at stationarity, plus the share of tasks starting on each rung.
 */
export function updownExpectation(rungs: Rung[], m: Record<Rung, RungModel>, down: number, up = 1, overhead = 0): { cost: number; seconds: number; pSolved: number; startShare: number[] } {
  const n = rungs.length, S = n * down;
  const idx = (r: number, k: number) => r * down + k;
  // Transition matrix as a sparse list per state.
  const next: [number, number][][] = Array.from({ length: S }, () => []);
  for (let r = 0; r < n; r++) for (let k = 0; k < down; k++) {
    const p = m[rungs[r]].p;
    const succ = k + 1 >= down ? idx(Math.max(0, r - 1), 0) : idx(r, k + 1);
    next[idx(r, k)].push([succ, p], [idx(Math.min(n - 1, r + up), 0), 1 - p]);
  }
  // Power iteration from the start state (the chain is finite; 4 rungs x 10 streaks at most = 40 states).
  let pi = new Array(S).fill(0); pi[0] = 1;
  for (let it = 0; it < 5000; it++) {
    const q = new Array(S).fill(0);
    for (let s = 0; s < S; s++) if (pi[s]) for (const [t, w] of next[s]) q[t] += pi[s] * w;
    // Average with the previous vector so periodic chains converge too (lazy chain has the same stationary law).
    let diff = 0;
    for (let s = 0; s < S; s++) { const v = 0.5 * (pi[s] + q[s]); diff += Math.abs(v - pi[s]); q[s] = v; }
    pi = q;
    if (diff < 1e-13) break;
  }
  let cost = 0, seconds = 0, pSolved = 0; const startShare = new Array(n).fill(0);
  for (let r = 0; r < n; r++) {
    const e = sequenceExpectation(rungs.slice(r), m, overhead);
    let w = 0; for (let k = 0; k < down; k++) w += pi[idx(r, k)];
    startShare[r] = w; cost += w * e.cost; seconds += w * e.seconds; pSolved += w * e.pSolved;
  }
  return { cost, seconds, pSolved, startShare };
}

/**
 * Dry-run expectation of a profile's strategy (08 section 4.4).
 * @param prof the (validated) profile; @param m per-rung model (defaults: calculations.md section 6);
 *   @param overhead fixed cost of every attempt (0 = the calculations.md section 6 numbers).
 */
export function expectProfile(prof: RoutingProfile, m: Record<Rung, RungModel> = DEFAULT_MODEL, overhead = 0): Expectation {
  const V = overhead;
  const rungs = ladderRungs(prof.ladder.start, prof.ladder.max, prof.ladder.skip);
  const top = rungs[rungs.length - 1], first = rungs[0];
  switch (prof.strategy) {
    case "fixed": return { cost: m[first].cost + V, seconds: m[first].seconds, pSolved: m[first].p, note: "one answer on the start rung" };
    case "tiered": {
      // Every lower rung writes notes (about 1/8 of an answer's cost, 1/4 of its time); the top rung answers once.
      const lower = rungs.slice(0, -1);
      return { cost: lower.reduce((a, r) => a + m[r].cost / 8 + V, 0) + m[top].cost + V, seconds: lower.reduce((a, r) => a + m[r].seconds / 4, 0) + m[top].seconds, pSolved: m[top].p, note: "notes from lower rungs, one answer from the top" };
    }
    case "climb": case "ladder_up": {
      const e = sequenceExpectation(rungs, m, V);
      return { ...e, note: prof.strategy === "climb" ? "move up on failure" : "every rung must pass the verifier" };
    }
    case "till_solved": {
      // `patience` tries per rung, then climb, at most `max_rounds` tries in total.
      const seq: Rung[] = [];
      for (const r of rungs) for (let i = 0; i < prof.till_solved.patience && seq.length < prof.till_solved.max_rounds; i++) seq.push(r);
      return { ...sequenceExpectation(seq, m, V), note: `${seq.length} tries at most (independence assumed: optimistic for retries)` };
    }
    case "ladder_updown": {
      const u = updownExpectation(rungs, m, prof.ladder.down_after_successes, prof.ladder.up_after_failures, V);
      return { cost: u.cost, seconds: u.seconds, pSolved: u.pSolved, note: `stationary mix: ${rungs.map((r, i) => `${r} ${(u.startShare[i] * 100).toFixed(0)}%`).join(", ")}` };
    }
    case "council": {
      // N = max_width candidates at once on the start rung; a verifier or judge picks one. Latency is one round.
      const N = prof.budget.max_width, r = first;
      return { cost: N * (m[r].cost + V), seconds: m[r].seconds, pSolved: 1 - (1 - m[r].p) ** N, note: `${N} candidates in parallel on ${r}` };
    }
    case "search": {
      // Budget-bounded tree search: modelled as max_width candidates per round for up to max_rounds rounds on the start rung.
      const N = prof.budget.max_width, R = Math.max(1, Math.floor(prof.till_solved.max_rounds / Math.max(1, N))), r = first;
      const q = (1 - m[r].p) ** N; let cost = 0, seconds = 0, reach = 1;
      for (let i = 0; i < R; i++) { cost += reach * N * (m[r].cost + V); seconds += reach * m[r].seconds; reach *= q; }
      return { cost, seconds, pSolved: 1 - reach, note: `${R} rounds x ${N} candidates (upper bound on success: search shares context)` };
    }
  }
}

/**
 * Bayesian rung estimate from the experience store's route records: Beta(1 + passes, 1 + fails) posterior mean
 * (Laplace's rule of succession). 08 section 4.4 "the ladder learns".
 */
export function posteriorP(passes: number, fails: number): number {
  if (!Number.isInteger(passes) || !Number.isInteger(fails) || passes < 0 || fails < 0) throw new Error("counts must be non-negative integers");
  return (passes + 1) / (passes + fails + 2);
}

/**
 * The start rung that minimises the expected cost of climbing for the current rung model (Pass 7, calculations.md
 * section 17). With independent tasks this rule is never worse than the yo-yo ladder, because the yo-yo only moves the
 * start away from this minimum; feed it per-task-class posteriors (posteriorP) and it adapts like the yo-yo without the
 * hysteresis trap.
 * @param rungs ordered rungs; @param m per-rung model; @param overhead fixed cost per attempt.
 * @returns the best start rung and its expected cost (ties go to the lower rung).
 */
export function bestStart(rungs: Rung[], m: Record<Rung, RungModel>, overhead = 0): { rung: Rung; cost: number } {
  let best = { rung: rungs[0], cost: Infinity };
  for (let i = 0; i < rungs.length; i++) {
    const c = sequenceExpectation(rungs.slice(i), m, overhead).cost;
    if (c < best.cost - 1e-12) best = { rung: rungs[i], cost: c };
  }
  return best;
}
