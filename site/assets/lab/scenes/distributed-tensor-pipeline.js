/**
 * File: site/assets/lab/scenes/distributed-tensor-pipeline.js
 * Purpose: Structural Visual Lab scene — "C++20 Distributed Tensor & Pipeline
 *          Sharding (`P2P-AI-Distributed`)". Shows how the Go gateway signs an
 *          immutable execution plan (`POST /v1/admin/plans`) while worker stages
 *          exchange framed activation tensors directly peer-to-peer over mTLS 1.3
 *          (zero activation bytes through the gateway). Computes the exact
 *          micro-batch pipeline bubble fraction `(p - 1) / (m + p - 1)`.
 *
 * Inputs:  Validated parameters `{ stages: 2..4, microBatches: 1..8, linkGbps: 1..10 }`
 *          and mode (`'pipeline' | 'hybrid-tp' | 'stage-fail'`).
 * Outputs: Pure snapshot timeline, Three.js stage topology under `ctx.root`,
 *          projected labels, and pipeline math side panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped; mode allow-listed.
 *   - CWE-400: bounded stages (2..4) and pre-allocated mesh pool in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['pipeline', 'hybrid-tp', 'stage-fail']);
const TOTAL_LAYERS = 64;
const ACT_MIB = 0.5; // FP16 residual activation tensor frame (MiB per micro-batch)

/**
 * Simulate signed plan issuance and micro-batch pipeline execution across p workers.
 * @param {object} rawParams `{ stages: 2..4, microBatches: 1..8, linkGbps: 1..10 }`
 * @param {string} rawMode `'pipeline' | 'hybrid-tp' | 'stage-fail'`
 */
