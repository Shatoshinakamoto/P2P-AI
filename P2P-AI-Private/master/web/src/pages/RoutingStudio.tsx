// File: master/web/src/pages/RoutingStudio.tsx (new in P2P-AI-Private, 2026-12-03, Pass 7)
// Purpose: the routing studio of P2P-AI docs/brainstorm/08 section 4 (proposed ADR-045): pick engine lanes per role
//   (Ollama, NEXUS proxy, NEXUS native with or without dynamic slicing, tools nodes, or any mix), pick a strategy
//   (fixed, tiered, climb, till-solved, ladder up, yo-yo ladder, council, search) and the ladder from edge up to tier 4
//   (distributed), and see the expected cost, latency and success of every strategy BEFORE saving: a dry run.
// Inputs / trust boundaries: operator input in form fields and pasted JSON (untrusted until validateProfile says yes).
//   No network calls: the gateway endpoint that stores profiles does not exist yet (ADR-045 is Proposed), so this
//   page only produces a validated JSON document to copy.
// Security controls: every value is rendered by React as text, no dangerouslySetInnerHTML (CWE-79); pasted JSON is
//   size-capped before parsing (CWE-400) and strictly validated (routing.ts, CWE-20, CWE-1321); validation messages
//   are fixed texts and never echo the pasted content; numbers typed for success rates are clamped to [0, 1].
// Dependencies: React (already in the app) and ../routing (pure functions).
import { useMemo, useState } from "react";
import {
  DEFAULT_MODEL, LANES, PRESETS, ROLES, RUNGS, STRATEGIES, bestStart, defaultProfile, expectProfile, ladderRungs, roundsFor, validateProfile,
  type Lane, type Role, type Rung, type RungModel, type RoutingProfile, type Strategy,
} from "../routing";

const MAX_PASTE = 16_384;
const f2 = (x: number) => (Number.isFinite(x) ? x.toFixed(2) : "∞");
const pct = (x: number) => (x * 100).toFixed(1) + " %";
/** Clamps a typed probability to [0, 1]; anything unparsable becomes 0. */
export const clampP = (s: string): number => { const v = Number(s); return Number.isFinite(v) ? Math.min(1, Math.max(0, v)) : 0; };

/**
 * One comparison row per strategy for the current ladder and rung model.
 * @returns rows with the cost relative to "fixed on the top rung" (apex-only), the reference of 08 section 4.4.
 */
export function compareStrategies(base: RoutingProfile, m: Record<Rung, RungModel>, overhead = 0) {
  const rungs = ladderRungs(base.ladder.start, base.ladder.max, base.ladder.skip);
  const top = rungs[rungs.length - 1];
  const apexCost = m[top].cost + overhead;
  return STRATEGIES.map((s) => {
    const e = expectProfile({ ...base, strategy: s }, m, overhead);
    return { strategy: s, ...e, vsTop: e.cost / apexCost };
  });
}

