/**
 * File: site/assets/lab/scenes/mandatory-p2p-inference.js
 * Purpose: Structural Visual Lab scene — "Mandatory P2P Inference Path".
 *          Illustrates the P2P-AI architectural invariant (`GATEWAY_P2P_ONLY=true`):
 *          Client/Web -> Gateway (:8080) -> Built-in Node Port (:8090) / NodeBridge
 *          wire (Ed25519-signed `run_inference`) -> P2P-AI-Node -> Provider-local
 *          Ollama / NEXUS Engine. Proves zero direct Gateway -> Ollama bypass and
 *          fail-closed HTTP 503 behavior when the P2P node goes offline.
 *
 * Inputs:  Validated parameters `{ tokens, stream }` and mode
 *          (`'healthy' | 'node-offline' | 'bypass-attempt'`) from `LabPlayer`.
 * Outputs: Pure snapshot timeline `{ initial, steps }`, Three.js meshes under
 *          `ctx.root`, projected labels via `ctx.label`, and structured side panel.
 *
 * Security controls:
 *   - CWE-79 / CSP: zero `innerHTML`, zero inline styles; text via `LabPlayer`.
 *   - CWE-20: parameters clamped and mode allow-listed before simulation.
 *   - CWE-400: bounded steps and fixed mesh pool allocated once in `build()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['healthy', 'node-offline', 'bypass-attempt']);

const NODES = {
  client: { x: -11.0, y: 0.6, z: 0, label: 'Client / Web UI', color: 'accent' },
  gateway: { x: -4.2, y: 0.6, z: 0, label: 'Go Gateway :8080', color: 'violet' },
  bridge: { x: 2.4, y: 0.6, z: 0, label: 'Node Port :8090 / Wire', color: 'cyan' },
  node: { x: 8.6, y: 0.6, z: 0, label: 'P2P-AI-Node', color: 'green' },
  ollama: { x: 13.8, y: 0.6, z: 0, label: 'Local Ollama / NEXUS', color: 'amber' },
  canary: { x: -4.2, y: -4.4, z: 0, label: 'Legacy Ollama Canary', color: 'red' },
};

/**
 * Simulate one inference request traversing the mandatory P2P-AI topology.
 * @param {object} rawParams `{ tokens: 32..512, stream: 0|1 }`
 * @param {string} rawMode `'healthy' | 'node-offline' | 'bypass-attempt'`
 */