function simulate(rawParams, rawMode) {
  // SECURITY: clamp user parameters and allow-list mode (CWE-20).
  const p = clamp(Math.round(Number(rawParams.stages) || 3), 2, 4);
  const m = clamp(Math.round(Number(rawParams.microBatches) || 4), 1, 8);
  const linkGbps = clamp(Number(rawParams.linkGbps) || 2.5, 1, 10);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'pipeline';

  const layersPerStage = Math.floor(TOTAL_LAYERS / p);
  const bubble = (p - 1) / (m + p - 1);
  const frameMs = ((ACT_MIB * 8 * 1024) / (linkGbps * 1000)) + 0.8; // transfer + mTLS framing overhead
  const stageComputeMs = 14.0 / (mode === 'hybrid-tp' ? 1.45 : 1.0);

  const workers = Array.from({ length: p }, (_, i) => {
    const start = i * layersPerStage;
    const end = i === p - 1 ? TOTAL_LAYERS - 1 : (i + 1) * layersPerStage - 1;
    return {
      idx: i,
      role: i === 0 ? 'Head Stage' : i === p - 1 ? 'Tail Stage' : `Mid Stage ${i}`,
      layers: `L${start}–L${end}`,
      status: 'idle', // idle | verified | busy | dropped
      activeBatch: -1,
    };
  });

  const state = {
    mode,
    p,
    m,
    linkGbps,
    bubble,
    frameMs,
    stageComputeMs,
    workers,
    planSigned: false,
    gatewayActivationBytes: 0,
    mtlsReady: false,
    activeHops: [],
    completedBatches: 0,
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 1.9) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHops = [];
  };

  push(
    `Execution Plan Setup (${p} stages · ${m} micro-batches)`,
    `A ${TOTAL_LAYERS}-layer GGUF model is partitioned across ${p} heterogeneous GPU workers. Pipeline bubble fraction is (p-1)/(m+p-1) = (${p}-1)/(${m}+${p}-1) = ${(bubble * 100).toFixed(1)}%.`,
    2.4,
  );

  // Step 1: Gateway signs plan & checks SHA-256 model digests
  state.planSigned = true;
  for (const w of state.workers) w.status = 'verified';
  state.log.push({ text: `Gateway issued Ed25519 plan for ${p} workers (control-only)`, cls: 'good' });
  push(
    'Gateway signs plan (control plane only)',
    'The Go gateway signs canonical execution plan bytes (model SHA-256, stage layer ranges, peer IDs, expiry, nonce). Each C++ worker independently verifies the gateway signature and its own local GGUF SHA-256 before loading only its assigned layers.',
    2.4,
  );

  // Step 2: Direct mTLS 1.3 data plane between adjacent stages
  state.mtlsReady = true;
  for (let i = 0; i < p - 1; i += 1) {
    state.activeHops.push({ from: i, to: i + 1, color: 'cyan', label: 'mTLS 1.3 peer bind' });
  }
  state.log.push({ text: 'Direct mTLS 1.3 data-plane sessions opened (0 gateway bytes)', cls: 'good' });
  push(
    'Direct worker-to-worker mTLS 1.3 sessions',
    'Workers open authenticated mTLS 1.3 channels directly to their next pipeline stage with certificate-to-peer-ID binding. The gateway NEVER relays tensor or activation payloads (0 activation bytes through gateway).',
    2.2,
  );

  // Step 3: Pipeline schedule ticks (t = 0 .. m + p - 2)
  const totalTicks = m + p - 1;
  const shownTicks = Math.min(totalTicks, 6);
  for (let tick = 0; tick < shownTicks; tick += 1) {
    // Handle stage failure mode mid-schedule
    if (mode === 'stage-fail' && tick === Math.min(2, shownTicks - 1)) {
      const dead = state.workers[p - 1];
      dead.status = 'dropped';
      dead.activeBatch = -1;
      for (let i = 0; i < p - 1; i += 1) {
        state.workers[i].status = 'idle';
        state.workers[i].activeBatch = -1;
      }
      state.log.push({ text: `${dead.role} lost mTLS heartbeat -> session cancelled & leases freed`, cls: 'bad' });
      push(
        `Stage dropout (${dead.role}) -> Deterministic cancellation`,
        `${dead.role} disconnects mid-pipeline. Head detects broken mTLS framing immediately, aborts the distributed session, cancels remaining micro-batches, and releases worker VRAM leases with zero silent corruption.`,
        2.5,
      );
      return { initial, steps };
    }

    const hops = [];
    const activeLabels = [];
    for (let s = 0; s < p; s += 1) {
      const batchIdx = tick - s;
      if (batchIdx >= 0 && batchIdx < m) {
        state.workers[s].status = 'busy';
        state.workers[s].activeBatch = batchIdx;
        activeLabels.push(`S${s}:μB${batchIdx}`);
        if (s < p - 1) {
          hops.push({
            from: s,
            to: s + 1,
            color: mode === 'hybrid-tp' ? 'violet' : 'green',
            label: `μB${batchIdx} (${ACT_MIB} MiB)`,
          });
        }
        if (s === p - 1) state.completedBatches += 1;
      } else {
        state.workers[s].status = 'verified';
        state.workers[s].activeBatch = -1;
      }
    }
    state.activeHops = hops;
    state.log.push({ text: `Tick ${tick + 1}/${totalTicks}: ${activeLabels.join(' · ')} (${frameMs.toFixed(2)} ms hop)`, cls: 'hot' });
    push(
      `Pipeline Tick ${tick + 1} / ${totalTicks}${mode === 'hybrid-tp' ? ' (Pipeline + TP All-Reduce)' : ''}`,
      `Active stages: ${activeLabels.join(', ')}. Framed activation tensors (${ACT_MIB} MiB FP16) cross each mTLS link in ${frameMs.toFixed(2)} ms over ${linkGbps} Gbps LAN while compute runs in ${stageComputeMs.toFixed(1)} ms/stage.`,
      1.6,
    );
  }

  // Final completion state
  state.completedBatches = m;
  for (const w of state.workers) { w.status = 'verified'; w.activeBatch = -1; }
  state.activeHops = [{ from: p - 1, to: 0, color: 'amber', label: 'Token IDs -> Head' }];
  state.log.push({ text: `All ${m} micro-batches complete · efficiency ${((1 - bubble) * 100).toFixed(1)}%`, cls: 'good' });
  push(
    'Tail streams token IDs back to Head',
    `All ${m} micro-batches finish with pipeline utilization ${((1 - bubble) * 100).toFixed(1)}% (bubble ${(bubble * 100).toFixed(1)}%). Only compact 4-byte token IDs return from Tail to Head.`,
    2.4,
  );

  return { initial, steps };
}

