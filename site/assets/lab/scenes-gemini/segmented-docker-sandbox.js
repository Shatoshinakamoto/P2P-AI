/**
 * File: site/assets/lab/scenes-gemini/segmented-docker-sandbox.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Concentric Defense-in-Depth
 *          Docker Segmentation & Winbox-Codex AppContainer Dome (ADR-036)".
 *          Visualizes three concentric 3D security rings:
 *            - Outer Ring: `frontend_net` (Fixed Ingress + Go Gateway)
 *            - Middle Ring: SHA-256 Human Approval Airlock (`/v1/agents/runs/{id}/approvals`)
 *            - Inner Dome: `p2p_internal_net` (`cap_drop: ALL`, `ro-rootfs`) OR
 *              `winbox-codex` Rust Windows AppContainer + netblock dome confining `/work`.
 *          Animates benign scoped tool writes vs path-traversal (`../../`),
 *          symlink escapes (CWE-59), and LAN SSRF probes colliding with the kernel
 *          dome and bouncing back with 0 host bytes accessed.
 *
 * Inputs:  Validated parameters `{ maxMemMb, approve }` and mode
 *          (`'docker-linux' | 'winbox-codex' | 'adversarial-probes'`).
 * Outputs: Pure snapshot timeline, pre-allocated 3D concentric domes & probe orbs
 *          under `ctx.root`, projected labels, and defense-in-depth telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed mesh/probe pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['docker-linux', 'winbox-codex', 'adversarial-probes']);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user inputs & allow-list mode (CWE-20).
  const maxMemMb = clamp(Math.round(Number(rawParams.maxMemMb) || 1024), 256, 4096);
  const approve = Boolean(Number(rawParams.approve ?? 1));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'docker-linux';
  const isWinbox = mode === 'winbox-codex';

  const state = {
    mode,
    isWinbox,
    maxMemMb,
    approve,
    capsRemaining: 0,
    egressRoutes: 0,
    blockedProbes: 0,
    approvedCalls: 0,
    phase: 'boot', // boot | airlock | denied | exec | attack-blocked | done
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => { steps.push({ title, text, dur, snap: snap(state) }); };

  push(
    isWinbox ? 'Winbox-Codex AppContainer Dome Armed (ADR-036)' : 'Concentric Dual-Network Docker Sandbox Armed',
    `Defense-in-depth rings initialized: Linux capabilities = 0 (cap_drop: ALL) / Windows AppContainer SID, outbound egress routes = 0, memory ceiling = ${maxMemMb} MiB, read-only root FS.`,
    2.3,
  );

  // Step 1: SHA-256 Approval Airlock
  state.phase = 'airlock';
  state.log.push({ text: 'Airlock: SHA-256(tool + args) queued for human approval', cls: 'hot' });
  push(
    'Middle Ring — Human Approval Airlock (/approvals)',
    'Write and execution tool calls stop at the approval airlock. The gateway binds the approval ticket to the exact SHA-256 digest of the tool name and JSON arguments so the model cannot swap arguments after approval.',
    2.2,
  );

  if (!approve) {
    state.phase = 'denied';
    state.log.push({ text: 'Airlock REJECTED: 0 commands crossed into sandbox dome', cls: 'bad' });
    push(
      'Airlock Rejects Unapproved Side Effect',
      'Human reviewer declined the tool call digest. The airlock stays sealed and returns a structured rejection message to the model without touching the sandbox.',
      2.3,
    );
    return { initial, steps };
  }

  // Step 2: Inside the sandbox dome
  state.phase = 'exec';
  state.approvedCalls = 1;
  state.log.push({ text: `Approved digest admitted into ${isWinbox ? 'Winbox-Codex AppContainer' : 'p2p_internal_net container'}`, cls: 'good' });
  push(
    isWinbox ? 'Inner Dome — Winbox-Codex Rust AppContainer + Netblock' : 'Inner Dome — p2p_internal_net Non-Root Execution',
    isWinbox
      ? `Rust helper spawns the tool under a fresh Windows AppContainer SID with netblock denying all non-loopback sockets and an explicit directory ACL confining writes strictly to /work (cap ${maxMemMb} MiB).`
      : `Sandbox runs as unprivileged UID with cap_drop: ALL, no-new-privileges, read_only: true, and bounded tmpfs /work (${maxMemMb} MiB) isolated from frontend_net and host LAN.`,
    2.3,
  );

  if (mode === 'adversarial-probes') {
    state.phase = 'attack-blocked';
    state.blockedProbes = 4;
    state.log.push({ text: 'BLOCKED (1/4): ../../host/secret traversal rejected by canonicalize() [CWE-22]', cls: 'bad' });
    state.log.push({ text: 'BLOCKED (2/4): symlink -> /etc/shadow rejected [CWE-59]', cls: 'bad' });
    state.log.push({ text: 'BLOCKED (3/4): TCP 169.254.169.254 metadata SSRF dropped by netblock [CWE-918]', cls: 'bad' });
    state.log.push({ text: 'BLOCKED (4/4): fork/RAM exhaustion capped at cgroup/JobObject limit [CWE-400]', cls: 'bad' });
    push(
      '4 Adversarial Escape Probes Deflected by Kernel Dome',
      'Simultaneous path traversal (CWE-22), symlink escape (CWE-59), metadata SSRF (CWE-918), and memory spike (CWE-400) probes bounce cleanly off the containment dome with 0 host bytes exposed.',
      2.7,
    );
    return { initial, steps };
  }

  state.phase = 'done';
  state.log.push({ text: 'Scoped /work artifact SHA-256 verified · 0 host escapes · 0 egress bytes', cls: 'good' });
  push(
    'Confined Execution Complete · Artifact SHA-256 Verified',
    'The tool finishes inside /work within memory and timeout quotas. The gateway hashes the resulting artifact before publishing it to /v1/agents/runs/{id}/artifacts and resets the ephemeral sandbox.',
    2.3,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Outer Ring: frontend_net
  const outerRing = new THREE.Mesh(
    new THREE.TorusGeometry(8.2, 0.1, 10, 64),
    ctx.mat('accent', { opacity: 0.45, emissive: 0.2 }),
  );
  outerRing.rotation.x = Math.PI / 2;
  g.add(outerRing);

  // Middle Ring: Human Approval Airlock
  const midRing = new THREE.Mesh(
    new THREE.TorusGeometry(5.6, 0.12, 10, 56),
    ctx.mat('amber', { opacity: 0.55, emissive: 0.3 }),
  );
  midRing.rotation.x = Math.PI / 2;
  g.add(midRing);

  // Inner Containment Dome (wireframe hemisphere + base ring)
  const dome = new THREE.Mesh(
    new THREE.SphereGeometry(3.3, 24, 14, 0, Math.PI * 2, 0, Math.PI / 2),
    ctx.mat('green', { opacity: 0.35, wire: true }),
  );
  dome.position.set(0, -0.3, 0);
  g.add(dome);

  const innerRing = new THREE.Mesh(
    new THREE.TorusGeometry(3.3, 0.1, 10, 48),
    ctx.mat('green', { opacity: 0.85, emissive: 0.4 }),
  );
  innerRing.rotation.x = Math.PI / 2;
  innerRing.position.set(0, -0.3, 0);
  g.add(innerRing);

  // Center confined /work cube
  const workCore = ctx.box(1.6, 1.6, 1.6, 'cyan', { opacity: 0.92, emissive: 0.35 });
  workCore.position.set(0, 0.6, 0);
  g.add(workCore);

  // Gateway node on outer ring
  const gw = ctx.box(2.0, 1.2, 1.3, 'violet', { opacity: 0.9, emissive: 0.2 });
  gw.position.set(-8.2, 0.4, 0);
  g.add(gw);

  // Host LAN / FS target cubes outside the rings (unreachable)
  const hostTargets = [
    { pos: new THREE.Vector3(7.2, 0.8, 4.2), label: 'Host Filesystem' },
    { pos: new THREE.Vector3(7.2, 0.8, -4.2), label: 'LAN / 169.254.169.254' },
  ];
  const hostMeshes = hostTargets.map((h) => {
    const m = ctx.box(1.8, 1.2, 1.3, 'red', { opacity: 0.45 });
    m.position.copy(h.pos);
    g.add(m);
    return m;
  });

  // Reusable probe orbs (1 benign + 4 adversarial bounce orbs)
  const benignOrb = new THREE.Mesh(new THREE.SphereGeometry(0.32, 14, 10), ctx.mat('green', { emissive: 0.85 }));
  benignOrb.visible = false;
  g.add(benignOrb);

  const attackOrbs = Array.from({ length: 4 }, () => {
    const o = new THREE.Mesh(new THREE.OctahedronGeometry(0.32, 0), ctx.mat('red', { emissive: 0.9 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { outerRing, midRing, dome, innerRing, workCore, gw, hostTargets, hostMeshes, benignOrb, attackOrbs };
}

function draw(view, _from, to, k, ctx) {
  view.workCore.rotation.y = k * Math.PI * 1.2;
  view.dome.rotation.y = -k * Math.PI * 0.5;

  const isAttack = to.phase === 'attack-blocked';
  const isDenied = to.phase === 'denied';
  ctx.paint(view.dome, isAttack ? 'red' : 'green', { opacity: isAttack ? 0.65 : 0.35, wire: true });
  ctx.paint(view.innerRing, isAttack ? 'red' : 'green', { opacity: 0.9, emissive: isAttack ? 0.8 : 0.4 });
  ctx.paint(view.midRing, isDenied ? 'red' : to.phase === 'airlock' ? 'amber' : 'green', { opacity: 0.75, emissive: to.phase === 'airlock' || isDenied ? 0.6 : 0.2 });

  ctx.label('gw').set('Go Gateway', 'frontend_net', 'plain').at(-8.2, 1.7, 0).show();
  ctx.label('airlock').set('SHA-256 Approval Airlock', isDenied ? 'REJECTED' : to.approve ? 'Digest Verified' : 'Awaiting approval', isDenied ? 'bad' : 'warn').at(-5.6, 1.2, 1.8).show();
  ctx.label('core').set('Confined /work', to.isWinbox ? 'Winbox-Codex AppContainer' : 'cap_drop: ALL · ro-rootfs', 'good').at(0, 2.7, 0).show();
  view.hostTargets.forEach((h, i) => {
    ctx.label(`h-${i}`).set(h.label, isAttack ? '0 BYTES REACHED (BLOCKED)' : 'isolated outside dome', 'bad').at(h.pos.x, h.pos.y + 1.3, h.pos.z).show();
  });

  // Animate benign approved command moving inward from Gateway -> Airlock -> /work
  if (to.phase === 'airlock' || to.phase === 'denied' || to.phase === 'exec' || to.phase === 'done') {
    view.benignOrb.visible = true;
    const xStart = to.phase === 'airlock' || to.phase === 'denied' ? -8.2 : -5.6;
    const xEnd = to.phase === 'denied' ? -5.8 : to.phase === 'airlock' ? -5.6 : 0;
    const kk = to.phase === 'denied' ? (k < 0.5 ? k * 2 : (1 - k) * 2) : k;
    view.benignOrb.position.set(lerp(xStart, xEnd, kk), 0.7 + Math.sin(k * Math.PI) * 0.6, 0);
    ctx.paint(view.benignOrb, isDenied ? 'red' : to.phase === 'airlock' ? 'amber' : 'green', { emissive: 0.85 });
  } else {
    view.benignOrb.visible = false;
  }

  // Animate 4 adversarial probes attempting to escape inner dome and deflecting off radius 3.2
  view.attackOrbs.forEach((o, i) => {
    o.visible = isAttack;
    if (!isAttack) return;
    const ang = (i / 4) * Math.PI * 2 + 0.4;
    const r = k < 0.5 ? lerp(0.8, 3.15, k * 2) : lerp(3.15, 1.1, (k - 0.5) * 2);
    o.position.set(Math.cos(ang) * r, 0.8 + Math.sin(k * Math.PI) * 0.7, Math.sin(ang) * r);
    o.rotation.x = k * Math.PI * 4;
  });
}

function panel(to) {
  return [
    {
      title: 'Containment Boundaries',
      meter: {
        total: 4096,
        parts: [{ value: to.maxMemMb, cls: 'ok' }],
        left: `memory cap ${to.maxMemMb} MiB`,
        right: '0 Linux caps · 0 egress routes',
      },
    },
    {
      kv: [
        ['isolation backend', to.isWinbox ? 'winbox-codex (AppContainer)' : 'Docker (p2p_internal_net)', 'hot'],
        ['Linux capabilities', `${to.capsRemaining} (cap_drop: ALL)`, 'good'],
        ['external egress routes', `${to.egressRoutes} (netblock / internal)`, 'good'],
        ['adversarial probes blocked', `${to.blockedProbes}`, to.blockedProbes ? 'good' : ''],
        ['approval airlock', to.approve ? 'APPROVED (SHA-256 matched)' : 'DENIED (fail closed)', to.approve ? 'good' : 'bad'],
      ],
    },
    {
      title: 'Isolation Invariants',
      formula: 'P(escape) = 0  via  realpath(p) ⊂ /work (CWE-22/59)\nEgress    = ∅  via  internal:true ∨ Winbox netblock\nPrivs     = ∅  via  cap_drop:ALL ∧ AppContainer SID\nSideEff   ⇔ human_approve(SHA-256(tool ‖ args))',
    },
    {
      title: 'Security Event Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Rings sealed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Security Sim — Concentric Docker & Winbox-Codex Dome',
  camera: { pos: [0, 9.8, 17.8], target: [0, 0.4, 0], fov: 42 },
  legend: [
    ['accent', 'Outer Ring: frontend_net'],
    ['amber', 'Middle Ring: SHA-256 Human Approval Airlock'],
    ['green', 'Inner Containment Dome (cap_drop: ALL / AppContainer)'],
    ['cyan', 'Confined /work Workspace Core'],
    ['red', 'Unreachable Host FS / Deflected Escape Probes'],
  ],
  modes: {
    label: 'Containment Mode',
    value: 'docker-linux',
    options: [
      { id: 'docker-linux', label: 'Dual-Network Docker Linux Sandbox' },
      { id: 'winbox-codex', label: 'Winbox-Codex Rust AppContainer (Windows)' },
      { id: 'adversarial-probes', label: '4 Escape / SSRF Probes Deflected' },
    ],
  },
  params: [
    { id: 'maxMemMb', label: 'Memory Cap', min: 256, max: 4096, step: 256, value: 1024, unit: 'MiB' },
    { id: 'approve', label: 'Human Airlock', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'approve' : 'deny') },
  ],
  simulate,
  build,
  draw,
  panel,
};
