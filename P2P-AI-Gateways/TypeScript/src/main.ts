import { Gateway } from "./server.js";
import { ConfigError, configFromEnv } from "./config.js";

async function main(): Promise<void> {
  let cfg;
  try { cfg = configFromEnv(); } catch (e) {
    if (e instanceof ConfigError) { console.error("configuration error: " + e.message); process.exit(2); }
    throw e;
  }
  const gw = new Gateway(cfg);
  await gw.listen();
  console.log(`p2p-gateway listening on ${cfg.listen} (tiers=${cfg.clusters.map((c) => c[0]).join(",")})`);
  const stop = () => { void gw.close().then(() => process.exit(0)); };
  process.on("SIGINT", stop); process.on("SIGTERM", stop);
}
void main();
