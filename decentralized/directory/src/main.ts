// File: decentralized/directory/src/main.ts
// Purpose: starts the discovery directory. Off unless run. Settings from the environment (no secrets are needed).
// DIRECTORY_LISTEN (default 127.0.0.1:8787, loopback so nothing is exposed by accident), DIRECTORY_MAX_RECORDS (5000),
// DIRECTORY_RATE_PER_MIN (60), DIRECTORY_MAX_PER_SOURCE (20 distinct gateway ids per source address, 0 = off), DIRECTORY_TRUST_PROXY (0), DIRECTORY_TLS_CERT and DIRECTORY_TLS_KEY (PEM files; both or neither: serve HTTPS directly,
// else plain HTTP for a TLS-terminating reverse proxy; NIST SC-8). ADR-026 phase 3b: DIRECTORY_REACH_RENDEZVOUS (off | on)
// serves the reach rendezvous on /v1/reach/* (rendezvous.ts); it needs HTTPS (TLS here, or DIRECTORY_TRUST_PROXY=1 behind
// a TLS proxy) because its tokens are secrets (CWE-319). DIRECTORY_REACH_RENDEZVOUS_HOST (host[:port], optional) is the
// name registrations must sign; DIRECTORY_REACH_RENDEZVOUS_MAX (1024) caps registrations.
import { Store } from "./store.js";
import { makeServer } from "./server.js";
import { Rendezvous, validRendezvousHost } from "./rendezvous.js";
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
if (rvMode === "on" && !tls && process.env.DIRECTORY_TRUST_PROXY !== "1") { console.error("DIRECTORY_REACH_RENDEZVOUS=on needs DIRECTORY_TLS_CERT/KEY or DIRECTORY_TRUST_PROXY=1 behind a TLS proxy"); process.exit(2); }
const rvHost = (process.env.DIRECTORY_REACH_RENDEZVOUS_HOST ?? "").trim().toLowerCase();
if (rvHost && !validRendezvousHost(rvHost)) { console.error("DIRECTORY_REACH_RENDEZVOUS_HOST must be a host name with an optional :port"); process.exit(2); }
const rvMax = intEnv("DIRECTORY_REACH_RENDEZVOUS_MAX", 1024);
// Log lines carry gateway ids and outcomes only (CWE-532).
const rendezvous = rvMode === "on" ? new Rendezvous({ host: rvHost, maxGateways: rvMax, log: (line) => console.log(JSON.stringify({ level: "info", msg: line })) }) : undefined;
const server = makeServer(new Store(intEnv("DIRECTORY_MAX_RECORDS", 5000), false, Number(process.env.DIRECTORY_MAX_PER_SOURCE ?? 20)), { ratePerMin: intEnv("DIRECTORY_RATE_PER_MIN", 60), trustProxy: process.env.DIRECTORY_TRUST_PROXY === "1", tls, rendezvous });
server.listen(port, host, () => console.log(JSON.stringify({ level: "info", msg: "directory listening", host, port, tls: !!tls, rendezvous: !!rendezvous })));
