/**
 * File: site/assets/lab/scenes/ed25519-federation-hub-mesh.js
 * Purpose: Structural Visual Lab scene — "Ed25519 Federation Hub Mesh, Universal
 *          Accounts & Opt-In Master / P2P-AI-Stuns" (ADR-021 / ADR-024 / ADR-030 /
 *          ADR-032 / ADR-037). Visualizes nested Federation Hubs (`Root Hub` ->
 *          `Child Hub` -> `Member Gateways`), Ed25519 signed `P2PFED-CMD-V1`
 *          commands and signed adverts, `p2p-accounts` (:8081) OAuth PKCE S256 +
 *          Passkeys/TOTP home with encrypted short-lived memory-keyed visited
 *          gateway copies (crypto-shredding), and opt-in Master Gateway /
 *          P2P-AI-Stuns discovery.
 *
 * Inputs:  Validated parameters `{ members, trustFloor }` and mode
 *          (`'nested-federation' | 'accounts-copy-shred' | 'master-opt-in'`) from `LabPlayer`.
 * Outputs: Deterministic snapshot timeline, pre-allocated Three.js meshes under
 *          `ctx.root`, projected labels, and state telemetry panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; text set via `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed mesh pool built once in `build()`.
 *   - NIST IA-2 / AC-4 / SP 800-88: models pairwise subject IDs, effective-trust
 *     floor `min(member, node)`, and memory-key crypto-shredding.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, lerp, clamp, snap } from '../core.js';

const VALID_MODES = new Set(['nested-federation', 'accounts-copy-shred', 'master-opt-in']);

const POS = {
  accounts: { x: -11.4, y: 2.8, z: 0, label: 'p2p-accounts :8081', color: 'violet' },
  rootHub: { x: -3.2, y: 3.4, z: 0, label: 'Root Federation Hub :8082', color: 'accent' },
  childHub: { x: -3.2, y: -1.0, z: 0, label: 'Nested Child Hub', color: 'cyan' },
  memberA: { x: 5.2, y: 2.2, z: 0, label: 'Member Gateway A', color: 'green' },
  memberB: { x: 5.2, y: -2.2, z: 0, label: 'Member Gateway B', color: 'amber' },
  master: { x: 12.2, y: 0.0, z: 0, label: 'Master & P2P-AI-Stuns', color: 'orange' },
};

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user parameters and allow-list mode (CWE-20).
  const members = clamp(Math.round(Number(rawParams.members) || 4), 2, 6);
  const trustFloor = clamp(Math.round(Number(rawParams.trustFloor) ?? 1), 0, 1); // 0=public, 1=trusted
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'nested-federation';
  const trustLabel = trustFloor === 1 ? 'trusted' : 'public';

  const state = {
    mode,
    members,
    trustLabel,
    effectiveTrust: trustLabel,
    tokenAudience: 'gw-member-a',
    tokenTtlMin: 5,
    copyKeyState: 'none',
    masterOptIn: mode === 'master-opt-in',
    stunsVerified: false,
    revoked: false,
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
    'Ed25519 Federation Mesh & Home Account Authority',
    `Root Hub (:8082 HTTPS-only) coordinates ${members} member gateway(s) and nested child hubs. Every member dials out with an Ed25519 challenge (P2PFED-AUTH-V1) and reports self_reported model capacity by trust level — never node IDs or user data.`,
    2.4,
  );

  if (mode === 'accounts-copy-shred') {
    state.activeHop = { from: 'accounts', to: 'rootHub', color: 'violet', label: 'JWKS (/v1/keys) + aud list' };
    state.log.push({ text: 'p2p-accounts (:8081) signs 5-min EdDSA token (PKCE S256 + Passkey/TOTP)', cls: 'hot' });
    push(
      'OAuth 2.0 PKCE + Passkey/TOTP Issues 5-Min Pairwise Token',
      'User signs in ONLY on p2p-accounts (:8081). The home issues a 5-minute EdDSA access token scoped to one audience (aud=gw-member-a) with a pairwise subject ID so operators cannot correlate one person across gateways.',
      2.3,
    );

    state.copyKeyState = 'AES-256-GCM (RAM only)';
    state.activeHop = { from: 'accounts', to: 'memberA', color: 'green', label: 'Encrypted temp copy + RAM key' };
    state.log.push({ text: 'Member A stores encrypted project copy (random 96-bit nonce/file)', cls: 'good' });
    push(
      'Visited Gateway Holds Encrypted Temporary Copy',
      'Member Gateway A verifies the token against the hub-announced JWKS key, stores the working project encrypted with a 256-bit copy key held strictly in memory, and pushes git commits back to Home within seconds.',
      2.3,
    );

    state.copyKeyState = 'CRYPTO-SHREDDED (key dropped)';
    state.revoked = true;
    state.activeHop = { from: 'rootHub', to: 'memberA', color: 'red', label: 'Session end / revocation (~4s)' };
    state.log.push({ text: 'Copy key forgotten on exit + 24h purge timer (NIST SP 800-88)', cls: 'good' });
    push(
      'Crypto-Shredding & Hub Revocation Broadcast',
      'When the session ends (or account revocation propagates over hub heartbeats in ~4 s), Member A forgets the RAM copy key — instantly rendering disk ciphertext unreadable before the 24 h purge timer deletes it.',
      2.5,
    );
    return { initial, steps };
  }

  if (mode === 'master-opt-in') {
    state.activeHop = { from: 'memberA', to: 'master', color: 'orange', label: 'Opt-in POST /v1/register (signed advert)' };
    state.log.push({ text: 'ADR-037 opt-in: GATEWAY_MASTER=on + node serve_master=true', cls: 'hot' });
    push(
      'Opt-In Master Gateway Registration (ADR-032 / ADR-037)',
      'Master sharing is OFF by default since ADR-037 (2026-11-30). Gateways that explicitly opt in (--master) send their Ed25519-signed advert to the Master Registry; nodes still require explicit serve_master=true to accept origin="master" jobs.',
      2.5,
    );

    state.stunsVerified = true;
    state.activeHop = { from: 'master', to: 'memberA', color: 'cyan', label: 'Signed GET /v1/stuns (<=16 verified)' };
    state.log.push({ text: 'Master probed P2P-AI-Stuns UDP 3478 -> signed 1h list verified', cls: 'good' });
    push(
      'Signed P2P-AI-Stuns List Verification',
      'Before listing any P2P-AI-Stuns server (p2preach stun-serve on UDP 3478), the master sends a live STUN Binding probe and signs up to 16 healthy entries with its pinned release key (1 h validity). Opted-out gateways stay on public STUN.',
      2.5,
    );
    return { initial, steps };
  }

  // Default mode: nested-federation
  state.activeHop = { from: 'rootHub', to: 'childHub', color: 'cyan', label: `fed_infer (P2PFED-CMD-V1, ${trustLabel})` };
  state.log.push({ text: `Root Hub signs fed_infer (120s TTL, nonce) -> Child Hub`, cls: 'hot' });
  push(
    'Nested Hub Signed Dispatch (P2PFED-CMD-V1)',
    `Root Hub selects a cluster path and queues an Ed25519-signed fed_infer envelope (120 s TTL, random 16-byte nonce, opaque HMAC pseudonym — zero user identity or files) to Nested Child Hub.`,
    2.2,
  );

  const target = trustFloor === 1 ? 'memberA' : 'memberB';
  state.activeHop = {
    from: 'childHub',
    to: target,
    color: trustFloor === 1 ? 'green' : 'amber',
    label: `Effective trust = min(member, node) >= ${trustLabel}`,
  };
  state.log.push({ text: `Routed to ${target === 'memberA' ? 'Member A (trusted)' : 'Member B (public)'}; private never federated`, cls: 'good' });
  push(
    'Effective Trust Floor & Member Quota Enforcement',
    `Effective trust is min(member_trust_at_hub, node_trust_at_member). "private" prompts never leave the hub. ${target === 'memberA' ? 'Member A (trusted)' : 'Member B (public)'} executes under its capped internal federation API key.`,
    2.4,
  );

  state.activeHop = { from: target, to: 'rootHub', color: 'green', label: 'Re-validated answer (self_reported)' };
  state.log.push({ text: 'Hub rebuilt answer from allow-listed fields (<=4 MiB UTF-8)', cls: 'good' });
  push(
    'Allow-Listed Answer Rebuild & Reliability Accounting',
    'The hub rebuilds the response strictly from allow-listed fields (<=4 MiB valid UTF-8, bounded token counts so a member cannot overcharge quotas) and updates the member\'s 24-hour Bayesian reliability score.',
    2.4,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const hubZone = ctx.box(14.5, 8.2, 2.8, 'accent', { opacity: 0.04, edgeColor: 'accent', edgeOpacity: 0.35 });
  hubZone.position.set(1.0, 0.8, 0);
  g.add(hubZone);
  ctx.label('z-fed').set('Nested Federation Mesh (HTTPS + Ed25519)', 'Outbound-only members · Monitor key = 4 GET routes', 'title').at(1.0, 5.4, 0).show();

  const meshes = {};
  for (const [id, p] of Object.entries(POS)) {
    const m = ctx.box(id === 'rootHub' ? 2.8 : 2.3, 1.45, 1.45, p.color, { opacity: 0.86 });
    m.position.set(p.x, p.y, p.z);
    g.add(m);
    meshes[id] = m;
  }

  const edges = [
    ['accounts', 'rootHub', 'violet'],
    ['accounts', 'memberA', 'violet'],
    ['rootHub', 'childHub', 'cyan'],
    ['rootHub', 'memberA', 'green'],
    ['childHub', 'memberA', 'green'],
    ['childHub', 'memberB', 'amber'],
    ['memberA', 'master', 'orange'],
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
    const dimMaster = id === 'master' && !to.masterOptIn;
    ctx.paint(m, dimMaster ? 'muted' : p.color, {
      opacity: dimMaster ? 0.35 : 0.88,
      emissive: hit ? 0.45 : 0.08,
    });

    let sub = '';
    if (id === 'accounts') sub = 'PKCE S256 · Passkey · TOTP';
    if (id === 'rootHub') sub = `${to.members} members · P2PFED-CMD-V1`;
    if (id === 'childHub') sub = 'depth=1 · cluster router';
    if (id === 'memberA') sub = to.copyKeyState !== 'none' ? to.copyKeyState : 'trust=trusted · capped key';
    if (id === 'memberB') sub = 'trust=public · open cluster';
    if (id === 'master') sub = to.masterOptIn ? (to.stunsVerified ? 'Stuns signed (1h TTL)' : 'OPT-IN active') : 'OPT-OUT default (ADR-037)';

    ctx.label(`n-${id}`)
      .set(p.label, sub, hit ? 'hot' : dimMaster ? 'plain' : 'plain')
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
      title: 'Federation & Accounts State',
      kv: [
        ['scenario', to.mode, 'hot'],
        ['effective trust', to.effectiveTrust, 'good'],
        ['private prompts', 'NEVER federated (local only)', 'good'],
        ['access token TTL', `${to.tokenTtlMin} min (aud=${to.tokenAudience})`],
        ['visited copy key', to.copyKeyState === 'none' ? 'not mounted' : to.copyKeyState, to.revoked ? 'good' : ''],
        ['master sharing', to.masterOptIn ? 'OPT-IN (GATEWAY_MASTER=on)' : 'OFF by default (ADR-037)', to.masterOptIn ? 'warn' : 'good'],
      ],
    },
    {
      title: 'Trust & Reliability Math',
      formula: 'T_eff(req) = min(T_member_at_hub, T_node_at_member)\nRel_24h    = (ok_24h + 1) / (ok_24h + fail_24h + 2)\nToken aud  = single GATEWAY_ID · pairwise sub per gw\nShred      = drop(RAM copy_key) => ciphertext unreadable',
    },
    {
      title: 'Mesh Trace Log',
      log: to.log.length ? to.log : [{ text: 'Federation mesh listening…', cls: '' }],
    },
  ];
}

export default {
  title: 'Ed25519 Federation Hub Mesh, Accounts & Opt-In Master',
  camera: { pos: [0.5, 2.5, 27.5], target: [0.5, 0.4, 0], fov: 40 },
  legend: [
    ['violet', 'p2p-accounts (:8081) OAuth PKCE / JWKS'],
    ['accent', 'Root Federation Hub (:8082 HTTPS)'],
    ['cyan', 'Nested Child Hub & Verified Stuns'],
    ['green', 'Trusted Member Gateway'],
    ['amber', 'Public Open-Joining Member'],
    ['orange', 'Opt-in Master Gateway & P2P-AI-Stuns'],
  ],
  modes: {
    label: 'Mesh Flow',
    value: 'nested-federation',
    options: [
      { id: 'nested-federation', label: 'Nested Hub Signed Dispatch (ADR-024)' },
      { id: 'accounts-copy-shred', label: 'Universal Accounts & Crypto-Shredding (ADR-030)' },
      { id: 'master-opt-in', label: 'Opt-In Master & P2P-AI-Stuns (ADR-032/037)' },
    ],
  },
  params: [
    { id: 'members', label: 'Connected Members', min: 2, max: 6, step: 1, value: 4, unit: 'gws' },
    { id: 'trustFloor', label: 'Request Trust Floor', min: 0, max: 1, step: 1, value: 1, format: (v) => (v ? 'trusted' : 'public') },
  ],
  simulate,
  build,
  draw,
  panel,
};
