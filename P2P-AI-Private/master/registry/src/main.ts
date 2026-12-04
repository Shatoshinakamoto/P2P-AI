// File: master/registry/src/main.ts (copied from P2P-AI decentralized/directory/src/main.ts, see master/SOURCE.md)
// Purpose: starts the master registry (the discovery directory plus the ADR-032 additions below). Off unless run. Settings from the environment (no secrets are needed).
// DIRECTORY_LISTEN (default 127.0.0.1:8787, loopback so nothing is exposed by accident), DIRECTORY_MAX_RECORDS (5000),
// DIRECTORY_RATE_PER_MIN (60), DIRECTORY_MAX_PER_SOURCE (20 distinct gateway ids per source address, 0 = off), DIRECTORY_TRUST_PROXY (0) with DIRECTORY_TRUSTED_PROXIES and DIRECTORY_CLIENT_IP_HEADER (client_ip.ts: forwarded client addresses are believed only from those proxies, right to left), DIRECTORY_TLS_CERT and DIRECTORY_TLS_KEY (PEM files; both or neither: serve HTTPS directly,
// else plain HTTP for a TLS-terminating reverse proxy; NIST SC-8). ADR-026 phase 3b: DIRECTORY_REACH_RENDEZVOUS (off | on)
// serves the reach rendezvous on /v1/reach/* (rendezvous.ts); it needs HTTPS (TLS here, or DIRECTORY_TRUST_PROXY=1 with trusted proxies, behind
// a TLS proxy) because its tokens are secrets (CWE-319). DIRECTORY_REACH_RENDEZVOUS_HOST (host[:port], optional) is the
// name registrations must sign; DIRECTORY_REACH_RENDEZVOUS_MAX (1024) caps registrations.
import { Store } from "./store.js";
import { makeServer } from "./server.js";
import { parseClientIpHeader, parseTrustedProxies, TrustedProxies, ClientIpHeader } from "./client_ip.js";
import { Rendezvous, validRendezvousHost } from "./rendezvous.js";
import { readFileSync } from "node:fs";
import { GatewayKey, b64decode } from "../../protocol/src/index.js";
import { StunsStore } from "./stuns.js";
import { ListSigner, readSeedFile } from "./signed.js";

// ADR-032 phase 3 settings:
//   REGISTRY_ONLINE_KEY_FILE   64-hex online signing seed, 0600 (secret; secrets manager on the master host)
//   REGISTRY_ONLINE_CERT_FILE  JSON {cert, cert_sig} made by keytool cert on the offline root machine
//   REGISTRY_STUNS_KEYS        comma-separated base64 public keys of the project's own P2P-AI-Stuns servers
//   REGISTRY_STUNS_OPEN        false (default) | true: let volunteers' Stuns servers register (decision M6)
//   REGISTRY_ALLOW_PRIVATE     0 (default) | 1: INSECURE — DEV ONLY, local test runs on loopback addresses
// Without the key and certificate the registry still serves adverts but answers 503 on the signed lists.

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
// SECURITY-WARNING: REGISTRY_ALLOW_PRIVATE=1 accepts loopback and private addresses; for local test runs only.
const allowPrivate = process.env.REGISTRY_ALLOW_PRIVATE === "1";
if (allowPrivate) console.log(JSON.stringify({ level: "warn", msg: "REGISTRY_ALLOW_PRIVATE=1: INSECURE — DEV ONLY, private addresses accepted" }));
let signer: ListSigner | undefined;
const onlineKeyFile = process.env.REGISTRY_ONLINE_KEY_FILE ?? "", onlineCertFile = process.env.REGISTRY_ONLINE_CERT_FILE ?? "";
if (!onlineKeyFile !== !onlineCertFile) { console.error("REGISTRY_ONLINE_KEY_FILE and REGISTRY_ONLINE_CERT_FILE must be set together"); process.exit(2); }
if (onlineKeyFile) {
  // Fail closed: a bad key, a group-readable file or a certificate for another key stops start-up (CWE-636).
  try { signer = new ListSigner(new GatewayKey(readSeedFile(onlineKeyFile, "REGISTRY_ONLINE_KEY_FILE")), JSON.parse(readFileSync(onlineCertFile, "utf8"))); }
  catch (e) { console.error(`online signing key: ${(e as Error).message}`); process.exit(2); }
  const left = signer.notAfter - Math.floor(Date.now() / 1000);
  if (left <= 0) { console.error("REGISTRY_ONLINE_CERT_FILE has expired; ask the root key holder for a new certificate"); process.exit(2); }
  if (left < 14 * 86400) console.log(JSON.stringify({ level: "warn", msg: "online key certificate ends in less than 14 days", days_left: Math.floor(left / 86400) }));
}
const stunsKeys = (process.env.REGISTRY_STUNS_KEYS ?? "").split(",").map((k) => k.trim()).filter(Boolean);
if (stunsKeys.some((k) => !b64decode(k, 32))) { console.error("REGISTRY_STUNS_KEYS must be base64 Ed25519 public keys (32 bytes)"); process.exit(2); }
const stunsOpen = (process.env.REGISTRY_STUNS_OPEN ?? "false").trim().toLowerCase();
if (stunsOpen !== "false" && stunsOpen !== "true") { console.error("REGISTRY_STUNS_OPEN must be true or false"); process.exit(2); }
const stuns = new StunsStore({ allowKeys: new Set(stunsKeys), open: stunsOpen === "true", allowPrivate });
const server = makeServer(new Store(intEnv("DIRECTORY_MAX_RECORDS", 5000), allowPrivate, Number(process.env.DIRECTORY_MAX_PER_SOURCE ?? 20)), { ratePerMin: intEnv("DIRECTORY_RATE_PER_MIN", 60), trusted, clientIpHeader, tls, rendezvous, stuns, signer });
server.listen(port, host, () => console.log(JSON.stringify({ level: "info", msg: "registry listening", host, port, tls: !!tls, rendezvous: !!rendezvous, signed_lists: !!signer, stuns_keys: stunsKeys.length, stuns_open: stunsOpen === "true" })));
