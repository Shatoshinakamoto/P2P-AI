/**
 * File: site/assets/lab/scenes-gemini/ed25519-federation-hub-mesh.js
 * Purpose: Gemini 3D Packet & Math Simulation — "Nested Federation Pyramid,
 *          Ed25519 Signed Adverts, 4-Second Revocation Waves & P2P-AI-Stuns".
 *          Models multi-level federation depth, Bayesian 24 h member reliability
 *          `(ok+1)/(ok+fail+2)`, pairwise OIDC access-token lifetime decay,
 *          hub-propagated revocation waves, and opt-in Master / STUN Binding
 *          verification in 3D space with curved conduits and expanding wave rings.
 *
 * Inputs:  Validated parameters `{ hubDepth, ttlMin, members }` and mode
 *          (`'nested-trust-floor' | 'revocation-wave' | 'master-stuns-opt-in'`) from `LabPlayer`.
 * Outputs: Deterministic snapshot timeline, pre-allocated Three.js meshes/tubes,
 *          projected labels, and cryptographic/trust math panel.
 *
 * Security controls:
 *   - CWE-79 / CSP (`script-src 'self'; style-src 'self'`): zero `innerHTML`,
 *     zero inline styles; DOM managed exclusively by `LabPlayer`.
 *   - CWE-20: parameters defensively clamped and mode allow-listed.
 *   - CWE-400: fixed mesh/orb pools allocated once in `build()`; zero allocations in `draw()`.
 *
 * Dependencies: `../core.js`.
 */

import { THREE, clamp, snap, rng } from '../core.js';

const VALID_MODES = new Set(['nested-trust-floor', 'revocation-wave', 'master-stuns-opt-in']);

const APEX = new THREE.Vector3(0, 4.6, 0);
const ACCOUNTS = new THREE.Vector3(-10.2, 3.2, 1.4);
const MASTER = new THREE.Vector3(10.4, 3.2, -1.2);
const CHILDREN = [
  new THREE.Vector3(-4.8, 0.8, 1.5),
  new THREE.Vector3(4.8, 0.8, -1.5),
];
const LEAVES = [
  new THREE.Vector3(-8.4, -3.2, 2.0),
  new THREE.Vector3(-2.4, -3.2, 1.2),
  new THREE.Vector3(2.4, -3.2, -1.2),
  new THREE.Vector3(8.4, -3.2, -2.0),
];

