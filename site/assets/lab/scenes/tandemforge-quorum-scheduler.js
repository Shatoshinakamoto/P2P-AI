/**
 * File: site/assets/lab/scenes/tandemforge-quorum-scheduler.js
 * Purpose: Structural Visual Lab scene — "KV-Aware VRAM Placement, Trust Tiers
 *          & TandemForge GPU vs CPU Scheduler (`POST /v1/admin/scheduler/explain`)".
 *          Demonstrates how the Go gateway evaluates candidate P2P nodes using
 *          strict trust-tier gates (`private` > `trusted` > `public`), per-device
 *          VRAM + KV headroom checks (never summing VRAM across peers as one pool),
 *          model affinity, queue depth, and measured TandemForge GPU (113.6 tok/s)
 *          vs CPU (9.3 tok/s) throughput.
 *
 * Inputs:  Validated parameters `{ ctxK, gpuQueue }` and mode
 *          (`'gpu-affinity' | 'trust-gate' | 'gpu-busy-cpu'`).
 * Outputs: Pure snapshot timeline, Three.js scheduler/node arena under `ctx.root`,
 *          projected labels, and `/v1/admin/scheduler/explain` scoring table.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters clamped and mode validated against allow-list.
 *   - CWE-400: fixed node count and reusable meshes allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['gpu-affinity', 'trust-gate', 'gpu-busy-cpu']);
const TRUST_RANK = { private: 3, trusted: 2, public: 1 };

const CANDIDATES = [
  { id: 'N1', name: 'GPU-Priv (RX 7900)', trust: 'private', device: 'GPU', vramGb: 20, weightsGb: 7.45, warm: true, tps: 113.6, x: -7.5, y: -2.8, color: 'green' },
  { id: 'N2', name: 'CPU-Priv (Ryzen 24T)', trust: 'private', device: 'CPU', vramGb: 32, weightsGb: 7.77, warm: true, tps: 9.3, x: -2.5, y: -2.8, color: 'amber' },
  { id: 'N3', name: 'GPU-Trusted (RTX 16G)', trust: 'trusted', device: 'GPU', vramGb: 16, weightsGb: 7.45, warm: false, tps: 88.4, x: 2.5, y: -2.8, color: 'cyan' },
  { id: 'N4', name: 'GPU-Public (24G Pool)', trust: 'public', device: 'GPU', vramGb: 24, weightsGb: 7.45, warm: true, tps: 121.0, x: 7.5, y: -2.8, color: 'violet' },
];

const GW_POS = { x: 0, y: 3.6, z: 0 };

function simulate(rawParams, rawMode) {
  // SECURITY: clamp numeric inputs & allow-list mode (CWE-20).
  const ctxK = clamp(Math.round(Number(rawParams.ctxK) || 8), 2, 32);
  const gpuQueue = clamp(Math.round(Number(rawParams.gpuQueue) || 0), 0, 6);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'gpu-affinity';

  const minTrust = mode === 'trust-gate' || mode === 'gpu-busy-cpu' ? 'private' : 'trusted';
  // Approximate KV cache footprint for qwen2.5-coder:7b (~0.18 GiB per 1k tokens)
  const kvGb = ctxK * 0.18;

  const scored = CANDIDATES.map((c) => {
    const q = c.id === 'N1' ? (mode === 'gpu-busy-cpu' ? Math.max(4, gpuQueue) : gpuQueue) : (c.id === 'N3' ? 1 : 0);
    const neededGb = c.weightsGb + kvGb;
    const freeGb = Math.max(0, c.vramGb - (c.warm ? c.weightsGb : 0) - q * 1.4);
    const trustOk = TRUST_RANK[c.trust] >= TRUST_RANK[minTrust];
    const memOk = neededGb <= c.vramGb && (kvGb <= freeGb || !c.warm);
    const overloaded = q >= 4;
    let reason = 'eligible';
    let score = 0;

    if (!trustOk) {
      reason = `trust ${c.trust} < ${minTrust}`;
    } else if (!memOk) {
      reason = `VRAM ${neededGb.toFixed(1)}G > ${c.vramGb}G`;
    } else if (overloaded) {
      reason = `queue ${q}/4 saturated`;
    } else {
      // Weighted scheduler score: affinity + measured TandemForge tok/s + free headroom - queue penalty
      score = Math.round(
        (c.warm ? 35 : 10)
        + Math.min(45, c.tps * 0.38)
        + Math.min(15, freeGb * 0.8)
        - q * 12,
      );
    }
    return {
      ...c,
      queue: q,
      neededGb,
      freeGb,
      eligible: trustOk && memOk && !overloaded,
      reason,
      score,
    };
  });

  const eligible = scored.filter((s) => s.eligible).sort((a, b) => b.score - a.score);
  const winner = eligible[0] || null;

  const state = {
    mode,
    minTrust,
    ctxK,
    kvGb,
    nodes: scored.map((s) => ({ ...s, stage: 'idle' })),
    winnerId: null,
    activeHop: null,
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHop = null;
  };

  push(
    `Placement Request (min_trust=${minTrust} · ${ctxK}k KV ctx)`,
    `POST /v1/admin/scheduler/explain evaluates 4 peers for qwen2.5-coder:7b with ${ctxK}k context (~${kvGb.toFixed(2)} GiB KV cache). Per-device memory is checked independently — peer VRAM is never summed as one pool.`,
    2.4,
  );

  // Step 1: Trust-tier gate
  for (const n of state.nodes) {
    n.stage = TRUST_RANK[n.trust] >= TRUST_RANK[minTrust] ? 'pass-trust' : 'rejected';
  }
  const rejectedTrust = state.nodes.filter((n) => n.stage === 'rejected').map((n) => `${n.id}(${n.trust})`);
  state.log.push({
    text: rejectedTrust.length
      ? `Trust gate (${minTrust}): filtered out ${rejectedTrust.join(', ')}`
      : `Trust gate (${minTrust}): all candidates passed`,
    cls: rejectedTrust.length ? 'warn' : 'good',
  });
  push(
    `Step 1 — Trust-Tier Gate (min_trust = ${minTrust})`,
    rejectedTrust.length
      ? `Nodes below "${minTrust}" trust (${rejectedTrust.join(', ')}) are disqualified immediately even if they advertise faster GPUs or more VRAM. Private prompts never spill to public volunteers.`
      : 'All candidate nodes satisfy the requested minimum trust tier.',
    2.3,
  );

  // Step 2: KV-aware VRAM & queue admission check
  for (const n of state.nodes) {
    if (n.stage === 'rejected') continue;
    n.stage = n.eligible ? 'scored' : 'rejected';
  }
  const memOrQRejects = state.nodes.filter((n) => !n.eligible && TRUST_RANK[n.trust] >= TRUST_RANK[minTrust]);
  state.log.push({
    text: memOrQRejects.length
      ? `Capacity/Queue gate excluded: ${memOrQRejects.map((x) => `${x.id} (${x.reason})`).join('; ')}`
      : 'All trust-eligible nodes have sufficient single-device VRAM + KV headroom',
    cls: memOrQRejects.length ? 'warn' : 'good',
  });
  push(
    'Step 2 — KV-Aware Per-Device VRAM & Queue Admission',
    `Each remaining peer verifies weights + ${kvGb.toFixed(2)} GiB KV cache fits inside its single device and that active queue depth is below its concurrency cap.`,
    2.2,
  );

  // Step 3: Winner selected & TandemForge dispatch
  if (winner) {
    state.winnerId = winner.id;
    for (const n of state.nodes) {
      if (n.id === winner.id) n.stage = 'winner';
    }
    state.activeHop = { toIdx: CANDIDATES.findIndex((c) => c.id === winner.id), color: winner.device === 'GPU' ? 'green' : 'amber', label: `Dispatch -> ${winner.id} (${winner.tps} tok/s)` };
    state.log.push({ text: `Selected ${winner.id} (${winner.name}) · score ${winner.score} · ${winner.tps} tok/s`, cls: 'good' });
    push(
      `Step 3 — Dispatched to ${winner.id} (${winner.device} · ${winner.tps} tok/s)`,
      `${winner.name} wins with score ${winner.score} (warm=${winner.warm}, queue=${winner.queue}, TandemForge measured ${winner.tps} tok/s). ${winner.device === 'CPU' ? 'GPU node was saturated, so the scheduler fell back cleanly to the private CPU node instead of dropping trust.' : 'GPU placement delivers ~12.2× higher decode throughput than CPU.'}`,
      2.5,
    );
  } else {
    state.log.push({ text: 'No eligible peer satisfied trust + KV + queue -> HTTP 503', cls: 'bad' });
    push(
      'Step 3 — No Eligible Node (Fail-Closed 503)',
      'Zero peers satisfy both the trust-tier requirement and single-device KV memory headroom. The scheduler returns HTTP 503 with an explainability trace rather than weakening trust.',
      2.4,
    );
  }

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const gw = ctx.box(3.4, 1.3, 1.5, 'accent', { opacity: 0.9, emissive: 0.2 });
  gw.position.set(GW_POS.x, GW_POS.y, GW_POS.z);
  g.add(gw);
  ctx.label('gw').set('Go Gateway Scheduler', 'POST /v1/admin/scheduler/explain', 'title').at(0, 4.9, 0.3).show();

  const nodeMeshes = [];
  const bars = [];
  for (const c of CANDIDATES) {
    const m = ctx.box(2.3, 1.5, 1.5, c.color, { opacity: 0.85 });
    m.position.set(c.x, c.y, 0);
    g.add(m);
    nodeMeshes.push(m);

    // Score bar pedestal next to each node
    const bar = ctx.box(0.45, 1.0, 0.45, 'green', { opacity: 0.85 });
    bar.position.set(c.x + 1.55, c.y - 0.3, 0);
    g.add(bar);
    bars.push(bar);

    g.add(ctx.line([[GW_POS.x, GW_POS.y, 0], [c.x, c.y, 0]], 'border-strong', 0.4));
  }

  const pkt = ctx.box(0.55, 0.55, 0.55, 'green', { emissive: 0.7 });
  pkt.visible = false;
  g.add(pkt);

  return { gw, nodeMeshes, bars, pkt };
}

function draw(view, _from, to, k, ctx) {
  to.nodes.forEach((n, idx) => {
    const m = view.nodeMeshes[idx];
    const bar = view.bars[idx];
    const col = n.stage === 'rejected' ? 'red'
      : n.stage === 'winner' ? 'green'
        : n.stage === 'scored' ? n.color
          : 'muted';
    ctx.paint(m, col, {
      opacity: n.stage === 'rejected' ? 0.32 : 0.92,
      emissive: n.stage === 'winner' ? 0.5 : n.stage === 'rejected' ? 0.2 : 0.1,
    });

    const h = n.eligible ? Math.max(0.25, (n.score / 100) * 3.0) : 0.15;
    bar.scale.set(1, h, 1);
    bar.position.y = CANDIDATES[idx].y - 0.75 + h * 0.5;
    ctx.paint(bar, n.stage === 'winner' ? 'green' : n.eligible ? 'cyan' : 'red', { opacity: n.eligible ? 0.85 : 0.25 });

    const sub = n.stage === 'rejected'
      ? `REJECT: ${n.reason}`
      : n.stage === 'winner'
        ? `WINNER · score ${n.score} · ${n.tps} tok/s`
        : `${n.trust} · ${n.vramGb}G · ${n.tps} tok/s`;
    ctx.label(`c-${idx}`)
      .set(`${n.id} · ${n.name}`, sub, n.stage === 'rejected' ? 'bad' : n.stage === 'winner' ? 'good' : 'plain')
      .at(CANDIDATES[idx].x, CANDIDATES[idx].y + 1.45, 0.5)
      .show();
  });

  if (to.activeHop) {
    const target = CANDIDATES[to.activeHop.toIdx];
    view.pkt.visible = true;
    view.pkt.position.set(lerp(GW_POS.x, target.x, k), lerp(GW_POS.y, target.y, k), 0.6);
    ctx.paint(view.pkt, to.activeHop.color, { emissive: 0.75 });
    ctx.label('dispatch')
      .set(to.activeHop.label, '', 'packet')
      .at(view.pkt.position.x, view.pkt.position.y + 0.75, 0.7)
      .show();
  } else {
    view.pkt.visible = false;
    ctx.label('dispatch').show(false);
  }
}

function panel(to) {
  return [
    {
      title: 'Scheduler Explainability (/v1/admin/scheduler/explain)',
      kv: [
        ['required trust tier', to.minTrust, 'hot'],
        ['KV cache estimate', `${to.kvGb.toFixed(2)} GiB (${to.ctxK}k ctx)`],
        ['selected node', to.winnerId || 'NONE (503 fail-closed)', to.winnerId ? 'good' : 'bad'],
        ['TandemForge GPU / CPU', '113.6 tok/s vs 9.3 tok/s (12.2×)'],
      ],
    },
    {
      title: 'Candidate Evaluation Table',
      table: {
        head: ['Node', 'Trust', 'Q', 'Score / Decision'],
        rows: to.nodes.map((n) => ({
          cells: [
            `${n.id} ${n.device}`,
            n.trust,
            `${n.queue}/4`,
            n.eligible ? `${n.score} (${n.tps} t/s)` : n.reason,
          ],
          cls: n.id === to.winnerId ? 'good' : !n.eligible ? 'bad' : '',
        })),
      },
    },
    {
      title: 'Placement Formula',
      formula: 'Eligible ⇔ trust(n) ≥ min_trust\n         ∧ weights + KV(ctx) ≤ device_VRAM(n)\n         ∧ queue(n) < max_concurrency(n)\nScore(n) = 35·warm + 0.38·tps + 0.8·free_G - 12·queue',
    },
    {
      title: 'Decision Log',
      log: to.log.length ? to.log : [{ text: 'Ready to evaluate candidates…', cls: '' }],
    },
  ];
}

export default {
  title: 'KV-Aware VRAM Placement & TandemForge Trust Scheduler',
  camera: { pos: [0, 1.5, 24], target: [0, 0.3, 0], fov: 42 },
  legend: [
    ['accent', 'Go Gateway Scheduler'],
    ['green', 'Private GPU / Selected Winner'],
    ['amber', 'Private CPU Fallback (9.3 tok/s)'],
    ['cyan', 'Trusted GPU Candidate'],
    ['violet', 'Public Volunteer GPU'],
    ['red', 'Disqualified (Trust / VRAM / Queue)'],
  ],
  modes: {
    label: 'Scheduling Scenario',
    value: 'gpu-affinity',
    options: [
      { id: 'gpu-affinity', label: 'KV-Warm GPU Affinity (113.6 tok/s)' },
      { id: 'trust-gate', label: 'Private Trust Gate Blocks Public GPU' },
      { id: 'gpu-busy-cpu', label: 'GPU Saturated -> Private CPU Fallback' },
    ],
  },
  params: [
    { id: 'ctxK', label: 'KV Context Window', min: 2, max: 32, step: 2, value: 8, unit: 'k tok' },
    { id: 'gpuQueue', label: 'N1 GPU Queue Depth', min: 0, max: 6, step: 1, value: 0, unit: 'jobs' },
  ],
  simulate,
  build,
  draw,
  panel,
};
