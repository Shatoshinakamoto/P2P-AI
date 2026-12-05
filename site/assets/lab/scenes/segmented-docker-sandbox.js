/**
 * File: site/assets/lab/scenes/segmented-docker-sandbox.js
 * Purpose: Structural Visual Lab scene — "Segmented Docker Sandbox & Winbox-Codex
 *          Isolation (ADR-036)". Shows dual-network Docker segmentation
 *          (`frontend_net` / `web_control` vs `p2p_internal_net` / `provider_backend`,
 *          non-root `cap_drop: ALL`, read-only root FS), the `winbox-codex` Rust
 *          Windows AppContainer/netblock sandbox, workspace path confinement, and
 *          explicit human approval gates (`/v1/agents/runs/{id}/approvals`).
 *
 * Inputs:  Validated parameters `{ approvalGranted, capsDropped }` and mode
 *          (`'docker-segmented' | 'winbox-codex' | 'escape-attempt'`).
 * Outputs: Pure snapshot timeline, Three.js containment zones under `ctx.root`,
 *          projected labels, and security posture side panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters clamped and mode allow-listed.
 *   - CWE-400: bounded steps and reusable mesh pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, snap } from '../core.js';

const VALID_MODES = new Set(['docker-segmented', 'winbox-codex', 'escape-attempt']);

const NODES = {
  ingress: { x: -10.5, y: 1.4, z: 0, label: 'Fixed Ingress', color: 'accent' },
  gateway: { x: -4.2, y: 1.4, z: 0, label: 'Go Gateway', color: 'violet' },
  approval: { x: -4.2, y: -3.2, z: 0, label: 'Approval Gate', color: 'amber' },
  sandbox: { x: 3.2, y: 1.4, z: 0, label: 'Sandbox Runner', color: 'green' },
  work: { x: 9.6, y: 1.4, z: 0, label: 'Confined /work', color: 'cyan' },
  host: { x: 9.6, y: -3.4, z: 0, label: 'Host FS & LAN', color: 'red' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: validate mode and boolean flags (CWE-20).
  const approvalGranted = Boolean(Number(rawParams.approvalGranted ?? 1));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'docker-segmented';
  const isWinbox = mode === 'winbox-codex';

  const state = {
    mode,
    isWinbox,
    approvalGranted,
    sandboxEngine: isWinbox ? 'winbox-codex (Rust AppContainer + netblock)' : 'Docker Linux (cap_drop: ALL, ro-rootfs)',
    approvalState: 'pending',
    confinement: 'enforced',
    egress: 'DENY ALL (0 external routes)',
    activeHop: null,
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.1) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHop = null;
  };

  push(
    isWinbox ? 'Winbox-Codex AppContainer Initialized (ADR-036)' : 'Dual-Network Docker Segmentation Initialized',
    isWinbox
      ? 'On Windows, the Rust winbox-codex helper launches tools inside a restricted Windows AppContainer SID with zero network capability (netblock) and an explicit ACL granting write access only to the session workspace folder.'
      : 'Containers split cleanly across frontend_net (ingress/web) and p2p_internal_net (gateway/node/sandbox). Every runner runs non-root with cap_drop: ALL, read_only: true, and a bounded tmpfs /work.',
    2.5,
  );

  // Step 1: Agent requests write/exec tool
  state.activeHop = { from: 'ingress', to: 'gateway', color: 'accent', label: 'Agent tool call: write_file / test' };
  state.log.push({ text: 'Agent requested side-effect tool call (args SHA-256 computed)', cls: 'hot' });
  push(
    'Agent Requests Side-Effect Tool Call',
    'Read-only workspace tools run directly under node policy, while write/exec tools pause at the Go gateway. The gateway hashes the exact tool name and arguments (SHA-256) and emits an approval request.',
    2.2,
  );

  // Step 2: Explicit Approval Gate
  if (!approvalGranted) {
    state.approvalState = 'REJECTED by user';
    state.activeHop = { from: 'gateway', to: 'approval', color: 'red', label: 'Approval DENIED' };
    state.log.push({ text: 'Human rejected tool call digest -> returned safely to model', cls: 'bad' });
    push(
      'Approval Gate Denies Execution (Fail Closed)',
      'Because the caller rejected (or timed out) /v1/agents/runs/{id}/approvals, no signed command is ever dispatched to the sandbox runner. The model receives a structured rejection message.',
      2.4,
    );
    return { initial, steps };
  }

  state.approvalState = 'APPROVED (digest verified)';
  state.activeHop = { from: 'approval', to: 'gateway', color: 'amber', label: 'POST /approvals (digest match)' };
  state.log.push({ text: 'Operator approved exact arg digest; role & project ACL re-checked', cls: 'good' });
  push(
    'Explicit Human Approval & Role Re-Check',
    'The operator approves the exact argument SHA-256 via /v1/agents/runs/{id}/approvals. The gateway re-checks key revocation, editor role, and quota after approval before signing the node command.',
    2.2,
  );

  // Step 3: Dispatch into isolated sandbox
  state.activeHop = { from: 'gateway', to: 'sandbox', color: 'green', label: isWinbox ? 'Winbox-Codex launch' : 'p2p_internal_net dispatch' };
  state.log.push({ text: `Dispatched to ${isWinbox ? 'Rust AppContainer + netblock' : 'non-root ro-rootfs container'}`, cls: 'good' });
  push(
    isWinbox ? 'Winbox-Codex Launches Restricted AppContainer' : 'Sandbox Executes on Isolated Internal Network',
    isWinbox
      ? 'The pinned Rust helper drops privileges to a unique AppContainer token, blocks outbound TCP/UDP via Windows netblock rules, and confines filesystem handles strictly below the workspace root.'
      : 'The sandbox container receives the signed command over p2p_internal_net with zero internet/LAN egress, no Linux capabilities, and a read-only root filesystem.',
    2.3,
  );

  if (mode === 'escape-attempt') {
    state.confinement = 'ATTACK BLOCKED (CWE-22 + CWE-918)';
    state.activeHop = { from: 'sandbox', to: 'host', color: 'red', label: '../../etc/passwd & LAN SSRF BLOCKED' };
    state.log.push({ text: 'BLOCKED: symlink/.. traversal escaped /work -> denied (CWE-22)', cls: 'bad' });
    state.log.push({ text: 'BLOCKED: outbound LAN/metadata TCP socket denied (netblock / internal net)', cls: 'bad' });
    push(
      'Escape & SSRF Probes Blocked at Kernel Boundary',
      'Both a path-traversal / symlink write targeting the host filesystem (CWE-22) and an SSRF connection targeting host/LAN IPs (CWE-918) are rejected by workspace path canonicalization plus kernel network isolation.',
      2.6,
    );
    return { initial, steps };
  }

  // Step 4: Clean write inside confined /work & verified artifact digest
  state.activeHop = { from: 'sandbox', to: 'work', color: 'cyan', label: 'Scoped /work write + SHA-256' };
  state.log.push({ text: 'Tool completed inside confined /work; artifact SHA-256 verified', cls: 'good' });
  push(
    'Confined /work Output & Artifact Verification',
    'Only files inside the confined workspace are modified. Output artifacts are SHA-256 verified against the node response, bounded by size/quota limits, and recorded under /v1/agents/runs/{id}/artifacts.',
    2.3,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Dual network zone boxes
  const frontZone = ctx.box(10.6, 8.2, 2.8, 'accent', { opacity: 0.04, edgeColor: 'accent', edgeOpacity: 0.45 });
  frontZone.position.set(-7.3, -0.5, 0);
  g.add(frontZone);
  ctx.label('z-front').set('frontend_net (web_control)', 'Ingress + Go Gateway + Approvals', 'title').at(-7.3, 4.1, 0).show();

  const privZone = ctx.box(10.4, 5.2, 2.8, 'green', { opacity: 0.05, edgeColor: 'green', edgeOpacity: 0.5 });
  privZone.position.set(6.4, 1.4, 0);
  g.add(privZone);
  ctx.label('z-priv').set('p2p_internal_net / AppContainer', 'cap_drop: ALL · ro-rootfs · netblock', 'title').at(6.4, 4.5, 0).show();

  // Red containment wall above Host FS & LAN
  const wall = ctx.box(9.8, 0.16, 2.8, 'red', { opacity: 0.7, emissive: 0.35 });
  wall.position.set(6.4, -1.6, 0);
  g.add(wall);
  ctx.label('z-wall').set('KERNEL CONFINEMENT & NETBLOCK WALL', 'Zero host FS escape · Zero LAN egress', 'bad').at(6.4, -1.6, 1.5).show();

  const meshes = {};
  for (const [id, n] of Object.entries(NODES)) {
    const m = ctx.box(2.3, 1.4, 1.5, n.color, { opacity: 0.88 });
    m.position.set(n.x, n.y, n.z);
    g.add(m);
    meshes[id] = m;
  }

  g.add(ctx.line([[NODES.ingress.x, NODES.ingress.y, 0], [NODES.gateway.x, NODES.gateway.y, 0]], 'accent', 0.5));
  g.add(ctx.line([[NODES.gateway.x, NODES.gateway.y, 0], [NODES.approval.x, NODES.approval.y, 0]], 'amber', 0.5));
  g.add(ctx.line([[NODES.gateway.x, NODES.gateway.y, 0], [NODES.sandbox.x, NODES.sandbox.y, 0]], 'green', 0.55));
  g.add(ctx.line([[NODES.sandbox.x, NODES.sandbox.y, 0], [NODES.work.x, NODES.work.y, 0]], 'cyan', 0.55));

  const pkt = ctx.box(0.54, 0.54, 0.54, 'green', { emissive: 0.65 });
  pkt.visible = false;
  g.add(pkt);

  return { meshes, pkt };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const n = NODES[id];
    const isHit = to.activeHop && (to.activeHop.to === id || to.activeHop.from === id);
    ctx.paint(m, n.color, {
      opacity: id === 'host' ? 0.45 : 0.9,
      emissive: isHit ? 0.45 : 0.1,
    });
    let sub = '';
    if (id === 'sandbox') sub = to.isWinbox ? 'winbox-codex (Rust)' : 'non-root · cap_drop ALL';
    if (id === 'approval') sub = to.approvalState;
    if (id === 'work') sub = 'bounded tmpfs / ACL root';
    if (id === 'host') sub = to.mode === 'escape-attempt' ? 'PROTECTED (0 access)' : 'unreachable';
    ctx.label(`n-${id}`)
      .set(id === 'sandbox' && to.isWinbox ? 'Winbox-Codex Helper' : n.label, sub, id === 'host' && to.mode === 'escape-attempt' ? 'bad' : isHit ? 'hot' : 'plain')
      .at(n.x, n.y + 1.25, 0.5)
      .show();
  }

  if (to.activeHop) {
    const a = NODES[to.activeHop.from];
    const b = NODES[to.activeHop.to];
    const kk = to.activeHop.to === 'host' ? Math.min(0.48, k * 0.6) : k;
    view.pkt.visible = true;
    view.pkt.position.set(lerp(a.x, b.x, kk), lerp(a.y, b.y, kk) + 0.35, 0.6);
    ctx.paint(view.pkt, to.activeHop.color, { emissive: 0.7 });
    ctx.label('pkt')
      .set(to.activeHop.label, '', to.activeHop.color === 'red' ? 'bad' : 'packet')
      .at(view.pkt.position.x, view.pkt.position.y + 0.75, 0.65)
      .show();
  } else {
    view.pkt.visible = false;
    ctx.label('pkt').show(false);
  }
}

function panel(to) {
  return [
    {
      title: 'Sandbox & Network Hardening',
      kv: [
        ['isolation engine', to.sandboxEngine, 'hot'],
        ['approval gate', to.approvalState, to.approvalState.startsWith('APPROVED') ? 'good' : to.approvalState.startsWith('REJECTED') ? 'bad' : 'warn'],
        ['workspace confinement', to.confinement, to.confinement.includes('BLOCKED') ? 'good' : 'good'],
        ['egress policy', to.egress, 'good'],
        ['container privileges', 'non-root · cap_drop ALL · ro-rootfs', 'good'],
      ],
    },
    {
      title: 'Security Controls Enforced',
      formula: 'Docker:  frontend_net ∩ provider_backend = ∅ (NIST SC-7)\nWinbox:  AppContainer SID + netblock + scoped dir ACL (ADR-036)\nPath:    realpath(target) ∈ workspace_root (CWE-22, CWE-59)\nWrite:   human approval(SHA-256(args)) required (NIST AC-3)',
    },
    {
      title: 'Audit Trail',
      log: to.log.length ? to.log : [{ text: 'Waiting for agent tool request…', cls: '' }],
    },
  ];
}

export default {
  title: 'Dual-Network Docker & Winbox-Codex Sandbox Isolation',
  camera: { pos: [0, 1.8, 25], target: [0, 0.2, 0], fov: 42 },
  legend: [
    ['accent', 'Fixed Ingress / frontend_net'],
    ['violet', 'Go Gateway Control Plane'],
    ['amber', 'Human Tool Approval Gate'],
    ['green', 'Hardened Sandbox / Winbox-Codex'],
    ['cyan', 'Confined Workspace (/work)'],
    ['red', 'Protected Host FS / Blocked Escape'],
  ],
  modes: {
    label: 'Isolation Backend',
    value: 'docker-segmented',
    options: [
      { id: 'docker-segmented', label: 'Dual-Network Docker Segmentation (Linux)' },
      { id: 'winbox-codex', label: 'Winbox-Codex Rust AppContainer + Netblock (Windows)' },
      { id: 'escape-attempt', label: 'Path Traversal & LAN SSRF Attack Blocked' },
    ],
  },
  params: [
    { id: 'approvalGranted', label: 'Human Approval Gate', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'approve' : 'reject') },
  ],
  simulate,
  build,
  draw,
  panel,
};