function simulate(rawParams, rawMode) {
  // SECURITY: clamp user controls and validate mode allow-list (CWE-20).
  const hubDepth = clamp(Math.round(Number(rawParams.hubDepth) || 2), 1, 3);
  const ttlMin = clamp(Math.round(Number(rawParams.ttlMin) || 5), 1, 10);
  const members = clamp(Math.round(Number(rawParams.members) || 4), 2, 6);
  const mode = VALID_MODES.has(rawMode) ? rawMode : 'nested-trust-floor';

  const rand = rng(901 + hubDepth * 17 + members);
  const kid = Array.from({ length: 8 }, () => '0123456789abcdef'[Math.floor(rand() * 16)]).join('');

  const ok24 = 148;
  const fail24 = 2;
  const reliability = (ok24 + 1) / (ok24 + fail24 + 2);
  const revPropS = 4.0; // measured 4 s propagation in ADR-030 phase A2b

  const state = {
    mode,
    hubDepth,
    ttlMin,
    members,
    kid,
    reliability,
    revPropS,
    phase: 'armed', // armed | sign | descend | revoke | stuns | complete
    waveRadius: 0,
    tokensRevoked: 0,
    stunsActive: mode === 'master-stuns-opt-in',
    log: [],
  };

  const steps = [];
  const initial = snap(state);
  const push = (title, text, dur = 2.0) => {
    steps.push({ title, text, dur, snap: snap(state) });
  };

  push(
    '3D Nested Federation Pyramid Armed',
    `Hierarchy depth=${hubDepth}, ${members} member gateways, p2p-accounts Ed25519 JWKS kid=${kid}…, access token TTL=${ttlMin} min, and 24 h member reliability R=${reliability.toFixed(4)}.`,
    2.2,
  );

  if (mode === 'revocation-wave') {
    state.phase = 'sign';
    state.log.push({ text: `p2p-accounts issued aud-bound token (kid=${kid}, TTL=${ttlMin}m)`, cls: 'hot' });
    push(
      'Short-Lived Pairwise Access Token Active',
      `User signed in via OAuth 2.0 PKCE S256 + Passkey on p2p-accounts (:8081). Member gateways verify EdDSA signature + exact GATEWAY_ID audience without contacting the home per request.`,
      2.0,
    );

    state.phase = 'revoke';
    state.waveRadius = 1.0;
    state.tokensRevoked = members;
    state.log.push({ text: `Revocation wave fanned out across ${members} members in ~${revPropS}s`, cls: 'bad' });
    push(
      `Account Revocation Wave Propagates in ~${revPropS} s (Phase A2b)`,
      `On password reset, device removal, or admin disable, p2p-accounts pushes the revocation to Root Hub, which delivers it on every member heartbeat so all ${members} gateways drop sessions and crypto-shred RAM copy keys.`,
      2.5,
    );

    state.phase = 'complete';
    state.log.push({ text: '0 active tokens remaining · RAM copy keys zeroized', cls: 'good' });
    push(
      'All Visited Sessions Terminated & Copies Shredded',
      'Every member gateway rejected subsequent tokens for the revoked account and discarded its in-memory AES-256-GCM copy key (NIST SP 800-88).',
      2.2,
    );
    return { initial, steps };
  }

  if (mode === 'master-stuns-opt-in') {
    state.phase = 'stuns';
    state.log.push({ text: 'Opt-in gateway sent signed advert to Master POST /v1/register', cls: 'hot' });
    push(
      'Opt-In Gateway Registration & Live UDP 3478 STUN Probe',
      'Only gateways with GATEWAY_MASTER=on register with the Master Registry. P2P-AI-Stuns servers must pass a live UDP 3478 STUN Binding probe before entering the signed /v1/stuns list.',
      2.3,
    );

    state.phase = 'complete';
    state.log.push({ text: 'Desktop & p2preach verified 1h signed /v1/stuns list (<=16 servers)', cls: 'good' });
    push(
      'Signed STUN List Verified Against Pinned Release Key',
      'Apps verify the 1-hour canonical JSON signature against the release-pinned master root key. Nodes still enforce serve_master=false by default (ADR-037) so master origin work requires explicit volunteer consent.',
      2.4,
    );
    return { initial, steps };
  }

  // Default: nested-trust-floor
  state.phase = 'sign';
  state.log.push({ text: `Root Hub signed P2PFED-CMD-V1 (TTL 120s, HMAC pseudonym)`, cls: 'hot' });
  push(
    'Ed25519 Signed P2PFED-CMD-V1 Envelope Created',
    'Root Hub strips user identity, assigns an HMAC-SHA256 pseudonym (tag P2PFED-USER-V1), enforces private-never-federated, and signs the command envelope with its dedicated hub key.',
    2.1,
  );

  state.phase = 'descend';
  state.log.push({ text: `Child Hub verified hub key pin; T_eff = min(member, node)`, cls: 'good' });
  push(
    `Nested Descent (depth=${hubDepth}) & Cluster Placement`,
    `Child Hub verifies the Ed25519 signature + nonce replay cache, evaluates cluster reliability (R=${reliability.toFixed(3)}), and dispatches only to members whose node trust meets the floor.`,
    2.3,
  );

  state.phase = 'complete';
  state.log.push({ text: `Answer rebuilt from allow-listed fields (<=4 MiB UTF-8)`, cls: 'good' });
  push(
    'Bounded Allow-Listed Result Returns Up the Pyramid',
    'Each hop re-validates UTF-8 content caps and token counts against the original request budget so no downstream member can spoof usage or inject unsanitized fields.',
    2.3,
  );

  return { initial, steps };
}

