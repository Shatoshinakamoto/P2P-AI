#!/usr/bin/env node
// Peer agent: dependency-free (Node >= 18). Sends heartbeats with hardware/load to the gateway.
// Usage: node scripts/peer-agent.mjs --gateway https://host --token p2p_peer_xxx [--interval 15] [--region eu]
// --gateway is the WEB APP's address: the agent posts to <url>/api/gateway/heartbeat (P2P-AI-Web legacy peer
// registry). Real inference nodes attach to a gateway instead (P2P-AI-Nodes). Moved here from
// p2p-ai-model-network/cli/ on 2026-11-12 when that legacy folder was removed. Docs: docs/commands/peer-agent.md.
// SECURITY: token via --token or P2P_PEER_TOKEN env (prefer env; never logged). Only HTTPS gateways
// are accepted except localhost (CWE-319). Agent never executes remote commands; it only reports state.
import os from "node:os";

const args = Object.fromEntries(process.argv.slice(2).reduce((a, v, i, arr) => (v.startsWith("--") ? [...a, [v.slice(2), arr[i + 1]]] : a), []));
const gateway = (args.gateway || process.env.P2P_GATEWAY || "").replace(/\/$/, "");
const token = args.token || process.env.P2P_PEER_TOKEN || "";
const interval = Math.max(5, Number(args.interval || 15));
const ollama = process.env.OLLAMA_URL || "http://127.0.0.1:11434";

if (!gateway || !token) { console.error("Usage: node peer-agent.mjs --gateway <url> --token <p2p_peer_...>"); process.exit(2); }
const u = new URL(gateway);
if (u.protocol !== "https:" && !["localhost", "127.0.0.1", "[::1]"].includes(u.hostname)) { console.error("Refusing non-HTTPS gateway."); process.exit(2); }

async function loadedModels() {
  try {
    const r = await fetch(`${ollama}/api/ps`, { signal: AbortSignal.timeout(3000) });
    const j = await r.json();
    return (j.models || []).map((m) => String(m.name).slice(0, 120)).slice(0, 2);
  } catch { return []; }
}

function load() {
  const cores = os.cpus().length || 1;
  return Math.min(100, Math.round((os.loadavg()[0] / cores) * 100));
}

async function beat() {
  const body = {
    cpuName: (os.cpus()[0]?.model || "cpu").slice(0, 120), cpuCores: os.cpus().length,
    ramGb: Math.round(os.totalmem() / 2 ** 30), os: os.platform(), load: load(),
    region: args.region?.slice(0, 60), loadedModels: await loadedModels(),
  };
  try {
    const r = await fetch(`${gateway}/api/gateway/heartbeat`, {
      method: "POST", headers: { "content-type": "application/json", authorization: `Bearer ${token}` },
      body: JSON.stringify(body), signal: AbortSignal.timeout(10000),
    });
    console.log(new Date().toISOString(), r.ok ? "heartbeat ok" : `heartbeat failed ${r.status}`);
  } catch (e) { console.error("heartbeat error:", e.message); }
}

await beat();
setInterval(beat, interval * 1000);