export function RoutingStudio() {
  const [prof, setProf] = useState<RoutingProfile>(defaultProfile);
  const [model, setModel] = useState<Record<Rung, RungModel>>(DEFAULT_MODEL);
  const [paste, setPaste] = useState(""); const [pasteMsg, setPasteMsg] = useState("");
  const [overhead, setOverhead] = useState(0);
  const [rp, setRp] = useState("0.3"); const [rt, setRt] = useState("0.95");
  const check = useMemo(() => validateProfile(prof), [prof]);
  const rows = useMemo(() => (check.ok ? compareStrategies(prof, model, overhead) : []), [check, prof, model, overhead]);
  const best = useMemo(() => (check.ok ? bestStart(ladderRungs(prof.ladder.start, prof.ladder.max, prof.ladder.skip), model, overhead) : null), [check, prof, model, overhead]);
  const set = <K extends keyof RoutingProfile>(k: K, v: RoutingProfile[K]) => setProf((p) => ({ ...p, [k]: v }));
  const toggleLane = (role: Role, lane: Lane) => setProf((p) => {
    const cur = p.engines[role];
    const nextL = cur.includes(lane) ? cur.filter((l) => l !== lane) : [...cur, lane];
    return { ...p, engines: { ...p.engines, [role]: nextL } };
  });
  const load = () => {
    setPasteMsg("");
    if (paste.length > MAX_PASTE) return setPasteMsg(`Too long (more than ${MAX_PASTE} characters).`); // SECURITY: CWE-400
    let v: unknown;
    try { v = JSON.parse(paste); } catch { return setPasteMsg("Not valid JSON."); }
    const r = validateProfile(v);
    if (!r.ok) return setPasteMsg("Refused: " + r.errors.join("; "));
    setProf(r.profile); setPasteMsg("Loaded.");
  };
  let rounds = "";
  try { const n = roundsFor(clampP(rp), Number(rt)); rounds = Number.isFinite(n) ? String(n) : "never (p = 0)"; } catch { rounds = "target must be between 0 and 1"; }

  return (
    <section>
      <h2>Routing studio <span className="badge">dry run</span></h2>
      <p className="muted">Design a routing profile and see what it costs before anyone runs it. Costs are relative GPU-seconds of
        one answer; success rates are illustrative until the ladder log measures them. Saving needs the gateway&apos;s
        profile endpoint (ADR-045, proposed), so for now copy the JSON below.</p>

      <div className="card">
        <h3>Engines</h3>
        <label>Preset
          <select aria-label="Engine preset" value="" onChange={(e) => { const p = PRESETS[e.target.value]; if (p) set("engines", { ...p }); }}>
            <option value="">Choose a preset…</option>
            {Object.keys(PRESETS).map((k) => <option key={k} value={k}>{k}</option>)}
          </select>
        </label>
        {ROLES.map((role) => (
          <fieldset key={role} className="lanes"><legend>{role}</legend>
            {LANES.map((lane) => (
              <label key={lane} className="check"><input type="checkbox" checked={prof.engines[role].includes(lane)} onChange={() => toggleLane(role, lane)} /> {lane}</label>
            ))}
          </fieldset>
        ))}
      </div>

      <div className="card">
        <h3>Strategy and ladder</h3>
        <label>Strategy
          <select aria-label="Strategy" value={prof.strategy} onChange={(e) => set("strategy", e.target.value as Strategy)}>
            {STRATEGIES.map((s) => <option key={s} value={s}>{s}</option>)}
          </select>
        </label>
        <div className="row">
          <label>Start rung<select aria-label="Start rung" value={prof.ladder.start} onChange={(e) => set("ladder", { ...prof.ladder, start: e.target.value as Rung, skip: [] })}>{RUNGS.map((r) => <option key={r}>{r}</option>)}</select></label>
          <label>Top rung<select aria-label="Top rung" value={prof.ladder.max} onChange={(e) => set("ladder", { ...prof.ladder, max: e.target.value as Rung, skip: [] })}>{RUNGS.map((r) => <option key={r}>{r}</option>)}</select></label>
        </div>
        <div className="row">
          <label>Down after successes<input aria-label="Down after successes" type="number" min={1} max={10} value={prof.ladder.down_after_successes} onChange={(e) => set("ladder", { ...prof.ladder, down_after_successes: Math.trunc(Number(e.target.value)) })} /></label>
          <label>Up after failures<input aria-label="Up after failures" type="number" min={1} max={3} value={prof.ladder.up_after_failures} onChange={(e) => set("ladder", { ...prof.ladder, up_after_failures: Math.trunc(Number(e.target.value)) })} /></label>
        </div>
        <div className="row">
          <label>Patience (tries per rung)<input aria-label="Patience" type="number" min={1} max={10} value={prof.till_solved.patience} onChange={(e) => set("till_solved", { ...prof.till_solved, patience: Math.trunc(Number(e.target.value)) })} /></label>
          <label>Max rounds<input aria-label="Max rounds" type="number" min={1} max={50} value={prof.till_solved.max_rounds} onChange={(e) => set("till_solved", { ...prof.till_solved, max_rounds: Math.trunc(Number(e.target.value)) })} /></label>
          <label>Width (council, search)<input aria-label="Width" type="number" min={1} max={16} value={prof.budget.max_width} onChange={(e) => set("budget", { ...prof.budget, max_width: Math.trunc(Number(e.target.value)) })} /></label>
        </div>
      </div>

      <div className="card">
        <h3>Rung model</h3>
        <p className="muted">Chance the verifier accepts one answer on each rung. Feed it from route records with the posterior (passes + 1) / (passes + fails + 2).</p>
        <label>Fixed cost per attempt (re-reading a long prompt, running the tests)
          <input aria-label="Overhead per attempt" type="number" min={0} max={1000} value={overhead} onChange={(e) => { const v = Number(e.target.value); setOverhead(Number.isFinite(v) ? Math.min(1000, Math.max(0, v)) : 0); }} />
        </label>
        {RUNGS.map((r) => (
          <div className="row" key={r}>
            <span>{r}</span>
            <label>success<input aria-label={`success ${r}`} type="number" step="0.05" min={0} max={1} value={model[r].p} onChange={(e) => setModel((m) => ({ ...m, [r]: { ...m[r], p: clampP(e.target.value) } }))} /></label>
            <span className="muted">cost {model[r].cost}, {model[r].seconds} s</span>
          </div>
        ))}
      </div>

      {!check.ok ? (
        <div className="card" role="alert"><h3>Profile problems</h3><ul>{check.errors.map((x) => <li key={x} className="error">{x}</li>)}</ul></div>
      ) : (
        <div className="card">
          <h3>Expected per task</h3>
          <table className="grid" aria-label="Strategy comparison">
            <thead><tr><th>Strategy</th><th>cost</th><th>vs top only</th><th>seconds</th><th>P(solved)</th></tr></thead>
            <tbody>{rows.map((r) => (
              <tr key={r.strategy} aria-current={r.strategy === prof.strategy ? "true" : undefined} className={r.strategy === prof.strategy ? "on" : undefined} title={r.note}>
                <td>{r.strategy}</td><td>{f2(r.cost)}</td><td>{f2(r.vsTop)}x</td><td>{f2(r.seconds)}</td><td>{pct(r.pSolved)}</td>
              </tr>
            ))}</tbody>
          </table>
          {best && <p data-testid="best-start">Cheapest start rung for this model: <strong>{best.rung}</strong> (expected cost {f2(best.cost)}). With independent tasks no ladder rule beats climbing from here; the yo-yo pays only with a large per-attempt cost and runs of similar tasks (calculations.md section 17).</p>}
          <p className="muted">{rows.find((r) => r.strategy === prof.strategy)?.note}. Attempts are treated as independent, which is optimistic for retries on one rung.</p>
        </div>
      )}

      <div className="card">
        <h3>Till-solved rounds</h3>
        <div className="row">
          <label>success per try<input aria-label="Round success" value={rp} onChange={(e) => setRp(e.target.value)} /></label>
          <label>target<input aria-label="Round target" value={rt} onChange={(e) => setRt(e.target.value)} /></label>
        </div>
        <p>Rounds needed: <strong data-testid="rounds">{rounds}</strong></p>
      </div>

      <div className="card">
        <h3>Profile JSON</h3>
        <pre data-testid="profile-json">{JSON.stringify(prof, null, 2)}</pre>
        <label>Paste a profile<textarea aria-label="Paste a profile" rows={4} value={paste} onChange={(e) => setPaste(e.target.value)} /></label>
        <button onClick={load}>Load</button>
        {pasteMsg && <p role="status" className={pasteMsg === "Loaded." ? "ok" : "error"}>{pasteMsg}</p>}
      </div>
    </section>
  );
}
