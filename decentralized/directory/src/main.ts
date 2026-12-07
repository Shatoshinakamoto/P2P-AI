// File: decentralized/directory/src/main.ts
// Purpose: starts the discovery directory. Off unless run. Settings from the environment (no secrets are needed).
// DIRECTORY_LISTEN (default 127.0.0.1:8787, loopback so nothing is exposed by accident), DIRECTORY_MAX_RECORDS (5000),
// DIRECTORY_RATE_PER_MIN (60), DIRECTORY_MAX_PER_SOURCE (20 distinct gateway ids per source address, 0 = off), DIRECTORY_TRUST_PROXY (0) with DIRECTORY_TRUSTED_PROXIES and DIRECTORY_CLIENT_IP_HEADER (client_ip.ts: forwarded client addresses are believed only from those proxies, right to left), DIRECTORY_TLS_CERT and DIRECTORY_TLS_KEY (PEM files; both or neither: serve HTTPS directly,
// else plain HTTP for a TLS-terminating reverse proxy; NIST SC-8). ADR-026 phase 3b: DIRECTORY_REACH_RENDEZVOUS (off | on)
// serves the reach rendezvous on /v1/reach/* (rendezvous.ts); it needs HTTPS (TLS here, or DIRECTORY_TRUST_PROXY=1 with trusted proxies, behind
// a TLS proxy) because its tokens are secrets (CWE-319). DIRECTORY_REACH_RENDEZVOUS_HOST (host[:port], optional) is the
// name registrations must sign; DIRECTORY_REACH_RENDEZVOUS_MAX (1024) caps registrations.
// NR-16/NR-17 (docs/brainstorm/21): DIRECTORY_OPERATOR (off | on) requires `X-P2P-Operator` (a universal-account token
// with scope "operate") on every publish, checked against DIRECTORY_OPERATOR_ISSUER, DIRECTORY_OPERATOR_AUDIENCE and the
// pinned DIRECTORY_OPERATOR_KEYS (operator.ts); DIRECTORY_MAX_PER_OPERATOR (3, 0 = off) and
// DIRECTORY_MAX_ORCH_PER_OPERATOR (1, 0 = off) cap one person's gateways and Dev-Orchestrators; DIRECTORY_RATE_LIMITS
// (on | off) is the switch for the per-source token bucket and the per-source and per-person caps.
// ADR-039 M5: DIRECTORY_ORCH_WITHOUT_OPERATOR (refuse | allow, default refuse): a Dev-Orchestrator record is listed only
// with a signed-in operator (DIRECTORY_OPERATOR=on); allow is for a private network or a test.
import { Store } from "./store.js";
import { makeServer } from "./server.js";
import { parseClientIpHeader, parseTrustedProxies, TrustedProxies, ClientIpHeader } from "./client_ip.js";
import { Rendezvous, validRendezvousHost } from "./rendezvous.js";
import { OperatorGate, parseOperatorKeys, validOperatorAudience } from "./operator.js";
import { readFileSync } from "node:fs";

