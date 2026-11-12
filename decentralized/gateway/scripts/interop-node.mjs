// File: decentralized/gateway/scripts/interop-node.mjs
// Purpose: end-to-end check that an ORIGINAL node from P2P-AI-Nodes (any of the five languages) attaches to this decentralized
//   gateway over the signed node protocol (NODE-SPEC section 3) and serves a chat through the gateway's /api/chat, using a stub
//   Ollama. Usage (after `npm run build` here):
//     node scripts/interop-node.mjs <python|go|typescript|rust|cpp> [--bin <path to a built node binary>]
//   python runs `python3 -m p2pnode`; typescript runs the built CLI in P2P-AI-Nodes/TypeScript/dist; go, rust and cpp need a
//   built binary (--bin), defaulting to the usual build output when it exists. Exit 0 = attached and answered with the stub's
//   text; 1 = failed; 2 = bad usage or the node is not built.
// Security: test data only; every listener is on 127.0.0.1 and nothing leaves the machine. The enrollment token file is
//   written 0600 in a fresh temp folder that is removed at the end.
import http from "node:http";
import { spawn } from "node:child_process";
import { existsSync, mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../dist/src/dgateway.js";
import { defaultDConfig } from "../dist/src/config.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const nodes = path.resolve(here, "../../../P2P-AI-Nodes");
const lang = process.argv[2]; const bi = process.argv.indexOf("--bin"); const binArg = bi > 0 ? process.argv[bi + 1] : "";
const exe = process.platform === "win32" ? ".exe" : "";
// How to start each node: [command, args before --config, working folder, default binary to check]
const LAUNCH = {
  python: () => ["python3", ["-m", "p2pnode"], path.join(nodes, "Python")],
  typescript: () => [process.execPath, [path.join(nodes, "TypeScript", "dist", "src", "cli.js")], path.join(nodes, "TypeScript")],
  go: () => [binArg || path.join(nodes, "Go", "p2pnode" + exe), [], path.join(nodes, "Go")],
  rust: () => [binArg || path.join(nodes, "Rust", "target", "debug", "p2pnode" + exe), [], path.join(nodes, "Rust")],
  cpp: () => [binArg || path.join(nodes, "CPP", "build", "p2pnode" + exe), [], path.join(nodes, "CPP")],
};
if (!LAUNCH[lang]) { console.error("usage: node scripts/interop-node.mjs <python|go|typescript|rust|cpp> [--bin <node binary>]"); process.exit(2); }
const [cmd, preArgs, nodeDir] = LAUNCH[lang]();
if (cmd !== "python3" && !existsSync(lang === "typescript" ? preArgs[0] : cmd)) {
  console.error(`the ${lang} node is not built: ${lang === "typescript" ? preArgs[0] : cmd} is missing (see docs/tutorials/decentralized-quickstart.md, step 3)`); process.exit(2);
}
const dir = mkdtempSync(path.join(tmpdir(), "dgw-interop-"));
const DIGEST = "cd".repeat(32);
const ollama = http.createServer((req, res) => {
  let body = ""; req.on("data", (c) => (body += c));
  req.on("end", () => {
    const j = (o) => { res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify(o)); };
    if (req.url === "/api/tags") return j({ models: [{ name: "tiny:1b", digest: DIGEST, size: 1e9 }] });
    if (req.url === "/api/ps") return j({ models: [{ name: "tiny:1b", digest: DIGEST, size_vram: 1e9 }] });
    if (req.url === "/api/chat") {
      res.writeHead(200, { "Content-Type": "application/x-ndjson" });
      res.write(JSON.stringify({ message: { role: "assistant", content: "stub " }, done: false }) + "\n");
      return res.end(JSON.stringify({ message: { role: "assistant", content: "answer" }, done: true, eval_count: 2, prompt_eval_count: 1 }) + "\n");
    }
    j({ version: "0.0.0" });
  });
});
await new Promise((r) => ollama.listen(0, "127.0.0.1", r));
const cfg = defaultConfig(); cfg.adminKey = "admin-key-0123456789abcdef"; cfg.enrollToken = "enroll-token-0123456789";
const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), nodeAttach: { listen: "127.0.0.1:0", keyFile: path.join(dir, "node.key"), allowedPeers: [], tlsCert: "", tlsKey: "", allowInsecureHttp: false } });
const port = await gw.listen(0, "127.0.0.1");
writeFileSync(path.join(dir, "enroll.token"), cfg.enrollToken + "\n", { mode: 0o600 });
writeFileSync(path.join(dir, "node.json"), JSON.stringify({
  node_name: "interop-" + lang, gateway_url: `http://127.0.0.1:${gw.nodePort}`, gateway_id: gw.nodeAttach.gatewayId, gateway_public_key_hex: gw.nodeAttach.key.publicKey.toString("hex"),
  identity_key_file: "node.key", enroll_token_file: "enroll.token", ollama_url: `http://127.0.0.1:${ollama.address().port}`, mode: "PUBLIC", allowed_models: ["tiny:1b"],
  heartbeat_interval_s: 1, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] } }));
const node = spawn(cmd, [...preArgs, "--config", path.join(dir, "node.json")], { cwd: nodeDir, stdio: ["ignore", "inherit", "inherit"] });
let code = 1;
try {
  for (let i = 0; i < 40 && ![...gw.registry.nodes.values()].some((n) => n.models.includes("tiny:1b")); i++) await new Promise((r) => setTimeout(r, 500));
  if (![...gw.registry.nodes.values()].length) throw new Error("the node never attached");
  const k = await (await fetch(`http://127.0.0.1:${port}/v1/admin/keys`, { method: "POST", headers: { Authorization: "Bearer " + cfg.adminKey, "Content-Type": "application/json" }, body: JSON.stringify({ name: "i", role: "user" }) })).json();
  const r = await fetch(`http://127.0.0.1:${port}/api/chat`, { method: "POST", headers: { Authorization: "Bearer " + k.key, "Content-Type": "application/json" }, body: JSON.stringify({ model: "tiny:1b", messages: [{ role: "user", content: "hi" }], stream: false }) });
  const a = await r.json();
  if (r.status !== 200) { const n = [...gw.registry.nodes.values()][0]; const d = await fetch(n.endpoint + "/api/chat", { method: "POST", body: JSON.stringify({ model: "tiny:1b", messages: [{ role: "user", content: "hi" }] }) }); console.error("direct proxy:", d.status, await d.text(), "models", n.models); }
  console.log(lang, "node: status", r.status, JSON.stringify(a.message ?? a));
  if (r.status === 200 && a.message?.content === "stub answer") code = 0;
} catch (e) { console.error(String(e)); }
node.kill("SIGTERM"); await gw.close(); ollama.close(); rmSync(dir, { recursive: true, force: true });
console.log(code === 0 ? `PASS: the original ${lang} node attached and answered through the decentralized gateway` : `FAIL: ${lang} node`);
process.exit(code);