function build(ctx) {
  const g = new THREE.Group();
  ctx.root.add(g);

  const apexMesh = new THREE.Mesh(
    new THREE.OctahedronGeometry(1.35, 0),
    ctx.mat('accent', { opacity: 0.92, emissive: 0.35 }),
  );
  apexMesh.position.copy(APEX);
  g.add(apexMesh);

  const acctMesh = ctx.box(2.3, 1.4, 1.4, 'violet', { opacity: 0.88, emissive: 0.2 });
  acctMesh.position.copy(ACCOUNTS);
  g.add(acctMesh);

  const masterMesh = ctx.box(2.3, 1.4, 1.4, 'orange', { opacity: 0.85, emissive: 0.15 });
  masterMesh.position.copy(MASTER);
  g.add(masterMesh);

  const childMeshes = CHILDREN.map((p) => {
    const m = new THREE.Mesh(new THREE.OctahedronGeometry(1.0, 0), ctx.mat('cyan', { opacity: 0.88, emissive: 0.2 }));
    m.position.copy(p);
    g.add(m);
    return m;
  });

  const leafMeshes = LEAVES.map((p, idx) => {
    const col = idx < 2 ? 'green' : 'amber';
    const m = ctx.box(1.9, 1.15, 1.15, col, { opacity: 0.86, emissive: 0.12 });
    m.position.copy(p);
    g.add(m);
    return m;
  });

  // Curved conduits
  const acctCurve = new THREE.CatmullRomCurve3([ACCOUNTS, new THREE.Vector3(-5.0, 4.4, 0.8), APEX]);
  const masterCurve = new THREE.CatmullRomCurve3([MASTER, new THREE.Vector3(5.2, 4.4, -0.6), APEX]);
  const downCurves = [
    new THREE.CatmullRomCurve3([APEX, CHILDREN[0], LEAVES[0]]),
    new THREE.CatmullRomCurve3([APEX, CHILDREN[0], LEAVES[1]]),
    new THREE.CatmullRomCurve3([APEX, CHILDREN[1], LEAVES[2]]),
    new THREE.CatmullRomCurve3([APEX, CHILDREN[1], LEAVES[3]]),
  ];
  g.add(new THREE.Mesh(new THREE.TubeGeometry(acctCurve, 32, 0.06, 8, false), ctx.mat('violet', { opacity: 0.45 })));
  g.add(new THREE.Mesh(new THREE.TubeGeometry(masterCurve, 32, 0.06, 8, false), ctx.mat('orange', { opacity: 0.35 })));
  for (const c of downCurves) {
    g.add(new THREE.Mesh(new THREE.TubeGeometry(c, 40, 0.06, 8, false), ctx.mat('cyan', { opacity: 0.4 })));
  }

  // Expanding revocation wave torus
  const revWave = new THREE.Mesh(
    new THREE.TorusGeometry(1.0, 0.08, 8, 36),
    ctx.mat('red', { opacity: 0.85, emissive: 0.8 }),
  );
  revWave.rotation.x = Math.PI / 2;
  revWave.position.copy(APEX);
  revWave.visible = false;
  g.add(revWave);

  // Pre-allocated packet orbs
  const orbs = Array.from({ length: 8 }, () => {
    const o = new THREE.Mesh(new THREE.SphereGeometry(0.24, 10, 8), ctx.mat('cyan', { emissive: 0.85 }));
    o.visible = false;
    g.add(o);
    return o;
  });

  return { apexMesh, acctMesh, masterMesh, childMeshes, leafMeshes, acctCurve, masterCurve, downCurves, revWave, orbs };
}

function draw(view, _from, to, k, ctx) {
  view.apexMesh.rotation.y = k * Math.PI;
  ctx.label('apex').set('Root Federation Hub :8082', `depth=${to.hubDepth} · ${to.members} members`, 'hot').at(APEX.x, APEX.y + 1.75, 0).show();
  ctx.label('acct').set('p2p-accounts :8081', `kid=${to.kid} · TTL ${to.ttlMin}m`, to.phase === 'revoke' ? 'bad' : 'plain').at(ACCOUNTS.x, ACCOUNTS.y + 1.3, ACCOUNTS.z).show();

  ctx.paint(view.masterMesh, to.stunsActive ? 'orange' : 'muted', { opacity: to.stunsActive ? 0.92 : 0.35, emissive: to.stunsActive ? 0.4 : 0.05 });
  ctx.label('master').set('Master / P2P-AI-Stuns', to.stunsActive ? 'OPT-IN · UDP 3478 verified' : 'OFF (ADR-037 default)', to.stunsActive ? 'hot' : 'plain').at(MASTER.x, MASTER.y + 1.3, MASTER.z).show();

  for (let i = 0; i < view.childMeshes.length; i += 1) {
    view.childMeshes[i].rotation.y = -k * Math.PI * 1.2;
    ctx.label(`ch-${i}`).set(`Child Hub #${i + 1}`, i === 0 ? 'trusted cluster' : 'volunteers cluster', 'plain').at(CHILDREN[i].x, CHILDREN[i].y + 1.4, CHILDREN[i].z).show();
  }
  for (let i = 0; i < view.leafMeshes.length; i += 1) {
    const show = i < Math.min(4, to.members);
    view.leafMeshes[i].visible = show;
    if (!show) { ctx.label(`lf-${i}`).show(false); continue; }
    ctx.label(`lf-${i}`).set(`Member GW ${i + 1}`, i < 2 ? 'trusted' : 'public', 'plain').at(LEAVES[i].x, LEAVES[i].y - 1.15, LEAVES[i].z).show();
  }

  // Revocation wave expansion
  view.revWave.visible = to.phase === 'revoke';
  if (view.revWave.visible) {
    const s = 1.0 + k * 9.5;
    view.revWave.scale.set(s, s, 1);
    view.revWave.position.y = APEX.y - k * 7.6;
  }

  for (let i = 0; i < view.orbs.length; i += 1) {
    const o = view.orbs[i];
    const show = to.phase !== 'armed';
    o.visible = show;
    if (!show) continue;
    const u = (k + (i % 2) * 0.5) % 1;
    if (to.phase === 'stuns') {
      o.position.copy(view.masterCurve.getPoint(i % 2 === 0 ? u : 1 - u));
      ctx.paint(o, 'orange', { emissive: 0.85 });
    } else if (to.phase === 'sign' || to.phase === 'revoke') {
      const curve = i < 4 ? view.acctCurve : view.downCurves[i - 4];
      o.position.copy(curve.getPoint(u));
      ctx.paint(o, to.phase === 'revoke' ? 'red' : 'violet', { emissive: 0.85 });
    } else {
      const curve = view.downCurves[i % view.downCurves.length];
      o.position.copy(curve.getPoint(to.phase === 'complete' ? 1 - u : u));
      ctx.paint(o, to.phase === 'complete' ? 'green' : 'cyan', { emissive: 0.85 });
    }
  }
}