function build(ctx, p) {
  const stages = clamp(Math.round(Number(p.stages) || 3), 2, 4);
  const g = new THREE.Group();
  ctx.root.add(g);

  // Overhead Go Gateway control plane
  const gwPos = new THREE.Vector3(0, 5.0, -1.2);
  const gw = ctx.box(3.4, 1.2, 1.3, 'violet', { opacity: 0.88, emissive: 0.2 });
  gw.position.copy(gwPos);
  g.add(gw);
  ctx.label('gw').set('Go Gateway Control Plane', 'Signs plan only · 0 tensor bytes', 'title').at(0, 6.2, -1.2).show();

  const spacing = 6.2;
  const startX = -((stages - 1) * spacing) / 2;
  const workerMeshes = [];
  const positions = [];

  for (let i = 0; i < stages; i += 1) {
    const pos = new THREE.Vector3(startX + i * spacing, -0.6, 0);
    positions.push(pos);
    const m = ctx.box(2.5, 2.0, 1.8, 'accent', { opacity: 0.85 });
    m.position.copy(pos);
    g.add(m);
    workerMeshes.push(m);

    // Subtle control line from gateway to each worker
    g.add(ctx.line([gwPos, pos], 'violet', 0.25));
    // Direct data-plane mTLS line between adjacent stages
    if (i > 0) {
      g.add(ctx.line([positions[i - 1], pos], 'cyan', 0.65));
    }
  }

  // Reusable hop packets pool (up to 4 simultaneous hops)
  const hopPkts = [];
  for (let i = 0; i < 4; i += 1) {
    const pk = ctx.box(0.55, 0.55, 0.55, 'green', { emissive: 0.65 });
    pk.visible = false;
    g.add(pk);
    hopPkts.push(pk);
  }

  return { gw, workerMeshes, positions, hopPkts, stages };
}

function draw(view, _from, to, k, ctx) {
  ctx.paint(view.gw, 'violet', { opacity: 0.9, emissive: to.planSigned ? 0.3 : 0.1 });

  for (let i = 0; i < view.stages; i += 1) {
    const w = to.workers[i];
    const m = view.workerMeshes[i];
    const col = w.status === 'dropped' ? 'red'
      : w.status === 'busy' ? 'green'
        : w.status === 'verified' ? 'accent'
          : 'muted';
    ctx.paint(m, col, {
      opacity: w.status === 'dropped' ? 0.4 : 0.9,
      emissive: w.status === 'busy' ? 0.45 : w.status === 'dropped' ? 0.3 : 0.1,
    });
    const sub = w.status === 'dropped' ? 'DROPPED · cancelled'
      : w.activeBatch >= 0 ? `${w.layers} · running μB${w.activeBatch}`
        : `${w.layers} · ${w.status}`;
    ctx.label(`w-${i}`)
      .set(w.role, sub, w.status === 'dropped' ? 'bad' : w.status === 'busy' ? 'good' : 'plain')
      .at(view.positions[i].x, view.positions[i].y + 1.65, 0.5)
      .show();
  }

  for (let i = 0; i < view.hopPkts.length; i += 1) {
    const pk = view.hopPkts[i];
    const hop = to.activeHops[i];
    if (!hop || !view.positions[hop.from] || !view.positions[hop.to]) {
      pk.visible = false;
      ctx.label(`hop-${i}`).show(false);
      continue;
    }
    const a = view.positions[hop.from];
    const b = view.positions[hop.to];
    const arcY = hop.from > hop.to ? -1.8 * Math.sin(k * Math.PI) : 1.1 * Math.sin(k * Math.PI);
    pk.visible = true;
    pk.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + arcY, 0.5);
    ctx.paint(pk, hop.color, { emissive: 0.7 });
    ctx.label(`hop-${i}`)
      .set(hop.label, '', hop.color === 'amber' ? 'warn' : 'packet')
      .at(pk.position.x, pk.position.y + 0.75, 0.6)
      .show();
  }
}

