/**
 * File: site/assets/lab/scenes-gemini/stun-nat-hole-punching.js
 * Purpose: Gemini 3D Packet & Math Simulation — "STUN Reflexive Port Delta,
 *          NAT Hole-Punching Constellation & Ed25519 Verification (ADR-026)".
 *          Visualizes dual RFC 8489 STUN beacons and a Gateway `/v1/reach/*`
 *          rendezvous orbiting above two 3D NAT firewall planes, animating
 *          parabolic UDP Binding probes, symmetric port-stride divergence
 *          (`Δport = |p2 - p1|`), simultaneous UDP hole-punch timing convergence,
 *          ciphertext-only relay fallback RTT penalty, and mutual TLS 1.3 +
 *          Ed25519 key-pin handshake.
 *
 * Inputs:  Validated parameters `{ rttMs, portStride, spoofKey }` and mode
 *          (`'cone' | 'symmetric' | 'double-symmetric'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline, 3D curved arc conduits and packet pools under
 *          `ctx.root`, projected labels, and NAT/RTT mathematical panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters defensively clamped; mode validated against allow-list.
 *   - CWE-400: fixed mesh/tube pools allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['cone', 'symmetric', 'double-symmetric']);

const P = {
  A: new THREE.Vector3(-9.5, -0.6, 1.2),
  natA: new THREE.Vector3(-5.2, -0.6, 0.8),
  B: new THREE.Vector3(9.5, -0.6, -1.2),
  natB: new THREE.Vector3(5.2, -0.6, -0.8),
  S1: new THREE.Vector3(-3.2, 5.6, -2.0),
  S2: new THREE.Vector3(3.2, 5.6, -2.0),
  RV: new THREE.Vector3(0, 3.6, 1.8),
  RL: new THREE.Vector3(0, -4.6, 0),
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user inputs & allow-list mode (CWE-20).
  const rttMs = clamp(Math.round(Number(rawParams.rttMs) || 38), 10, 220);
  const portStride = clamp(Math.round(Number(rawParams.portStride) || 128), 1, 1024);
  const spoofKey = Boolean(Number(rawParams.spoofKey ?? 0));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'cone';

  const deltaA = mode === 'double-symmetric' ? portStride : 0;
  const deltaB = mode === 'cone' ? 0 : portStride;
  const punchable = deltaA === 0 && deltaB === 0;
  const relayRttMs = Math.round(rttMs * 1.62 + 12);
  const effectiveRtt = punchable ? rttMs : relayRttMs;
  const punchSuccessProb = punchable ? 0.98 : Math.max(0.01, 1 / (1 + (deltaA + deltaB) * 0.45));

  const state = {
    mode,
    rttMs,
    relayRttMs,
    effectiveRtt,
    deltaA,
    deltaB,
    punchable,
    punchSuccessProb,
    spoofKey,
    phase: 'init', // init | stun | reach | punch-ok | punch-miss | relay | verified | rejected
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => { steps.push({ title, text, dur, snap: snap(state) }); };

  push(
    '3D NAT Traversal Constellation Ready',
    `Evaluating direct UDP hole punching vs encrypted relay fallback. NAT port divergence: Δp_A = ${deltaA}, Δp_B = ${deltaB}; theoretical blind-punch probability = ${(punchSuccessProb * 100).toFixed(1)}%.`,
    2.2,
  );

  state.phase = 'stun';
  state.log.push({ text: `STUN-1 & STUN-2: Node A Δp=${deltaA} (${deltaA === 0 ? 'EIM Cone' : 'EDM Sym'})`, cls: deltaA === 0 ? 'good' : 'warn' });
  state.log.push({ text: `STUN-1 & STUN-2: Node B Δp=${deltaB} (${deltaB === 0 ? 'EIM Cone' : 'EDM Sym'})`, cls: deltaB === 0 ? 'good' : 'warn' });
  push(
    'Dual RFC 8489 STUN Probes Measure Port Stride Δp',
    `Both nodes send Binding Requests with FINGERPRINT + 96-bit transaction IDs to STUN-1 and STUN-2 from one bound UDP socket. ${punchable ? 'Both observe Δp = 0 (stable Endpoint-Independent mapping).' : `Observed port divergence Δp_B = +${deltaB} proves Endpoint-Dependent (Symmetric) NAT.`}`,
    2.4,
  );

  state.phase = 'reach';
  state.log.push({ text: 'Signed candidate vectors exchanged via /v1/reach/{connect,answer}', cls: 'hot' });
  push(
    'Signed Candidate Pairing over Gateway /v1/reach/*',
    'Peers exchange Ed25519-signed host, reflexive, and relay candidates via the gateway rendezvous (/v1/reach/register, /inbox, /answer, /connect) with strict TTL expiry and replay protection.',
    2.2,
  );

  if (punchable) {
    state.phase = 'punch-ok';
    state.log.push({ text: `Simultaneous UDP punch converged in 1 RTT (${rttMs} ms)`, cls: 'good' });
    push(
      `Simultaneous Hole Punch Converges (${rttMs} ms RTT)`,
      `Both NAT A and NAT B install outbound stateful pinholes for the paired reflexive endpoints. Packets flow peer-to-peer directly over UDP/QUIC with zero relay latency overhead.`,
      2.3,
    );
  } else {
    state.phase = 'punch-miss';
    state.log.push({ text: `Direct punch missed (Δp=${deltaA + deltaB}) -> bounded timeout -> relay`, cls: 'warn' });
    push(
      `Symmetric Port Stride (Δp = ${deltaA + deltaB}) Defeats Direct Punch`,
      `Predicted blind-punch hit rate is only ${(punchSuccessProb * 100).toFixed(1)}%. NAT rejects mismatched external source ports; P2P-AI falls back cleanly to the ciphertext-only relay.`,
      2.3,
    );

    state.phase = 'relay';
    state.log.push({ text: `Encrypted relay active: ${relayRttMs} ms (+${relayRttMs - rttMs} ms penalty)`, cls: 'hot' });
    push(
      `Ciphertext-Only Relay Active (${relayRttMs} ms RTT)`,
      `End-to-end TLS 1.3 wraps every P2P frame before entering the relay (+${relayRttMs - rttMs} ms latency overhead). The relay sees only opaque ciphertext and routing IDs.`,
      2.2,
    );
  }

  if (spoofKey) {
    state.phase = 'rejected';
    state.log.push({ text: 'CRITICAL: Ed25519 raw public key != signed peer_id -> ABORTED', cls: 'bad' });
    push(
      'Ed25519 Key Pin Mismatch -> Handshake Aborted',
      'The peer TLS 1.3 raw public key (RFC 7250) failed SHA-256 peer_id pinning against the signed rendezvous advert. Connection terminated with 0 application bytes sent.',
      2.6,
    );
  } else {
    state.phase = 'verified';
    state.log.push({ text: `TLS 1.3 + Ed25519 mutual pin verified · ${effectiveRtt} ms ready`, cls: 'good' });
    push(
      `Mutual TLS 1.3 + Ed25519 Verified (${effectiveRtt} ms)`,
      `Both peers cryptographically pin each other's Ed25519 identity. Authenticated inference and workspace draft sync packets now stream over the ${punchable ? 'direct punched' : 'encrypted relay'} link.`,
      2.5,
    );
  }

  return { initial, steps };
}

function makeArc(ctx, a, b, lift, color, opacity = 0.45) {
  const mid = a.clone().lerp(b, 0.5);
  mid.y += lift;
  const curve = new THREE.CatmullRomCurve3([a, mid, b]);
  const mesh = new THREE.Mesh(
    new THREE.TubeGeometry(curve, 24, 0.045, 8, false),
    ctx.mat(color, { opacity, emissive: 0.3 }),
  );
  return { curve, mesh };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Peer A and Peer B + Identity verification torus rings
  const nodeA = ctx.box(1.9, 1.5, 1.5, 'accent', { opacity: 0.9, emissive: 0.2 });
  nodeA.position.copy(P.A);
  g.add(nodeA);

  const nodeB = ctx.box(1.9, 1.5, 1.5, 'green', { opacity: 0.9, emissive: 0.2 });
  nodeB.position.copy(P.B);
  g.add(nodeB);

  const idHaloA = new THREE.Mesh(new THREE.TorusGeometry(1.5, 0.06, 8, 28), ctx.mat('green', { opacity: 0.3 }));
  idHaloA.rotation.x = Math.PI / 2;
  idHaloA.position.copy(P.A);
  g.add(idHaloA);

  const idHaloB = new THREE.Mesh(new THREE.TorusGeometry(1.5, 0.06, 8, 28), ctx.mat('green', { opacity: 0.3 }));
  idHaloB.rotation.x = Math.PI / 2;
  idHaloB.position.copy(P.B);
  g.add(idHaloB);

  // Dual translucent NAT firewall walls
  const natA = ctx.box(0.32, 5.2, 3.6, 'border-strong', { opacity: 0.5 });
  natA.position.copy(P.natA);
  g.add(natA);
  const natB = ctx.box(0.32, 5.2, 3.6, 'border-strong', { opacity: 0.5 });
  natB.position.copy(P.natB);
  g.add(natB);

  // Overhead STUN-1, STUN-2, Rendezvous, and bottom Relay octahedra
  const s1 = new THREE.Mesh(new THREE.OctahedronGeometry(0.68, 0), ctx.mat('cyan', { emissive: 0.5 }));
  s1.position.copy(P.S1);
  g.add(s1);
  const s2 = new THREE.Mesh(new THREE.OctahedronGeometry(0.68, 0), ctx.mat('cyan', { emissive: 0.5 }));
  s2.position.copy(P.S2);
  g.add(s2);
  const rv = new THREE.Mesh(new THREE.OctahedronGeometry(0.75, 0), ctx.mat('amber', { emissive: 0.5 }));
  rv.position.copy(P.RV);
  g.add(rv);
  const rl = new THREE.Mesh(new THREE.OctahedronGeometry(0.8, 0), ctx.mat('violet', { emissive: 0.45 }));
  rl.position.copy(P.RL);
  g.add(rl);

  // Pre-built curved conduits
  const arcs = {
    aS1: makeArc(ctx, P.A, P.S1, 1.5, 'cyan', 0.55),
    aS2: makeArc(ctx, P.A, P.S2, 1.8, 'cyan', 0.55),
    bS1: makeArc(ctx, P.B, P.S1, 1.8, 'cyan', 0.55),
    bS2: makeArc(ctx, P.B, P.S2, 1.5, 'cyan', 0.55),
    aRv: makeArc(ctx, P.A, P.RV, 1.2, 'amber', 0.55),
    bRv: makeArc(ctx, P.B, P.RV, 1.2, 'amber', 0.55),
    direct: makeArc(ctx, P.A, P.B, 0.9, 'green', 0.65),
    aRl: makeArc(ctx, P.A, P.RL, -1.0, 'violet', 0.6),
    rlB: makeArc(ctx, P.RL, P.B, -1.0, 'violet', 0.6),
  };
  for (const a of Object.values(arcs)) {
    a.mesh.visible = false;
    g.add(a.mesh);
  }

  // Reusable animated packet spheres
  const pkts = Array.from({ length: 6 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.28, 12, 10), ctx.mat('cyan', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { nodeA, nodeB, idHaloA, idHaloB, natA, natB, s1, s2, rv, rl, arcs, pkts };
}

function draw(view, _from, to, k, ctx) {
  const spin = k * Math.PI * 1.5;
  view.s1.rotation.y = spin;
  view.s2.rotation.y = -spin;
  view.rv.rotation.y = spin * 0.8;
  view.rl.rotation.y = -spin * 0.8;

  ctx.label('s1').set('STUN-1', 'RFC 8489', 'plain').at(P.S1.x, P.S1.y + 1.1, P.S1.z).show();
  ctx.label('s2').set('STUN-2', 'RFC 8489', 'plain').at(P.S2.x, P.S2.y + 1.1, P.S2.z).show();
  ctx.label('rv').set('Gateway /v1/reach/*', 'Signed candidates', 'warn').at(P.RV.x, P.RV.y + 1.15, P.RV.z).show();
  ctx.label('rl').set('Encrypted Relay', to.phase === 'relay' || (to.phase === 'verified' && !to.punchable) ? `ACTIVE · ${to.relayRttMs} ms` : 'standby', to.phase === 'relay' ? 'hot' : 'plain').at(P.RL.x, P.RL.y - 1.2, P.RL.z).show();
  ctx.label('nA').set('Node A', to.deltaA === 0 ? 'EIM Cone (Δp=0)' : `Sym NAT (Δp=+${to.deltaA})`, 'plain').at(P.A.x, P.A.y + 1.4, P.A.z).show();
  ctx.label('nB').set('Node B', to.phase === 'rejected' ? 'KEY PIN MISMATCH' : to.deltaB === 0 ? 'EIM Cone (Δp=0)' : `Sym NAT (Δp=+${to.deltaB})`, to.phase === 'rejected' ? 'bad' : 'plain').at(P.B.x, P.B.y + 1.4, P.B.z).show();
  ctx.label('natA').set('NAT A', to.deltaA === 0 ? 'Cone' : 'Symmetric', to.deltaA ? 'warn' : 'plain').at(P.natA.x, P.natA.y + 3.1, P.natA.z).show();
  ctx.label('natB').set('NAT B', to.deltaB === 0 ? 'Cone' : 'Symmetric', to.phase === 'punch-miss' ? 'bad' : to.deltaB ? 'warn' : 'plain').at(P.natB.x, P.natB.y + 3.1, P.natB.z).show();

  const isVerified = to.phase === 'verified';
  const isRejected = to.phase === 'rejected';
  ctx.paint(view.idHaloA, isRejected ? 'red' : isVerified ? 'green' : 'muted', { opacity: isVerified || isRejected ? 0.9 : 0.25, emissive: isVerified || isRejected ? 0.65 : 0 });
  ctx.paint(view.idHaloB, isRejected ? 'red' : isVerified ? 'green' : 'muted', { opacity: isVerified || isRejected ? 0.9 : 0.25, emissive: isVerified || isRejected ? 0.65 : 0 });
  view.idHaloA.rotation.z = spin;
  view.idHaloB.rotation.z = -spin;

  ctx.paint(view.natB, to.phase === 'punch-miss' ? 'red' : to.deltaB ? 'amber' : 'border-strong', { opacity: to.phase === 'punch-miss' ? 0.8 : 0.48 });
  ctx.paint(view.natA, to.deltaA ? 'amber' : 'border-strong', { opacity: 0.48 });

  // Toggle visible arcs per phase
  const { arcs, pkts } = view;
  const showStun = to.phase === 'stun';
  const showReach = to.phase === 'reach';
  const showDirect = to.phase === 'punch-ok' || (to.punchable && (isVerified || isRejected));
  const showRelay = to.phase === 'relay' || (!to.punchable && (isVerified || isRejected));

  arcs.aS1.mesh.visible = showStun;
  arcs.aS2.mesh.visible = showStun;
  arcs.bS1.mesh.visible = showStun;
  arcs.bS2.mesh.visible = showStun;
  arcs.aRv.mesh.visible = showReach;
  arcs.bRv.mesh.visible = showReach;
  arcs.direct.mesh.visible = showDirect || to.phase === 'punch-miss';
  arcs.aRl.mesh.visible = showRelay;
  arcs.rlB.mesh.visible = showRelay;
  ctx.paint(arcs.direct.mesh, to.phase === 'punch-miss' || isRejected ? 'red' : 'green', { opacity: 0.65, emissive: 0.35 });

  // Place packets along active curves
  for (const o of pkts) o.visible = false;
  const move = (idx, curve, u, color) => {
    pkts[idx].visible = true;
    pkts[idx].position.copy(curve.getPoint(clamp(u, 0, 1)));
    ctx.paint(pkts[idx], color, { emissive: 0.85 });
  };
  if (showStun) {
    move(0, arcs.aS1.curve, k, 'cyan');
    move(1, arcs.aS2.curve, k, 'cyan');
    move(2, arcs.bS1.curve, k, 'cyan');
    move(3, arcs.bS2.curve, k, 'cyan');
  } else if (showReach) {
    move(0, arcs.aRv.curve, k, 'amber');
    move(1, arcs.bRv.curve, k, 'amber');
  } else if (to.phase === 'punch-miss') {
    move(0, arcs.direct.curve, Math.min(0.68, k * 0.85), 'red');
    move(1, arcs.direct.curve, Math.max(0.32, 1 - k * 0.85), 'red');
  } else if (showDirect) {
    const col = isRejected ? 'red' : 'green';
    move(0, arcs.direct.curve, k, col);
    move(1, arcs.direct.curve, 1 - k, col);
  } else if (showRelay) {
    const col = isRejected ? 'red' : isVerified ? 'green' : 'violet';
    move(0, arcs.aRl.curve, k, col);
    move(1, arcs.rlB.curve, k, col);
    move(2, arcs.rlB.curve, 1 - k, col);
    move(3, arcs.aRl.curve, 1 - k, col);
  }
}

function panel(to) {
  return [
    {
      title: 'NAT Port Divergence & RTT',
      meter: {
        total: Math.max(1, to.relayRttMs + 20),
        parts: [
          { value: to.rttMs, cls: 'ok' },
          { value: to.punchable ? 0 : to.relayRttMs - to.rttMs, cls: 'over' },
        ],
        left: `effective RTT ${to.effectiveRtt} ms`,
        right: to.punchable ? '0 ms relay penalty' : `+${to.relayRttMs - to.rttMs} ms via relay`,
      },
    },
    {
      kv: [
        ['port stride Δp_A / Δp_B', `${to.deltaA} / ${to.deltaB}`, to.punchable ? 'good' : 'warn'],
        ['direct punch prob', `${(to.punchSuccessProb * 100).toFixed(1)}%`, to.punchable ? 'good' : 'bad'],
        ['active transport', to.punchable ? 'Direct UDP/QUIC Punch' : 'Ciphertext-Only Relay', to.punchable ? 'good' : 'hot'],
        ['Ed25519 RFC 7250 pin', to.phase === 'verified' ? 'MUTUALLY VERIFIED' : to.phase === 'rejected' ? 'REJECTED (MITM blocked)' : 'pending', to.phase === 'verified' ? 'good' : to.phase === 'rejected' ? 'bad' : ''],
      ],
    },
    {
      title: 'NAT & Cryptographic Equations',
      formula: 'Δp_X     = |port(STUN_2) - port(STUN_1)|\nPunch    ⇔ Δp_A == 0 ∧ Δp_B == 0\nRTT_rel  ≈ 1.62 · RTT_dir + 12 ms  (ciphertext only)\nPeerID   = SHA-256(Ed25519_pub)[:40]  (RFC 7250 pin)',
    },
    {
      title: 'Traversal Telemetry',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Ready to probe STUN…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Math Simulation — STUN NAT Punching & Relay',
  camera: { pos: [0, 6.2, 23.5], target: [0, 0.2, 0], fov: 42 },
  legend: [
    ['cyan', 'Dual RFC 8489 STUN Binding Arcs'],
    ['amber', 'Gateway /v1/reach/* Signed Candidate Exchange'],
    ['green', 'Direct Punched UDP/QUIC + Ed25519 Verified'],
    ['violet', 'Ciphertext-Only Relay Conduit'],
    ['red', 'Symmetric NAT Drop / Ed25519 Key Mismatch'],
  ],
  modes: {
    label: 'NAT Pairing',
    value: 'cone',
    options: [
      { id: 'cone', label: 'Cone <-> Cone (Δp = 0, Direct Punch)' },
      { id: 'symmetric', label: 'Cone <-> Symmetric (Encrypted Relay)' },
      { id: 'double-symmetric', label: 'Symmetric <-> Symmetric (Relay Only)' },
    ],
  },
  params: [
    { id: 'rttMs', label: 'Direct RTT', min: 10, max: 220, step: 10, value: 38, unit: 'ms' },
    { id: 'portStride', label: 'Symmetric Δp', min: 1, max: 1024, step: 32, value: 128, unit: 'ports' },
    { id: 'spoofKey', label: 'Tamper Peer Key', min: 0, max: 1, step: 1, value: 0, format: (v) => (v ? 'yes (abort)' : 'no') },
  ],
  simulate,
  build,
  draw,
  panel,
};