const [host, portText] = (process.env.DIRECTORY_LISTEN ?? "127.0.0.1:8787").split(/:(?=[^:]*$)/);
const port = Number(portText);
if (!Number.isInteger(port) || port < 1 || port > 65535) { console.error("DIRECTORY_LISTEN must be host:port"); process.exit(2); }
const intEnv = (k: string, d: number) => { const v = Number(process.env[k] ?? d); if (!Number.isInteger(v) || v < 1) { console.error(`${k} must be a positive integer`); process.exit(2); } return v; };
const certFile = process.env.DIRECTORY_TLS_CERT ?? "", keyFile = process.env.DIRECTORY_TLS_KEY ?? "";
if (!certFile !== !keyFile) { console.error("DIRECTORY_TLS_CERT and DIRECTORY_TLS_KEY must be set together"); process.exit(2); }
// A missing or unreadable file stops start-up (fail closed); the key's content is never printed.
let tls: { cert: Buffer; key: Buffer } | undefined;
try { tls = certFile ? { cert: readFileSync(certFile), key: readFileSync(keyFile) } : undefined; } catch { console.error("cannot read DIRECTORY_TLS_CERT or DIRECTORY_TLS_KEY"); process.exit(2); }
const rvMode = (process.env.DIRECTORY_REACH_RENDEZVOUS ?? "off").trim().toLowerCase();
if (rvMode !== "off" && rvMode !== "on") { console.error("DIRECTORY_REACH_RENDEZVOUS must be off or on"); process.exit(2); }
// SECURITY: bearer tokens never travel over plain HTTP to the internet (CWE-319); fail closed.
// Forwarded client addresses (client_ip.ts). SECURITY: DIRECTORY_TRUST_PROXY=1 alone used to believe the leftmost
// X-Forwarded-For entry from any peer, which a client controls (CWE-348, finding P7-S1). It now needs the proxies'
// addresses; without them start-up stops (fail closed) instead of silently trusting nothing or everything.
const trustProxy = (process.env.DIRECTORY_TRUST_PROXY ?? "0").trim();
if (trustProxy !== "0" && trustProxy !== "1") { console.error("DIRECTORY_TRUST_PROXY must be 0 or 1"); process.exit(2); }
let trusted: TrustedProxies | null = null; let clientIpHeader: ClientIpHeader = "x-forwarded-for";
try { trusted = parseTrustedProxies(process.env.DIRECTORY_TRUSTED_PROXIES ?? ""); clientIpHeader = parseClientIpHeader(process.env.DIRECTORY_CLIENT_IP_HEADER ?? ""); }
catch (e) { console.error((e as Error).message); process.exit(2); }
if (trustProxy === "1" && !trusted) { console.error("DIRECTORY_TRUST_PROXY=1 needs DIRECTORY_TRUSTED_PROXIES (the proxy or tunnel addresses); see client_ip.ts"); process.exit(2); }
if (trustProxy === "0") trusted = null;
if (rvMode === "on" && !tls && !trusted) { console.error("DIRECTORY_REACH_RENDEZVOUS=on needs DIRECTORY_TLS_CERT/KEY, or DIRECTORY_TRUST_PROXY=1 with DIRECTORY_TRUSTED_PROXIES behind a TLS proxy"); process.exit(2); }
const rvHost = (process.env.DIRECTORY_REACH_RENDEZVOUS_HOST ?? "").trim().toLowerCase();
if (rvHost && !validRendezvousHost(rvHost)) { console.error("DIRECTORY_REACH_RENDEZVOUS_HOST must be a host name with an optional :port"); process.exit(2); }
const rvMax = intEnv("DIRECTORY_REACH_RENDEZVOUS_MAX", 1024);
// Log lines carry gateway ids and outcomes only (CWE-532).
const rendezvous = rvMode === "on" ? new Rendezvous({ host: rvHost, maxGateways: rvMax, log: (line) => console.log(JSON.stringify({ level: "info", msg: line })) }) : undefined;
// NR-16: operator identity. Fail closed: a bad or missing setting stops start-up (CWE-636).
const opMode = (process.env.DIRECTORY_OPERATOR ?? "off").trim().toLowerCase();
if (opMode !== "off" && opMode !== "on") { console.error("DIRECTORY_OPERATOR must be off or on"); process.exit(2); }
let operator: OperatorGate | undefined;
if (opMode === "on") {
  const issuer = (process.env.DIRECTORY_OPERATOR_ISSUER ?? "").trim();
  const audience = (process.env.DIRECTORY_OPERATOR_AUDIENCE ?? "").trim();
  if (!issuer || issuer.length > 256 || /\s/.test(issuer)) { console.error("DIRECTORY_OPERATOR=on needs DIRECTORY_OPERATOR_ISSUER (the account service issuer URL)"); process.exit(2); }
  if (!validOperatorAudience(audience)) { console.error("DIRECTORY_OPERATOR_AUDIENCE must be 3-128 characters of a-z 0-9 . _ : -"); process.exit(2); }
  try { operator = new OperatorGate({ issuer, audience, keys: parseOperatorKeys(process.env.DIRECTORY_OPERATOR_KEYS ?? "") }); }
  catch (e) { console.error((e as Error).message); process.exit(2); }
}
// NR-17: caps per person (0 = off) and the rate-limit switch.
const capEnv = (k: string, d: number) => { const v = Number(process.env[k] ?? d); if (!Number.isInteger(v) || v < 0 || v > 1000) { console.error(`${k} must be an integer from 0 to 1000`); process.exit(2); } return v; };
const caps = { maxPerOperator: capEnv("DIRECTORY_MAX_PER_OPERATOR", 3), maxOrchPerOperator: capEnv("DIRECTORY_MAX_ORCH_PER_OPERATOR", 1) };
const rlMode = (process.env.DIRECTORY_RATE_LIMITS ?? "on").trim().toLowerCase();
if (rlMode !== "on" && rlMode !== "off") { console.error("DIRECTORY_RATE_LIMITS must be on or off"); process.exit(2); }
// SECURITY-WARNING: off removes the per-source token bucket and the per-source and per-person caps (NIST SC-5);
// for a private network or a test only. The record cap, body cap and timeouts stay on.
if (rlMode === "off") console.warn(JSON.stringify({ level: "warn", msg: "DIRECTORY_RATE_LIMITS=off: per-source and per-person limits are OFF (private network or test only)" }));
// ADR-039 M5: Dev-Orchestrators need a signed-in operator unless this is switched to allow.
const orchMode = (process.env.DIRECTORY_ORCH_WITHOUT_OPERATOR ?? "refuse").trim().toLowerCase();
if (orchMode !== "refuse" && orchMode !== "allow") { console.error("DIRECTORY_ORCH_WITHOUT_OPERATOR must be refuse or allow"); process.exit(2); }
// SECURITY-WARNING: allow lists Dev-Orchestrators nobody signed in for (no per-person cap); private network or test only.
if (orchMode === "allow") console.warn(JSON.stringify({ level: "warn", msg: "DIRECTORY_ORCH_WITHOUT_OPERATOR=allow: Dev-Orchestrators are listed without a signed-in operator (private network or test only)" }));
const server = makeServer(new Store(intEnv("DIRECTORY_MAX_RECORDS", 5000), false, Number(process.env.DIRECTORY_MAX_PER_SOURCE ?? 20), caps, rlMode === "on", orchMode === "refuse"), { ratePerMin: intEnv("DIRECTORY_RATE_PER_MIN", 60), trusted, clientIpHeader, tls, rendezvous, operator, rateLimits: rlMode === "on" });
server.listen(port, host, () => console.log(JSON.stringify({ level: "info", msg: "directory listening", host, port, tls: !!tls, rendezvous: !!rendezvous, operator: !!operator, rate_limits: rlMode })));
