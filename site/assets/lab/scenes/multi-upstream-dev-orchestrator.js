/**
 * File: site/assets/lab/scenes/multi-upstream-dev-orchestrator.js
 * Purpose: Structural Visual Lab scene — "Multi-Upstream Nodes & Dev-Orchestrator
 *          Slot Pools" (ADR-039 M0 / M1a / M1b / Part C). Visualizes a single Go
 *          node serving multiple independent upstreams (Main Gateway, Gateway #2,
 *          and a Personal Dev-Orchestrator) under one global executor cap, bounded
 *          per-upstream queues, `main-first` vs `parallel` weighted round-robin,
 *          `reserve_for_main`, standby model-load guard (`AllowLoad`), per-upstream
 *          Ed25519 keys/pins/workdirs, and the Dev-Orchestrator's 117-model + 12-tool
 *          (4-OS) capped slot pools.
 *
 * Inputs:  Validated parameters `{ maxJobs, reserveMain, mainWeight }` and mode
 *          (`'main-first' | 'parallel' | 'standby-load-blocked'`) from `LabPlayer`.
 * Outputs: Deterministic snapshot timeline `{ initial, steps }`, Three.js meshes
 *          under `ctx.root`, projected DOM labels, and state telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; all labels/tables rendered via `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400 / CWE-770: fixed mesh pool built once; simulates global executor
 *     cap, bounded per-upstream queues, and standby model-load guard.
 *   - NIST AC-4 / CWE-359: models per-upstream node keys and isolated work folders.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['main-first', 'parallel', 'standby-load-blocked']);

const POS = {
  mainGw: { x: -11.5, y: 3.6, z: 0, label: 'Main Gateway (PRIVATE)', color: 'accent' },
  gw2: { x: -11.5, y: 0.0, z: 0, label: 'Gateway #2 (TRUSTED)', color: 'violet' },
  devOrch: { x: -11.5, y: -3.6, z: 0, label: 'Dev-Orchestrator (PUBLIC)', color: 'cyan' },
  sched: { x: -3.2, y: 0.0, z: 0, label: 'Node Upstream Scheduler', color: 'amber' },
  exec: { x: 4.0, y: 0.0, z: 0, label: 'Shared Go Executor', color: 'green' },
  pools: { x: 11.4, y: 0.0, z: 0, label: 'Orch Slot Pools (117+12)', color: 'cyan' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: defensive parameter clamping and mode allow-listing (CWE-20).
  const maxJobs = clamp(Math.round(Number(rawParams.maxJobs) || 4), 2, 8);
  const reserveMain = clamp(Math.round(Number(rawParams.reserveMain) ?? 1), 0, maxJobs - 1);
  const mainWeight = clamp(Math.round(Number(rawParams.mainWeight) || 2), 1, 4);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'main-first';

  const totalWeight = mainWeight + 1 + 1;
  const shareMain = Math.ceil((maxJobs * mainWeight) / totalWeight);
  const shareGw2 = Math.ceil((maxJobs * 1) / totalWeight);
  const shareOrch = Math.ceil((maxJobs * 1) / totalWeight);
  const standbyMax = Math.max(0, maxJobs - reserveMain);

  const state = {
    mode,
    maxJobs,
    reserveMain,
    mainWeight,
    shareMain,
    shareGw2,
    shareOrch,
    standbyMax,
    running: { mainGw: 0, gw2: 0, devOrch: 0 },
    queued: { mainGw: 0, gw2: 0, devOrch: 0 },
    mainIdleS: 0,
    standbyActive: false,
    loadRefused: false,
    activeHop: null,
    keyTag: 'separate_node_keys=true (3 Ed25519 IDs)',
    orchSlots: {
      bigNexus: '4/10',
      bigOllama: '2/5',
      medNexus: '12/20',
      medOllama: '6/10',
      smallNexus: '28/40',
      smallOllama: '15/20',
      tools: '9/12 (3×4 OS)',
    },
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.1) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHop = null;
  };

  push(
    'M1b Multi-Upstream Isolation Initialized',
    `One Go node opens 3 independent sessions (Main Gateway, Gateway #2, Dev-Orchestrator). Each uses its own Ed25519 identity key, TLS leaf pin, trust tier, and isolated workdir (<workspace_root>.upstreams/<name>), feeding one executor capped at max_concurrent_jobs=${maxJobs}.`,
    2.4,
  );

  // Step 1: Main gateway sends work
  state.running.mainGw = Math.min(maxJobs, Math.max(1, Math.min(2, maxJobs - 1)));
  state.activeHop = { from: 'mainGw', to: 'sched', color: 'accent', label: 'run_inference (main)' };
  state.log.push({ text: `Main Gateway admitted ${state.running.mainGw}/${maxJobs} slot(s) · key=main`, cls: 'hot' });
  push(
    'Main Gateway Admitted to Shared Executor',
    `Main Gateway jobs enter under key "main". Executor keys for extra upstreams are prefixed "<name>\\x1f<job_id>" so one upstream can never cancel, read, or collide with another upstream's jobs.`,
    2.0,
  );

  if (mode === 'standby-load-blocked') {
    state.queued.gw2 = 1;
    state.loadRefused = true;
    state.activeHop = { from: 'gw2', to: 'sched', color: 'red', label: 'load_model REFUSED (main busy)' };
    state.log.push({ text: 'AllowLoad(gw2) = FALSE while main active -> resource_exhausted', cls: 'bad' });
    push(
      'Model-Load Guard Blocks Standby VRAM Thrash',
      'Gateway #2 requests load_model for a different checkpoint while Main Gateway is active. AllowLoad(gw2) fails closed with resource_exhausted so secondary upstreams cannot evict the main gateway\'s resident model (CWE-400).',
      2.6,
    );
    state.running.mainGw = 0;
    state.mainIdleS = 35;
    state.loadRefused = false;
    state.standbyActive = true;
    state.queued.gw2 = 0;
    state.running.gw2 = Math.min(1, standbyMax);
    state.activeHop = { from: 'sched', to: 'exec', color: 'green', label: 'main_idle_s >= 30s -> AllowLoad OK' };
    state.log.push({ text: `Main idle ${state.mainIdleS}s >= 30s -> gw2 load allowed (${standbyMax} standby cap)`, cls: 'good' });
    push(
      'Main Idle Window Reached -> Standby Load Permitted',
      `Once Main Gateway has sent no jobs for main_idle_s (30 s) and has 0 queued jobs, AllowLoad(gw2) permits the model load while keeping reserve_for_main=${reserveMain} slot(s) free.`,
      2.4,
    );
    return { initial, steps };
  }

  if (mode === 'main-first') {
    state.queued.gw2 = 1;
    state.queued.devOrch = 1;
    state.activeHop = { from: 'devOrch', to: 'sched', color: 'amber', label: 'standby queued (depth<=2)' };
    state.log.push({ text: 'main-first: gw2 + devOrch held in bounded queues (wait <= 20s)', cls: 'warn' });
    push(
      'main-first: Standby Upstreams Wait in Bounded Queues',
      `In main-first mode, Gateway #2 and Dev-Orchestrator report standby:true in heartbeats. Their jobs wait in per-upstream queues (queue_depth<=2, queue_wait_s<=20s) and never preempt running or queued main work.`,
      2.3,
    );

    state.running.mainGw = 0;
    state.mainIdleS = 32;
    state.standbyActive = true;
    state.queued.gw2 = 0;
    state.queued.devOrch = 0;
    state.running.gw2 = Math.min(1, standbyMax);
    state.running.devOrch = Math.max(0, Math.min(1, standbyMax - state.running.gw2));
    state.activeHop = { from: 'sched', to: 'exec', color: 'cyan', label: `standby admitted (<= ${standbyMax} slots)` };
    state.log.push({ text: `Main idle ${state.mainIdleS}s -> standby uses ${state.running.gw2 + state.running.devOrch}/${standbyMax} (${reserveMain} reserved)`, cls: 'good' });
    push(
      'Main Idle -> Standby Runs While Reserving Main Slot',
      `After main_idle_s=30s of quiet from Main Gateway, standby jobs run up to max_concurrent_jobs - reserve_for_main = ${standbyMax} slot(s), leaving ${reserveMain} slot(s) permanently free for instant main arrival.`,
      2.4,
    );
  } else {
    // parallel weighted round-robin
    state.running.mainGw = Math.min(shareMain, maxJobs);
    const rem1 = maxJobs - state.running.mainGw;
    state.running.gw2 = Math.min(shareGw2, rem1);
    const rem2 = rem1 - state.running.gw2;
    state.running.devOrch = Math.min(shareOrch, rem2);
    state.queued.devOrch = state.running.devOrch === 0 ? 1 : 0;
    state.activeHop = { from: 'sched', to: 'exec', color: 'green', label: `WRR shares ${shareMain}/${shareGw2}/${shareOrch}` };
    state.log.push({ text: `parallel WRR (w=${mainWeight}:1:1): running ${state.running.mainGw}/${state.running.gw2}/${state.running.devOrch}`, cls: 'good' });
    push(
      'Parallel Weighted Round-Robin Across All Upstreams',
      `With upstream_mode=parallel (weights ${mainWeight}:1:1), each upstream holds at most ceil(${maxJobs} * w / ${totalWeight}) slots while peers wait: Main <= ${shareMain}, GW#2 <= ${shareGw2}, Dev-Orch <= ${shareOrch}.`,
      2.5,
    );
  }

  // Final step: Dev-Orchestrator slot pool verification
  state.activeHop = { from: 'exec', to: 'pools', color: 'cyan', label: 'Class measured + 30m lease' };
  state.log.push({ text: 'Dev-Orchestrator measured model_info + digest -> granted slot lease', cls: 'good' });
  push(
    'Dev-Orchestrator Measured Slot Pools & 4-OS Tool Caps',
    'Dev-Orchestrator measures each opted-in node via model_info + timed check prompt before granting a 30-min lease in its capped pools: Big (10 Nexus / 5 Ollama), Medium (20/10), Small (40/20), and Tools (12 total: 3 each for Linux, Windows, macOS, Universal).',
    2.6,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Node isolation boundary box
  const nodeBox = ctx.box(12.2, 6.2, 3.0, 'green', { opacity: 0.05, edgeColor: 'green', edgeOpacity: 0.45 });
  nodeBox.position.set(0.4, 0, 0);
  g.add(nodeBox);
  ctx.label('z-node').set('One Go Node Process (ADR-039 M1b)', '1 executor cap · isolated per-upstream keys & workdirs', 'title').at(0.4, 3.8, 0).show();

  const meshes = {};
  for (const [id, p] of Object.entries(POS)) {
    const w = id === 'pools' ? 3.0 : id === 'sched' || id === 'exec' ? 2.5 : 2.3;
    const h = id === 'pools' ? 4.8 : 1.5;
    const m = ctx.box(w, h, 1.5, p.color, { opacity: 0.86 });
    m.position.set(p.x, p.y, p.z);
    g.add(m);
    meshes[id] = m;
  }

  // Static topology lines
  for (const src of ['mainGw', 'gw2', 'devOrch']) {
    g.add(ctx.line([[POS[src].x, POS[src].y, 0], [POS.sched.x, POS.sched.y, 0]], POS[src].color, 0.55));
  }
  g.add(ctx.line([[POS.sched.x, POS.sched.y, 0], [POS.exec.x, POS.exec.y, 0]], 'amber', 0.65));
  g.add(ctx.line([[POS.exec.x, POS.exec.y, 0], [POS.pools.x, POS.pools.y, 0]], 'cyan', 0.55));

  // Fixed pool of 8 executor slot bars inside executor region
  const slotBars = Array.from({ length: 8 }, (_, idx) => {
    const m = ctx.box(0.32, 0.72, 0.72, 'muted', { opacity: 0.35 });
    m.position.set(2.6 + idx * 0.42, -1.75, 0.6);
    g.add(m);
    return m;
  });

  const pkt = ctx.box(0.55, 0.55, 0.55, 'accent', { emissive: 0.65 });
  pkt.visible = false;
  g.add(pkt);

  return { meshes, slotBars, pkt };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const p = POS[id];
    const hit = to.activeHop && (to.activeHop.from === id || to.activeHop.to === id);
    const bad = id === 'sched' && to.loadRefused;
    ctx.paint(m, bad ? 'red' : p.color, { opacity: 0.88, emissive: hit || bad ? 0.42 : 0.1 });

    let sub = '';
    if (id === 'mainGw') sub = `run ${to.running.mainGw} · q ${to.queued.mainGw} · w=${to.mainWeight}`;
    if (id === 'gw2') sub = `run ${to.running.gw2} · q ${to.queued.gw2} · w=1`;
    if (id === 'devOrch') sub = `run ${to.running.devOrch} · q ${to.queued.devOrch} · opt-in`;
    if (id === 'sched') sub = to.loadRefused ? 'AllowLoad REFUSED' : `${to.mode} · idle ${to.mainIdleS}s`;
    if (id === 'exec') sub = `${to.running.mainGw + to.running.gw2 + to.running.devOrch} / ${to.maxJobs} slots active`;
    if (id === 'pools') sub = 'Big 10/5 · Med 20/10 · Sm 40/20';

    ctx.label(`n-${id}`)
      .set(p.label, sub, bad ? 'bad' : hit ? 'hot' : 'plain')
      .at(p.x, p.y + (id === 'pools' ? 2.9 : 1.25), 0.5)
      .show();
  }

  // Paint fixed 8 executor slots: active main (accent), gw2 (violet), devOrch (cyan), reserved (amber), free (muted)
  const rMain = to.running.mainGw;
  const rGw2 = to.running.gw2;
  const rOrch = to.running.devOrch;
  for (let i = 0; i < view.slotBars.length; i += 1) {
    const bar = view.slotBars[i];
    bar.visible = i < to.maxJobs;
    if (!bar.visible) continue;
    let col = 'muted';
    let op = 0.3;
    if (i < rMain) { col = 'accent'; op = 0.92; }
    else if (i < rMain + rGw2) { col = 'violet'; op = 0.92; }
    else if (i < rMain + rGw2 + rOrch) { col = 'cyan'; op = 0.92; }
    else if (to.mode === 'main-first' && i >= to.maxJobs - to.reserveMain) { col = 'amber'; op = 0.72; }
    ctx.paint(bar, col, { opacity: op, emissive: op > 0.8 ? 0.35 : 0.05 });
  }

  if (to.activeHop) {
    const a = POS[to.activeHop.from];
    const b = POS[to.activeHop.to];
    view.pkt.visible = true;
    view.pkt.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + 0.45, 0.7);
    ctx.paint(view.pkt, to.activeHop.color, { emissive: 0.7 });
    ctx.label('pkt')
      .set(to.activeHop.label, '', to.activeHop.color === 'red' ? 'bad' : 'packet')
      .at(view.pkt.position.x, view.pkt.position.y + 0.75, 0.8)
      .show();
  } else {
    view.pkt.visible = false;
    ctx.label('pkt').show(false);
  }
}

function panel(to) {
  const activeTotal = to.running.mainGw + to.running.gw2 + to.running.devOrch;
  return [
    {
      title: 'Shared Executor Cap (CWE-400)',
      meter: {
        total: to.maxJobs,
        parts: [
          { value: to.running.mainGw, cls: 'accent' },
          { value: to.running.gw2, cls: 'violet' },
          { value: to.running.devOrch, cls: 'cyan' },
        ],
        left: `${activeTotal} / ${to.maxJobs} active slots`,
        right: to.mode === 'main-first' ? `reserve_for_main=${to.reserveMain}` : `WRR ${to.shareMain}/${to.shareGw2}/${to.shareOrch}`,
      },
    },
    {
      title: 'Per-Upstream Isolation (M1b)',
      kv: [
        ['upstream_mode', to.mode, 'hot'],
        ['node identities', to.keyTag, 'good'],
        ['standby model load', to.loadRefused ? 'REFUSED (main busy)' : 'guarded by AllowLoad', to.loadRefused ? 'bad' : 'good'],
        ['queue bounds', 'depth <= 2 · wait <= 20 s', 'good'],
        ['Dev-Orch cap', '117 model + 12 tools (3/OS)'],
      ],
    },
    {
      title: 'Slot & Queue Arbitration Math',
      formula: 'Parallel share_i = ceil(max_jobs * w_i / sum(w))\nMain-first cap   = max_jobs - reserve_for_main\nStandby starts  <=> main_queued==0 && idle>=main_idle_s\nExecutor key     = "<upstream>\\x1f<job_id>"',
    },
    {
      title: 'Event Log',
      log: to.log.length ? to.log : [{ text: 'Waiting for upstream job…', cls: '' }],
    },
  ];
}

export default {
  title: 'Multi-Upstream Nodes & Dev-Orchestrator Slot Pools (ADR-039)',
  camera: { pos: [0.2, 2.6, 26.5], target: [0.2, -0.2, 0], fov: 40 },
  legend: [
    ['accent', 'Main Gateway (priority / PRIVATE)'],
    ['violet', 'Secondary Gateway #2'],
    ['cyan', 'Personal Dev-Orchestrator & Slot Pools'],
    ['amber', 'Upstream Scheduler & reserve_for_main'],
    ['green', 'Shared Go Executor (1 global cap)'],
    ['red', 'Standby load_model refused (AllowLoad guard)'],
  ],
  modes: {
    label: 'Arbitration Mode',
    value: 'main-first',
    options: [
      { id: 'main-first', label: 'main-first (default, reserve_for_main)' },
      { id: 'parallel', label: 'parallel (weighted round-robin)' },
      { id: 'standby-load-blocked', label: 'Standby Model-Load Guard (AllowLoad)' },
    ],
  },
  params: [
    { id: 'maxJobs', label: 'max_concurrent_jobs', min: 2, max: 8, step: 1, value: 4, unit: 'slots' },
    { id: 'reserveMain', label: 'reserve_for_main', min: 0, max: 3, step: 1, value: 1, unit: 'slots' },
    { id: 'mainWeight', label: 'main_weight (WRR)', min: 1, max: 4, step: 1, value: 2, unit: 'x' },
  ],
  simulate,
  build,
  draw,
  panel,
};