function panel(to) {
  const utilPct = (1 - to.bubble) * 100;
  return [
    {
      title: 'Pipeline Utilization vs Bubble',
      meter: {
        total: 100,
        parts: [
          { value: utilPct, cls: 'ok' },
          { value: to.bubble * 100, cls: 'over' },
        ],
        left: `useful compute ${utilPct.toFixed(1)}%`,
        right: `bubble ${(to.bubble * 100).toFixed(1)}%`,
      },
    },
    {
      kv: [
        ['stages (p) / micro-batches (m)', `p = ${to.p} · m = ${to.m}`, 'hot'],
        ['bubble fraction', `${(to.bubble * 100).toFixed(1)}%`, to.bubble > 0.35 ? 'warn' : 'good'],
        ['mTLS hop framing latency', `${to.frameMs.toFixed(2)} ms (${ACT_MIB} MiB @ ${to.linkGbps} Gbps)`],
        ['stage compute time', `${to.stageComputeMs.toFixed(1)} ms / stage`],
        ['gateway tensor bytes', '0 B (control-plane only)', 'good'],
        ['completed micro-batches', `${to.completedBatches} / ${to.m}`],
      ],
    },
    {
      title: 'Pipeline Bubble & Latency Math',
      formula: 'f_bubble = (p - 1) / (m + p - 1)\nT_hop    = (|h^(l)| / BW_lan) + t_mTLS_frame\nT_step   = (m + p - 1) · max(t_stage, T_hop)\nSecurity: Gateway signs plan; workers verify SHA-256 + mTLS',
    },
    {
      title: 'Execution Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Waiting for signed plan…', cls: '' }],
    },
  ];
}

export default {
  title: 'Distributed Tensor Pipeline & Bubble Math (P2P-AI-Distributed)',
  camera: { pos: [0, 2.2, 22], target: [0, 1.2, 0], fov: 42 },
  legend: [
    ['violet', 'Go Gateway (signed plan only)'],
    ['accent', 'Verified C++20 Stage Worker'],
    ['green', 'Active stage / activation tensor frame'],
    ['cyan', 'mTLS 1.3 direct data-plane channel'],
    ['amber', 'Token IDs returned Tail -> Head'],
    ['red', 'Worker dropout / cancelled session'],
  ],
  modes: {
    label: 'Parallelism Mode',
    value: 'pipeline',
    options: [
      { id: 'pipeline', label: 'Pipeline Parallelism (PP)' },
      { id: 'hybrid-tp', label: 'Hybrid PP + Tensor Parallel (TP)' },
      { id: 'stage-fail', label: 'Stage Dropout & Fail-Closed Cancel' },
    ],
  },
  params: [
    { id: 'stages', label: 'Pipeline Stages (p)', min: 2, max: 4, step: 1, value: 3 },
    { id: 'microBatches', label: 'Micro-batches (m)', min: 1, max: 8, step: 1, value: 4 },
    { id: 'linkGbps', label: 'LAN Link', min: 1, max: 10, step: 0.5, value: 2.5, unit: 'Gbps' },
  ],
  simulate,
  build,
  draw,
  panel,
};
