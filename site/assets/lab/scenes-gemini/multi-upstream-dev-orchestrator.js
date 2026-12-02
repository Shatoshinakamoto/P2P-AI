/**
 * File: site/assets/lab/scenes-gemini/multi-upstream-dev-orchestrator.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Multi-Upstream Weighted
 *          Round-Robin, Bounded Queue Expiry & Dev-Orchestrator Slot Matrix"
 *          (ADR-039). Animates live job packets converging along curved 3D
 *          conduits into an octagonal Go Node Scheduler, enforces `ceil(C*w/W)`
 *          slot bounds, `queue_wait_s` expiry (`resource_exhausted`), `AllowLoad`
 *          model-eviction protection, and the Dev-Orchestrator's 117-model +
 *          12-tool (4-OS) + 50% Nexus swarm-entry slot matrix.
 *
 * Inputs:  Validated parameters `{ maxJobs, mainIdleS, weightRatio }` and mode
 *          (`'main-first' | 'parallel-wrr' | 'slot-overflow'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline, pre-allocated Three.js geometries/tubes under
 *          `ctx.root`, projected labels, and quantitative scheduling telemetry.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; text rendered through `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400 / CWE-770: fixed packet/slot pools built once in `build()`;
 *     zero GPU allocations inside `draw()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['main-first', 'parallel-wrr', 'slot-overflow']);

const UPSTREAMS = [
  { id: 'main', label: 'Main Gateway', x: -11.5, y: 3.4, z: 1.6, color: 'accent' },
  { id: 'gw2', label: 'Gateway #2', x: -11.5, y: 0.2, z: -1.6, color: 'violet' },
  { id: 'orch', label: 'Dev-Orchestrator', x: -11.5, y: -3.2, z: 1.4, color: 'cyan' },
];
const SCHED_POS = new THREE.Vector3(-2.6, 0.2, 0);
const EXEC_POS = new THREE.Vector3(4.2, 0.2, 0);
const MATRIX_POS = new THREE.Vector3(11.0, 0.2, 0);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp all numeric controls and allow-list mode (CWE-20).
  const maxJobs = clamp(Math.round(Number(rawParams.maxJobs) || 4), 2, 8);
  const mainIdleS = clamp(Math.round(Number(rawParams.mainIdleS) || 30), 10, 60);
  const weightRatio = clamp(Math.round(Number(rawParams.weightRatio) || 2), 1, 4);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'main-first';

  const reserve = Math.min(1, maxJobs - 1);
  const totalW = weightRatio + 2;
  const shareMain = Math.ceil((maxJobs * weightRatio) / totalW);
  const sharePeer = Math.ceil((maxJobs * 1) / totalW);
  const standbyCap = Math.max(0, maxJobs - reserve);

  const state = {
    mode,
    maxJobs,
    mainIdleS,
    weightRatio,
    reserve,
    shareMain,
    sharePeer,
    standbyCap,
    queueDepthCap: 2,
    queueWaitCap: 20,
    idleClock: 0,
    activeMain: 0,
    activeGw2: 0,
    activeOrch: 0,
    queuedTotal: 0,
    refusedCount: 0,
    swarmEntries: 18,
    swarmCap: 35, // half of 70 Nexus slots (5+10+20)
    phase: 'init', // init | main | queued | burst | overflow | settled
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
  };

  push(
    '3D Multi-Upstream Packet Conduit Armed',
    `3 independent upstream sessions share one Go executor (C=${maxJobs}). Separate Ed25519 keys, TLS leaf pins, and <workspace_root>.upstreams/<name> isolation directories are active.`,
    2.2,
  );

  // Step 1: Main traffic stream
  state.phase = 'main';
  state.activeMain = Math.min(2, maxJobs);
  state.log.push({ text: `[main] ${state.activeMain}/${maxJobs} active · heartbeat standby=false`, cls: 'hot' });
  push(
    'Main Gateway Packets Enter Shared Executor',
    `Main Gateway occupies ${state.activeMain} slot(s). Heartbeats to Gateway #2 and Dev-Orchestrator advertise honest available_slots and standby flags so remote schedulers avoid over-dispatching.`,
    2.0,
  );

  if (mode === 'slot-overflow') {
    state.phase = 'overflow';
    state.activeMain = maxJobs;
    state.queuedTotal = 4; // 2 per extra upstream
    state.refusedCount = 3;
    state.log.push({ text: 'Queue full (depth=2) & wait > 20s -> instant resource_exhausted', cls: 'bad' });
    push(
      'Queue Saturation -> Instant Fail-Fast (resource_exhausted)',
      `All ${maxJobs} slots and per-upstream queues (depth=2) are full. Extra arrivals fail immediately with resource_exhausted (0 running jobs preempted) so upstreams reroute to standby peers instead of stalling.`,
      2.5,
    );
    state.phase = 'settled';
    state.activeMain = Math.max(1, maxJobs - 1);
    state.queuedTotal = 1;
    state.log.push({ text: 'Dev-Orchestrator promoted standby node into freed lease slot', cls: 'good' });
    push(
      'Dev-Orchestrator Standby List & 30-Min Lease Promotion',
      'On the Dev-Orchestrator, main-first secondary nodes sit on a separate standby list without consuming active slot caps until promoted when an active lease expires (30 min idle or 2 min silent heartbeat).',
      2.3,
    );
    return { initial, steps };
  }

  if (mode === 'main-first') {
    state.phase = 'queued';
    state.queuedTotal = 2;
    state.idleClock = Math.round(mainIdleS * 0.4);
    state.log.push({ text: `idle=${state.idleClock}s < ${mainIdleS}s -> standby queued; AllowLoad=false`, cls: 'warn' });
    push(
      `Standby Held Until main_idle_s (${mainIdleS}s) Elapses`,
      `Secondary packets wait in bounded queues while idle=${state.idleClock}s < ${mainIdleS}s. Standby model loads are refused (AllowLoad=false) so Ollama/NEXUS never swaps out the main gateway's model.`,
      2.2,
    );

    state.phase = 'burst';
    state.activeMain = 0;
    state.idleClock = mainIdleS + 2;
    state.queuedTotal = 0;
    state.activeGw2 = Math.min(1, standbyCap);
    state.activeOrch = Math.max(0, Math.min(standbyCap - state.activeGw2, 2));
    state.log.push({ text: `idle=${state.idleClock}s >= ${mainIdleS}s -> standby runs ${state.activeGw2 + state.activeOrch}/${standbyCap} (${reserve} reserved)`, cls: 'good' });
    push(
      'Idle Threshold Met -> Standby Executes Under Reserve Guard',
      `Main Gateway stayed quiet for ${state.idleClock}s. Secondary upstreams use up to C - reserve_for_main = ${standbyCap} slot(s) while ${reserve} slot remains immediately available for Main Gateway.`,
      2.4,
    );
  } else {
    // parallel-wrr
    state.phase = 'burst';
    state.activeMain = Math.min(shareMain, maxJobs);
    const left = maxJobs - state.activeMain;
    state.activeGw2 = Math.min(sharePeer, left);
    state.activeOrch = Math.min(sharePeer, Math.max(0, left - state.activeGw2));
    state.log.push({ text: `Parallel WRR (${weightRatio}:1:1): active ${state.activeMain} / ${state.activeGw2} / ${state.activeOrch}`, cls: 'good' });
    push(
      'Parallel Weighted Round-Robin Slot Sharing',
      `All 3 upstreams drain simultaneously. Weighted caps ceil(${maxJobs} * w / ${totalW}) keep Main <= ${shareMain} and each peer <= ${sharePeer} whenever another upstream has queued work.`,
      2.4,
    );
  }

  state.phase = 'settled';
  state.log.push({ text: `Orch pools: 117 model slots (<=35 swarm entries) + 12 tools (3 per OS)`, cls: 'good' });
  push(
    'Dev-Orchestrator Pool Matrix & Swarm Entry 50% Rule',
    'The Dev-Orchestrator enforces hard upper caps: 10+5 Big, 20+10 Medium, 40+20 Small (at most 50% Nexus slots = 35 held by swarm entry nodes, 1 slot per swarm) plus 12 Tools places (3 each: Linux, Windows, macOS, Universal).',
    2.4,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const upMeshes = [];
  const upCurves = [];
  for (const u of UPSTREAMS) {
    const pos = new THREE.Vector3(u.x, u.y, u.z);
    const m = ctx.box(2.1, 1.35, 1.35, u.color, { opacity: 0.88, emissive: 0.16 });
    m.position.copy(pos);
    g.add(m);
    upMeshes.push(m);

    const mid = new THREE.Vector3((u.x + SCHED_POS.x) * 0.5, u.y * 0.55, u.z * 0.6);
    const curve = new THREE.CatmullRomCurve3([pos, mid, SCHED_POS]);
    upCurves.push(curve);
    const tube = new THREE.Mesh(
      new THREE.TubeGeometry(curve, 36, 0.065, 8, false),
      ctx.mat(u.color, { opacity: 0.45, emissive: 0.2 }),
    );
    g.add(tube);
  }

  // Octagonal Go Node Scheduler core + rotating halo
  const schedMesh = new THREE.Mesh(
    new THREE.OctahedronGeometry(1.35, 0),
    ctx.mat('amber', { opacity: 0.9, emissive: 0.3 }),
  );
  schedMesh.position.copy(SCHED_POS);
  g.add(schedMesh);

  const schedRing = new THREE.Mesh(
    new THREE.TorusGeometry(1.85, 0.06, 8, 28),
    ctx.mat('amber', { opacity: 0.45 }),
  );
  schedRing.rotation.x = Math.PI / 2;
  schedRing.position.copy(SCHED_POS);
  g.add(schedRing);

  // Shared Executor cylinder
  const execMesh = new THREE.Mesh(
    new THREE.CylinderGeometry(1.25, 1.25, 2.2, 16),
    ctx.mat('green', { opacity: 0.88, emissive: 0.2 }),
  );
  execMesh.position.copy(EXEC_POS);
  g.add(execMesh);

  const schedToExec = new THREE.CatmullRomCurve3([
    SCHED_POS,
    new THREE.Vector3(0.8, 1.2, 0.6),
    EXEC_POS,
  ]);
  g.add(new THREE.Mesh(
    new THREE.TubeGeometry(schedToExec, 28, 0.08, 8, false),
    ctx.mat('green', { opacity: 0.45 }),
  ));

  // Dev-Orchestrator 4-tier slot matrix (Big/Med/Small/Tools stacked blocks)
  const matrixTiers = [
    { label: 'Big (10N/5O)', y: 2.4, color: 'violet' },
    { label: 'Med (20N/10O)', y: 0.9, color: 'cyan' },
    { label: 'Small (40N/20O)', y: -0.6, color: 'accent' },
    { label: 'Tools (3×4 OS)', y: -2.1, color: 'green' },
  ].map((t) => {
    const b = ctx.box(2.7, 0.95, 1.6, t.color, { opacity: 0.82 });
    b.position.set(MATRIX_POS.x, t.y, 0);
    g.add(b);
    return { ...t, mesh: b };
  });

  const execToMatrix = new THREE.CatmullRomCurve3([
    EXEC_POS,
    new THREE.Vector3(7.6, 1.0, -0.5),
    MATRIX_POS,
  ]);
  g.add(new THREE.Mesh(
    new THREE.TubeGeometry(execToMatrix, 28, 0.06, 8, false),
    ctx.mat('cyan', { opacity: 0.4 }),
  ));

  // Pre-allocated orb pools (zero allocations in draw())
  const upOrbs = UPSTREAMS.map((u) => Array.from({ length: 3 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat(u.color, { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  }));
  const execOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.26, 10, 8), ctx.mat('green', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { upMeshes, upCurves, schedMesh, schedRing, execMesh, schedToExec, execToMatrix, matrixTiers, upOrbs, execOrbs };
}

function draw(view, _from, to, k, ctx) {
  view.schedMesh.rotation.y = k * Math.PI * 1.5;
  view.schedRing.rotation.z = -k * Math.PI * 1.2;

  const counts = [to.activeMain, to.activeGw2, to.activeOrch];
  for (let i = 0; i < UPSTREAMS.length; i += 1) {
    const u = UPSTREAMS[i];
    const active = counts[i] > 0;
    ctx.paint(view.upMeshes[i], u.color, { opacity: active ? 0.94 : 0.55, emissive: active ? 0.42 : 0.1 });
    ctx.label(`up-${u.id}`)
      .set(u.label, `active ${counts[i]} · pin OK`, active ? 'hot' : 'plain')
      .at(u.x, u.y + 1.25, u.z)
      .show();

    for (let j = 0; j < view.upOrbs[i].length; j += 1) {
      const o = view.upOrbs[i][j];
      const show = active || (to.phase === 'queued' && i > 0) || (to.phase === 'overflow');
      o.visible = show;
      if (!show) continue;
      const uT = (k + j / 3) % 1;
      o.position.copy(view.upCurves[i].getPoint(to.phase === 'overflow' && i > 0 ? Math.min(0.6, uT) : uT));
      ctx.paint(o, to.phase === 'overflow' && i > 0 ? 'red' : u.color, { emissive: 0.8 });
    }
  }

  const totalRun = to.activeMain + to.activeGw2 + to.activeOrch;
  ctx.paint(view.schedMesh, to.phase === 'overflow' ? 'red' : 'amber', { emissive: 0.45 });
  ctx.label('sched')
    .set('Upstream Scheduler', `${to.mode} · q=${to.queuedTotal}`, to.phase === 'overflow' ? 'bad' : 'hot')
    .at(SCHED_POS.x, SCHED_POS.y + 2.05, 0)
    .show();

  ctx.paint(view.execMesh, 'green', { opacity: 0.9, emissive: totalRun > 0 ? 0.35 : 0.1 });
  ctx.label('exec')
    .set('Shared Executor', `${totalRun}/${to.maxJobs} slots`, 'good')
    .at(EXEC_POS.x, EXEC_POS.y + 1.9, 0)
    .show();

  for (let i = 0; i < view.matrixTiers.length; i += 1) {
    const t = view.matrixTiers[i];
    ctx.paint(t.mesh, t.color, { opacity: to.phase === 'settled' ? 0.94 : 0.6, emissive: to.phase === 'settled' ? 0.35 : 0.08 });
    ctx.label(`tier-${i}`).set(t.label, '', to.phase === 'settled' ? 'hot' : 'plain').at(MATRIX_POS.x, t.y + 0.72, 0.9).show();
  }

  for (let i = 0; i < view.execOrbs.length; i += 1) {
    const o = view.execOrbs[i];
    const show = totalRun > 0;
    o.visible = show;
    if (!show) continue;
    const curve = i % 2 === 0 ? view.schedToExec : view.execToMatrix;
    o.position.copy(curve.getPoint((k + i * 0.25) % 1));
    ctx.paint(o, i % 2 === 0 ? 'green' : 'cyan', { emissive: 0.8 });
  }
}

function panel(to) {
  const totalRun = to.activeMain + to.activeGw2 + to.activeOrch;
  return [
    {
      title: 'Global Executor Utilization',
      meter: {
        total: to.maxJobs,
        parts: [
          { value: to.activeMain, cls: 'accent' },
          { value: to.activeGw2, cls: 'violet' },
          { value: to.activeOrch, cls: 'cyan' },
        ],
        left: `${totalRun} / ${to.maxJobs} slots`,
        right: to.refusedCount ? `${to.refusedCount} refused (503/exhausted)` : `queued ${to.queuedTotal}`,
      },
    },
    {
      kv: [
        ['mode', to.mode, 'hot'],
        ['WRR share (Main / Peer)', `${to.shareMain} / ${to.sharePeer} slots (w=${to.weightRatio}:1:1)`],
        ['main_idle_s clock', `${to.idleClock}s / ${to.mainIdleS}s`, to.idleClock >= to.mainIdleS ? 'good' : 'warn'],
        ['standby slot ceiling', `${to.standbyCap} (reserve=${to.reserve})`],
        ['Nexus swarm entries', `${to.swarmEntries} / ${to.swarmCap} (50% cap)`, 'good'],
        ['Tools 4-OS cap', '12 total (3 Linux/Win/Mac/Univ)'],
      ],
    },
    {
      title: 'ADR-039 Slot & Queue Math',
      formula: 'WRR_cap(i)  = ceil(C * w_i / sum(w))\nStandby_max = max(0, C - reserve_for_main)\nSwarm_cap   = floor(0.5 * Nexus_pool_cap)\nFail-fast:  q_len >= depth || wait > 20s => resource_exhausted',
    },
    {
      title: 'Packet Telemetry Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Conduits armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Packet Simulation — Multi-Upstream & Dev-Orchestrator',
  camera: { pos: [0.0, 5.8, 25.0], target: [0.0, 0.0, 0], fov: 42 },
  legend: [
    ['accent', 'Main Gateway conduit'],
    ['violet', 'Secondary Gateway #2 conduit'],
    ['cyan', 'Dev-Orchestrator & Slot Pool Matrix'],
    ['amber', 'Go Node Upstream Scheduler'],
    ['green', 'Shared Go Executor (global cap)'],
    ['red', 'Queue saturation / resource_exhausted'],
  ],
  modes: {
    label: 'Scheduling Scenario',
    value: 'main-first',
    options: [
      { id: 'main-first', label: 'main-first + reserve_for_main' },
      { id: 'parallel-wrr', label: 'parallel Weighted Round-Robin' },
      { id: 'slot-overflow', label: 'Queue Full -> Fail-Fast + Standby Promotion' },
    ],
  },
  params: [
    { id: 'maxJobs', label: 'Executor Cap C', min: 2, max: 8, step: 1, value: 4, unit: 'slots' },
    { id: 'mainIdleS', label: 'main_idle_s', min: 10, max: 60, step: 5, value: 30, unit: 's' },
    { id: 'weightRatio', label: 'Main Weight', min: 1, max: 4, step: 1, value: 2, unit: 'x' },
  ],
  simulate,
  build,
  draw,
  panel,
};
