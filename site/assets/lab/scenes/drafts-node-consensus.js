/**
 * File: site/assets/lab/scenes/drafts-node-consensus.js
 * Purpose: Structural Visual Lab scene — "Draft Lines Copy Sync & Multi-Upstream
 *          Node Consensus (ADR-035 U1–U4 & ADR-039 M1b)". Shows how P2P-AI
 *          synchronizes `universal`, `linux`, and `windows` workspace copies
 *          through signed content-addressed gateway draft lines (`/drafts/{id}/commit`,
 *          `/promote`) without shared writable host directories, and how a single
 *          multi-upstream node (ADR-039 M1b) serves Gateway A (Main) and Gateway B
 *          (Secondary) with strictly isolated session sandboxes.
 *
 * Inputs:  Validated parameters `{ conflict, approvePromote }` and mode
 *          (`'universal-first' | 'multi-upstream-main' | 'multi-upstream-parallel'`).
 * Outputs: Pure snapshot timeline, Three.js draft/upstream layout under `ctx.root`,
 *          projected labels, and draft manifest/session side panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters clamped and mode allow-listed.
 *   - CWE-400: bounded steps and reusable mesh pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['universal-first', 'multi-upstream-main', 'multi-upstream-parallel']);

const NODES = {
  gwA: { x: -8.5, y: 4.0, z: 0, label: 'Gateway A (Main)', color: 'violet' },
  gwB: { x: 8.5, y: 4.0, z: 0, label: 'Gateway B (Secondary)', color: 'cyan' },
  draft: { x: 0, y: 1.5, z: 0, label: 'Signed Draft Store', color: 'amber' },
  univ: { x: -8.5, y: -3.2, z: 0, label: 'Universal Copy (U1)', color: 'accent' },
  linux: { x: 0, y: -3.2, z: 0, label: 'Linux Copy (U2)', color: 'green' },
  win: { x: 8.5, y: -3.2, z: 0, label: 'Windows Copy (U3)', color: 'orange' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user parameters & allow-list mode (CWE-20).
  const conflict = Boolean(Number(rawParams.conflict ?? 0));
  const approvePromote = Boolean(Number(rawParams.approvePromote ?? 1));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'universal-first';

  const state = {
    mode,
    conflict,
    approvePromote,
    mainVersion: 'v12 (sha:a41c)',
    draftRev: 'draft-00 (base v12)',
    gwBState: mode === 'universal-first' ? 'standby' : mode === 'multi-upstream-main' ? 'queued (main-first)' : 'isolated parallel slot',
    copies: {
      univ: 'v12',
      linux: 'v12',
      win: 'v12',
    },
    promoted: false,
    flows: [],
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.1) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.flows = [];
  };

  push(
    'ADR-035 Draft Line & ADR-039 Multi-Upstream Baseline',
    'Each OS target holds an isolated workspace copy (no shared writable folder). Changes move through content-addressed signed draft manifests on the gateway, while ADR-039 lets nodes serve multiple gateways with strict session isolation.',
    2.5,
  );

  // Step 1: Edit in Universal copy (U1)
  state.copies.univ = 'draft-01 (edited)';
  state.draftRev = 'draft-01 (sha:7e2b)';
  state.flows = [{ from: 'univ', to: 'draft', color: 'accent', label: 'POST /drafts/{id}/commit' }];
  state.log.push({ text: 'U1: Universal sandbox committed delta sha:7e2b to draft line', cls: 'hot' });
  push(
    'U1: Universal Copy Edits & Commits Signed Draft',
    'The agent edits files inside the throw-away Universal sandbox (LSP + git-without-hooks) and commits a content-addressed manifest delta to the gateway draft line. Project main v12 stays untouched.',
    2.2,
  );

  // Step 2: Multi-upstream scheduling step (ADR-039 M1b)
  if (mode !== 'universal-first') {
    const isMainFirst = mode === 'multi-upstream-main';
    state.gwBState = isMainFirst ? 'yielded to Main (ADR-039 O3)' : 'active in isolated tenant dir';
    state.flows = isMainFirst
      ? [
          { from: 'gwA', to: 'linux', color: 'violet', label: 'Main Priority Slot' },
          { from: 'gwB', to: 'win', color: 'amber', label: 'Deferred until Main idle' },
        ]
      : [
          { from: 'gwA', to: 'linux', color: 'violet', label: 'Tenant A Session' },
          { from: 'gwB', to: 'win', color: 'cyan', label: 'Tenant B Session (Isolated)' },
        ];
    state.log.push({
      text: isMainFirst
        ? 'ADR-039 M1b: Node prioritizes Gateway A (Main); Gateway B waits on standby'
        : 'ADR-039 M1b: Node serves Gateway A & B in parallel with separate Ed25519 keys & sandboxes',
      cls: isMainFirst ? 'warn' : 'good',
    });
    push(
      isMainFirst ? 'ADR-039 M1b: Main-First Multi-Upstream Priority' : 'ADR-039 M1b: Parallel Multi-Upstream Isolation',
      isMainFirst
        ? 'Under default main-first policy, the node allocates compute/tool slots to Gateway A (Main) first and only leases spare slots to Gateway B when Main has no waiting jobs.'
        : 'Under parallel multi-upstream mode, the node maintains distinct Ed25519 trust anchors, separate tmpfs workspace roots, and independent quota buckets so Gateway A and Gateway B can never observe each other.',
      2.5,
    );
  }

  // Step 3: Materialize signed draft onto Linux & Windows copies (U2/U3)
  state.copies.linux = 'draft-01 (building)';
  state.copies.win = 'draft-01 (testing)';
  state.flows = [
    { from: 'draft', to: 'linux', color: 'green', label: 'Materialize sha:7e2b' },
    { from: 'draft', to: 'win', color: 'orange', label: 'Materialize sha:7e2b' },
  ];
  state.log.push({ text: 'U2/U3: Linux & Windows copies verified SHA-256 blobs & ran OS tests', cls: 'good' });
  push(
    'U2–U3: Per-OS Copies Verify & Test Draft Manifest',
    'Linux and Windows sandbox nodes fetch only the changed content-addressed blobs using scoped single-use fetch grants, verify every SHA-256 digest, and run native OS build/test toolkits.',
    2.3,
  );

  // Step 4: Optimistic concurrency / conflict check + human promote gate (U4)
  if (conflict) {
    state.flows = [{ from: 'draft', to: 'gwA', color: 'red', label: '409 Conflict (base != v13)' }];
    state.log.push({ text: 'U4: Main advanced to v13 -> conflict detected, commit aborted (0 partial writes)', cls: 'bad' });
    push(
      'U4: Optimistic Concurrency Rejects Stale Promote',
      'Project main moved from v12 to v13 while the draft ran. Because draft promotion checks optimistic base version + per-path digests atomically, Gateway A returns HTTP 409 Conflict and commits nothing.',
      2.5,
    );
  } else if (!approvePromote) {
    state.flows = [{ from: 'gwA', to: 'draft', color: 'amber', label: 'Awaiting Human Promote' }];
    state.log.push({ text: 'U4: Draft verified on all OSes; main v12 unchanged until approved', cls: 'warn' });
    push(
      'U4: Promote Gate Held for Explicit Operator Approval',
      'Per ADR-035, automated stages can edit and verify draft lines freely, but only an explicitly approved POST /drafts/{id}/promote advances the project\'s main version.',
      2.4,
    );
  } else {
    state.promoted = true;
    state.mainVersion = 'v13 (sha:7e2b)';
    state.copies.univ = 'v13';
    state.copies.linux = 'v13';
    state.copies.win = 'v13';
    state.flows = [{ from: 'draft', to: 'gwA', color: 'green', label: 'POST /promote -> main v13' }];
    state.log.push({ text: 'U4: Approved promote committed atomic manifest v13 to project main', cls: 'good' });
    push(
      'U4: Approved Promote Advances Main Atomically',
      'An authorized editor approves POST /v1/projects/{id}/drafts/{draft_id}/promote. The gateway atomically updates project main to v13 with verified SHA-256 digests and cleans up throw-away draft artifacts.',
      2.5,
    );
  }

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const meshes = {};
  for (const [id, n] of Object.entries(NODES)) {
    const m = ctx.box(id === 'draft' ? 2.8 : 2.3, 1.4, 1.5, n.color, { opacity: 0.88 });
    m.position.set(n.x, n.y, n.z);
    g.add(m);
    meshes[id] = m;
  }

  // Topology links
  g.add(ctx.line([[NODES.gwA.x, NODES.gwA.y, 0], [NODES.draft.x, NODES.draft.y, 0]], 'violet', 0.55));
  g.add(ctx.line([[NODES.gwB.x, NODES.gwB.y, 0], [NODES.win.x, NODES.win.y, 0]], 'cyan', 0.35));
  for (const k of ['univ', 'linux', 'win']) {
    g.add(ctx.line([[NODES.draft.x, NODES.draft.y, 0], [NODES[k].x, NODES[k].y, 0]], 'amber', 0.5));
  }

  const pkts = [];
  for (let i = 0; i < 4; i += 1) {
    const pk = ctx.box(0.5, 0.5, 0.5, 'green', { emissive: 0.65 });
    pk.visible = false;
    g.add(pk);
    pkts.push(pk);
  }
  return { meshes, pkts };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const n = NODES[id];
    const dimGwB = id === 'gwB' && to.mode === 'universal-first';
    ctx.paint(m, n.color, {
      opacity: dimGwB ? 0.3 : 0.9,
      emissive: (id === 'gwA' && to.promoted) ? 0.45 : dimGwB ? 0.02 : 0.14,
    });
    let sub = '';
    if (id === 'gwA') sub = `main: ${to.mainVersion}`;
    if (id === 'gwB') sub = to.gwBState;
    if (id === 'draft') sub = to.draftRev;
    if (id === 'univ') sub = to.copies.univ;
    if (id === 'linux') sub = to.copies.linux;
    if (id === 'win') sub = to.copies.win;
    ctx.label(`n-${id}`)
      .set(n.label, sub, id === 'gwA' && to.promoted ? 'good' : 'plain')
      .at(n.x, n.y + 1.25, 0.5)
      .show();
  }

  for (let i = 0; i < view.pkts.length; i += 1) {
    const pk = view.pkts[i];
    const fl = to.flows[i];
    if (!fl) {
      pk.visible = false;
      ctx.label(`fl-${i}`).show(false);
      continue;
    }
    const a = NODES[fl.from];
    const b = NODES[fl.to];
    pk.visible = true;
    pk.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + Math.sin(k * Math.PI) * 0.6, 0.6);
    ctx.paint(pk, fl.color, { emissive: 0.7 });
    ctx.label(`fl-${i}`)
      .set(fl.label, '', fl.color === 'red' ? 'bad' : 'packet')
      .at(pk.position.x, pk.position.y + 0.7, 0.65)
      .show();
  }
}

function panel(to) {
  return [
    {
      title: 'Draft Consensus & Isolation',
      kv: [
        ['project main', to.mainVersion, to.promoted ? 'good' : ''],
        ['active draft', to.draftRev, 'hot'],
        ['Gateway B policy', to.gwBState],
        ['shared writable dir', 'NONE (content-addressed sync)', 'good'],
        ['promote status', to.promoted ? 'PROMOTED atomically' : to.conflict ? '409 CONFLICT (0 writes)' : 'held at approval gate', to.promoted ? 'good' : to.conflict ? 'bad' : 'warn'],
      ],
    },
    {
      title: 'Workspace Copy Versions',
      table: {
        head: ['Copy', 'Role', 'State'],
        rows: [
          { cells: ['universal', 'ADR-035 U1 edit', to.copies.univ], cls: 'hot' },
          { cells: ['linux', 'ADR-035 U2 test', to.copies.linux], cls: '' },
          { cells: ['windows', 'ADR-035 U3 / M1b', to.copies.win], cls: '' },
        ],
      },
    },
    {
      title: 'Invariants (ADR-035 & ADR-039)',
      formula: 'Promote:  base_ver(draft) == head_ver(main) ∧ approved\nSync:     blob_sha256 == manifest[path] (no shared host FS)\nIsolation: Gateway_A ∩ Gateway_B = ∅ (keys, tmpfs, quotas)',
    },
    {
      title: 'Sync Log',
      log: to.log.length ? to.log : [{ text: 'Waiting for draft commit…', cls: '' }],
    },
  ];
}

export default {
  title: 'Draft Lines Copy Sync (ADR-035) & Multi-Upstream Nodes (ADR-039)',
  camera: { pos: [0, 1.5, 24], target: [0, 0.3, 0], fov: 42 },
  legend: [
    ['violet', 'Gateway A (Main)'],
    ['cyan', 'Gateway B (Secondary Upstream)'],
    ['amber', 'Signed Content-Addressed Draft Store'],
    ['accent', 'Universal Copy (U1)'],
    ['green', 'Linux Copy / Verified Promote'],
    ['orange', 'Windows Copy (U3)'],
  ],
  modes: {
    label: 'Workflow Mode',
    value: 'universal-first',
    options: [
      { id: 'universal-first', label: 'ADR-035 Universal-First Draft Sync (U1–U4)' },
      { id: 'multi-upstream-main', label: 'ADR-039 M1b Multi-Upstream (Main First)' },
      { id: 'multi-upstream-parallel', label: 'ADR-039 M1b Multi-Upstream (Parallel Isolated)' },
    ],
  },
  params: [
    { id: 'conflict', label: 'Main Version Conflict', min: 0, max: 1, step: 1, value: 0, format: (v) => (v ? 'yes (409)' : 'no') },
    { id: 'approvePromote', label: 'Approve Promote (U4)', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'approved' : 'hold') },
  ],
  simulate,
  build,
  draw,
  panel,
};
