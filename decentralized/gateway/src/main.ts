// File: decentralized/gateway/src/main.ts
// Purpose: process entry of the decentralized main gateway: reads GATEWAY_* (base gateway) and DGW_* (this layer),
//   starts the server, stops cleanly on SIGINT/SIGTERM. Config errors exit 2 without a stack trace (CWE-209).
import { configFromEnv, ConfigError } from "p2p-gateway/config";
import { DecentralizedGateway } from "./dgateway.js";
import { dConfigFromEnv, DConfigError } from "./config.js";

async function main(): Promise<void> {
  let gw: DecentralizedGateway;
  try { gw = new DecentralizedGateway(configFromEnv(), dConfigFromEnv()); } catch (e) {
    if (e instanceof ConfigError || e instanceof DConfigError) { console.error("configuration error: " + e.message); process.exit(2); }
    console.error("start-up error: " + (e instanceof Error ? e.message : "unknown error")); process.exit(1);
  }
  try { await gw.listen(); } catch (e) {
    console.error("server startup error: " + (e instanceof Error ? e.message : "unknown error")); process.exit(1);
  }
  console.log(`p2p-decentralized-gateway listening on ${gw.cfg.listen} (discovery ${gw.advertiser ? "on, id " + gw.advertiser.key.id : "off"})`);
  const stop = () => { void gw.close().then(() => process.exit(0)); };
  process.on("SIGINT", stop); process.on("SIGTERM", stop);
}
void main();
