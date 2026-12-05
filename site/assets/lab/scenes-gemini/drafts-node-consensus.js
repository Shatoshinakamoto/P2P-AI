/**
 * File: site/assets/lab/scenes-gemini/drafts-node-consensus.js
 * Purpose: Gemini 3D Packet & Math Simulation — "ADR-035 Content-Addressed Draft
 *          Consensus & ADR-039 Multi-Upstream Session Isolation". Visualizes a
 *          3D dual-gateway control layer above a central Merkle Draft Vault and
 *          four isolated OS copy nodes (`universal`, `linux`, `windows`, `macos`),
 *          calculating SHA-256 delta transfer compression (`changed / total`),
 *          optimistic concurrency version checks (`base == head`), and strict
 *          tenant partition math across multi-upstream gateways (M1b).
 *
 * Inputs:  Validated parameters `{ filesTotal, filesChanged, conflict }` and mode
 *          (`'universal-first' | 'multi-upstream-main' | 'multi-upstream-parallel'`).
 * Outputs: Pure snapshot timeline, 3D curved sync conduits + Merkle vault under
 *          `ctx.root`, projected labels, and delta/isolation math panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed mesh/packet pools allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, clamp, snap, rng } from '../core.js';

const VALID_MODES = new Set(['universal-first', 'multi-upstream-main', 'multi-upstream-parallel']);

const POS = {
  gwA: new THREE.Vector3(-6.2, 5.2, -1.2),
  gwB: new THREE.Vector3(6.2, 5.2, -1.2),
  vault: new THREE.Vector3(0, 1.8, 0),
  univ: new THREE.Vector3(-7.6, -2.6, 2.2),
  linux: new THREE.Vector3(-2.6, -2.6, -1.8),
  win: new THREE.Vector3(2.6, -2.6, 2.2),
  mac: new THREE.Vector3(7.6, -2.6, -1.8),
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp numeric inputs & allow-list mode (CWE-20).
  const filesTotal = clamp(Math.round(Number(rawParams.filesTotal) || 400), 50, 2000);
  const filesChanged = clamp(Math.round(Number(rawParams.filesChanged) || 12), 1, Math.min(200, filesTotal));
  const conflict = Boolean(Number(rawParams.conflict ?? 0));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'universal-first';

  const rand = rng(35 + filesTotal + filesChanged * 7);
  const hex8 = () => Array.from({ length: 8 }, () => '0123456789abcdef'[Math.floor(rand() * 16)]).join('');

  const avgFileKb = 18;
  const fullMb = (filesTotal * avgFileKb) / 1024;
  const deltaMb = (filesChanged * avgFileKb) / 1024;
  const savedPct = (1 - filesChanged / filesTotal) * 100;
  const baseHash = hex8();
  const draftHash = hex8();

  const state = {
    mode,
    filesTotal,
    filesChanged,
    fullMb,
    deltaMb,
    savedPct,
    conflict,
    baseVer: 12,
    headVer: 12,
    baseHash,
    draftHash,
    phase: 'init', // init | edit | upstream | sync | promote-ok | promote-409
    tenantBarrierFlash: false,
    copies: { univ: `v12 (${baseHash})`, linux: `v12`, win: `v12`, mac: `v12` },
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.tenantBarrierFlash = false;
  };

  push(
    `Merkle Draft Vault Armed (${filesTotal} files · v12)`,
    `Four isolated OS copies hold read-verified blobs for project main v12 (root ${baseHash}). Syncing ${filesChanged} changed files transfers ${deltaMb.toFixed(2)} MiB instead of ${fullMb.toFixed(1)} MiB (${savedPct.toFixed(1)}% saved).`,
    2.3,
  );

  // Step 1: U1 Universal edit commits content-addressed delta
  state.phase = 'edit';
  state.copies.univ = `draft (${draftHash})`;
  state.log.push({ text: `U1 commit: ${filesChanged} SHA-256 blobs (${deltaMb.toFixed(2)} MiB) -> Merkle root ${draftHash}`, cls: 'hot' });
  push(
    `U1: Universal Copy Commits ${filesChanged}-File Delta`,
    `Universal sandbox uploads only ${filesChanged} mutated content-addressed blobs (${deltaMb.toFixed(2)} MiB) to the gateway draft store, signing manifest root ${draftHash}. Main v12 remains immutable.`,
    2.1,
  );

  // Step 2: Multi-upstream ADR-039 M1b scheduling & tenant isolation check
  if (mode !== 'universal-first') {
    state.phase = 'upstream';
    state.tenantBarrierFlash = true;
    const parallel = mode === 'multi-upstream-parallel';
    state.log.push({
      text: parallel
        ? 'ADR-039 M1b parallel: Gateway A & B isolated (keys, tmpfs, draft roots disjoint)'
        : 'ADR-039 M1b main-first: Gateway A preempts slot; Gateway B queued cleanly',
      cls: parallel ? 'good' : 'warn',
    });
    push(
      parallel ? 'ADR-039 M1b: Parallel Multi-Upstream Tenant Partition' : 'ADR-039 M1b: Main-First Priority Scheduling',
      parallel
        ? 'The Windows/macOS nodes serve Gateway A and Gateway B concurrently inside disjoint Ed25519 trust roots and tmpfs directories. Cross-gateway draft visibility is mathematically ∅.'
        : 'Main-first policy (ADR-039 O3) assigns node capacity to Gateway A first while keeping Gateway B attached on standby with its own isolated identity state.',
      2.4,
    );
  }

  // Step 3: U2–U3 Fan-out content-addressed sync to Linux, Windows, macOS copies
  state.phase = 'sync';
  state.copies.linux = `verified (${draftHash})`;
  state.copies.win = `verified (${draftHash})`;
  state.copies.mac = `verified (${draftHash})`;
  state.log.push({ text: `U2–U3 fanout: 3 OS copies fetched ${deltaMb.toFixed(2)} MiB delta (${savedPct.toFixed(1)}% dedup)`, cls: 'good' });
  push(
    `U2–U3: Scoped Fetch Grants Sync All OS Copies (${savedPct.toFixed(1)}% Dedup)`,
    `Linux, Windows, and macOS copies pull only the ${filesChanged} changed SHA-256 blobs via single-use fetch grants, verify every digest against ${draftHash}, and execute native build/test matrices.`,
    2.2,
  );

  // Step 4: U4 Optimistic concurrency check & atomic promote
  if (conflict) {
    state.phase = 'promote-409';
    state.headVer = 13;
    state.log.push({ text: 'U4 ABORT (409): base_ver(12) != head_ver(13) -> 0 bytes mutated in main', cls: 'bad' });
    push(
      'U4: Optimistic Concurrency Conflict (HTTP 409)',
      'Another approved promote moved main from v12 to v13 before this draft finished. Atomic CAS check base_ver(12) == head_ver(13) fails closed; main stays clean with zero partial merge corruption.',
      2.5,
    );
  } else {
    state.phase = 'promote-ok';
    state.headVer = 13;
    state.baseHash = draftHash;
    state.copies.univ = `v13 (${draftHash})`;
    state.copies.linux = `v13 (${draftHash})`;
    state.copies.win = `v13 (${draftHash})`;
    state.copies.mac = `v13 (${draftHash})`;
    state.log.push({ text: `U4 PROMOTED: main v12 -> v13 (root ${draftHash}) after explicit approval`, cls: 'good' });
    push(
      'U4: Approved Atomic Promote -> Main v13',
      `Explicit editor approval commits root ${draftHash} atomically as project main v13 (CAS 12 -> 13). All four OS copies now converge on the exact verified manifest.`,
      2.5,
    );
  }

  return { initial, steps };
}

function makeTube(ctx, a, b, lift, color) {
  const mid = a.clone().lerp(b, 0.5);
  mid.y += lift;
  const curve = new THREE.CatmullRomCurve3([a, mid, b]);
  const mesh = new THREE.Mesh(
    new THREE.TubeGeometry(curve, 22, 0.048, 8, false),
    ctx.mat(color, { opacity: 0.45, emissive: 0.25 }),
  );
  return { curve, mesh };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const gwA = ctx.box(2.5, 1.3, 1.5, 'violet', { opacity: 0.9, emissive: 0.25 });
  gwA.position.copy(POS.gwA);
  g.add(gwA);

  const gwB = ctx.box(2.5, 1.3, 1.5, 'cyan', { opacity: 0.9, emissive: 0.25 });
  gwB.position.copy(POS.gwB);
  g.add(gwB);

  // Tenant isolation wall between Gateway A and Gateway B
  const barrier = ctx.box(0.16, 3.2, 3.4, 'amber', { opacity: 0.35, emissive: 0.2 });
  barrier.position.set(0, 5.2, -1.2);
  g.add(barrier);
  ctx.label('bar').set('Tenant Partition', 'A ∩ B = ∅', 'warn').at(0, 7.1, -1.2).show();

  // Central rotating Merkle Draft Vault
  const vault = new THREE.Mesh(new THREE.OctahedronGeometry(1.15, 0), ctx.mat('amber', { opacity: 0.92, emissive: 0.4 }));
  vault.position.copy(POS.vault);
  g.add(vault);
  const vaultRing = new THREE.Mesh(new THREE.TorusGeometry(1.65, 0.055, 8, 32), ctx.mat('amber', { opacity: 0.55 }));
  vaultRing.rotation.x = Math.PI / 2;
  vaultRing.position.copy(POS.vault);
  g.add(vaultRing);

  const copies = {
    univ: ctx.box(1.9, 1.3, 1.4, 'accent', { opacity: 0.9 }),
    linux: ctx.box(1.9, 1.3, 1.4, 'green', { opacity: 0.9 }),
    win: ctx.box(1.9, 1.3, 1.4, 'orange', { opacity: 0.9 }),
    mac: ctx.box(1.9, 1.3, 1.4, 'cyan', { opacity: 0.9 }),
  };
  for (const [k, m] of Object.entries(copies)) {
    m.position.copy(POS[k]);
    g.add(m);
  }

  const tubes = {
    uToV: makeTube(ctx, POS.univ, POS.vault, 1.2, 'accent'),
    vToL: makeTube(ctx, POS.vault, POS.linux, 1.0, 'green'),
    vToW: makeTube(ctx, POS.vault, POS.win, 1.0, 'orange'),
    vToM: makeTube(ctx, POS.vault, POS.mac, 1.2, 'cyan'),
    vToA: makeTube(ctx, POS.vault, POS.gwA, 1.1, 'violet'),
    bToW: makeTube(ctx, POS.gwB, POS.win, 1.2, 'cyan'),
  };
  for (const t of Object.values(tubes)) g.add(t.mesh);

  const orbs = Array.from({ length: 6 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.28, 12, 10), ctx.mat('green', { emissive: 0.85 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { gwA, gwB, barrier, vault, vaultRing, copies, tubes, orbs };
}

function draw(view, _from, to, k, ctx) {
  view.vault.rotation.y = k * Math.PI * 1.5;
  view.vaultRing.rotation.z = -k * Math.PI;

  const dimB = to.mode === 'universal-first';
  ctx.paint(view.gwB, 'cyan', { opacity: dimB ? 0.3 : 0.92, emissive: to.phase === 'upstream' ? 0.55 : 0.15 });
  ctx.paint(view.gwA, to.phase === 'promote-409' ? 'red' : to.phase === 'promote-ok' ? 'green' : 'violet', {
    opacity: 0.92,
    emissive: to.phase === 'promote-ok' || to.phase === 'promote-409' ? 0.55 : 0.2,
  });
  ctx.paint(view.barrier, to.tenantBarrierFlash ? 'green' : 'amber', {
    opacity: to.tenantBarrierFlash ? 0.75 : 0.3,
    emissive: to.tenantBarrierFlash ? 0.65 : 0.15,
  });

  ctx.label('gwA').set('Gateway A (Main)', `main v${to.headVer} · ${to.baseHash}`, to.phase === 'promote-ok' ? 'good' : to.phase === 'promote-409' ? 'bad' : 'plain').at(POS.gwA.x, POS.gwA.y + 1.3, POS.gwA.z).show();
  ctx.label('gwB').set('Gateway B (Upstream 2)', dimB ? 'standby' : to.mode === 'multi-upstream-main' ? 'queued (main-first)' : 'isolated parallel', 'plain').at(POS.gwB.x, POS.gwB.y + 1.3, POS.gwB.z).show();
  ctx.label('vault').set('Merkle Draft Vault', `root ${to.draftHash} · ${to.deltaMb.toFixed(2)} MiB`, 'hot').at(POS.vault.x, POS.vault.y + 1.65, POS.vault.z).show();

  const meta = {
    univ: ['Universal (U1)', to.copies.univ],
    linux: ['Linux (U2)', to.copies.linux],
    win: ['Windows (U3)', to.copies.win],
    mac: ['macOS (U4)', to.copies.mac],
  };
  for (const [key, [title, sub]] of Object.entries(meta)) {
    ctx.label(`cp-${key}`).set(title, sub, to.phase === 'promote-ok' ? 'good' : 'plain').at(POS[key].x, POS[key].y - 1.35, POS[key].z).show();
  }

  for (const o of view.orbs) o.visible = false;
  const send = (idx, curve, u, color) => {
    view.orbs[idx].visible = true;
    view.orbs[idx].position.copy(curve.getPoint(clamp(u, 0, 1)));
    ctx.paint(view.orbs[idx], color, { emissive: 0.85 });
  };

  if (to.phase === 'edit') {
    send(0, view.tubes.uToV.curve, k, 'accent');
    send(1, view.tubes.uToV.curve, (k + 0.5) % 1, 'accent');
  } else if (to.phase === 'upstream') {
    send(0, view.tubes.vToA.curve, 1 - k, 'violet');
    send(1, view.tubes.bToW.curve, k, to.mode === 'multi-upstream-parallel' ? 'cyan' : 'amber');
  } else if (to.phase === 'sync') {
    send(0, view.tubes.vToL.curve, k, 'green');
    send(1, view.tubes.vToW.curve, k, 'orange');
    send(2, view.tubes.vToM.curve, k, 'cyan');
  } else if (to.phase === 'promote-ok' || to.phase === 'promote-409') {
    send(0, view.tubes.vToA.curve, k, to.phase === 'promote-ok' ? 'green' : 'red');
  }
}

function panel(to) {
  return [
    {
      title: 'Content-Addressed Sync Savings',
      meter: {
        total: Math.max(1, to.filesTotal),
        parts: [
          { value: to.filesChanged, cls: 'used' },
          { value: to.filesTotal - to.filesChanged, cls: 'ok' },
        ],
        left: `transferred ${to.deltaMb.toFixed(2)} MiB (${to.filesChanged} files)`,
        right: `${to.savedPct.toFixed(1)}% deduplicated`,
      },
    },
    {
      kv: [
        ['main head / base', `head v${to.headVer} · draft base v${to.baseVer}`, to.phase === 'promote-409' ? 'bad' : 'good'],
        ['draft Merkle root', to.draftHash, 'hot'],
        ['full vs delta payload', `${to.fullMb.toFixed(1)} MiB -> ${to.deltaMb.toFixed(2)} MiB`, 'good'],
        ['multi-upstream boundary', 'disjoint Ed25519 + tmpfs roots', 'good'],
      ],
    },
    {
      title: 'Draft Consensus & CAS Equations',
      formula: 'Dedup   = 1 - (|Δ_blobs| / |W_total|)\nCAS     : promote(d) succeeds ⇔ base(d) == head(main)\nVerify  : ∀p ∈ Δ, SHA-256(bytes[p]) == manifest[p]\nM1b Iso : Session(GW_A) ∩ Session(GW_B) = ∅',
    },
    {
      title: 'Consensus Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Draft vault ready…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Math Simulation — Draft Sync (ADR-035) & Multi-Upstream (ADR-039)',
  camera: { pos: [0.2, 6.2, 23.0], target: [0, 0.8, 0], fov: 42 },
  legend: [
    ['violet', 'Gateway A (Main)'],
    ['cyan', 'Gateway B (Secondary) / macOS Copy'],
    ['amber', 'Merkle Draft Vault / Tenant Partition'],
    ['accent', 'Universal Copy (U1)'],
    ['green', 'Linux Copy / Verified Promote'],
    ['orange', 'Windows Copy (U3)'],
  ],
  modes: {
    label: 'Consensus Scenario',
    value: 'universal-first',
    options: [
      { id: 'universal-first', label: 'ADR-035 Universal-First Draft Sync' },
      { id: 'multi-upstream-main', label: 'ADR-039 M1b Multi-Upstream (Main First)' },
      { id: 'multi-upstream-parallel', label: 'ADR-039 M1b Multi-Upstream (Parallel)' },
    ],
  },
  params: [
    { id: 'filesTotal', label: 'Workspace Files', min: 50, max: 2000, step: 50, value: 400 },
    { id: 'filesChanged', label: 'Changed Files Δ', min: 1, max: 150, step: 1, value: 12 },
    { id: 'conflict', label: 'Simulate Head Conflict', min: 0, max: 1, step: 1, value: 0, format: (v) => (v ? 'yes (409)' : 'no') },
  ],
  simulate,
  build,
  draw,
  panel,
};