function panel(to) {
  return [
    {
      title: 'Bayesian 24h Member Reliability',
      meter: {
        total: 100,
        parts: [{ value: Math.round(to.reliability * 100), cls: 'ok' }],
        left: `R = ${to.reliability.toFixed(4)}`,
        right: '148 ok / 2 fault (24h window)',
      },
    },
    {
      kv: [
        ['hierarchy depth', `${to.hubDepth} level(s) · ${to.members} members`, 'hot'],
        ['JWKS key ID', `EdDSA kid=${to.kid}`, 'good'],
        ['access token TTL', `${to.ttlMin} min (1 gateway aud)`],
        ['revocation fan-out', `~${to.revPropS.toFixed(1)} s (${to.tokensRevoked} dropped)`, to.tokensRevoked ? 'bad' : 'good'],
        ['master / Stuns mode', to.stunsActive ? 'OPT-IN verified' : 'OFF (ADR-037 default)', to.stunsActive ? 'warn' : 'good'],
      ],
    },
    {
      title: 'Federation & OIDC Equations',
      formula: 'T_eff        = min(T_member, T_node); private => local\nRel_24h      = (ok + 1) / (ok + fail + 2)\nPseudonym    = HMAC-SHA256(K_pseudo, "P2PFED-USER-V1"||uid)\nRevoke_bound = min(t_heartbeat_fanout ~4s, TTL_access)',
    },
    {
      title: 'Packet Telemetry Log',
      log: to.log.length ? to.log.slice(-6) : [{ text: 'Federation pyramid armed…', cls: '' }],
    },
  ];
}

export default {
  title: 'Gemini 3D Packet Simulation — Federation Mesh & Accounts',
  camera: { pos: [0.0, 5.2, 24.5], target: [0.0, 0.4, 0], fov: 42 },
  legend: [
    ['accent', 'Root Federation Hub (:8082)'],
    ['violet', 'p2p-accounts (:8081) OAuth PKCE / JWKS'],
    ['cyan', 'Nested Child Hubs & Signed Commands'],
    ['green', 'Trusted Member Gateways / Verified Answers'],
    ['amber', 'Public Open-Joining Members'],
    ['orange', 'Opt-in Master & P2P-AI-Stuns (UDP 3478)'],
  ],
  modes: {
    label: 'Mesh Scenario',
    value: 'nested-trust-floor',
    options: [
      { id: 'nested-trust-floor', label: 'Nested Hub Signed Dispatch & Trust Floor' },
      { id: 'revocation-wave', label: '4-Second Account Revocation & Shred Wave' },
      { id: 'master-stuns-opt-in', label: 'Opt-In Master Registry & STUN Probe' },
    ],
  },
  params: [
    { id: 'hubDepth', label: 'Hub Nesting Depth', min: 1, max: 3, step: 1, value: 2, unit: 'lvls' },
    { id: 'ttlMin', label: 'Access Token TTL', min: 1, max: 10, step: 1, value: 5, unit: 'min' },
    { id: 'members', label: 'Member Gateways', min: 2, max: 6, step: 1, value: 4, unit: 'gws' },
  ],
  simulate,
  build,
  draw,
  panel,
};