function simulate(rawParams, rawMode) {
  // SECURITY: defensive parameter clamping and mode allow-listing (CWE-20).
  const tokens = clamp(Math.round(Number(rawParams.tokens) || 128), 32, 512);
  const stream = Boolean(Number(rawParams.stream ?? 1));
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'healthy';

  const state = {
    mode,
    tokens,
    stream,
    p2pOnly: true,
    nodeOnline: mode !== 'node-offline',
    bypassBlocked: false,
    httpStatus: '—',
    activeHop: null,
    returnHop: null,
    signed: false,
    tokensDone: 0,
    correlationId: 'req-9f4a21c8',
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
    state.activeHop = null;
    state.returnHop = null;
  };

  push(
    'Startup invariant: GATEWAY_P2P_ONLY=true',
    'The Go gateway starts with GATEWAY_P2P_ONLY=true and GATEWAY_OLLAMA_URL="". Docker segmentation places the gateway on web_control + provider_control only; it has zero network route to provider Ollama or the legacy canary.',
    2.4,
  );

  // Step 1: Client sends OpenAI-compatible request
  state.activeHop = { from: 'client', to: 'gateway', color: 'accent', label: 'POST /v1/chat/completions' };
  state.log.push({ text: `Client -> Gateway :8080 (${state.correlationId})`, cls: 'hot' });
  push(
    'Client sends /v1/chat/completions',
    `The Web UI or API client sends an authenticated request (${tokens} max tokens, ${stream ? 'SSE stream' : 'JSON'}) to the ingress-backed Go gateway. Bearer key, quotas, and model allow-list are checked first.`,
    2.0,
  );

  if (mode === 'bypass-attempt') {
    state.bypassBlocked = true;
    state.httpStatus = 'BLOCKED (0 B sent)';
    state.activeHop = { from: 'gateway', to: 'canary', color: 'red', label: 'DIRECT BYPASS DENIED' };
    state.log.push({ text: 'Firewall + GATEWAY_P2P_ONLY blocked direct Ollama probe', cls: 'bad' });
    push(
      'Direct Gateway -> Ollama bypass blocked',
      'Even if misconfigured or probed, the gateway cannot dial provider Ollama or the legacy canary on direct_ollama. Startup rejects non-empty GATEWAY_OLLAMA_URL and Docker internal network isolation drops direct packets.',
      2.6,
    );
    state.activeHop = { from: 'gateway', to: 'bridge', color: 'cyan', label: 'Redirected to P2P Wire' };
    state.signed = true;
    state.log.push({ text: 'Gateway queues Ed25519-signed run_inference on :8090', cls: 'good' });
    push(
      'Only legal compute path: signed P2P wire',
      'The gateway queues a signed NODE-SPEC command on its outbound node port (:8090) so the provider node executes inference inside its own isolated backend network.',
      2.2,
    );
  }

  if (mode === 'node-offline') {
    state.httpStatus = '503 Service Unavailable';
    state.activeHop = { from: 'gateway', to: 'bridge', color: 'amber', label: 'No online P2P peer' };
    state.log.push({ text: 'Scheduler: 0 online nodes advertising model -> FAIL CLOSED 503', cls: 'bad' });
    push(
      'Node offline -> Fail closed (HTTP 503)',
      'Because the P2P node stopped heartbeating, the gateway immediately fails closed with HTTP 503 Service Unavailable. It NEVER falls back to local Ollama or returns a synthetic response.',
      2.6,
    );
    state.returnHop = { from: 'gateway', to: 'client', color: 'red', label: 'HTTP 503 (no fallback)' };
    push(
      'Client receives bounded 503 error',
      'The client receives a deterministic 503 JSON error naming no internal hosts or keys. Once the P2P node reconnects with a valid Ed25519 heartbeat, traffic resumes automatically.',
      2.2,
    );
    return { initial, steps };
  }

  // Step 2: Signed command queued on Node Port :8090 / NodeBridge wire
  state.signed = true;
  state.activeHop = { from: 'gateway', to: 'bridge', color: 'cyan', label: 'Ed25519 signed run_inference' };
  state.log.push({ text: 'Gateway signs canonical command bytes (Ed25519 + nonce)', cls: 'good' });
  push(
    'Ed25519 signed command on Node Port (:8090)',
    'The gateway signs the typed run_inference command (job ID, correlation ID, model digest, max_tokens, nonce, expiry) with its private command-signing key and enqueues it for the attached node.',
    2.2,
  );

  // Step 3: P2P Node pulls command on outbound heartbeat and verifies signature + local policy
  state.activeHop = { from: 'bridge', to: 'node', color: 'green', label: 'Outbound heartbeat poll' };
  state.log.push({ text: 'P2P-AI-Node verified Ed25519 sig, nonce & local resource policy', cls: 'good' });
  push(
    'P2P-AI-Node verifies signature & local policy',
    'The P2P node initiates all connections outbound (nothing dials into the provider LAN). It checks the gateway public key pin, replay cache, prompt byte cap, and local CPU/VRAM admission limits.',
    2.3,
  );

  // Step 4: Node invokes provider-local Ollama / NEXUS Engine
  state.activeHop = { from: 'node', to: 'ollama', color: 'amber', label: 'Loopback /api/chat' };
  state.tokensDone = Math.round(tokens * 0.5);
  state.log.push({ text: `Provider-local engine generating ${tokens} tok on isolated backend`, cls: 'hot' });
  push(
    'Node executes inference on local Ollama / NEXUS',
    'Only the P2P-AI-Node sits on provider_backend alongside its local Ollama / NEXUS runtime. Prompts never touch redirects (HTTP redirects are refused by both gateway and node clients).',
    2.2,
  );

  // Step 5: Streamed tokens return over node events -> gateway -> client
  state.tokensDone = tokens;
  state.httpStatus = '200 OK';
  state.returnHop = { from: 'ollama', to: 'client', color: 'green', label: stream ? `SSE ${tokens} tokens` : `JSON ${tokens} tokens` };
  state.log.push({ text: `200 OK · ${tokens} tokens attributed to node job (${state.correlationId})`, cls: 'good' });
  push(
    'Result events stream back with full attribution',
    `The node streams token chunks to /v1/node/events; the gateway relays ${stream ? 'SSE chunks' : 'the final JSON payload'} to the client with end-to-end correlation ID ${state.correlationId} and zero direct Ollama connectivity.`,
    2.5,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  // Network zone boundary boxes
  const gwZone = ctx.box(11.6, 5.2, 2.8, 'violet', { opacity: 0.04, edgeColor: 'violet', edgeOpacity: 0.4 });
  gwZone.position.set(-7.4, 0.6, 0);
  g.add(gwZone);
  ctx.label('z-gw').set('web_control + gateway', 'GATEWAY_P2P_ONLY=true', 'title').at(-7.4, 3.7, 0).show();

  const provZone = ctx.box(10.6, 5.2, 2.8, 'green', { opacity: 0.04, edgeColor: 'green', edgeOpacity: 0.45 });
  provZone.position.set(11.0, 0.6, 0);
  g.add(provZone);
  ctx.label('z-prov').set('provider_backend', 'Node-only local Ollama/NEXUS', 'title').at(11.0, 3.7, 0).show();

  // Red firewall plane between Gateway and Legacy Ollama Canary
  const fw = ctx.box(5.4, 0.16, 2.8, 'red', { opacity: 0.65, emissive: 0.35 });
  fw.position.set(-4.2, -2.0, 0);
  g.add(fw);
  ctx.label('z-fw').set('NETWORK ISOLATION BARRIER', '0 direct Gateway -> Ollama routes', 'bad').at(-4.2, -2.0, 1.5).show();

  const meshes = {};
  for (const [id, n] of Object.entries(NODES)) {
    const m = ctx.box(id === 'gateway' || id === 'node' ? 2.4 : 2.0, 1.4, 1.4, n.color, { opacity: 0.85 });
    m.position.set(n.x, n.y, n.z);
    g.add(m);
    meshes[id] = m;
  }

  // Static topology links along the mandatory chain
  const chain = ['client', 'gateway', 'bridge', 'node', 'ollama'];
  for (let i = 0; i < chain.length - 1; i += 1) {
    const a = NODES[chain[i]];
    const b = NODES[chain[i + 1]];
    g.add(ctx.line([[a.x, a.y, 0], [b.x, b.y, 0]], 'border-strong', 0.6));
  }
  g.add(ctx.line([[NODES.gateway.x, NODES.gateway.y, 0], [NODES.canary.x, NODES.canary.y, 0]], 'red', 0.35));

  // Reusable forward & return packet indicators (zero allocations in draw)
  const fwdPkt = ctx.box(0.55, 0.55, 0.55, 'accent', { emissive: 0.6 });
  fwdPkt.visible = false;
  g.add(fwdPkt);

  const retPkt = ctx.box(0.5, 0.5, 0.5, 'green', { emissive: 0.6 });
  retPkt.visible = false;
  g.add(retPkt);

  return { meshes, fwdPkt, retPkt };
}

function draw(view, _from, to, k, ctx) {
  for (const [id, m] of Object.entries(view.meshes)) {
    const n = NODES[id];
    const offline = id === 'node' && !to.nodeOnline;
    const isHit = (to.activeHop && (to.activeHop.to === id || to.activeHop.from === id))
      || (to.returnHop && to.returnHop.to === id);
    ctx.paint(m, offline ? 'red' : n.color, {
      opacity: offline ? 0.35 : id === 'canary' ? 0.45 : 0.88,
      emissive: isHit ? 0.4 : offline ? 0.25 : 0.08,
    });
    let sub = '';
    if (id === 'gateway') sub = 'GATEWAY_OLLAMA_URL=""';
    if (id === 'bridge') sub = to.signed ? 'Ed25519 verified' : 'outbound poll only';
    if (id === 'node') sub = to.nodeOnline ? 'online · policy ok' : 'OFFLINE (fail closed)';
    if (id === 'ollama') sub = to.tokensDone ? `${to.tokensDone} tok generated` : 'loopback only';
    if (id === 'canary') sub = to.bypassBlocked ? 'REACHABILITY: 0 (blocked)' : 'isolated direct_ollama';
    ctx.label(`n-${id}`)
      .set(n.label, sub, offline || (id === 'canary' && to.bypassBlocked) ? 'bad' : isHit ? 'hot' : 'plain')
      .at(n.x, n.y + 1.25, 0.4)
      .show();
  }

  if (to.activeHop) {
    const a = NODES[to.activeHop.from];
    const b = NODES[to.activeHop.to];
    const kk = to.activeHop.to === 'canary' ? Math.min(0.45, k * 0.55) : k;
    view.fwdPkt.visible = true;
    view.fwdPkt.position.set(lerp(a.x, b.x, kk), lerp(a.y, b.y, kk) + 0.35, 0.5);
    ctx.paint(view.fwdPkt, to.activeHop.color, { emissive: 0.65 });
    ctx.label('pkt-fwd')
      .set(to.activeHop.label, '', to.activeHop.color === 'red' ? 'bad' : 'packet')
      .at(view.fwdPkt.position.x, view.fwdPkt.position.y + 0.75, 0.6)
      .show();
  } else {
    view.fwdPkt.visible = false;
    ctx.label('pkt-fwd').show(false);
  }

  if (to.returnHop) {
    const a = NODES[to.returnHop.from];
    const b = NODES[to.returnHop.to];
    view.retPkt.visible = true;
    view.retPkt.position.set(lerp(a.x, b.x, k), lerp(a.y, b.y, k) - 0.85, 0.5);
    ctx.paint(view.retPkt, to.returnHop.color, { emissive: 0.65 });
    ctx.label('pkt-ret')
      .set(to.returnHop.label, '', to.returnHop.color === 'red' ? 'bad' : 'good')
      .at(view.retPkt.position.x, view.retPkt.position.y - 0.65, 0.6)
      .show();
  } else {
    view.retPkt.visible = false;
    ctx.label('pkt-ret').show(false);
  }
}

function panel(to) {
  return [
    {
      title: 'Mandatory P2P Invariant',
      kv: [
        ['GATEWAY_P2P_ONLY', 'true (fail closed)', 'good'],
        ['GATEWAY_OLLAMA_URL', '"" (empty / forbidden)', 'good'],
        ['node status', to.nodeOnline ? 'ONLINE (attached :8090)' : 'OFFLINE', to.nodeOnline ? 'good' : 'bad'],
        ['Ed25519 command sig', to.signed ? 'verified + nonce checked' : 'pending', to.signed ? 'good' : ''],
        ['HTTP outcome', to.httpStatus, to.httpStatus.startsWith('200') ? 'good' : to.httpStatus.includes('503') || to.httpStatus.includes('BLOCKED') ? 'bad' : ''],
        ['direct bypass traffic', '0 bytes (network isolated)', 'good'],
      ],
    },
    {
      title: 'Token Delivery',
      meter: {
        total: to.tokens,
        parts: [{ value: to.tokensDone, cls: 'ok' }],
        left: `${to.tokensDone} / ${to.tokens} tokens`,
        right: to.stream ? 'SSE stream' : 'buffered JSON',
      },
    },
    {
      title: 'Enforcement Rule',
      formula: 'Allowed: Client -> Gateway(:8080) -> NodePort(:8090)\n         -> P2P-AI-Node -> Local Ollama/NEXUS\nDenied:  Gateway -> Ollama (direct_ollama = 0 routes)\nOutage:  nodes_online == 0  ==>  HTTP 503 (never fallback)',
    },
    {
      title: 'Trace Log',
      log: to.log.length ? to.log : [{ text: 'Waiting for inference request…', cls: '' }],
    },
  ];
}

export default {
  title: 'Mandatory P2P Inference Path (Zero Direct Bypass)',
  camera: { pos: [1.5, 2.2, 26], target: [1.5, -0.5, 0], fov: 40 },
  legend: [
    ['accent', 'Client / Web UI'],
    ['violet', 'Go Gateway (:8080)'],
    ['cyan', 'Signed NODE-SPEC Wire (:8090)'],
    ['green', 'P2P-AI-Node'],
    ['amber', 'Provider-local Ollama / NEXUS'],
    ['red', 'Blocked direct Ollama bypass / 503'],
  ],
  modes: {
    label: 'Scenario',
    value: 'healthy',
    options: [
      { id: 'healthy', label: 'Healthy P2P Inference' },
      { id: 'node-offline', label: 'Node Offline (Fail-Closed 503)' },
      { id: 'bypass-attempt', label: 'Direct Ollama Bypass Blocked' },
    ],
  },
  params: [
    { id: 'tokens', label: 'Max Tokens', min: 32, max: 512, step: 32, value: 128, unit: 'tok' },
    { id: 'stream', label: 'SSE Stream', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'on' : 'off') },
  ],
  simulate,
  build,
  draw,
  panel,
};
