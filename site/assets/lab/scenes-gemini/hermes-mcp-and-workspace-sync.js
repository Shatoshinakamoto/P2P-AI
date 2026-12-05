/**
 * File: site/assets/lab/scenes-gemini/hermes-mcp-and-workspace-sync.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Chunked Upload Digest Assembly,
 *          Node.js 22 Permission-Shielded MCP Host, Approval Digest Binding &
 *          Optimistic Per-Path Workspace Delta Merge". Animates chunk spheres
 *          assembling into a SHA-256 quarantine vault, Ed25519 fetch-grant pulses
 *          to the Go node, a spinning Node.js `--permission` shield ring,
 *          `arguments_sha256` verification, and delta CAS merge math.
 *
 * Inputs:  Validated parameters `{ chunks, fileMb, maxSteps }` and mode
 *          (`'hermes-end-to-end' | 'approval-hash-mismatch' | 'delta-cas-conflict'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline, pre-allocated Three.js meshes/tubes under
 *          `ctx.root`, projected labels, and integrity/concurrency math panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; DOM rendered exclusively through `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-362 / CWE-345: models per-path optimistic delta CAS and exact
 *     `arguments_sha256` approval binding.
 *   - CWE-400: fixed orb pools allocated once in `build()`; zero GPU allocations in `draw()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, clamp, snap, rng } from '../core.js';

const VALID_MODES = new Set(['hermes-end-to-end', 'approval-hash-mismatch', 'delta-cas-conflict']);

const STATIONS = [
  new THREE.Vector3(-11.8, 0.8, 1.4),  // 0: Hermes / Client
  new THREE.Vector3(-6.2, 2.2, -1.0),  // 1: Upload Vault + Quarantine
  new THREE.Vector3(-0.4, 0.6, 1.0),   // 2: Go Gateway (Agent/MCP)
  new THREE.Vector3(5.6, 1.8, -1.0),   // 3: Go Node Workspace + ZIP Guard
  new THREE.Vector3(11.4, 0.6, 1.2),   // 4: Node.js 22 MCP Host
];
const ARTIFACT_POS = new THREE.Vector3(5.6, -3.2, 1.0);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user controls and validate mode allow-list (CWE-20).
  const chunks = clamp(Math.round(Number(rawParams.chunks) || 4), 2, 8);
  const fileMb = clamp(Math.round(Number(rawParams.fileMb) || 16), 4, 64);
  const maxSteps = clamp(Math.round(Number(rawParams.maxSteps) || 6), 2, 12);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'hermes-end-to-end';

  const rand = rng(701 + chunks * 13 + fileMb);
  const hex8 = () => Array.from({ length: 8 }, () => '0123456789abcdef'[Math.floor(rand() * 16)]).join('');
  const partMb = (fileMb / chunks).toFixed(1);

  const state = {
    mode,
    chunks,
    fileMb,
    partMb,
    maxSteps,
    fileSha: hex8(),
    argsSha: hex8(),
    submittedSha: '',
    baseVersion: 4,
    headVersion: mode === 'delta-cas-conflict' ? 5 : 4,
    phase: 'armed', // armed | upload | materialize | mcp | approve | reject | delta | conflict
    stepCount: 0,
    log: [],
  };
  state.submittedSha = mode === 'approval-hash-mismatch' ? hex8() : state.argsSha;

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
  };

  push(
    '3D Upload, Agent & MCP Corridor Armed',
    `Target ${fileMb} MiB upload (${chunks} parts × ${partMb} MiB), bounded agent run (<= ${maxSteps} steps, <= 1024 SSE events), and Node.js 22 permission-model MCP host.`,
    2.2,
  );

  // Step 1: Chunk assembly + clamd
  state.phase = 'upload';
  state.stepCount = 1;
  state.log.push({ text: `${chunks} parts × ${partMb} MiB -> SHA-256 ${state.fileSha}… · clamd clean`, cls: 'good' });
  push(
    `Fixed-Part Assembly (${chunks} × ${partMb} MiB) & Quarantine`,
    `Each PUT /v1/uploads/{id}/parts/{k} checks exact part size and X-Part-SHA256. /complete validates full digest ${state.fileSha}…, sniffs content type, and clears ClamAV quarantine.`,
    2.1,
  );

  // Step 2: Signed workspace_materialize
  state.phase = 'materialize';
  state.stepCount = 2;
  state.log.push({ text: `Ed25519 workspace_materialize v${state.baseVersion} + ZIP bomb guard OK`, cls: 'hot' });
  push(
    'Ed25519 Fetch Grant -> Isolated Node Workspace',
    `Gateway signs workspace_materialize (manifest v${state.baseVersion}). The Go node verifies every blob digest and guards archive extraction against ../ traversal, symlinks, XML DTDs, and zip bombs.`,
    2.1,
  );

  // Step 3: Node.js 22 MCP host
  state.phase = 'mcp';
  state.stepCount = 3;
  state.log.push({ text: 'Node 22 MCP host (--permission) served fs-workspace call', cls: 'good' });
  push(
    'Permission-Shielded Node.js 22 MCP Host Execution',
    'The Go node validates path confinement and dispatches stdio JSON-RPC with _meta["p2p-ai/workspace_id"] to fs-workspace (0 npm packages, no child processes, no network). Tool output returns wrapped as {"untrusted":true}.',
    2.2,
  );

  if (mode === 'approval-hash-mismatch') {
    state.phase = 'reject';
    state.stepCount = 4;
    state.log.push({ text: `APPROVAL REJECTED: expected ${state.argsSha} != got ${state.submittedSha}`, cls: 'bad' });
    push(
      'arguments_sha256 Mismatch -> Write Refused (CWE-345)',
      `A stale or altered UI submitted approval digest ${state.submittedSha} instead of pending ${state.argsSha}. Gateway rejects the approval with 409 so a swapped tool call can never execute silently.`,
      2.5,
    );
    return { initial, steps };
  }

  state.phase = 'approve';
  state.stepCount = 4;
  state.log.push({ text: `Owner key approved arguments_sha256=${state.argsSha} -> artifact registered`, cls: 'good' });
  push(
    'Exact arguments_sha256 Match -> Write & Artifact Registration',
    `Owner key confirmed digest ${state.argsSha}. Gateway verifies returned bytes against the write payload and stores a provenance-linked artifact (GET /v1/agents/runs/{id}/artifacts).`,
    2.2,
  );

  if (mode === 'delta-cas-conflict') {
    state.phase = 'conflict';
    state.stepCount = 5;
    state.log.push({ text: `CONFLICT: v${state.baseVersion} -> v${state.headVersion} touched same path (0 bytes committed)`, cls: 'bad' });
    push(
      'Optimistic Per-Path Delta CAS Conflict -> Zero Silent Overwrite',
      `Project advanced from v${state.baseVersion} to v${state.headVersion} on an overlapping path. POST /v1/projects/{id}/workspace/sync/delta aborts atomically (commits nothing) and reports exact conflict paths.`,
      2.5,
    );
    return { initial, steps };
  }

  state.phase = 'delta';
  state.stepCount = 5;
  state.headVersion = state.baseVersion + 1;
  state.log.push({ text: `workspace_delta merged cleanly -> manifest v${state.headVersion} (Hermes MCP synced)`, cls: 'good' });
  push(
    `Per-Path Delta Committed -> Manifest v${state.headVersion}`,
    `Disjoint paths merged atomically into manifest v${state.headVersion}. Hermes clients using POST /v1/projects/{id}/mcp immediately observe the new version on their next tools/call.`,
    2.3,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const colors = ['accent', 'violet', 'cyan', 'amber', 'green'];
  const meshes = STATIONS.map((p, i) => {
    const m = i === 2 || i === 4
      ? new THREE.Mesh(new THREE.OctahedronGeometry(1.15, 0), ctx.mat(colors[i], { opacity: 0.9, emissive: 0.25 }))
      : ctx.box(2.0, 1.35, 1.35, colors[i], { opacity: 0.88, emissive: 0.14 });
    m.position.copy(p);
    g.add(m);
    return m;
  });

  // Spinning Node.js --permission shield torus around station 4
  const permRing = new THREE.Mesh(
    new THREE.TorusGeometry(1.75, 0.07, 8, 30),
    ctx.mat('green', { opacity: 0.6, emissive: 0.4 }),
  );
  permRing.rotation.x = Math.PI / 2;
  permRing.position.copy(STATIONS[4]);
  g.add(permRing);

  const artifactMesh = ctx.box(2.2, 1.25, 1.35, 'green', { opacity: 0.85 });
  artifactMesh.position.copy(ARTIFACT_POS);
  g.add(artifactMesh);

  const fwdCurve = new THREE.CatmullRomCurve3(STATIONS);
  g.add(new THREE.Mesh(new THREE.TubeGeometry(fwdCurve, 64, 0.075, 8, false), ctx.mat('cyan', { opacity: 0.45 })));

  const retCurve = new THREE.CatmullRomCurve3([STATIONS[4], ARTIFACT_POS, STATIONS[2]]);
  g.add(new THREE.Mesh(new THREE.TubeGeometry(retCurve, 44, 0.065, 8, false), ctx.mat('green', { opacity: 0.4 })));

  const fwdOrbs = Array.from({ length: 6 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('violet', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const retOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('green', { emissive: 0.85 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { meshes, permRing, artifactMesh, fwdCurve, retCurve, fwdOrbs, retOrbs };
}

function draw(view, _from, to, k, ctx) {
  const labels = [
    ['Hermes / Client', `${to.fileMb} MiB (${to.chunks} parts)`],
    ['Upload + clamd', `sha ${to.fileSha}…`],
    ['Go Gateway', to.phase === 'reject' ? 'APPROVAL 409' : `args ${to.argsSha}…`],
    ['Go Node + ZIP Guard', `manifest v${to.baseVersion}`],
    ['Node 22 MCP Host', '--permission · 0 npm'],
  ];
  const activeIdx = to.phase === 'armed' ? 0
    : to.phase === 'upload' ? 1
      : to.phase === 'materialize' ? 3
        : to.phase === 'mcp' ? 4
          : to.phase === 'approve' || to.phase === 'reject' ? 2 : 4;

  view.meshes[2].rotation.y = k * Math.PI;
  view.meshes[4].rotation.y = -k * Math.PI * 1.2;
  view.permRing.rotation.z = k * Math.PI * 1.6;

  for (let i = 0; i < STATIONS.length; i += 1) {
    const bad = (i === 2 && to.phase === 'reject');
    ctx.label(`st-${i}`)
      .set(labels[i][0], labels[i][1], bad ? 'bad' : i === activeIdx ? 'hot' : 'plain')
      .at(STATIONS[i].x, STATIONS[i].y + 1.4, STATIONS[i].z)
      .show();
  }

  const artBad = to.phase === 'conflict';
  ctx.paint(view.artifactMesh, artBad ? 'red' : 'green', { opacity: 0.88, emissive: to.phase === 'delta' || artBad ? 0.45 : 0.1 });
  ctx.label('art')
    .set('Artifacts & Delta CAS', artBad ? `CONFLICT v${to.baseVersion} vs v${to.headVersion}` : `head v${to.headVersion}`, artBad ? 'bad' : 'good')
    .at(ARTIFACT_POS.x, ARTIFACT_POS.y - 1.15, ARTIFACT_POS.z)
    .show();

  for (let i = 0; i < view.fwdOrbs.length; i += 1) {
    const o = view.fwdOrbs[i];
    const show = to.phase === 'upload' || to.phase === 'materialize' || to.phase === 'mcp';
    o.visible = show;
    if (!show) continue;
    const maxU = to.phase === 'upload' ? 0.35 : to.phase === 'materialize' ? 0.75 : 1.0;
    const u = ((k + i / view.fwdOrbs.length) % 1) * maxU;
    o.position.copy(view.fwdCurve.getPoint(u));
    ctx.paint(o, to.phase === 'upload' ? 'violet' : 'amber', { emissive: 0.85 });
  }

  for (let i = 0; i < view.retOrbs.length; i += 1) {
    const o = view.retOrbs[i];
    const show = to.phase === 'approve' || to.phase === 'delta' || to.phase === 'conflict' || to.phase === 'reject';
    o.visible = show;
    if (!show) continue;
    const u = (k + i / view.retOrbs.length) % 1;
    o.position.copy(view.retCurve.getPoint(u));
    ctx.paint(o, to.phase === 'conflict' || to.phase === 'reject' ? 'red' : 'green', { emissive: 0.85 });
  }
}

function panel(to) {
  return [
    {
      title: 'Agent Run Step Budget',
      meter: {
        total: to.maxSteps,
        parts: [{ value: Math.min(to.stepCount, to.maxSteps), cls: to.phase === 'reject' || to.phase === 'conflict' ? 'over' : 'ok' }],
        left: `Step ${to.stepCount} / ${to.maxSteps}`,
        right: `${to.fileMb} MiB (${to.chunks} × ${to.partMb} MiB)`,
      },
    },
    {
      kv: [
        ['blob SHA-256', `${to.fileSha}… (verified)`, 'good'],
        ['expected args hash', `${to.argsSha}…`],
        ['submitted args hash', `${to.submittedSha}…`, to.submittedSha === to.argsSha ? 'good' : 'bad'],
        ['manifest CAS', `base v${to.baseVersion} -> head v${to.headVersion}`, to.phase === 'conflict' ? 'bad' : 'good'],
        ['MCP session caps', '8/key · 256/gw · 30m idle', 'good'],
      ],
    },
    {
      title: 'Workspace & Approval Equations',
      formula: 'H_part(k)  = SHA256(chunk_k),  sum(|chunk_k|) == declared_size\nApprove    <=> SHA256(canonical_args) == submitted_digest\nCAS_merge  <=> paths(delta) ∩ paths(v_base..v_head) == ∅\nTool_wrap  = {"untrusted": true, "content": result}',
    },
    {
      title: 'Packet Telemetry Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Workspace corridor armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Packet Simulation — Hermes MCP & Workspace Sync',
  camera: { pos: [0.0, 5.4, 24.5], target: [0.0, 0.0, 0], fov: 42 },
  legend: [
    ['accent', 'Hermes / OpenAI + MCP Client'],
    ['violet', 'Chunked SHA-256 Upload & Quarantine'],
    ['cyan', 'Go Gateway (Approvals + Remote MCP)'],
    ['amber', 'Go Node Workspace & ZIP Guard'],
    ['green', 'Node.js 22 MCP Host (--permission) & Artifacts'],
    ['red', 'Approval digest mismatch / CAS conflict'],
  ],
  modes: {
    label: 'Integrity Scenario',
    value: 'hermes-end-to-end',
    options: [
      { id: 'hermes-end-to-end', label: 'End-to-End Upload, Approval & Delta Merge' },
      { id: 'approval-hash-mismatch', label: 'Approval arguments_sha256 Mismatch (409)' },
      { id: 'delta-cas-conflict', label: 'Workspace Delta CAS Conflict (Atomic Abort)' },
    ],
  },
  params: [
    { id: 'chunks', label: 'Upload Parts', min: 2, max: 8, step: 1, value: 4, unit: 'parts' },
    { id: 'fileMb', label: 'Payload Size', min: 4, max: 64, step: 4, value: 16, unit: 'MiB' },
    { id: 'maxSteps', label: 'Max Agent Steps', min: 2, max: 12, step: 1, value: 6, unit: 'steps' },
  ],
  simulate,
  build,
  draw,
  panel,
};
