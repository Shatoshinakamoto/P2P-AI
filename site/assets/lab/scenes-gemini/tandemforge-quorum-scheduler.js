/**
 * File: site/assets/lab/scenes-gemini/tandemforge-quorum-scheduler.js
 * Purpose: Gemini 3D Packet & Math Simulation — "KV-Aware VRAM Placement,
 *          Trust-Tier Gates & TandemForge GPU vs CPU Scoring Scheduler".
 *          Models exact GQA KV-cache memory growth:
 *              `M_KV = 2 * L * n_kv * d_head * S * b_bytes`
 *          as stacked 3D volumetric cylinders (Weights + Active KV + Free Headroom)
 *          inside each peer's single-device VRAM ceiling (never summing peer VRAM),
 *          enforces `private > trusted > public` trust-tier laser gates, and dispatches
 *          workloads using real TandemForge measured throughput (113.6 tok/s GPU vs
 *          9.3 tok/s CPU, 12.2× speedup).
 *
 * Inputs:  Validated parameters `{ ctxK: 2..64, concurrency: 1..4, gpuQueue: 0..5 }`
 *          and mode (`'gpu-private' | 'trust-gate' | 'cpu-overflow'`).
 * Outputs: Pure snapshot timeline, 3D volumetric VRAM cylinders & dispatch curves
 *          under `ctx.root`, projected labels, and exact KV/score math panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed 4-peer arena and reusable mesh pools allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['gpu-private', 'trust-gate', 'cpu-overflow']);
const TRUST_RANK = { private: 3, trusted: 2, public: 1 };

// Qwen2.5-Coder-7B GQA geometry: L=28 layers, n_kv=4 KV heads, d_head=128, FP16 (2 B)
const LAYERS = 28;
const N_KV = 4;
const D_HEAD = 128;
const BYTES_PER_EL = 2;
const KV_GIB_PER_1K = (2 * LAYERS * N_KV * D_HEAD * 1024 * BYTES_PER_EL) / (1024 ** 3); // ~0.0547 GiB per 1k ctx per stream

const PEERS = [
  { id: 'P1', name: 'Priv-GPU (20G)', trust: 'private', device: 'GPU', capGb: 20, weightsGb: 7.45, warm: true, tps: 113.6, ttftMs: 73, x: -7.2, z: 1.4, color: 'green' },
  { id: 'P2', name: 'Priv-CPU (32G)', trust: 'private', device: 'CPU', capGb: 32, weightsGb: 7.77, warm: true, tps: 9.3, ttftMs: 343, x: -2.4, z: -1.4, color: 'amber' },
  { id: 'P3', name: 'Trust-GPU (12G)', trust: 'trusted', device: 'GPU', capGb: 12, weightsGb: 7.45, warm: false, tps: 86.0, ttftMs: 120, x: 2.4, z: -1.4, color: 'cyan' },
  { id: 'P4', name: 'Pub-GPU (24G)', trust: 'public', device: 'GPU', capGb: 24, weightsGb: 7.45, warm: true, tps: 121.0, ttftMs: 68, x: 7.2, z: 1.4, color: 'violet' },
];
const GW_POS = new THREE.Vector3(0, 5.6, 0);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user inputs & allow-list mode (CWE-20).
  const ctxK = clamp(Math.round(Number(rawParams.ctxK) || 8), 2, 64);
  const concurrency = clamp(Math.round(Number(rawParams.concurrency) || 2), 1, 4);
  const gpuQueue = clamp(Math.round(Number(rawParams.gpuQueue) || 0), 0, 5);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'gpu-private';

  const minTrust = mode === 'trust-gate' || mode === 'cpu-overflow' ? 'private' : 'trusted';
  // Include KV buffer + scratch workspace activations (~2.4x raw KV factor for safety reserve)
  const kvTotalGb = ctxK * concurrency * KV_GIB_PER_1K * 2.4;

  const evals = PEERS.map((p) => {
    const q = p.id === 'P1' ? (mode === 'cpu-overflow' ? Math.max(4, gpuQueue) : gpuQueue) : (p.id === 'P3' ? 1 : 0);
    const totalNeedGb = p.weightsGb + kvTotalGb;
    const freeGb = p.capGb - totalNeedGb;
    const trustOk = TRUST_RANK[p.trust] >= TRUST_RANK[minTrust];
    const vramOk = freeGb >= 0.5; // enforce safety reserve margin
    const queueOk = q < 4;

    let reason = 'eligible';
    let score = 0;
    if (!trustOk) reason = `trust ${p.trust} < ${minTrust}`;
    else if (!vramOk) reason = `OOM (${totalNeedGb.toFixed(1)}G > ${p.capGb}G)`;
    else if (!queueOk) reason = `queue ${q}/4 full`;
    else {
      score = Math.round((p.warm ? 35 : 8) + Math.min(48, p.tps * 0.4) + Math.min(15, freeGb * 0.6) - q * 11);
    }

    return {
      ...p,
      queue: q,
      kvGb: kvTotalGb,
      totalNeedGb,
      freeGb: Math.max(0, freeGb),
      trustOk,
      vramOk,
      queueOk,
      eligible: trustOk && vramOk && queueOk,
      reason,
      score,
      state: 'idle',
    };
  });

  const ranked = evals.filter((e) => e.eligible).sort((a, b) => b.score - a.score);
  const winner = ranked[0] || null;

  const state = {
    mode,
    minTrust,
    ctxK,
    concurrency,
    kvTotalGb,
    peers: evals,
    winnerId: null,
    winnerIdx: -1,
    phase: 'init', // init | trust | vram | dispatch | fail503
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => { steps.push({ title, text, dur, snap: snap(state) }); };

  push(
    `KV-Aware Scheduler Explain (${ctxK}k ctx × ${concurrency} streams)`,
    `Computing single-device KV + reserve budget: ${kvTotalGb.toFixed(2)} GiB on top of 7.45 GiB qwen2.5-coder:7b weights. Peer VRAM is evaluated per device — never summed across nodes.`,
    2.3,
  );

  // Step 1: Trust-Tier Laser Gate
  state.phase = 'trust';
  for (const p of state.peers) p.state = p.trustOk ? 'trust-ok' : 'rejected';
  const trustOut = state.peers.filter((p) => !p.trustOk).map((p) => `${p.id}(${p.trust})`);
  state.log.push({
    text: trustOut.length
      ? `Trust gate (${minTrust}): disqualified ${trustOut.join(', ')}`
      : `Trust gate (${minTrust}): all peers allowed`,
    cls: trustOut.length ? 'warn' : 'good',
  });
  push(
    `Gate 1 — Trust Tier Floor (min_trust = ${minTrust})`,
    trustOut.length
      ? `Disqualified ${trustOut.join(', ')} immediately. Even though P4 advertises 24 GiB VRAM and 121 tok/s, a private workload never leaks to a public volunteer tier.`
      : 'All candidate peers meet the requested trust floor.',
    2.2,
  );

  // Step 2: Single-Device VRAM + KV Headroom & Queue Gate
  state.phase = 'vram';
  for (const p of state.peers) {
    if (!p.trustOk) continue;
    p.state = p.eligible ? 'scored' : 'rejected';
  }
  const capOut = state.peers.filter((p) => p.trustOk && !p.eligible);
  state.log.push({
    text: capOut.length
      ? `VRAM/Queue gate rejected: ${capOut.map((p) => `${p.id} (${p.reason})`).join('; ')}`
      : 'All trust-eligible peers fit weights + KV within single-device VRAM',
    cls: capOut.length ? 'warn' : 'good',
  });
  push(
    'Gate 2 — Volumetric Single-Device VRAM + KV Reserve Check',
    `Each peer compares (weights + ${kvTotalGb.toFixed(2)} GiB KV/scratch) against its individual VRAM ceiling plus queue cap (4 concurrent jobs).`,
    2.2,
  );

  // Step 3: Dispatch to top-scoring node or fail closed 503
  if (winner) {
    state.phase = 'dispatch';
    state.winnerId = winner.id;
    state.winnerIdx = PEERS.findIndex((x) => x.id === winner.id);
    state.peers[state.winnerIdx].state = 'winner';
    const speedup = (winner.tps / 9.3).toFixed(1);
    state.log.push({ text: `DISPATCH -> ${winner.id} (${winner.device}) · score ${winner.score} · ${winner.tps} tok/s (${speedup}× CPU)`, cls: 'good' });
    push(
      `Dispatched to ${winner.id} (${winner.name} · ${winner.tps} tok/s)`,
      `${winner.id} wins with score ${winner.score} (TTFT ${winner.ttftMs} ms, TandemForge measured ${winner.tps} tok/s — ${speedup}× CPU baseline).`,
      2.6,
    );
  } else {
    state.phase = 'fail503';
    state.log.push({ text: '0 eligible peers satisfied trust + single-device VRAM -> HTTP 503', cls: 'bad' });
    push(
      'Fail-Closed HTTP 503 (Zero Eligible Peers)',
      'No single device satisfies both the trust tier and the KV memory footprint. The gateway returns 503 with the full /v1/admin/scheduler/explain decision record.',
      2.5,
    );
  }

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Overhead Gateway Scheduler Octahedron + scan wave ring
  const gw = new THREE.Mesh(new THREE.OctahedronGeometry(0.9, 0), ctx.mat('accent', { emissive: 0.45 }));
  gw.position.copy(GW_POS);
  g.add(gw);
  ctx.label('gw').set('Go Gateway Scheduler', 'POST /v1/admin/scheduler/explain', 'title').at(0, 6.9, 0).show();

  const scanRing = new THREE.Mesh(new THREE.TorusGeometry(1.0, 0.06, 8, 48), ctx.mat('cyan', { opacity: 0.7, emissive: 0.5 }));
  scanRing.rotation.x = Math.PI / 2;
  scanRing.position.copy(GW_POS);
  scanRing.visible = false;
  g.add(scanRing);

  const peerViews = [];
  const dispatchCurves = [];

  for (let i = 0; i < PEERS.length; i += 1) {
    const p = PEERS[i];
    const baseY = -2.2;
    const capH = (p.capGb / 32) * 5.2;

    // Translucent outer VRAM capacity cylinder (wireframe boundary)
    const shell = new THREE.Mesh(
      new THREE.CylinderGeometry(1.15, 1.15, capH, 20, 1, true),
      ctx.mat(p.color, { opacity: 0.3, wire: true }),
    );
    shell.position.set(p.x, baseY + capH * 0.5, p.z);
    g.add(shell);

    // Base platform disc
    const base = new THREE.Mesh(
      new THREE.CylinderGeometry(1.25, 1.25, 0.16, 20),
      ctx.mat(p.color, { opacity: 0.85 }),
    );
    base.position.set(p.x, baseY, p.z);
    g.add(base);

    // Model weights volume cylinder
    const wH = Math.min(capH, (p.weightsGb / 32) * 5.2);
    const weightsCyl = new THREE.Mesh(
      new THREE.CylinderGeometry(0.95, 0.95, wH, 20),
      ctx.mat(p.color, { opacity: 0.82, emissive: 0.15 }),
    );
    weightsCyl.position.set(p.x, baseY + 0.08 + wH * 0.5, p.z);
    g.add(weightsCyl);

    // Dynamic KV cache volume cylinder stacked on top of weights
    const kvCyl = new THREE.Mesh(
      new THREE.CylinderGeometry(0.92, 0.92, 1.0, 20),
      ctx.mat('cyan', { opacity: 0.85, emissive: 0.4 }),
    );
    kvCyl.position.set(p.x, baseY + 0.08 + wH + 0.5, p.z);
    g.add(kvCyl);

    peerViews.push({ shell, base, weightsCyl, kvCyl, baseY, capH, wH, pos: new THREE.Vector3(p.x, baseY + capH, p.z) });

    // Curved dispatch conduit from Scheduler -> Peer
    const targetPt = new THREE.Vector3(p.x, baseY + capH + 0.3, p.z);
    const mid = GW_POS.clone().lerp(targetPt, 0.5);
    mid.y += 0.9;
    const curve = new THREE.CatmullRomCurve3([GW_POS, mid, targetPt]);
    dispatchCurves.push(curve);
    g.add(ctx.line([GW_POS, targetPt], 'border-strong', 0.28));
  }

  const dispatchOrb = new THREE.Mesh(new THREE.SphereGeometry(0.36, 14, 10), ctx.mat('green', { emissive: 0.85 }));
  dispatchOrb.visible = false;
  g.add(dispatchOrb);

  return { gw, scanRing, peerViews, dispatchCurves, dispatchOrb };
}

function draw(view, _from, to, k, ctx) {
  view.gw.rotation.y = k * Math.PI * 1.6;
  view.scanRing.visible = to.phase === 'trust' || to.phase === 'vram';
  if (view.scanRing.visible) {
    const s = lerp(0.8, 9.5, k);
    view.scanRing.scale.set(s, s, 1);
    view.scanRing.position.y = lerp(5.6, -1.5, k);
    ctx.paint(view.scanRing, to.phase === 'trust' ? 'amber' : 'cyan', { opacity: 0.65, emissive: 0.5 });
  }

  to.peers.forEach((p, idx) => {
    const pv = view.peerViews[idx];
    const isRej = p.state === 'rejected';
    const isWin = p.state === 'winner';

    const kvH = Math.max(0.15, (p.kvGb / 32) * 5.2);
    pv.kvCyl.scale.set(1, kvH, 1);
    pv.kvCyl.position.y = pv.baseY + 0.08 + pv.wH + kvH * 0.5;

    const overCap = !p.vramOk;
    ctx.paint(pv.weightsCyl, isRej ? 'red' : p.color, { opacity: isRej ? 0.32 : 0.86, emissive: isWin ? 0.5 : 0.12 });
    ctx.paint(pv.kvCyl, overCap ? 'red' : isWin ? 'green' : 'cyan', { opacity: isRej && !overCap ? 0.25 : 0.88, emissive: overCap || isWin ? 0.6 : 0.25 });
    ctx.paint(pv.base, isWin ? 'green' : isRej ? 'red' : p.color, { opacity: isRej ? 0.35 : 0.9, emissive: isWin ? 0.55 : 0.1 });

    const sub = isRej
      ? `REJECT: ${p.reason}`
      : isWin
        ? `SELECTED · score ${p.score} · ${p.tps} t/s`
        : `${p.trust} · ${p.totalNeedGb.toFixed(1)}/${p.capGb}G · ${p.tps} t/s`;
    ctx.label(`pv-${idx}`)
      .set(`${p.id} · ${p.name}`, sub, isRej ? 'bad' : isWin ? 'good' : 'plain')
      .at(pv.pos.x, pv.pos.y + 1.0, pv.pos.z)
      .show();
  });

  if (to.phase === 'dispatch' && to.winnerIdx >= 0) {
    view.dispatchOrb.visible = true;
    const pt = view.dispatchCurves[to.winnerIdx].getPoint(k);
    view.dispatchOrb.position.copy(pt);
    const w = to.peers[to.winnerIdx];
    ctx.paint(view.dispatchOrb, w.device === 'GPU' ? 'green' : 'amber', { emissive: 0.9 });
    ctx.label('disp').set(`Dispatch -> ${w.id}`, `${w.tps} tok/s`, 'packet').at(pt.x, pt.y + 0.85, pt.z).show();
  } else {
    view.dispatchOrb.visible = false;
    ctx.label('disp').show(false);
  }
}

function panel(to) {
  const winner = to.winnerIdx >= 0 ? to.peers[to.winnerIdx] : null;
  return [
    {
      title: 'Winner VRAM Volumetric Budget',
      meter: {
        total: winner ? winner.capGb : 20,
        parts: [
          { value: winner ? winner.weightsGb : 7.45, cls: 'used' },
          { value: to.kvTotalGb, cls: winner ? 'ok' : 'over' },
        ],
        left: winner ? `${winner.id}: ${winner.totalNeedGb.toFixed(1)} / ${winner.capGb} GiB` : `KV need ${to.kvTotalGb.toFixed(2)} GiB`,
        right: winner ? `${winner.tps} tok/s (${winner.device})` : '503 fail-closed',
      },
    },
    {
      kv: [
        ['min trust floor', to.minTrust, 'hot'],
        ['KV + scratch budget', `${to.kvTotalGb.toFixed(2)} GiB (${to.ctxK}k × ${to.concurrency})`],
        ['TandemForge GPU / CPU', '113.6 vs 9.3 tok/s (12.2×)'],
        ['selected peer', winner ? `${winner.id} (${winner.name})` : 'NONE (HTTP 503)', winner ? 'good' : 'bad'],
      ],
    },
    {
      title: 'Peer Scoring Matrix',
      table: {
        head: ['Peer', 'Trust', 'Need/Cap', 'Outcome'],
        rows: to.peers.map((p) => ({
          cells: [
            `${p.id} ${p.device}`,
            p.trust,
            `${p.totalNeedGb.toFixed(1)}/${p.capGb}G`,
            p.eligible ? `score ${p.score}` : p.reason,
          ],
          cls: p.id === to.winnerId ? 'good' : !p.eligible ? 'bad' : '',
        })),
      },
    },
    {
      title: 'KV Cache & Placement Equations',
      formula: 'M_KV   = 2 · L · n_kv · d_head · S · B · b_dtype\nFit(n) ⇔ M_weights + M_KV + M_res ≤ VRAM_device(n)\nTrust  ⇔ rank(trust(n)) ≥ rank(min_trust)\nScore  = 35·warm + 0.4·tps + 0.6·free_G - 11·queue',
    },
    {
      title: 'Scheduler Trace',
      log: to.log.length ? to.log.slice(-5) : [{ text: 'Evaluating VRAM cylinders…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Volumetric Sim — KV-Aware VRAM & Trust Scheduler',
  camera: { pos: [0.4, 7.6, 20.5], target: [0, 1.0, 0], fov: 42 },
  legend: [
    ['green', 'Private GPU / Selected Dispatch (113.6 tok/s)'],
    ['cyan', 'Dynamic KV Cache Cylinder / Trusted GPU'],
    ['amber', 'Private CPU Fallback (9.3 tok/s)'],
    ['violet', 'Public Volunteer GPU'],
    ['red', 'Disqualified (Trust / Single-Device OOM / Queue)'],
  ],
  modes: {
    label: 'Placement Scenario',
    value: 'gpu-private',
    options: [
      { id: 'gpu-private', label: 'KV-Warm GPU Dispatch (113.6 tok/s)' },
      { id: 'trust-gate', label: 'Private Trust Gate Blocks Public GPU' },
      { id: 'cpu-overflow', label: 'GPU Queue Full -> Private CPU Fallback' },
    ],
  },
  params: [
    { id: 'ctxK', label: 'Context Length S', min: 2, max: 64, step: 2, value: 8, unit: 'k tok' },
    { id: 'concurrency', label: 'Concurrent Streams', min: 1, max: 4, step: 1, value: 2 },
    { id: 'gpuQueue', label: 'P1 GPU Queue', min: 0, max: 5, step: 1, value: 0 },
  ],
  simulate,
  build,
  draw,
  panel,
};
