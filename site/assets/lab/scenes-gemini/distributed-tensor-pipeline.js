/**
 * File: site/assets/lab/scenes-gemini/distributed-tensor-pipeline.js
 * Purpose: Gemini 3D Packet & Math Simulation — "C++20 Distributed Pipeline &
 *          Tensor Sharding Ring (`P2P-AI-Distributed`)". Models a 3D circular
 *          GPU stage ring beneath the Go Gateway signed-plan authority, animating
 *          framed activation tensors `h^(l)` across mTLS 1.3 TubeGeometry hops,
 *          rising 3D per-stage utilization towers, and exact GPipe/1F1B bubble
 *          fraction `(p-1)/(m+p-1)` plus FP16 vs INT8 activation compression math.
 *
 * Inputs:  Validated parameters `{ stages: 2..5, microBatches: 1..12, linkGbps: 1..25 }`
 *          and mode (`'fp16' | 'int8-compressed' | 'stage-fail'`) from `LabPlayer`.
 * Outputs: Deterministic timeline snapshots, pre-allocated 3D stage ring and
 *          packet pools under `ctx.root`, projected labels, and math panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped; mode validated against allow-list.
 *   - CWE-400: bounded stage count (2..5) and fixed mesh pools allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['fp16', 'int8-compressed', 'stage-fail']);
const HIDDEN_DIM = 4096;
const SEQ_MICRO = 64;
const TOTAL_LAYERS = 64;
const RING_R = 6.2;

function stagePos(i, p) {
  const theta = (i / p) * Math.PI * 2 - Math.PI / 2;
  return new THREE.Vector3(Math.cos(theta) * RING_R, 0.2, Math.sin(theta) * RING_R);
}

function simulate(rawParams, rawMode) {
  // SECURITY: clamp numeric inputs & allow-list mode (CWE-20).
  const p = clamp(Math.round(Number(rawParams.stages) || 4), 2, 5);
  const m = clamp(Math.round(Number(rawParams.microBatches) || 6), 1, 12);
  const linkGbps = clamp(Number(rawParams.linkGbps) || 2.5, 1, 25);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'fp16';

  const bytesPerElem = mode === 'int8-compressed' ? 1 : 2;
  const actBytes = SEQ_MICRO * HIDDEN_DIM * bytesPerElem;
  const actKib = actBytes / 1024;
  const bubble = (p - 1) / (m + p - 1);
  const hopTxMs = ((actBytes * 8) / (linkGbps * 1e9)) * 1000 + 0.65; // serialization + mTLS 1.3 record framing
  const stageComputeMs = 11.5;
  const stepPeriodMs = Math.max(stageComputeMs, hopTxMs);
  const totalStepMs = (m + p - 1) * stepPeriodMs;
  const effectiveTps = (m * 1000) / Math.max(1, totalStepMs);

  const layersPer = Math.floor(TOTAL_LAYERS / p);
  const stages = Array.from({ length: p }, (_, i) => ({
    idx: i,
    name: i === 0 ? 'S0 Head' : i === p - 1 ? `S${i} Tail` : `S${i} Mid`,
    layers: `L${i * layersPer}–L${i === p - 1 ? TOTAL_LAYERS - 1 : (i + 1) * layersPer - 1}`,
    util: 0,
    batch: -1,
    dropped: false,
  }));

  const state = {
    mode,
    p,
    m,
    linkGbps,
    actKib,
    bubble,
    hopTxMs,
    stageComputeMs,
    totalStepMs,
    effectiveTps,
    stages,
    planWave: false,
    activeHops: [],
    tokenReturn: false,
    tick: 0,
    totalTicks: m + p - 1,
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 1.7) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.planWave = false;
    state.activeHops = [];
    state.tokenReturn = false;
  };

  push(
    `3D Sharded Ring (${p} GPU Stages · Bubble ${(bubble * 100).toFixed(1)}%)`,
    `Partitioning ${TOTAL_LAYERS} transformer layers across ${p} peer GPUs. Activation payload |h^(l)| = ${SEQ_MICRO}×${HIDDEN_DIM}×${bytesPerElem}B = ${actKib.toFixed(0)} KiB (${mode === 'int8-compressed' ? 'INT8 compressed' : 'FP16 raw'}).`,
    2.2,
  );

  // Step 1: Signed plan broadcast wave from overhead Gateway
  state.planWave = true;
  state.log.push({ text: `Ed25519 plan broadcast to ${p} workers · 0 tensor bytes via gateway`, cls: 'good' });
  push(
    'Ed25519 Signed Plan Broadcast & GGUF SHA-256 Gate',
    'The Go gateway signs the canonical stage plan (model SHA-256, peer IDs, layer ranges, lease expiry). Every worker validates the signature and verifies its local GGUF file hash before allocating stage VRAM.',
    2.1,
  );

  // Step 2: Micro-batch waves circulating the 3D ring
  const simTicks = Math.min(state.totalTicks, 7);
  for (let t = 0; t < simTicks; t += 1) {
    state.tick = t + 1;

    if (mode === 'stage-fail' && t === Math.min(2, simTicks - 1)) {
      const deadIdx = p - 1;
      state.stages[deadIdx].dropped = true;
      state.stages[deadIdx].batch = -1;
      for (let i = 0; i < p; i += 1) state.stages[i].util = i === deadIdx ? 0 : 0.1;
      state.log.push({ text: `Stage ${deadIdx} mTLS peer drop -> replay ledger fenced & leases freed`, cls: 'bad' });
      push(
        `Tail Stage Drop (S${deadIdx}) -> Immediate Lease Cancellation`,
        `Worker S${deadIdx} drops its mTLS 1.3 connection mid-sweep. Head aborts all in-flight micro-batches, zeroes partial KV buffers, and fences the plan nonce in the replay ledger.`,
        2.5,
      );
      return { initial, steps };
    }

    const hops = [];
    let busyCount = 0;
    for (let s = 0; s < p; s += 1) {
      const b = t - s;
      if (b >= 0 && b < m) {
        state.stages[s].batch = b;
        state.stages[s].util = clamp(state.stages[s].util + 1 / simTicks, 0.15, 1);
        busyCount += 1;
        if (s < p - 1) hops.push({ from: s, to: s + 1, batch: b });
      } else {
        state.stages[s].batch = -1;
      }
    }
    state.activeHops = hops;
    const instantUtil = (busyCount / p) * 100;
    state.log.push({ text: `Tick ${t + 1}/${state.totalTicks}: ${busyCount}/${p} GPUs active (${instantUtil.toFixed(0)}%) · hop ${hopTxMs.toFixed(2)} ms`, cls: busyCount === p ? 'good' : 'hot' });
    push(
      `Micro-Batch Wave ${t + 1} / ${state.totalTicks} (${busyCount}/${p} Stages Active)`,
      `${busyCount === p ? 'Full steady-state pipeline occupancy!' : 'Pipeline ramp/drain bubble phase.'} Framed activation tensors (${actKib.toFixed(0)} KiB) traverse direct mTLS 1.3 channels in ${hopTxMs.toFixed(2)} ms at ${linkGbps} Gbps.`,
      1.5,
    );
  }

  // Final token return arc Tail -> Head
  state.tokenReturn = true;
  for (const s of state.stages) { s.batch = -1; s.util = 1 - bubble; }
  state.log.push({ text: `Sweep complete · throughput ${effectiveTps.toFixed(1)} μB/s · eff ${((1 - bubble) * 100).toFixed(1)}%`, cls: 'good' });
  push(
    `Sweep Complete · ${((1 - bubble) * 100).toFixed(1)}% Pipeline Efficiency`,
    `Tail streams compact 4-byte token IDs back to Head. Increasing micro-batches m shrinks bubble (p-1)/(m+p-1) from ${(100 * (p - 1) / p).toFixed(0)}% (m=1) down to ${(bubble * 100).toFixed(1)}% (m=${m}).`,
    2.5,
  );

  return { initial, steps };
}

function build(ctx, rawParams) {
  const p = clamp(Math.round(Number(rawParams.stages) || 4), 2, 5);
  const g = new THREE.Group();
  ctx.root.add(g);

  // Torus mTLS backbone ring
  const ring = new THREE.Mesh(
    new THREE.TorusGeometry(RING_R, 0.09, 12, 64),
    ctx.mat('cyan', { opacity: 0.42, emissive: 0.25 }),
  );
  ring.rotation.x = Math.PI / 2;
  ring.position.set(0, 0.2, 0);
  g.add(ring);

  // Overhead Go Gateway plan beacon + expanding signed-plan pulse ring
  const gwPos = new THREE.Vector3(0, 5.8, 0);
  const gw = new THREE.Mesh(new THREE.OctahedronGeometry(0.85, 0), ctx.mat('violet', { emissive: 0.45 }));
  gw.position.copy(gwPos);
  g.add(gw);
  ctx.label('gw').set('Go Gateway Authority', 'Ed25519 Signed Plan · 0 Tensor Bytes', 'title').at(0, 7.0, 0).show();

  const planRing = new THREE.Mesh(
    new THREE.TorusGeometry(1.0, 0.06, 8, 48),
    ctx.mat('violet', { opacity: 0.85, emissive: 0.6 }),
  );
  planRing.rotation.x = Math.PI / 2;
  planRing.position.copy(gwPos);
  planRing.visible = false;
  g.add(planRing);

  const positions = [];
  const stageNodes = [];
  const towers = [];
  const hopCurves = [];

  for (let i = 0; i < p; i += 1) {
    const pos = stagePos(i, p);
    positions.push(pos);

    const node = ctx.box(1.6, 1.3, 1.6, 'accent', { opacity: 0.9, emissive: 0.2 });
    node.position.copy(pos);
    g.add(node);
    stageNodes.push(node);

    // Rising utilization gauge tower beside each worker
    const tower = ctx.box(0.45, 1.0, 0.45, 'green', { opacity: 0.85, emissive: 0.3 });
    tower.position.set(pos.x * 1.28, 0.2, pos.z * 1.28);
    g.add(tower);
    towers.push(tower);

    // Thin control-plane line from overhead gateway
    g.add(ctx.line([gwPos, pos], 'violet', 0.22));
  }

  // Curved mTLS 1.3 hop tubes between adjacent stages
  for (let i = 0; i < p - 1; i += 1) {
    const mid = positions[i].clone().lerp(positions[i + 1], 0.5);
    mid.y += 1.5;
    const curve = new THREE.CatmullRomCurve3([positions[i], mid, positions[i + 1]]);
    hopCurves.push(curve);
    const tube = new THREE.Mesh(
      new THREE.TubeGeometry(curve, 24, 0.055, 8, false),
      ctx.mat('green', { opacity: 0.4, emissive: 0.25 }),
    );
    g.add(tube);
  }

  // Return token arc from Tail -> Head
  const retMid = positions[p - 1].clone().lerp(positions[0], 0.5);
  retMid.y -= 1.6;
  const retCurve = new THREE.CatmullRomCurve3([positions[p - 1], retMid, positions[0]]);
  const retOrb = new THREE.Mesh(new THREE.OctahedronGeometry(0.42, 0), ctx.mat('amber', { emissive: 0.8 }));
  retOrb.visible = false;
  g.add(retOrb);

  // Reusable activation orb pool (zero draw() allocations)
  const actOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.32, 14, 10), ctx.mat('green', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { p, gw, planRing, positions, stageNodes, towers, hopCurves, retCurve, retOrb, actOrbs };
}

function draw(view, _from, to, k, ctx) {
  view.gw.rotation.y = k * Math.PI * 1.5;

  view.planRing.visible = to.planWave;
  if (to.planWave) {
    const s = lerp(0.6, RING_R + 1.0, k);
    view.planRing.scale.set(s, s, 1);
    view.planRing.position.y = lerp(5.8, 0.2, k);
  }

  for (let i = 0; i < view.p; i += 1) {
    const st = to.stages[i];
    const m = view.stageNodes[i];
    const t = view.towers[i];
    const col = st.dropped ? 'red' : st.batch >= 0 ? 'green' : 'accent';
    ctx.paint(m, col, {
      opacity: st.dropped ? 0.35 : 0.92,
      emissive: st.batch >= 0 ? 0.55 : st.dropped ? 0.35 : 0.15,
    });
    const h = Math.max(0.2, st.util * 3.6);
    t.scale.set(1, h, 1);
    t.position.y = -0.4 + h * 0.5;
    ctx.paint(t, st.dropped ? 'red' : st.batch >= 0 ? 'green' : 'cyan', { opacity: st.dropped ? 0.25 : 0.85 });

    const sub = st.dropped ? 'DROPPED · fenced'
      : st.batch >= 0 ? `${st.layers} · μB${st.batch}`
        : `${st.layers} · idle (bubble)`;
    ctx.label(`st-${i}`)
      .set(st.name, sub, st.dropped ? 'bad' : st.batch >= 0 ? 'good' : 'plain')
      .at(view.positions[i].x, view.positions[i].y + 1.5, view.positions[i].z)
      .show();
  }

  for (let i = 0; i < view.actOrbs.length; i += 1) {
    const orb = view.actOrbs[i];
    const hop = to.activeHops[i];
    if (!hop || !view.hopCurves[hop.from]) {
      orb.visible = false;
      ctx.label(`act-${i}`).show(false);
      continue;
    }
    orb.visible = true;
    orb.position.copy(view.hopCurves[hop.from].getPoint(k));
    ctx.paint(orb, to.mode === 'int8-compressed' ? 'violet' : 'green', { emissive: 0.8 });
    ctx.label(`act-${i}`)
      .set(`h^(l) μB${hop.batch}`, `${to.actKib.toFixed(0)} KiB`, 'packet')
      .at(orb.position.x, orb.position.y + 0.75, orb.position.z)
      .show();
  }

  view.retOrb.visible = to.tokenReturn;
  if (to.tokenReturn) {
    view.retOrb.position.copy(view.retCurve.getPoint(k));
    view.retOrb.rotation.y = k * Math.PI * 4;
    ctx.label('tok-ret').set('4B Token ID -> Head', 'direct mTLS', 'warn').at(view.retOrb.position.x, view.retOrb.position.y - 0.75, view.retOrb.position.z).show();
  } else {
    ctx.label('tok-ret').show(false);
  }
}

function panel(to) {
  const utilPct = (1 - to.bubble) * 100;
  return [
    {
      title: 'Pipeline Efficiency vs Bubble',
      meter: {
        total: 100,
        parts: [
          { value: utilPct, cls: 'ok' },
          { value: to.bubble * 100, cls: 'over' },
        ],
        left: `useful ${utilPct.toFixed(1)}%`,
        right: `bubble ${(to.bubble * 100).toFixed(1)}%`,
      },
    },
    {
      kv: [
        ['stages p / micro-batches m', `p = ${to.p} · m = ${to.m}`, 'hot'],
        ['activation frame |h^(l)|', `${to.actKib.toFixed(0)} KiB (${to.mode === 'int8-compressed' ? 'INT8 2×' : 'FP16'})`],
        ['mTLS hop transfer', `${to.hopTxMs.toFixed(2)} ms @ ${to.linkGbps} Gbps`, to.hopTxMs > to.stageComputeMs ? 'warn' : 'good'],
        ['bottleneck', to.hopTxMs > to.stageComputeMs ? 'NETWORK BOUND' : 'COMPUTE BOUND', to.hopTxMs > to.stageComputeMs ? 'warn' : 'good'],
        ['micro-batch throughput', `${to.effectiveTps.toFixed(1)} μB/s`],
        ['gateway activation relay', '0 bytes (strictly control-plane)', 'good'],
      ],
    },
    {
      title: 'Exact Sharding Equations',
      formula: 'f_bubble = (p - 1) / (m + p - 1)\n|h^(l)|  = B_micro · d_model · b_dtype\nT_hop    = (8 · |h^(l)| / BW_lan) + t_mTLS\nT_sweep  = (m + p - 1) · max(t_stage, T_hop)',
    },
    {
      title: 'Pipeline Event Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Ring initialized…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Math Simulation — Distributed Tensor Pipeline Ring',
  camera: { pos: [0.5, 9.6, 17.5], target: [0, 1.5, 0], fov: 42 },
  legend: [
    ['violet', 'Go Gateway Plan Signer / INT8 Compressed Activation'],
    ['cyan', 'mTLS 1.3 Ring Backbone'],
    ['green', 'Active GPU Stage & FP16 Activation Frame'],
    ['amber', 'Compact 4B Token ID Return (Tail -> Head)'],
    ['red', 'Stage Dropout / Fenced Replay Ledger'],
  ],
  modes: {
    label: 'Transport & Failure Mode',
    value: 'fp16',
    options: [
      { id: 'fp16', label: 'FP16 Activation Frames (512 KiB/hop)' },
      { id: 'int8-compressed', label: 'INT8 Compressed Activations (256 KiB/hop)' },
      { id: 'stage-fail', label: 'Tail Dropout & Lease Cancellation' },
    ],
  },
  params: [
    { id: 'stages', label: 'GPU Stages (p)', min: 2, max: 5, step: 1, value: 4 },
    { id: 'microBatches', label: 'Micro-batches (m)', min: 1, max: 12, step: 1, value: 6 },
    { id: 'linkGbps', label: 'Inter-Node LAN', min: 1, max: 25, step: 1, value: 2.5, unit: 'Gbps' },
  ],
  simulate,
  build,
  draw,
  panel,
};
