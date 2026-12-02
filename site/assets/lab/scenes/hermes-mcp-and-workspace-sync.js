/**
 * File: site/assets/lab/scenes/hermes-mcp-and-workspace-sync.js
 * Purpose: Structural Visual Lab scene — "Hermes Remote MCP, Chunked Uploads,
 *          Hardened ZIP Guard & Durable Agent Runs" (GO_FILE_AGENT_HERMES_API
 *          Slices A–H). Visualizes resumable chunked uploads with per-part
 *          SHA-256 verification, ClamAV INSTREAM quarantine + allow-list sniffing,
 *          project manifest & signed `workspace_materialize` fetch grants,
 *          hardened ZIP bomb/traversal/symlink guards, supervised Node.js 22
 *          MCP host (`--permission`, 0 npm packages), `arguments_sha256` human
 *          write approvals, and Streamable HTTP `/v1/projects/{id}/mcp` for Hermes.
 *
 * Inputs:  Validated parameters `{ chunks, writeAccess }` and mode
 *          (`'upload-and-mcp' | 'write-approval' | 'zip-bomb-blocked'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline, pre-allocated Three.js meshes under `ctx.root`,
 *          projected labels, and security telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; DOM rendered exclusively through `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-22 / CWE-409 / CWE-434: models path traversal, symlink, case-collision,
 *     and decompression-ratio ZIP-bomb guards plus content-sniffed type allow-lists.
 *   - CWE-400: fixed mesh pool built once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['upload-and-mcp', 'write-approval', 'zip-bomb-blocked']);

const POS = {
  hermes: { x: -12.0, y: 0.4, z: 0, label: 'Hermes / Client', color: 'accent' },
  uploads: { x: -6.2, y: 2.6, z: 0, label: 'Upload + Quarantine', color: 'violet' },
  gateway: { x: -1.0, y: -1.4, z: 0, label: 'Go Gateway (Agent/MCP)', color: 'cyan' },
  nodeSync: { x: 5.2, y: 1.8, z: 0, label: 'Go Node + ZIP Guard', color: 'amber' },
  mcpHost: { x: 11.4, y: 1.8, z: 0, label: 'Node.js 22 MCP Host', color: 'green' },
  artifacts: { x: 5.2, y: -2.8, z: 0, label: 'Artifacts & Delta CAS', color: 'green' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user parameters and allow-list mode (CWE-20).
  const chunks = clamp(Math.round(Number(rawParams.chunks) || 4), 2, 8);
  const writeAccess = clamp(Math.round(Number(rawParams.writeAccess) ?? 1), 0, 1);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'upload-and-mcp';

  const state = {
    mode,
    chunks,
    chunksDone: 0,
    writeAccess: Boolean(writeAccess),
    quarantineState: 'staging',
    zipBlocked: false,
    approvalState: 'none',
    argsHash: 'e3b0c44298fc…',
    deltaState: 'idle',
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
    'Resumable Upload & Workspace Pipeline Ready',
    `Hermes / Web clients attach files via fixed-part SHA-256 chunked uploads (POST /v1/uploads -> PUT .../parts/{n}), bind MCP sessions to one key + project + permission level (${writeAccess ? 'editor write' : 'read-only'}), and never reach compute nodes directly.`,
    2.4,
  );

  // Step 1: Chunked upload + quarantine
  state.chunksDone = chunks;
  state.quarantineState = 'clamd clean · sniff OK';
  state.activeHop = { from: 'hermes', to: 'uploads', color: 'violet', label: `${chunks} SHA-256 parts -> /complete` };
  state.log.push({ text: `Uploaded ${chunks}/${chunks} chunks · SHA-256 verified · clamd clean`, cls: 'good' });
  push(
    `Resumable ${chunks}-Part Upload & Quarantine Scan`,
    `Every part carries its own SHA-256 header. Completion re-verifies the whole-file digest, binds extension to content sniffing (HTML/SVG/macro Office rejected), and scans via ClamAV INSTREAM before leaving quarantine.`,
    2.2,
  );

  if (mode === 'zip-bomb-blocked') {
    state.zipBlocked = true;
    state.quarantineState = 'ARCHIVE REJECTED';
    state.activeHop = { from: 'gateway', to: 'nodeSync', color: 'red', label: 'ZIP GUARD: traversal / bomb denied' };
    state.log.push({ text: 'Node ZIP guard blocked ../ traversal, symlink & >100:1 bomb ratio', cls: 'bad' });
    push(
      'Hardened Go Node ZIP Guard Blocks Hostile Archive',
      'Before extracting any entry, the Go node archive inspector rejects path traversal (../), symlinks, case-folded duplicates, encrypted/nested archives, XML DTDs (XXE), and decompression-ratio zip bombs — writing zero bytes to disk.',
      2.6,
    );
    return { initial, steps };
  }

  // Step 2: Signed workspace_materialize fetch grant
  state.activeHop = { from: 'gateway', to: 'nodeSync', color: 'amber', label: 'Signed workspace_materialize grant' };
  state.log.push({ text: 'Node fetched manifest blobs via expiring Ed25519 grant', cls: 'hot' });
  push(
    'Ed25519 Signed workspace_materialize to Go Node',
    'Gateway signs a short-lived workspace_materialize command carrying blob digests and byte caps. The Go node materializes the project version into a confined job directory and refuses any digest mismatch.',
    2.2,
  );

  // Step 3: Supervised Node.js 22 MCP host
  state.activeHop = { from: 'nodeSync', to: 'mcpHost', color: 'green', label: 'stdio JSON-RPC (--permission)' };
  state.log.push({ text: 'fs-workspace 1.2.0 (0 npm pkgs, --permission, no child procs)', cls: 'good' });
  push(
    'Supervised Node.js 22 MCP Host (fs-workspace)',
    'Go supervises an embedded, zero-npm Node.js 22 MCP server over private stdio JSON-RPC with Node permission flags (read/write confined strictly to workspace_root, no child processes, no network namespace, pinned manifest SHA-256).',
    2.3,
  );

  if (mode === 'write-approval') {
    state.approvalState = 'PENDING arguments_sha256';
    state.activeHop = { from: 'gateway', to: 'hermes', color: 'amber', label: 'SSE tool.approval_required' };
    state.log.push({ text: `Write tool paused · arguments_sha256=${state.argsHash}`, cls: 'warn' });
    push(
      'Durable Agent Run Pauses for arguments_sha256 Approval',
      `An agent run proposing write_file emits tool.approval_required over SSE (with Last-Event-ID replay). Only the run's owning key can POST /v1/agents/runs/{id}/approvals — and MUST repeat the exact arguments_sha256 digest.`,
      2.4,
    );

    if (!writeAccess) {
      state.approvalState = 'DENIED (read-only role)';
      state.activeHop = { from: 'hermes', to: 'gateway', color: 'red', label: '403 viewer cannot approve writes' };
      state.log.push({ text: 'Role re-checked before execution: viewer -> write refused', cls: 'bad' });
      push(
        'Read-Only Role Blocks Write Execution',
        'Even if a model requests a write tool, the gateway re-checks key validity, project role, and quota before AND after approval. Read-only sessions fail closed.',
        2.3,
      );
      return { initial, steps };
    }

    state.approvalState = 'APPROVED (digest matched)';
    state.deltaState = 'artifact.created + CAS merged';
    state.activeHop = { from: 'mcpHost', to: 'artifacts', color: 'green', label: 'SHA-256 verified artifact + delta' };
    state.log.push({ text: 'write_file bytes digest-checked -> registered artifact + delta merge', cls: 'good' });
    push(
      'Approved Write Registered as Artifact & Merged via Delta CAS',
      'Gateway compares the node response digest against the bytes sent, records a durable artifact (GET /v1/agents/runs/{id}/artifacts), and merges workspace_delta per-path with optimistic concurrency (conflicts commit nothing).',
      2.5,
    );
    return { initial, steps };
  }

  // Default: Hermes Streamable HTTP remote MCP
  state.deltaState = writeAccess ? 'MCP write ready (destructiveHint)' : 'MCP read-only session';
  state.activeHop = { from: 'hermes', to: 'gateway', color: 'cyan', label: `POST /v1/projects/{id}/mcp (${writeAccess ? 'write' : 'read'})` };
  state.log.push({ text: `Hermes MCP session bound to 1 key + 1 project (${writeAccess ? 'write' : 'read-only'})`, cls: 'good' });
  push(
    'Hermes OpenAI + Authenticated Remote HTTP MCP',
    `Hermes calls OpenAI /v1/chat/completions plus Streamable HTTP POST /v1/projects/{id}/mcp (tools-only JSON-RPC: initialize, ping, tools/list, tools/call). Sessions are memory-bounded (8/key, 256/gateway, 30m idle).`,
    2.5,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const gwZone = ctx.box(10.6, 7.2, 2.8, 'cyan', { opacity: 0.04, edgeColor: 'cyan', edgeOpacity: 0.35 });
  gwZone.position.set(-3.6, 0.4, 0);
  g.add(gwZone);
  ctx.label('z-gw').set('Go Gateway Control & Blob Plane', 'Resumable uploads · ACLs · Agent runs · Remote MCP', 'title').at(-3.6, 4.5, 0).show();

  const nodeZone = ctx.box(11.4, 7.2, 2.8, 'green', { opacity: 0.04, edgeColor: 'green', edgeOpacity: 0.4 });
  nodeZone.position.set(8.2, 0.4, 0);
  g.add(nodeZone);
  ctx.label('z-nd').set('Go Node Isolated Workspace & MCP Host', 'No npm · --permission · ZIP guard · no host FS', 'title').at(8.2, 4.5, 0).show();

  const meshes = {};
  for (const [id, p] of Object.entries(POS)) {
    const m = ctx.box(2.4, 1.45, 1.45, p.color, { opacity: 0.86 });
    m.position.set(p.x, p.y, p.z);
    g.add(m);
    meshes[id] = m;
  }

  const edges = [
    ['hermes', 'uploads', 'violet'],
    ['hermes', 'gateway', 'cyan'],
    ['uploads', 'gateway', 'violet'],
    ['gateway', 'nodeSync', 'amber'],
    ['nodeSync', 'mcpHost', 'green'],
    ['mcpHost', 'artifacts', 'green'],
    ['artifacts', 'gateway', 'green'],
  ];
  for (const [a, b, c] of edges) {
    g.add(ctx.line([[POS[a].x, POS[a].y, 0], [POS[b].x, POS[b].y, 0]], c, 0.45));
  }

  const pkt = ctx.box(0.55, 0.55, 0.55, 'cyan', { emissive: 0.7 });
  pkt.visible = false;
  g.add(pkt);

  return { meshes, pkt };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const p = POS[id];
    const hit = to.activeHop && (to.activeHop.from === id || to.activeHop.to === id);
    const bad = (id === 'nodeSync' && to.zipBlocked) || (id === 'gateway' && to.approvalState.startsWith('DENIED'));
    ctx.paint(m, bad ? 'red' : p.color, { opacity: 0.88, emissive: hit || bad ? 0.45 : 0.1 });

    let sub = '';
    if (id === 'hermes') sub = to.writeAccess ? 'role: editor (write)' : 'role: viewer (read)';
    if (id === 'uploads') sub = `${to.chunksDone}/${to.chunks} parts · ${to.quarantineState}`;
    if (id === 'gateway') sub = to.approvalState !== 'none' ? to.approvalState : '/v1/projects/{id}/mcp';
    if (id === 'nodeSync') sub = to.zipBlocked ? 'ZIP GUARD BLOCKED' : 'confined job dir';
    if (id === 'mcpHost') sub = 'Node 22 --permission';
    if (id === 'artifacts') sub = to.deltaState;

    ctx.label(`n-${id}`)
      .set(p.label, sub, bad ? 'bad' : hit ? 'hot' : 'plain')
      .at(p.x, p.y + 1.25, 0.5)
      .show();
  }

  if (to.activeHop) {
    const a = POS[to.activeHop.from];
    const b = POS[to.activeHop.to];
    view.pkt.visible = true;
    view.pkt.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + 0.4, 0.6);
    ctx.paint(view.pkt, to.activeHop.color, { emissive: 0.75 });
    ctx.label('pkt')
      .set(to.activeHop.label, '', to.activeHop.color === 'red' ? 'bad' : 'packet')
      .at(view.pkt.position.x, view.pkt.position.y + 0.75, 0.7)
      .show();
  } else {
    view.pkt.visible = false;
    ctx.label('pkt').show(false);
  }
}

function panel(to) {
  return [
    {
      title: 'Chunked Upload Progress',
      meter: {
        total: to.chunks,
        parts: [{ value: to.chunksDone, cls: to.zipBlocked ? 'over' : 'ok' }],
        left: `${to.chunksDone} / ${to.chunks} SHA-256 parts`,
        right: to.quarantineState,
      },
    },
    {
      title: 'Workspace, Agent & MCP Controls',
      kv: [
        ['scenario', to.mode, 'hot'],
        ['project role', to.writeAccess ? 'editor (write eligible)' : 'viewer (read-only)', to.writeAccess ? 'good' : 'warn'],
        ['MCP sandbox', 'Node 22 --permission · 0 npm', 'good'],
        ['ZIP archive guard', to.zipBlocked ? 'BLOCKED hostile entry' : 'traversal/symlink/bomb armed', to.zipBlocked ? 'bad' : 'good'],
        ['write approval', to.approvalState, to.approvalState.startsWith('APPROVED') ? 'good' : to.approvalState.startsWith('DENIED') ? 'bad' : ''],
      ],
    },
    {
      title: 'Integrity & Approval Invariants',
      formula: 'Part_k:   SHA256(bytes_k) == X-Part-SHA256 && len == part_size\nApproval: POST /approvals requires exact arguments_sha256\nDelta:    commit iff changed_paths(delta) ∩ changed_since(v0) == ∅\nMCP:      session bound to (key_id, project_id, access)',
    },
    {
      title: 'Pipeline Log',
      log: to.log.length ? to.log : [{ text: 'Waiting for upload or MCP call…', cls: '' }],
    },
  ];
}

export default {
  title: 'Hermes Remote MCP, Chunked Uploads & Agent Workspace Sync',
  camera: { pos: [0.0, 2.2, 27.5], target: [0.0, 0.0, 0], fov: 40 },
  legend: [
    ['accent', 'Hermes / API Client'],
    ['violet', 'Chunked Uploads + Quarantine (clamd)'],
    ['cyan', 'Go Gateway (Agent Runs + Remote HTTP MCP)'],
    ['amber', 'Go Node Workspace Sync + Hardened ZIP Guard'],
    ['green', 'Node.js 22 MCP Host (--permission) & Artifacts'],
    ['red', 'Blocked ZIP bomb / traversal / role violation'],
  ],
  modes: {
    label: 'Workflow Scenario',
    value: 'upload-and-mcp',
    options: [
      { id: 'upload-and-mcp', label: 'Chunked Upload -> Workspace -> Hermes MCP' },
      { id: 'write-approval', label: 'Durable Agent Run + arguments_sha256 Approval' },
      { id: 'zip-bomb-blocked', label: 'Hardened ZIP Bomb & Traversal Blocked' },
    ],
  },
  params: [
    { id: 'chunks', label: 'Upload Parts', min: 2, max: 8, step: 1, value: 4, unit: 'parts' },
    { id: 'writeAccess', label: 'Project Role', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'editor' : 'viewer') },
  ],
  simulate,
  build,
  draw,
  panel,
};
