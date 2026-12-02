/**
 * File: site/assets/lab/scenes/nexus-parity-and-dual-router.js
 * Purpose: Structural Visual Lab scene — "NEXUS Parity Gate & Dual Ollama/NEXUS
 *          Smart Router" (ADR-038 E1–E10 & ADR-039 Part G). Visualizes:
 *            1. `scripts/nexus_parity_gate.py` comparing Ollama vs `nexus-runtime`
 *               across 6 greedy prompts (`temp=0, top_k=1, seed=42`, 32 tok) +
 *               1 `get_weather` tool-call check -> reviewed `parity-pass-list.json`
 *               pinned by `(model, ollama_digest, engine_version, <=180d expiry)`.
 *            2. Simultaneous dual routing in the Dev-Orchestrator: local typed
 *               decision model (`pjev-2b`, confidence >= 0.90 else rules) routing
 *               to Setup 1 (**9router-style Ollama combos**, fallback chains, RTK
 *               compression) and Setup 2 (**NEXUS routing**, ToolCards, signed
 *               mid-prompt injection relay `/api/nexus/sessions/{id}/inject`).
 *
 * Inputs:  Validated parameters `{ confidencePct, rtkPct }` and mode
 *          (`'parity-pass-dual-route' | 'parity-fail-closed' | 'mid-prompt-inject'`) from `LabPlayer`.
 * Outputs: Deterministic snapshot timeline, pre-allocated Three.js meshes under
 *          `ctx.root`, projected labels, and state telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; DOM updated solely through `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-636 / CWE-807: gateway checks its own reviewed pass list (never trusts
 *     node parity claims alone); low decision confidence falls back to rules.
 *   - CWE-639: mid-prompt inject relay binds a 128-bit session capability to owner key.
 *   - CWE-400: fixed mesh pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['parity-pass-dual-route', 'parity-fail-closed', 'mid-prompt-inject']);

const POS = {
  parity: { x: -11.4, y: 2.8, z: 0, label: 'nexus_parity_gate.py', color: 'violet' },
  passList: { x: -4.2, y: 2.8, z: 0, label: 'parity-pass-list.json', color: 'green' },
  decider: { x: -4.2, y: -2.2, z: 0, label: 'Local Decision Model (pjev-2b)', color: 'accent' },
  rOllama: { x: 3.6, y: -3.2, z: 0, label: 'Setup 1: 9router Ollama', color: 'amber' },
  rNexus: { x: 3.6, y: 1.6, z: 0, label: 'Setup 2: NEXUS Router', color: 'cyan' },
  ollamaPool: { x: 11.4, y: -3.2, z: 0, label: 'Ollama Nodes (RTK)', color: 'amber' },
  nexusPool: { x: 11.4, y: 1.6, z: 0, label: 'NEXUS Nodes / Swarms', color: 'cyan' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp numeric controls and allow-list mode (CWE-20).
  const confidencePct = clamp(Math.round(Number(rawParams.confidencePct) || 92), 70, 99);
  const rtkPct = clamp(Math.round(Number(rawParams.rtkPct) || 75), 0, 90);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'parity-pass-dual-route';

  const conf = confidencePct / 100;
  const aboveLine = conf >= 0.9;
  const rawTokens = 4000;
  const savedTokens = Math.round(rawTokens * (rtkPct / 100));

  const state = {
    mode,
    confidencePct,
    conf,
    aboveLine,
    rtkPct,
    rawTokens,
    savedTokens,
    promptsPassed: 0,
    toolCallMatch: false,
    passListApproved: false,
    nativeAllowed: false,
    injectMode: 'none',
    activeHop: null,
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.1) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHop = null;
  };

  push(
    'ADR-038 Parity Gate + ADR-039 Part G Dual Router',
    'Before nexus-runtime serves any model natively, nexus_parity_gate.py verifies exact greedy text on 6 fixed prompts plus 1 tool-call check against Ollama. Meanwhile the Dev-Orchestrator runs 9router-style Ollama combos and NEXUS routing side by side.',
    2.5,
  );

  if (mode === 'parity-fail-closed') {
    state.promptsPassed = 5;
    state.toolCallMatch = false;
    state.passListApproved = false;
    state.nativeAllowed = false;
    state.activeHop = { from: 'parity', to: 'passList', color: 'red', label: 'FAIL CLOSED (5/6 + tool miss)' };
    state.log.push({ text: 'Parity gate: 5/6 prompts matched, tool call missed -> REJECTED', cls: 'bad' });
    push(
      'Parity Gate Fails Closed -> Model Stays on Proxy / Ollama',
      'There is NO partial score: every prompt and the get_weather tool call must match Ollama. Failing models never enter parity-pass-list.json and stay on nexus-proxy (forwarding to Ollama), never nexus-runtime.',
      2.5,
    );
    state.activeHop = { from: 'rOllama', to: 'ollamaPool', color: 'amber', label: 'Fallback to 9router Ollama combo' };
    state.log.push({ text: `Routed safely to Ollama combo · RTK trimmed ${savedTokens} tokens`, cls: 'good' });
    push(
      'Safe Fallback to 9router-Style Ollama Combo Pool',
      'Because gateway confirmation requires (model, Ollama SHA-256 digest, engine_version, unexpired <=180d) in its own reviewed list, unverified native engines cannot silently receive network traffic (CWE-636, CWE-807).',
      2.4,
    );
    return { initial, steps };
  }

  // Parity pass path
  state.promptsPassed = 6;
  state.toolCallMatch = true;
  state.passListApproved = true;
  state.nativeAllowed = true;
  state.activeHop = { from: 'parity', to: 'passList', color: 'green', label: '6/6 greedy + tool call PASS' };
  state.log.push({ text: 'PR + HistoryTest -> deploy/nexus/parity-pass-list.json (90d TTL)', cls: 'good' });
  push(
    '6/6 Greedy Prompts + Tool Call Match -> Pass List Entry',
    'All 6 fixed greedy prompts (temp=0, top_k=1, seed=42) and the get_weather tool call match Ollama. Reviewed PR records model tag, Ollama SHA-256 digest, engine_version, and expiry (<=180d); gateway independently confirms claims in GET /v1/status.',
    2.4,
  );

  // Local decision model split
  state.activeHop = {
    from: 'decider',
    to: aboveLine ? 'rNexus' : 'rOllama',
    color: aboveLine ? 'cyan' : 'amber',
    label: aboveLine ? `p=${conf.toFixed(2)} >= 0.90 -> NEXUS` : `p=${conf.toFixed(2)} < 0.90 -> combo rules`,
  };
  state.log.push({
    text: aboveLine
      ? `Local pjev-2b p=${conf.toFixed(2)} >= 0.90 -> selected routing.nexus`
      : `Local pjev-2b p=${conf.toFixed(2)} < 0.90 -> deterministic combo rules`,
    cls: aboveLine ? 'hot' : 'warn',
  });
  push(
    'Local One-Pass Decision Model (Prompts Never Leave PC)',
    `Typed decision model (pjev-2b, one forward pass, probability vector only — no generated text or tool calls) scores pool choice locally. ${aboveLine ? `Confidence ${conf.toFixed(2)} >= 0.90 selects routing.nexus.` : `Confidence ${conf.toFixed(2)} < 0.90 falls back to deterministic combo rules.`}`,
    2.4,
  );

  if (mode === 'mid-prompt-inject') {
    state.injectMode = 'native (128-bit session cap)';
    state.activeHop = { from: 'rNexus', to: 'nexusPool', color: 'cyan', label: 'Signed inject -> native next-step' };
    state.log.push({ text: 'POST /api/nexus/sessions/{id}/inject -> signed node inject cmd', cls: 'hot' });
    push(
      'Mid-Prompt Injection Relay (Native NEXUS vs Labelled Ollama Restart)',
      'IDE sends POST /api/nexus/sessions/{id}/inject with a 128-bit owner-bound session capability. Gateway relays a signed inject command strictly to the serving NEXUS node (native next-step entry); Ollama nodes never receive nexus_inject.',
      2.6,
    );
    return { initial, steps };
  }

  // Simultaneous dual execution
  state.activeHop = { from: 'rOllama', to: 'ollamaPool', color: 'amber', label: `RTK -${rtkPct}% (${rawTokens - savedTokens} tok)` };
  state.log.push({ text: `Dual active: Ollama combo (-${rtkPct}% RTK) || NEXUS ToolCards`, cls: 'good' });
  push(
    'Simultaneous Dual Routing: 9router Ollama || NEXUS Pool',
    `Both routing setups run at once with strict pool isolation (a combo in routing.ollama can never name a NEXUS node and vice versa). RTK compresses diffs/grep/ls by ${rtkPct}% locally before prompts leave the owner PC.`,
    2.5,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const parityZone = ctx.box(11.6, 3.0, 2.4, 'violet', { opacity: 0.04, edgeColor: 'violet', edgeOpacity: 0.4 });
  parityZone.position.set(-7.8, 2.8, 0);
  g.add(parityZone);
  ctx.label('z-par').set('ADR-038 E3 Parity Gate', '6 greedy prompts + tool call · fail closed', 'title').at(-7.8, 4.8, 0).show();

  const routerZone = ctx.box(12.2, 7.6, 2.8, 'cyan', { opacity: 0.04, edgeColor: 'cyan', edgeOpacity: 0.35 });
  routerZone.position.set(7.4, -0.8, 0);
  g.add(routerZone);
  ctx.label('z-rtr').set('ADR-039 Part G Dual Routing Pools', 'routing.ollama || routing.nexus (disjoint)', 'title').at(7.4, 3.6, 0).show();

  const meshes = {};
  for (const [id, p] of Object.entries(POS)) {
    const m = ctx.box(2.5, 1.35, 1.4, p.color, { opacity: 0.86 });
    m.position.set(p.x, p.y, p.z);
    g.add(m);
    meshes[id] = m;
  }

  const edges = [
    ['parity', 'passList', 'violet'],
    ['passList', 'rNexus', 'green'],
    ['decider', 'rNexus', 'cyan'],
    ['decider', 'rOllama', 'amber'],
    ['rNexus', 'nexusPool', 'cyan'],
    ['rOllama', 'ollamaPool', 'amber'],
  ];
  for (const [a, b, c] of edges) {
    g.add(ctx.line([[POS[a].x, POS[a].y, 0], [POS[b].x, POS[b].y, 0]], c, 0.5));
  }

  const pkt = ctx.box(0.55, 0.55, 0.55, 'cyan', { emissive: 0.75 });
  pkt.visible = false;
  g.add(pkt);

  return { meshes, pkt };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const p = POS[id];
    const hit = to.activeHop && (to.activeHop.from === id || to.activeHop.to === id);
    const bad = (id === 'passList' && to.mode === 'parity-fail-closed' && to.promptsPassed > 0);
    ctx.paint(m, bad ? 'red' : p.color, { opacity: 0.88, emissive: hit || bad ? 0.45 : 0.1 });

    let sub = '';
    if (id === 'parity') sub = `${to.promptsPassed}/6 greedy · tool ${to.toolCallMatch ? 'OK' : 'wait'}`;
    if (id === 'passList') sub = to.passListApproved ? 'CONFIRMED (<=180d)' : bad ? 'REJECTED (0 added)' : '0 models today (E3)';
    if (id === 'decider') sub = `p=${to.conf.toFixed(2)} (min 0.90)`;
    if (id === 'rOllama') sub = `RTK -${to.rtkPct}% · fallback chain`;
    if (id === 'rNexus') sub = to.injectMode !== 'none' ? to.injectMode : 'ToolCards · native if listed';
    if (id === 'ollamaPool') sub = `${to.rawTokens - to.savedTokens} tok sent`;
    if (id === 'nexusPool') sub = to.nativeAllowed ? 'nexus-runtime eligible' : 'nexus-proxy only';

    ctx.label(`n-${id}`)
      .set(p.label, sub, bad ? 'bad' : hit ? 'hot' : 'plain')
      .at(p.x, p.y + 1.2, 0.5)
      .show();
  }

  if (to.activeHop) {
    const a = POS[to.activeHop.from];
    const b = POS[to.activeHop.to];
    view.pkt.visible = true;
    view.pkt.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + 0.4, 0.6);
    ctx.paint(view.pkt, to.activeHop.color, { emissive: 0.75 });
    ctx.label('pkt')
      .set(to.activeHop.label, '', to.activeHop.color === 'red' ? 'bad' : 'packet')
      .at(view.pkt.position.x, view.pkt.position.y + 0.72, 0.7)
      .show();
  } else {
    view.pkt.visible = false;
    ctx.label('pkt').show(false);
  }
}

function panel(to) {
  return [
    {
      title: 'Parity Gate Checklist (All Required)',
      meter: {
        total: 7,
        parts: [{ value: to.promptsPassed + (to.toolCallMatch ? 1 : 0), cls: to.mode === 'parity-fail-closed' && to.promptsPassed > 0 ? 'over' : 'ok' }],
        left: `${to.promptsPassed}/6 prompts + ${to.toolCallMatch ? '1/1' : '0/1'} tool call`,
        right: to.passListApproved ? 'PASS' : 'FAIL CLOSED',
      },
    },
    {
      title: 'Dual Router & RTK Savings',
      kv: [
        ['pjev-2b confidence', `${to.conf.toFixed(2)} (line 0.90)`, to.aboveLine ? 'good' : 'warn'],
        ['RTK local compression', `${to.rtkPct}% (${to.rawTokens} -> ${to.rawTokens - to.savedTokens} tok)`, 'good'],
        ['pool isolation', 'routing.ollama ∩ routing.nexus = ∅', 'good'],
        ['mid-prompt inject', to.injectMode, to.injectMode !== 'none' ? 'hot' : ''],
        ['pass list pinning', '(model, sha256, engine_ver, <=180d)'],
      ],
    },
    {
      title: 'Parity & Routing Formulas',
      formula: 'Parity_pass <=> ∀i∈[1..6] txt_N(i)==txt_O(i) ∧ tool_N==tool_O\nRoute_pick  = argmax(P_jev) if max(P)>=0.90 else RuleCombo\nTokens_out  = Tokens_raw * (1 - r_RTK)\nInject_auth = 128-bit session_cap bound to (owner_key, node)',
    },
    {
      title: 'Router Trace Log',
      log: to.log.length ? to.log : [{ text: 'Parity gate and dual router armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'NEXUS Parity Gate & Dual Ollama/NEXUS Smart Router',
  camera: { pos: [0.2, 2.2, 28.0], target: [0.2, -0.2, 0], fov: 40 },
  legend: [
    ['violet', 'nexus_parity_gate.py (6 greedy + tool check)'],
    ['green', 'Reviewed parity-pass-list.json (pinned build)'],
    ['accent', 'Local Decision Model (pjev-2b, one forward pass)'],
    ['amber', 'Setup 1: 9router-style Ollama Combos + RTK'],
    ['cyan', 'Setup 2: NEXUS Router + Mid-Prompt Inject Relay'],
    ['red', 'Parity gate fail-closed rejection'],
  ],
  modes: {
    label: 'Parity & Routing Scenario',
    value: 'parity-pass-dual-route',
    options: [
      { id: 'parity-pass-dual-route', label: 'Parity Pass + Dual Simultaneous Routing' },
      { id: 'parity-fail-closed', label: 'Parity Mismatch -> Fail Closed to Proxy/Ollama' },
      { id: 'mid-prompt-inject', label: 'Signed NEXUS Mid-Prompt Injection Relay' },
    ],
  },
  params: [
    { id: 'confidencePct', label: 'Decision Confidence', min: 70, max: 99, step: 1, value: 92, format: (v) => `${(v / 100).toFixed(2)}` },
    { id: 'rtkPct', label: 'RTK Compression', min: 0, max: 90, step: 5, value: 75, unit: '%' },
  ],
  simulate,
  build,
  draw,
  panel,
};
