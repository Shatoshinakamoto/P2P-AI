/**
 * File: site/assets/lab/scenes/stun-nat-hole-punching.js
 * Purpose: Structural Visual Lab scene — "STUN Discovery, NAT Hole Punching &
 *          Ed25519 Peer Verification (ADR-026)". Demonstrates how a P2P-AI node
 *          discovers its reflexive address using dual RFC 8489 STUN servers,
 *          compares Endpoint-Independent (cone) vs Endpoint-Dependent (symmetric)
 *          NAT mappings, exchanges candidates via `/v1/reach/*` rendezvous,
 *          executes simultaneous UDP hole punching or falls back to an encrypted
 *          ciphertext-only relay, and verifies the peer's TLS/Ed25519 identity.
 *
 * Inputs:  Validated parameters `{ rttMs, badKey }` and mode
 *          (`'cone' | 'symmetric'`).
 * Outputs: Pure snapshot timeline, Three.js network topology under `ctx.root`,
 *          projected labels, and NAT/crypto telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles.
 *   - CWE-20: parameters clamped and mode validated against allow-list.
 *   - CWE-400: bounded steps and fixed mesh pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['cone', 'symmetric']);

const NODES = {
  peerA: { x: -10.5, y: -1.0, z: 0, label: 'Node A (Caller)', color: 'accent' },
  natA: { x: -5.6, y: -1.0, z: 0, label: 'NAT A (EIM Cone)', color: 'border-strong' },
  stun1: { x: -2.4, y: 4.8, z: 0, label: 'STUN-1 (RFC 8489)', color: 'cyan' },
  stun2: { x: 2.4, y: 4.8, z: 0, label: 'STUN-2 (RFC 8489)', color: 'cyan' },
  rv: { x: 0, y: 1.5, z: 0, label: 'Gateway /v1/reach/*', color: 'amber' },
  relay: { x: 0, y: -4.6, z: 0, label: 'Encrypted Relay', color: 'violet' },
  natB: { x: 5.6, y: -1.0, z: 0, label: 'NAT B', color: 'border-strong' },
  peerB: { x: 10.5, y: -1.0, z: 0, label: 'Node B (Target)', color: 'green' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp inputs & allow-list mode (CWE-20).
  const rttMs = clamp(Math.round(Number(rawParams.rttMs) || 35), 10, 200);
  const badKey = Boolean(Number(rawParams.badKey ?? 0));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'cone';
  const punchable = mode === 'cone';

  const state = {
    mode,
    rttMs,
    badKey,
    natA: 'EIM (203.0.113.10:51420)',
    natB: punchable ? 'EIM (198.51.100.42:62104)' : 'EDM Symmetric (port changes per dst)',
    pathMode: 'discovering',
    identityStatus: 'pending',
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
    'Single UDP Socket Opened (ADR-026)',
    'Both Node A and Node B bind one local UDP socket. Keeping the same socket for STUN probing and peer QUIC/TLS guarantees the NAT mapping observed during STUN stays valid for hole punching.',
    2.2,
  );

  // Step 1: Dual STUN binding discovery
  state.flows = [
    { from: 'peerA', to: 'stun1', color: 'cyan', label: 'Binding Req 1' },
    { from: 'peerA', to: 'stun2', color: 'cyan', label: 'Binding Req 2' },
    { from: 'peerB', to: 'stun1', color: 'cyan', label: 'Binding Req 1' },
    { from: 'peerB', to: 'stun2', color: 'cyan', label: 'Binding Req 2' },
  ];
  state.log.push({ text: 'Node A: STUN-1 & STUN-2 both return 203.0.113.10:51420 (Cone/EIM)', cls: 'good' });
  state.log.push({
    text: punchable
      ? 'Node B: STUN-1 & STUN-2 both return 198.51.100.42:62104 (Cone/EIM)'
      : 'Node B: STUN-1 -> :62104, STUN-2 -> :63911 (Symmetric/EDM NAT!)',
    cls: punchable ? 'good' : 'warn',
  });
  push(
    'Dual RFC 8489 STUN Reflexive Binding Discovery',
    punchable
      ? 'Each node probes two independent STUN servers. Matching reflexive ports from both STUN servers confirm Endpoint-Independent (Cone) NAT on both sides — direct UDP hole punching is viable.'
      : 'Node B observes a DIFFERENT external port from STUN-1 (:62104) vs STUN-2 (:63911). Its NAT is Endpoint-Dependent (Symmetric), predicting that direct UDP hole punching will miss.',
    2.6,
  );

  // Step 2: Candidate exchange via Gateway /v1/reach/*
  state.flows = [
    { from: 'peerA', to: 'rv', color: 'amber', label: 'POST /v1/reach/connect' },
    { from: 'peerB', to: 'rv', color: 'amber', label: 'POST /v1/reach/answer' },
  ];
  state.log.push({ text: 'Signed candidate lists exchanged via /v1/reach/* rendezvous', cls: 'hot' });
  push(
    'Candidate Pairing via Gateway Rendezvous (/v1/reach/*)',
    'Node A posts its signed reflexive + relay candidates to /v1/reach/connect; Node B polls /v1/reach/inbox and replies via /v1/reach/answer. Only signed adverts with pinned Ed25519 keys are accepted.',
    2.3,
  );

  // Step 3: Simultaneous UDP hole punch attempt
  if (punchable) {
    state.pathMode = 'direct-punch';
    state.flows = [
      { from: 'peerA', to: 'peerB', color: 'green', label: `Punch (${rttMs} ms RTT)` },
      { from: 'peerB', to: 'peerA', color: 'green', label: 'Simultaneous Punch' },
    ];
    state.log.push({ text: `Direct UDP hole punch succeeded across NAT A <-> NAT B (${rttMs} ms)`, cls: 'good' });
    push(
      'Simultaneous UDP Hole Punch Succeeds',
      `Both peers transmit UDP probe packets at the synchronized target instant. Each outbound packet installs a pinhole in its own NAT, allowing the peer's packet through directly with ${rttMs} ms RTT.`,
      2.3,
    );
  } else {
    state.pathMode = 'punch-failed';
    state.flows = [
      { from: 'peerA', to: 'natB', color: 'red', label: 'Dropped by Symmetric NAT B' },
      { from: 'peerB', to: 'natA', color: 'red', label: 'Port mismatch' },
    ];
    state.log.push({ text: 'Direct UDP punch dropped by Symmetric NAT B -> falling back to relay', cls: 'warn' });
    push(
      'Symmetric NAT Drops Direct Punch',
      'Because NAT B assigns a fresh unpredictable port for Node A\'s IP, packets aimed at STUN port :62104 are dropped. P2P-AI detects the bounded punch timeout and switches to the encrypted relay path.',
      2.4,
    );

    state.pathMode = 'relay';
    state.flows = [
      { from: 'peerA', to: 'relay', color: 'violet', label: 'TLS 1.3 Ciphertext' },
      { from: 'relay', to: 'peerB', color: 'violet', label: `Relayed (~${Math.round(rttMs * 1.65)} ms)` },
    ];
    state.log.push({ text: `Encrypted relay active (~${Math.round(rttMs * 1.65)} ms RTT, relay sees ciphertext only)`, cls: 'good' });
    push(
      'Ciphertext-Only Relay Fallback Established',
      `Traffic routes through the relay at ~${Math.round(rttMs * 1.65)} ms RTT. End-to-end TLS 1.3 terminates inside Node A and Node B — the relay forwards opaque frames and cannot inspect prompts or tokens.`,
      2.4,
    );
  }

  // Step 4: TLS 1.3 / Ed25519 Peer Identity Verification
  if (badKey) {
    state.identityStatus = 'REJECTED (Ed25519 mismatch)';
    state.flows = [{ from: 'peerB', to: 'peerA', color: 'red', label: 'Ed25519 Pin Mismatch!' }];
    state.log.push({ text: 'SECURITY: peer public key failed Ed25519 pin check -> connection closed', cls: 'bad' });
    push(
      'Ed25519 Identity Check Fails Closed',
      'The remote endpoint presented a key whose SHA-256 peer ID does not match the signed rendezvous advert. Node A immediately aborts the TLS 1.3 handshake before sending any workload bytes.',
      2.6,
    );
  } else {
    state.identityStatus = 'VERIFIED (TLS 1.3 + Ed25519)';
    state.flows = punchable
      ? [{ from: 'peerA', to: 'peerB', color: 'green', label: 'Mutual Ed25519 Verified' }]
      : [
          { from: 'peerA', to: 'relay', color: 'green', label: 'E2E Verified' },
          { from: 'relay', to: 'peerB', color: 'green', label: 'E2E Verified' },
        ];
    state.log.push({ text: 'Mutual TLS 1.3 / Ed25519 identity verified · session ready', cls: 'good' });
    push(
      'Mutual TLS 1.3 & Ed25519 Peer Identity Verified',
      'Both peers verify each other\'s Ed25519 public key against the pinned peer IDs from the signed rendezvous adverts. Authenticated P2P inference or sync frames now flow end-to-end.',
      2.4,
    );
  }

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const meshes = {};
  for (const [id, n] of Object.entries(NODES)) {
    const isNat = id === 'natA' || id === 'natB';
    const isServer = id === 'stun1' || id === 'stun2' || id === 'rv' || id === 'relay';
    const m = isNat
      ? ctx.box(0.45, 5.4, 2.2, 'border-strong', { opacity: 0.65 })
      : isServer
        ? new THREE.Mesh(new THREE.CylinderGeometry(0.85, 0.85, 1.2, 20), ctx.mat(n.color, { opacity: 0.85 }))
        : ctx.box(2.0, 1.5, 1.5, n.color, { opacity: 0.88 });
    m.position.set(n.x, n.y, n.z);
    g.add(m);
    meshes[id] = m;
  }

  // Guide lines
  g.add(ctx.line([[NODES.peerA.x, NODES.peerA.y, 0], [NODES.peerB.x, NODES.peerB.y, 0]], 'border-strong', 0.35));
  g.add(ctx.line([[NODES.peerA.x, NODES.peerA.y, 0], [NODES.relay.x, NODES.relay.y, 0], [NODES.peerB.x, NODES.peerB.y, 0]], 'violet', 0.3));

  const pkts = [];
  for (let i = 0; i < 4; i += 1) {
    const pk = ctx.box(0.48, 0.48, 0.48, 'cyan', { emissive: 0.65 });
    pk.visible = false;
    g.add(pk);
    pkts.push(pk);
  }
  return { meshes, pkts };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const n = NODES[id];
    const isRelayOn = id === 'relay' && to.pathMode === 'relay';
    const isNatBad = id === 'natB' && to.pathMode === 'punch-failed';
    ctx.paint(m, isNatBad ? 'red' : isRelayOn ? 'violet' : n.color, {
      opacity: id === 'relay' && !isRelayOn ? 0.35 : 0.88,
      emissive: isRelayOn || isNatBad ? 0.45 : 0.1,
    });
    let sub = '';
    if (id === 'natA') sub = 'EIM Cone';
    if (id === 'natB') sub = to.mode === 'cone' ? 'EIM Cone' : 'Symmetric EDM';
    if (id === 'peerA') sub = to.natA;
    if (id === 'peerB') sub = to.identityStatus.startsWith('REJECTED') ? 'BAD KEY' : to.mode === 'cone' ? '198.51.100.42:62104' : 'Port randomizes';
    ctx.label(`n-${id}`)
      .set(n.label, sub, isNatBad || (id === 'peerB' && to.identityStatus.startsWith('REJECTED')) ? 'bad' : isRelayOn ? 'hot' : 'plain')
      .at(n.x, n.y + (id.startsWith('nat') ? 3.2 : 1.3), 0.5)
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
    pk.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) + Math.sin(k * Math.PI) * 0.75, 0.5);
    ctx.paint(pk, fl.color, { emissive: 0.7 });
    ctx.label(`fl-${i}`)
      .set(fl.label, '', fl.color === 'red' ? 'bad' : 'packet')
      .at(pk.position.x, pk.position.y + 0.7, 0.6)
      .show();
  }
}

function panel(to) {
  const effectiveRtt = to.pathMode === 'relay' ? Math.round(to.rttMs * 1.65) : to.rttMs;
  return [
    {
      title: 'NAT & Transport State',
      kv: [
        ['Node A NAT', to.natA, 'good'],
        ['Node B NAT', to.natB, to.mode === 'cone' ? 'good' : 'warn'],
        ['active path', to.pathMode, to.pathMode === 'direct-punch' ? 'good' : to.pathMode === 'relay' ? 'hot' : to.pathMode === 'punch-failed' ? 'warn' : ''],
        ['effective RTT', `${effectiveRtt} ms`],
        ['peer identity', to.identityStatus, to.identityStatus.startsWith('VERIFIED') ? 'good' : to.identityStatus.startsWith('REJECTED') ? 'bad' : ''],
      ],
    },
    {
      title: 'STUN & Pinning Equations',
      formula: 'Cone (EIM):      map(STUN_1) == map(STUN_2)  => punchable\nSymmetric (EDM): map(STUN_1) != map(STUN_2)  => relay\nIdentity check:  SHA-256(Ed25519_pub)[:40] == peer_id\nRelay secrecy:   TLS 1.3 terminates at Node A <-> Node B',
    },
    {
      title: 'Discovery Log',
      log: to.log.length ? to.log : [{ text: 'Socket ready…', cls: '' }],
    },
  ];
}

export default {
  title: 'STUN Discovery, NAT Hole Punching & Ed25519 Verification',
  camera: { pos: [0, 1.5, 25], target: [0, 0.2, 0], fov: 42 },
  legend: [
    ['accent', 'Node A'],
    ['green', 'Node B / punched path'],
    ['cyan', 'Dual RFC 8489 STUN servers'],
    ['amber', 'Gateway /v1/reach/* rendezvous'],
    ['violet', 'Ciphertext-only relay fallback'],
    ['red', 'Symmetric NAT drop / bad Ed25519 key'],
  ],
  modes: {
    label: 'NAT Topology',
    value: 'cone',
    options: [
      { id: 'cone', label: 'Cone / EIM NAT (Direct Hole Punch)' },
      { id: 'symmetric', label: 'Symmetric / EDM NAT (Encrypted Relay Fallback)' },
    ],
  },
  params: [
    { id: 'rttMs', label: 'Direct WAN RTT', min: 10, max: 200, step: 5, value: 35, unit: 'ms' },
    { id: 'badKey', label: 'Simulate Spoofed Key', min: 0, max: 1, step: 1, value: 0, format: (v) => (v ? 'yes (reject)' : 'no') },
  ],
  simulate,
  build,
  draw,
  panel,
};
