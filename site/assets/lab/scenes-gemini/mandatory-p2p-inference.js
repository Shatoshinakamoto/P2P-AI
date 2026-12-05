/**
 * File: site/assets/lab/scenes-gemini/mandatory-p2p-inference.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Mandatory P2P Inference Packet
 *          Telemetry & Firewall Isolation". Models end-to-end token latency,
 *          Ed25519 canonical command signing overhead, outbound heartbeat polling
 *          jitter, SSE streaming cadence, and zero-bypass network segmentation
 *          (`GATEWAY_P2P_ONLY=true`) in a 3D multi-tier packet corridor with
 *          curved TubeGeometry conduits and a live firewall deflection shield.
 *
 * Inputs:  Validated parameters `{ tokens, heartbeatMs, tps }` and mode
 *          (`'healthy' | 'node-offline' | 'bypass-probe'`) from `LabPlayer`.
 * Outputs: Deterministic snapshot timeline, pre-allocated 3D meshes/tubes under
 *          `ctx.root`, projected labels, and latency/security math telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; all labels/tables created via `LabPlayer` APIs.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed packet/pulse pools allocated once in `build()` (zero GPU
 *     allocations inside `draw()`).
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap, rng } from '../core.js';

const VALID_MODES = new Set(['healthy', 'node-offline', 'bypass-probe']);

const STATIONS = [
  { id: 'client', label: 'Client / Web', x: -11.5, y: 0.4, z: 1.6, color: 'accent' },
  { id: 'ingress', label: 'Ingress :8080', x: -7.2, y: 0.8, z: -0.8, color: 'cyan' },
  { id: 'gateway', label: 'Go Gateway', x: -2.2, y: 1.2, z: 0.6, color: 'violet' },
  { id: 'nodeport', label: 'Node Port :8090', x: 3.0, y: 1.2, z: -0.6, color: 'cyan' },
  { id: 'node', label: 'P2P-AI-Node', x: 8.0, y: 0.8, z: 0.8, color: 'green' },
  { id: 'engine', label: 'Local Ollama/NEXUS', x: 12.6, y: 0.4, z: -1.0, color: 'amber' },
];
const CANARY_POS = new THREE.Vector3(-2.2, -4.2, 2.2);

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user inputs and validate mode allow-list (CWE-20).
  const tokens = clamp(Math.round(Number(rawParams.tokens) || 128), 32, 512);
  const heartbeatMs = clamp(Math.round(Number(rawParams.heartbeatMs) || 250), 50, 1000);
  const tps = clamp(Number(rawParams.tps) || 110, 10, 200);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'healthy';

  const rand = rng(42 + tokens + heartbeatMs);
  const hex12 = () => Array.from({ length: 12 }, () => '0123456789abcdef'[Math.floor(rand() * 16)]).join('');

  const sigMs = 0.45; // Ed25519 sign + verify
  const pollWaitMs = heartbeatMs * 0.5; // expected uniform arrival wait
  const prefillMs = 73.0; // measured TandemForge GPU short TTFT baseline
  const decodeMs = (tokens / tps) * 1000;
  const totalMs = sigMs + pollWaitMs + prefillMs + decodeMs;
  const itlMs = 1000 / tps;

  const state = {
    mode,
    tokens,
    heartbeatMs,
    tps,
    sigMs,
    pollWaitMs,
    prefillMs,
    decodeMs,
    totalMs,
    itlMs,
    reqId: `req-${hex12().slice(0, 8)}`,
    sigHex: hex12(),
    stageIdx: 0,
    nodeOnline: mode !== 'node-offline',
    shieldFlash: false,
    bypassDrops: 0,
    streamRatio: 0,
    packetPhase: 'idle', // idle | forward | bypass | fail503 | stream | done
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 1.9) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.shieldFlash = false;
  };

  push(
    '3D Zero-Bypass Inference Corridor Armed',
    `GATEWAY_P2P_ONLY=true with expected poll wait E[t_poll] = ${pollWaitMs.toFixed(0)} ms, Ed25519 sign/verify = ${sigMs} ms, and decode rate = ${tps} tok/s (ITL = ${itlMs.toFixed(1)} ms).`,
    2.3,
  );

  // Step 1: Client -> Ingress -> Gateway auth
  state.stageIdx = 2;
  state.packetPhase = 'forward';
  state.log.push({ text: `[${state.reqId}] Client -> Ingress -> Gateway auth & quota OK`, cls: 'hot' });
  push(
    'Ingress Proxy -> Go Gateway Admission',
    `Fixed-upstream ingress forwards POST /v1/chat/completions (${state.reqId}) over web_control to the Go gateway. API key scope, model entitlement, and token budget are verified before queueing.`,
    1.9,
  );

  if (mode === 'bypass-probe') {
    state.shieldFlash = true;
    state.bypassDrops = 3;
    state.packetPhase = 'bypass';
    state.log.push({ text: 'FIREWALL SHIELD: 3 direct Gateway -> Ollama canary probes dropped (0 B)', cls: 'bad' });
    push(
      'Firewall Shield Deflects Direct Ollama Bypass',
      'Simulated bypass packets aimed at the legacy Ollama canary on direct_ollama collide with the dual-network firewall plane (0 bytes delivered). Only the signed :8090 node conduit exists.',
      2.4,
    );
  }

  if (mode === 'node-offline') {
    state.stageIdx = 3;
    state.packetPhase = 'fail503';
    state.log.push({ text: 'Heartbeat silence exceeded -> 0 eligible peers -> HTTP 503', cls: 'bad' });
    push(
      'Node Heartbeat Expired -> Fail-Closed HTTP 503',
      'No attached node has heartbeated within the grace window. Rather than falling back to local Ollama, the gateway immediately emits a bounded HTTP 503 error wave back to the client.',
      2.5,
    );
    return { initial, steps };
  }

  // Step 2: Ed25519 Canonical Command Signing
  state.stageIdx = 3;
  state.packetPhase = 'forward';
  state.log.push({ text: `Ed25519 sig ${state.sigHex}… queued on :8090 (${sigMs} ms)`, cls: 'good' });
  push(
    'Ed25519 Command Signing & Nonce Binding (:8090)',
    `Gateway computes Ed25519 signature ${state.sigHex}… over canonical command bytes (job ID, correlation ID, model digest, nonce, expiry) in ${sigMs} ms and stages it on node port :8090.`,
    2.0,
  );

  // Step 3: Outbound Node Heartbeat Pull + Local Policy
  state.stageIdx = 4;
  state.packetPhase = 'forward';
  state.log.push({ text: `Node pulled job in ~${pollWaitMs.toFixed(0)} ms · Ed25519 + replay cache OK`, cls: 'good' });
  push(
    'Outbound Node Poll & Replay-Cache Verification',
    `The P2P-AI-Node pulls the signed command on its outbound heartbeat (~${pollWaitMs.toFixed(0)} ms mean wait), checks the pinned gateway public key, inserts the nonce into its bounded replay cache, and passes local VRAM/CPU admission.`,
    2.1,
  );

  // Step 4: Provider-Local Engine Prefill & SSE Token Stream
  state.stageIdx = 5;
  state.streamRatio = 0.5;
  state.packetPhase = 'stream';
  state.log.push({ text: `Local engine prefill ${prefillMs} ms + streaming @ ${tps} tok/s`, cls: 'hot' });
  push(
    `Local Engine Execution & SSE Token Stream (${tps} tok/s)`,
    `Only P2P-AI-Node reaches provider_backend (127.0.0.1:11434). Prefill completes in ${prefillMs} ms and SSE token frames stream back along the return conduit every ${itlMs.toFixed(1)} ms.`,
    2.2,
  );

  // Step 5: Completed request
  state.streamRatio = 1.0;
  state.packetPhase = 'done';
  state.log.push({ text: `200 OK · ${tokens} tok in ${(totalMs / 1000).toFixed(2)} s · 0 direct bypass bytes`, cls: 'good' });
  push(
    `Inference Complete · ${(totalMs / 1000).toFixed(2)} s Total Wall Time`,
    `All ${tokens} tokens delivered to the client with end-to-end correlation ${state.reqId}. Direct Gateway -> Ollama traffic remained strictly 0 bytes throughout.`,
    2.5,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const positions = STATIONS.map((s) => new THREE.Vector3(s.x, s.y, s.z));
  const stationMeshes = [];
  const halos = [];

  for (let i = 0; i < STATIONS.length; i += 1) {
    const s = STATIONS[i];
    const m = i === 2 || i === 4
      ? new THREE.Mesh(new THREE.OctahedronGeometry(1.15, 0), ctx.mat(s.color, { opacity: 0.9, emissive: 0.25 }))
      : ctx.box(1.9, 1.35, 1.35, s.color, { opacity: 0.88, emissive: 0.15 });
    m.position.copy(positions[i]);
    g.add(m);
    stationMeshes.push(m);

    const halo = new THREE.Mesh(new THREE.TorusGeometry(1.45, 0.05, 8, 28), ctx.mat(s.color, { opacity: 0.35 }));
    halo.rotation.x = Math.PI / 2;
    halo.position.copy(positions[i]);
    g.add(halo);
    halos.push(halo);
  }

  // Curved forward conduit tube through all 6 stations
  const fwdCurve = new THREE.CatmullRomCurve3(positions);
  const fwdTube = new THREE.Mesh(
    new THREE.TubeGeometry(fwdCurve, 64, 0.08, 8, false),
    ctx.mat('cyan', { opacity: 0.45, emissive: 0.25 }),
  );
  g.add(fwdTube);

  // Curved SSE return stream conduit arching cleanly above
  const retPts = [...positions].reverse().map((p) => new THREE.Vector3(p.x, p.y + 2.3, p.z));
  const retCurve = new THREE.CatmullRomCurve3(retPts);
  const retTube = new THREE.Mesh(
    new THREE.TubeGeometry(retCurve, 64, 0.06, 8, false),
    ctx.mat('green', { opacity: 0.35, emissive: 0.2 }),
  );
  g.add(retTube);

  // Isolated Legacy Ollama Canary + 3D red firewall shield disc
  const canary = ctx.box(2.0, 1.2, 1.4, 'red', { opacity: 0.45 });
  canary.position.copy(CANARY_POS);
  g.add(canary);
  ctx.label('canary').set('Legacy Ollama Canary', 'direct_ollama (0 routes)', 'bad').at(CANARY_POS.x, CANARY_POS.y - 1.25, CANARY_POS.z).show();

  const shield = new THREE.Mesh(
    new THREE.CylinderGeometry(2.4, 2.4, 0.12, 24),
    ctx.mat('red', { opacity: 0.55, emissive: 0.45 }),
  );
  shield.position.set(-2.2, -1.6, 1.4);
  g.add(shield);
  ctx.label('shield').set('GATEWAY_P2P_ONLY SHIELD', 'Drop direct Ollama TCP', 'bad').at(-2.2, -1.6, 3.4).show();

  // Reusable packet pools (zero draw() allocations)
  const fwdOrbs = Array.from({ length: 6 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.28, 12, 10), ctx.mat('cyan', { emissive: 0.75 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const streamOrbs = Array.from({ length: 8 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 12, 10), ctx.mat('green', { emissive: 0.8 }));
    o.visible = false;
    g.add(o);
    return o;
  });
  const bypassOrb = new THREE.Mesh(new THREE.OctahedronGeometry(0.35, 0), ctx.mat('red', { emissive: 0.85 }));
  bypassOrb.visible = false;
  g.add(bypassOrb);

  return { positions, stationMeshes, halos, fwdCurve, retCurve, shield, fwdOrbs, streamOrbs, bypassOrb };
}

function draw(view, _from, to, k, ctx) {
  for (let i = 0; i < STATIONS.length; i += 1) {
    const s = STATIONS[i];
    const m = view.stationMeshes[i];
    const offline = i >= 4 && !to.nodeOnline;
    const active = i <= to.stageIdx && !offline;
    ctx.paint(m, offline ? 'red' : s.color, {
      opacity: offline ? 0.32 : active ? 0.94 : 0.48,
      emissive: i === to.stageIdx ? 0.55 : active ? 0.25 : 0.05,
    });
    if (i === 2 || i === 4) m.rotation.y = k * Math.PI * (i === 2 ? 1 : -1);
    view.halos[i].rotation.z = k * Math.PI * (i % 2 === 0 ? 1.2 : -1.2);
    ctx.paint(view.halos[i], offline ? 'red' : active ? s.color : 'muted', { opacity: active ? 0.65 : 0.2 });

    const sub = i === 2 ? `sig ${to.sigHex.slice(0, 6)}…`
      : i === 4 ? (to.nodeOnline ? `poll ${to.heartbeatMs} ms` : 'OFFLINE · 503')
        : i === 5 ? `${to.tps} tok/s`
          : '';
    ctx.label(`st-${i}`)
      .set(s.label, sub, offline ? 'bad' : i === to.stageIdx ? 'hot' : 'plain')
      .at(view.positions[i].x, view.positions[i].y + 1.4, view.positions[i].z)
      .show();
  }

  // Firewall shield pulse on bypass probe
  const sScale = to.shieldFlash ? 1.0 + Math.sin(k * Math.PI) * 0.25 : 1.0;
  view.shield.scale.set(sScale, 1, sScale);
  ctx.paint(view.shield, 'red', { opacity: to.shieldFlash ? 0.85 : 0.45, emissive: to.shieldFlash ? 0.8 : 0.3 });

  view.bypassOrb.visible = to.packetPhase === 'bypass';
  if (view.bypassOrb.visible) {
    // Bounce back off the red firewall plane
    const bounce = k < 0.5 ? k * 2 : (1 - k) * 2;
    view.bypassOrb.position.set(-2.2, lerp(1.0, -1.35, bounce), lerp(0.6, 1.4, bounce));
  }

  // Forward command packets along fwdCurve
  const maxU = clamp(to.stageIdx / (STATIONS.length - 1), 0.05, 1);
  for (let i = 0; i < view.fwdOrbs.length; i += 1) {
    const o = view.fwdOrbs[i];
    const show = to.packetPhase === 'forward' || to.packetPhase === 'fail503';
    o.visible = show;
    if (!show) continue;
    const u = ((k + i / view.fwdOrbs.length) % 1) * maxU;
    o.position.copy(view.fwdCurve.getPoint(u));
    ctx.paint(o, to.packetPhase === 'fail503' ? 'red' : 'cyan', { emissive: 0.75 });
  }

  // Return SSE token stream along retCurve
  for (let i = 0; i < view.streamOrbs.length; i += 1) {
    const o = view.streamOrbs[i];
    const show = to.packetPhase === 'stream' || to.packetPhase === 'done';
    o.visible = show;
    if (!show) continue;
    const u = (k + i / view.streamOrbs.length) % 1;
    o.position.copy(view.retCurve.getPoint(u));
    ctx.paint(o, 'green', { emissive: 0.8 });
  }
}

function panel(to) {
  const streamed = Math.round(to.tokens * to.streamRatio);
  return [
    {
      title: 'End-to-End Latency Breakdown',
      meter: {
        total: Math.max(1, to.totalMs),
        parts: [
          { value: to.pollWaitMs + to.sigMs, cls: 'mark' },
          { value: to.prefillMs, cls: 'used' },
          { value: to.decodeMs, cls: 'ok' },
        ],
        left: `TTFT ${(to.sigMs + to.pollWaitMs + to.prefillMs).toFixed(0)} ms`,
        right: `total ${(to.totalMs / 1000).toFixed(2)} s`,
      },
    },
    {
      kv: [
        ['correlation ID', to.reqId, 'hot'],
        ['Ed25519 sign + verify', `${to.sigMs.toFixed(2)} ms`, 'good'],
        ['E[poll wait] (Δhb / 2)', `${to.pollWaitMs.toFixed(0)} ms (hb=${to.heartbeatMs} ms)`],
        ['decode ITL / rate', `${to.itlMs.toFixed(1)} ms/tok (${to.tps} tok/s)`, 'good'],
        ['tokens streamed', `${streamed} / ${to.tokens}`],
        ['direct bypass probes', `${to.bypassDrops} blocked (0 B leaked)`, 'good'],
      ],
    },
    {
      title: 'P2P-AI Latency & Security Math',
      formula: 'TTFT    = t_auth + t_ed25519 + (Δ_hb / 2) + t_prefill\nT_wall  = TTFT + (N_tokens / R_decode)\nBypass:   P(Gateway -> Ollama_direct) == 0\nOutage:   online_peers == 0  =>  HTTP 503 (fail closed)',
    },
    {
      title: 'Packet Telemetry Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Conduit armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Packet Simulation — Mandatory P2P Inference',
  camera: { pos: [0.5, 6.2, 24.5], target: [0.5, -0.2, 0], fov: 42 },
  legend: [
    ['cyan', 'Forward signed command conduit (:8080 -> :8090)'],
    ['green', 'Return SSE token stream / P2P-AI-Node'],
    ['violet', 'Go Gateway (Ed25519 signer)'],
    ['amber', 'Provider-local Ollama / NEXUS Engine'],
    ['red', 'GATEWAY_P2P_ONLY firewall shield / blocked bypass'],
  ],
  modes: {
    label: 'Packet Scenario',
    value: 'healthy',
    options: [
      { id: 'healthy', label: 'Full P2P Signed Stream (200 OK)' },
      { id: 'bypass-probe', label: 'Direct Ollama Bypass Deflected' },
      { id: 'node-offline', label: 'Node Offline -> Fail-Closed 503' },
    ],
  },
  params: [
    { id: 'tokens', label: 'Output Tokens', min: 32, max: 512, step: 32, value: 128, unit: 'tok' },
    { id: 'heartbeatMs', label: 'Heartbeat Δhb', min: 50, max: 1000, step: 50, value: 250, unit: 'ms' },
    { id: 'tps', label: 'Node Decode Rate', min: 10, max: 200, step: 10, value: 110, unit: 'tok/s' },
  ],
  simulate,
  build,
  draw,
  panel,
};
