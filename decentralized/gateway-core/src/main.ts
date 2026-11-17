import { Gateway } from "./server.js";
import { ConfigError, configFromEnv } from "./config.js";
import { setupLogging } from "./logging.js";

async function main(): Promise<void> {
  let cfg;
  try { cfg = configFromEnv(); } catch (e) {
    if (e instanceof ConfigError) { console.error("configuration error: " + e.message); process.exit(2); }
    throw e;
  }
  setupLogging(cfg.logFormat); // GATEWAY_LOG_FORMAT=json: every log line is one JSON object
  const gw = new Gateway(cfg);
  try { await gw.listen(); } catch (e) {
    console.error("server startup error: " + (e instanceof Error ? e.message : "unknown error"));
    process.exit(1);
  }
  console.log(`p2p-gateway listening on ${cfg.listen} (tiers=${cfg.clusters.map((c) => c[0]).join(",")})`);
  const stop = () => { void gw.close().then(() => process.exit(0)); };
  process.on("SIGINT", stop); process.on("SIGTERM", stop);
}
void main();
