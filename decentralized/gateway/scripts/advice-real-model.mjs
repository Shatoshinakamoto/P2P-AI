// File: decentralized/gateway/scripts/advice-real-model.mjs
// Purpose: runs POST /v1/admin/recommendations/advice against a REAL Ollama model. TEST HARNESS ONLY.
//   Env: OLLAMA_URL (default http://127.0.0.1:11434), ADVICE_MODEL (default: the smallest model Ollama lists).
//   The gateway uses the Ollama as its own private local node; one made-up failing node creates a recommendation to explain.
//   Exit 0 = HTTP 200, non-empty text, no decision recorded. Test data only; nothing leaves the machine.
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../dist/src/dgateway.js";
import { defaultDConfig } from "../dist/src/config.js";

const url = (process.env.OLLAMA_URL || "http://127.0.0.1:11434").replace(/\/+$/, "");
let model = process.env.ADVICE_MODEL || "";
if (!model) {
  const tags = await (await fetch(url + "/api/tags")).json();
  const ms = (tags.models || []).filter((m) => !/embed|cloud/i.test(m.name) && m.size > 1e8).sort((a, b) => a.size - b.size);
  if (!ms.length) { console.error("no local chat model installed in Ollama (cloud and embedding models are skipped); set ADVICE_MODEL"); process.exit(3); }
  model = ms[0].name;
}
console.log("model:", model);
const cfg = defaultConfig(); cfg.adminKey = "admin-key-0123456789abcdef"; cfg.ollamaUrl = url; cfg.localVramGb = 64; // the local Ollama is a private static node; do not let the VRAM estimate refuse the model
const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), adviceModel: model });
const port = await gw.listen(0, "127.0.0.1");
const [bad] = gw.registry.register("flaky-node", "gpu", 8, 16, 4, "http://10.9.9.9:1", ["tiny:1b"], false, false, "public"); bad.failures = 7;
await gw.refreshLocal?.().catch(() => {});
const t0 = Date.now(); let code = 1;
try {
  const r = await fetch(`http://127.0.0.1:${port}/v1/admin/recommendations/advice`, { method: "POST", headers: { Authorization: "Bearer " + cfg.adminKey } });
  const a = await r.json();
  console.log("status", r.status, "seconds", Math.round((Date.now() - t0) / 100) / 10);
  console.log(JSON.stringify(a, null, 1).slice(0, 3000));
  const list = await (await fetch(`http://127.0.0.1:${port}/v1/admin/recommendations`, { headers: { Authorization: "Bearer " + cfg.adminKey } })).json();
  const untouched = list.data.every((x) => x.status === "open");
  console.log("recommendations still open:", untouched);
  if (r.status === 200 && typeof a.text === "string" && a.text.length > 20 && untouched) code = 0;
} catch (e) { console.error(String(e)); }
await gw.close();
process.exit(code);
