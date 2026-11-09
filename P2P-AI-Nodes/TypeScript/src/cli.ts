#!/usr/bin/env node
// CLI: p2pnode --config node.json [--once] [--print-capabilities] [--version]
import { VERSION, ConfigError, load } from "./config.js";
import { KeyFileError } from "./keyfile.js";
import { Node } from "./node.js";
import { discover } from "./discovery.js";

async function main(): Promise<number> {
  const a = process.argv.slice(2);
  if (a.includes("--version")) { console.log("p2pnode-typescript " + VERSION); return 0; }
  const known = ["--config", "--once", "--print-capabilities", "--version", "--discover"];
  const ci = a.indexOf("--config");
  if (a.some((x, i) => x.startsWith("--") && !known.includes(x)) || (ci >= 0 && !a[ci + 1])) { console.error("usage: p2pnode --config <file> [--once] [--print-capabilities]"); return 2; }
  let cfg;
  try { cfg = load(ci >= 0 ? a[ci + 1] : undefined); }
  catch (e) { console.error("config error:", e instanceof ConfigError ? e.message : e); return 2; }
  if (a.includes("--discover")) {
    // Suggest mode only: list, never connect (docs/features/node-discovery.md).
    if (cfg.discovery !== "suggest") { console.error('discovery is off: set "discovery": "suggest" and "discovery_directories" in the config'); return 2; }
    console.log(JSON.stringify(await discover(cfg), null, 1));
    return 0;
  }
  let node: Node;
  // An unsafe or malformed identity key file stops the node like a bad config (exit 2, as in the other nodes).
  try { node = new Node(cfg); }
  catch (e) { if (e instanceof KeyFileError) { console.error("config error:", e.message); return 2; } throw e; }
  if (a.includes("--print-capabilities")) { console.log(JSON.stringify(await node.capabilities(), null, 1)); return 0; }
  // NODE-SPEC 11: SIGINT and SIGTERM start a graceful shutdown. On Windows Node delivers Ctrl+Break as SIGBREAK and
  // closing the console window as SIGHUP (SIGHUP is left alone elsewhere, so `nohup` keeps working).
  const signals: NodeJS.Signals[] = ["SIGINT", "SIGTERM", ...(process.platform === "win32" ? (["SIGBREAK", "SIGHUP"] as NodeJS.Signals[]) : [])];
  for (const s of signals) process.on(s, () => node.shutdown());
  return node.run(a.includes("--once"));
}
// process.exit after run(): jobs abandoned after the grace period must not keep the process alive (NODE-SPEC 11).
main().then((c) => process.exit(c));
