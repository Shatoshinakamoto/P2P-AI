/**
 * File: site/assets/lab/scenes-gemini/nexus-parity-and-dual-router.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Greedy Parity Comparator,
 *          pjev-2b Confidence Prism, RTK Token Compression & Signed Mid-Prompt
 *          Injection Beam" (ADR-038 E1–E10 & ADR-039 Part G). Visualizes 6 greedy
 *          parity token streams + tool-call verification feeding a signed pass-list
 *          vault, a central `pjev-2b` confidence prism splitting packets into parallel
 *          9router-style Ollama and NEXUS conduits, and a 128-bit capability
 *          mid-prompt injection beam entering an active NEXUS generation stream.
 *
 * Inputs:  Validated parameters `{ confidencePct, promptTokens, rtkSavePct }` and mode
 *          (`'dual-router-active' | 'low-confidence-fallback' | 'parity-gate-reject'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline, pre-allocated Three.js geometries/tubes under
 *          `ctx.root`, projected labels, and quantitative routing/compression panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; text rendered through `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-636 / CWE-639: fail-closed parity gate, local-only decision model,
 *     and 128-bit session capability binding for injection relay.
 *   - CWE-400: fixed orb pools built once in `build()`; zero GPU allocations in `draw()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, clamp, snap, rng } from '../core.js';

const VALID_MODES = new Set(['dual-router-active', 'low-confidence-fallback', 'parity-gate-reject']);

const PARITY_POS = new THREE.Vector3(-11.2, 2.2, 1.2);
const VAULT_POS = new THREE.Vector3(-5.8, 2.4, -0.8);
const PRISM_POS = new THREE.Vector3(-1.2, -0.4, 0.2);
const OLLAMA_POS = new THREE.Vector3(6.2, -2.8, 1.4);
const NEXUS_POS = new THREE.Vector3(6.2, 2.2, -1.2);
const SINK_O = new THREE.Vector3(12.2, -2.8, 1.0);
const SINK_N = new THREE.Vector3(12.2, 2.2, -1.0);
const INJECT_SRC = new THREE.Vector3(6.2, 5.4, 1.4);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp numeric parameters and allow-list mode (CWE-20).
  const confidencePct = clamp(Math.round(Number(rawParams.confidencePct) || 92), 65, 98);
  const promptTokens = clamp(Math.round(Number(rawParams.promptTokens) || 8000), 1000, 16000);
  const rtkSavePct = clamp(Math.round(Number(rawParams.rtkSavePct) || 85), 0, 95);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'dual-router-active';

  const rand = rng(308 + confidencePct + promptTokens);
  const digest = Array.from({ length: 12 }, () => '0123456789abcdef'[Math.floor(rand() * 16)]).join('');

  const effectiveConf = mode === 'low-confidence-fallback' ? Math.min(0.82, confidencePct / 100) : confidencePct / 100;
  const useDecision = effectiveConf >= 0.9;
  const rtkOutTokens = Math.max(128, Math.round(promptTokens * (1 - rtkSavePct / 100)));
  const toolCardOutTokens = Math.max(120, Math.round(promptTokens * 0.08)); // ToolCards ~92% reduction

  const state = {
    mode,
    effectiveConf,
    useDecision,
    promptTokens,
    rtkSavePct,
    rtkOutTokens,
    toolCardOutTokens,
    digest,
    parityChecks: 0,
    parityOk: false,
    injectActive: false,
    phase: 'armed', // armed | parity | prism | dual | inject | reject
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
  };

  push(
    '3D Parity & Dual-Router Telemetry Armed',
    `Comparing Ollama vs nexus-runtime (digest ${digest}…), local pjev-2b threshold=0.90, raw prompt=${promptTokens} tok (RTK -> ${rtkOutTokens} tok, ToolCards -> ${toolCardOutTokens} tok).`,
    2.2,
  );

  if (mode === 'parity-gate-reject') {
    state.phase = 'reject';
    state.parityChecks = 5;
    state.parityOk = false;
    state.log.push({ text: `Greedy diff on prompt #6 -> exit != 0 · NOT added to pass list`, cls: 'bad' });
    push(
      'Parity Gate Rejects Floating-Point / Token Drift',
      'Prompt #6 diverged from Ollama greedy output (temp=0, top_k=1, seed=42). The gate exits non-zero, parity-pass-list.json stays untouched, and nodes keep routing that model via nexus-proxy / Ollama.',
      2.5,
    );
    state.phase = 'dual';
    state.log.push({ text: `Traffic safely stays on 9router Ollama combo (${rtkOutTokens} tok after RTK)`, cls: 'good' });
    push(
      'Safe Fail-Closed Routing Over Verified Ollama Combos',
      `Gateway never relies on unverified node self-claims (CWE-807). Requests execute over the 9router-style Ollama combo with RTK reducing payload from ${promptTokens} to ${rtkOutTokens} tokens.`,
      2.3,
    );
    return { initial, steps };
  }

  // Parity pass
  state.phase = 'parity';
  state.parityChecks = 7;
  state.parityOk = true;
  state.log.push({ text: `7/7 checks passed (6 greedy + get_weather) · pinned ${digest}…`, cls: 'good' });
  push(
    '7/7 Greedy + Tool-Call Parity Verified & Pinned',
    `All 6 fixed prompts and the get_weather tool call matched Ollama exactly. Entry pins model, Ollama digest ${digest}…, engine_version, and expiry <=180d inside parity-pass-list.json.`,
    2.2,
  );

  // Decision model prism
  state.phase = 'prism';
  state.log.push({
    text: useDecision
      ? `pjev-2b local forward pass p=${effectiveConf.toFixed(2)} >= 0.90 -> smart pool dispatch`
      : `pjev-2b p=${effectiveConf.toFixed(2)} < 0.90 -> fallback to deterministic combo rules`,
    cls: useDecision ? 'hot' : 'warn',
  });
  push(
    useDecision ? 'Local pjev-2b Prism Splits Requests Across Disjoint Pools' : 'Low Confidence (<0.90) Falls Back to Deterministic Rules',
    useDecision
      ? `One-pass local classifier scored p=${effectiveConf.toFixed(2)} >= 0.90 with zero prompt egress. Coding/tool tasks route to routing.nexus (${toolCardOutTokens} tok ToolCards); general combos route to routing.ollama (${rtkOutTokens} tok RTK).`
      : `Because p=${effectiveConf.toFixed(2)} fell below the 0.90 confidence floor, the router ignores the classifier and executes deterministic ordered fallback combo rules (CWE-20).`,
    2.4,
  );

  // Dual rail + mid-prompt injection beam
  state.phase = 'inject';
  state.injectActive = true;
  state.log.push({ text: 'Signed mid-prompt inject (128-bit cap) entered NEXUS stream natively', cls: 'hot' });
  push(
    'Dual Conduits Active + Signed Mid-Prompt Injection Beam',
    'While 9router-style Ollama combos and NEXUS routing run concurrently in disjoint pools, an owner-authenticated POST /api/nexus/sessions/{id}/inject relays a signed inject command straight into the live NEXUS decoding step.',
    2.5,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const parityMesh = ctx.box(2.2, 1.4, 1.4, 'violet', { opacity: 0.88, emissive: 0.2 });
  parityMesh.position.copy(PARITY_POS);
  g.add(parityMesh);

  const vaultMesh = ctx.box(2.1, 1.4, 1.4, 'green', { opacity: 0.88, emissive: 0.2 });
  vaultMesh.position.copy(VAULT_POS);
  g.add(vaultMesh);

  // Central pjev-2b confidence prism (octahedron + halo)
  const prismMesh = new THREE.Mesh(
    new THREE.OctahedronGeometry(1.4, 0),
    ctx.mat('accent', { opacity: 0.92, emissive: 0.35 }),
  );
  prismMesh.position.copy(PRISM_POS);
  g.add(prismMesh);

  const prismRing = new THREE.Mesh(
    new THREE.TorusGeometry(1.9, 0.06, 8, 28),
    ctx.mat('accent', { opacity: 0.45 }),
  );
  prismRing.rotation.x = Math.PI / 2;
  prismRing.position.copy(PRISM_POS);
  g.add(prismRing);

  const rOllamaMesh = ctx.box(2.2, 1.3, 1.3, 'amber', { opacity: 0.88 });
  rOllamaMesh.position.copy(OLLAMA_POS);
  g.add(rOllamaMesh);

  const rNexusMesh = ctx.box(2.2, 1.3, 1.3, 'cyan', { opacity: 0.88 });
  rNexusMesh.position.copy(NEXUS_POS);
  g.add(rNexusMesh);

  const sinkOMesh = ctx.box(2.0, 1.3, 1.3, 'amber', { opacity: 0.82 });
  sinkOMesh.position.copy(SINK_O);
  g.add(sinkOMesh);

  const sinkNMesh = ctx.box(2.0, 1.3, 1.3, 'cyan', { opacity: 0.82 });
  sinkNMesh.position.copy(SINK_N);
  g.add(sinkNMesh);

  const injectMesh = new THREE.Mesh(
    new THREE.OctahedronGeometry(0.75, 0),
    ctx.mat('violet', { opacity: 0.9, emissive: 0.5 }),
  );
  injectMesh.position.copy(INJECT_SRC);
  g.add(injectMesh);

  // Curved conduits
  const parityCurve = new THREE.CatmullRomCurve3([PARITY_POS, VAULT_POS, PRISM_POS]);
  const ollamaCurve = new THREE.CatmullRomCurve3([PRISM_POS, OLLAMA_POS, SINK_O]);
  const nexusCurve = new THREE.CatmullRomCurve3([PRISM_POS, NEXUS_POS, SINK_N]);
  const injectCurve = new THREE.CatmullRomCurve3([INJECT_SRC, new THREE.Vector3(6.2, 3.8, 0.2), NEXUS_POS]);

  g.add(new THREE.Mesh(new THREE.TubeGeometry(parityCurve, 40, 0.065, 8, false), ctx.mat('violet', { opacity: 0.45 })));
  g.add(new THREE.Mesh(new THREE.TubeGeometry(ollamaCurve, 40, 0.075, 8, false), ctx.mat('amber', { opacity: 0.48 })));
  g.add(new THREE.Mesh(new THREE.TubeGeometry(nexusCurve, 40, 0.075, 8, false), ctx.mat('cyan', { opacity: 0.48 })));
  g.add(new THREE.Mesh(new THREE.TubeGeometry(injectCurve, 24, 0.055, 8, false), ctx.mat('violet', { opacity: 0.4 })));

  // Fixed pre-allocated packet orb pools (zero allocations inside draw)
  const parityOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('green', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const ollamaOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('amber', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const nexusOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('cyan', { emissive: 0.85 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const injectOrb = new THREE.Mesh(new THREE.OctahedronGeometry(0.32, 0), ctx.mat('violet', { emissive: 0.9 }));
  injectOrb.visible = false;
  g.add(injectOrb);

  return {
    parityMesh, vaultMesh, prismMesh, prismRing, rOllamaMesh, rNexusMesh, sinkOMesh, sinkNMesh, injectMesh,
    parityCurve, ollamaCurve, nexusCurve, injectCurve,
    parityOrbs, ollamaOrbs, nexusOrbs, injectOrb,
  };
}

function draw(view, _from, to, k, ctx) {
  view.prismMesh.rotation.y = k * Math.PI * 1.4;
  view.prismRing.rotation.z = -k * Math.PI;
  view.injectMesh.rotation.y = k * Math.PI * 2;

  const rej = to.phase === 'reject';
  ctx.paint(view.vaultMesh, rej ? 'red' : 'green', { opacity: 0.9, emissive: to.parityOk || rej ? 0.45 : 0.1 });
  ctx.label('par').set('nexus_parity_gate.py', `${to.parityChecks}/7 checks`, rej ? 'bad' : 'plain').at(PARITY_POS.x, PARITY_POS.y + 1.35, PARITY_POS.z).show();
  ctx.label('vlt').set('parity-pass-list.json', to.parityOk ? `pin ${to.digest.slice(0, 6)}…` : rej ? 'REJECTED' : '0 models (E3)', rej ? 'bad' : to.parityOk ? 'good' : 'plain').at(VAULT_POS.x, VAULT_POS.y + 1.35, VAULT_POS.z).show();
  ctx.label('prm').set('pjev-2b Decision Prism', `p=${to.effectiveConf.toFixed(2)} ${to.useDecision ? '>= 0.90' : '< 0.90 (rules)'}`, to.useDecision ? 'hot' : 'warn').at(PRISM_POS.x, PRISM_POS.y + 2.0, PRISM_POS.z).show();
  ctx.label('ro').set('9router Ollama Setup', `RTK -${to.rtkSavePct}%`, 'plain').at(OLLAMA_POS.x, OLLAMA_POS.y - 1.2, OLLAMA_POS.z).show();
  ctx.label('rn').set('NEXUS Routing Setup', 'ToolCards + inject', 'plain').at(NEXUS_POS.x, NEXUS_POS.y + 1.25, NEXUS_POS.z).show();
  ctx.label('so').set('Ollama Pool', `${to.rtkOutTokens} tok`, 'plain').at(SINK_O.x, SINK_O.y - 1.2, SINK_O.z).show();
  ctx.label('sn').set('NEXUS Pool', `${to.toolCardOutTokens} tok`, to.parityOk ? 'good' : 'plain').at(SINK_N.x, SINK_N.y + 1.25, SINK_N.z).show();
  ctx.label('inj').set('Mid-Prompt Inject', to.injectActive ? '128-bit cap active' : 'standby', to.injectActive ? 'hot' : 'plain').at(INJECT_SRC.x, INJECT_SRC.y + 1.1, INJECT_SRC.z).show();

  for (let i = 0; i < view.parityOrbs.length; i += 1) {
    const o = view.parityOrbs[i];
    const show = to.phase === 'parity' || to.phase === 'reject';
    o.visible = show;
    if (!show) continue;
    const u = ((k + i / 4) % 1) * (rej ? 0.52 : 1);
    o.position.copy(view.parityCurve.getPoint(u));
    ctx.paint(o, rej ? 'red' : 'green', { emissive: 0.85 });
  }

  for (let i = 0; i < view.ollamaOrbs.length; i += 1) {
    const o = view.ollamaOrbs[i];
    const show = to.phase === 'prism' || to.phase === 'dual' || to.phase === 'inject';
    o.visible = show;
    if (!show) continue;
    o.position.copy(view.ollamaCurve.getPoint((k + i / 4) % 1));
  }

  for (let i = 0; i < view.nexusOrbs.length; i += 1) {
    const o = view.nexusOrbs[i];
    const show = to.parityOk && (to.phase === 'prism' || to.phase === 'inject');
    o.visible = show;
    if (!show) continue;
    o.position.copy(view.nexusCurve.getPoint((k + i / 4) % 1));
  }

  view.injectOrb.visible = to.injectActive;
  if (view.injectOrb.visible) {
    view.injectOrb.position.copy(view.injectCurve.getPoint(k));
  }
}

function panel(to) {
  return [
    {
      title: 'Token Footprint After Local Compression',
      meter: {
        total: to.promptTokens,
        parts: [
          { value: to.toolCardOutTokens, cls: 'cyan' },
          { value: Math.max(0, to.rtkOutTokens - to.toolCardOutTokens), cls: 'warn' },
        ],
        left: `ToolCards ${to.toolCardOutTokens} · RTK ${to.rtkOutTokens}`,
        right: `raw ${to.promptTokens} tok`,
      },
    },
    {
      kv: [
        ['parity gate', `${to.parityChecks}/7 (${to.parityOk ? 'PASS' : 'FAIL CLOSED'})`, to.parityOk ? 'good' : 'bad'],
        ['pjev-2b confidence', `${to.effectiveConf.toFixed(2)} (min 0.90)`, to.useDecision ? 'good' : 'warn'],
        ['routing dispatch', to.useDecision ? 'smart decision model' : 'deterministic combo rules'],
        ['RTK token savings', `${to.rtkSavePct}% (${to.promptTokens - to.rtkOutTokens} tok saved)`, 'good'],
        ['mid-prompt inject', to.injectActive ? 'native NEXUS next-step' : 'idle', to.injectActive ? 'hot' : ''],
      ],
    },
    {
      title: 'Parity & Compression Equations',
      formula: 'Gate_ok    = (6/6 greedy_eq) ∧ (tool_args_eq) ∧ (age <= 180d)\nTok_RTK    = Tok_raw * (1 - r_RTK)\nTok_TC     ≈ 0.08 * Tok_raw  (90–99% ToolCards reduction)\nFallback   : p_max < 0.90  =>  ordered 9router combo rules',
    },
    {
      title: 'Packet Telemetry Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Dual router armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Packet Simulation — NEXUS Parity & Dual Router',
  camera: { pos: [0.5, 5.8, 26.0], target: [0.5, 0.2, 0], fov: 42 },
  legend: [
    ['violet', 'Parity Comparator & Mid-Prompt Inject Beam'],
    ['green', 'Reviewed parity-pass-list.json Vault'],
    ['accent', 'Local pjev-2b Confidence Prism'],
    ['amber', '9router-style Ollama Combo Rail (RTK)'],
    ['cyan', 'NEXUS Native / Swarm Rail (ToolCards)'],
    ['red', 'Fail-closed parity drift rejection'],
  ],
  modes: {
    label: 'Simulation Mode',
    value: 'dual-router-active',
    options: [
      { id: 'dual-router-active', label: 'Parity Pass + Dual Rails + Native Inject' },
      { id: 'low-confidence-fallback', label: 'pjev-2b < 0.90 -> Deterministic Rule Fallback' },
      { id: 'parity-gate-reject', label: 'Parity Drift -> Fail Closed to Proxy/Ollama' },
    ],
  },
  params: [
    { id: 'confidencePct', label: 'pjev-2b Confidence', min: 65, max: 98, step: 1, value: 92, format: (v) => `${(v / 100).toFixed(2)}` },
    { id: 'promptTokens', label: 'Raw Prompt Size', min: 1000, max: 16000, step: 1000, value: 8000, unit: 'tok' },
    { id: 'rtkSavePct', label: 'RTK Compression', min: 0, max: 95, step: 5, value: 85, unit: '%' },
  ],
  simulate,
  build,
  draw,
  panel,
};
