// File: decentralized/directory/src/main.ts
// Purpose: starts the discovery directory. Off unless run. Settings from the environment (no secrets are needed).
// DIRECTORY_LISTEN (default 127.0.0.1:8787, loopback so nothing is exposed by accident), DIRECTORY_MAX_RECORDS (5000),
// DIRECTORY_RATE_PER_MIN (60), DIRECTORY_MAX_PER_SOURCE (20 distinct gateway ids per source address, 0 = off), DIRECTORY_TRUST_PROXY (0). TLS is expected at the reverse proxy (NIST SC-8).
import { Store } from "./store.js";
import { makeServer } from "./server.js";

const [host, portText] = (process.env.DIRECTORY_LISTEN ?? "127.0.0.1:8787").split(/:(?=[^:]*$)/);
const port = Number(portText);
if (!Number.isInteger(port) || port < 1 || port > 65535) { console.error("DIRECTORY_LISTEN must be host:port"); process.exit(2); }
const intEnv = (k: string, d: number) => { const v = Number(process.env[k] ?? d); if (!Number.isInteger(v) || v < 1) { console.error(`${k} must be a positive integer`); process.exit(2); } return v; };
const server = makeServer(new Store(intEnv("DIRECTORY_MAX_RECORDS", 5000), false, Number(process.env.DIRECTORY_MAX_PER_SOURCE ?? 20)), { ratePerMin: intEnv("DIRECTORY_RATE_PER_MIN", 60), trustProxy: process.env.DIRECTORY_TRUST_PROXY === "1" });
server.listen(port, host, () => console.log(JSON.stringify({ level: "info", msg: "directory listening", host, port })));
