// Bootstrap seed data for the demo database.
// Loads public CSVs into the database on first run.
import { db } from "@/db";
import { clusters, models, peers, settings } from "@/db/schema";
import { readFile } from "fs/promises";
import { parse } from "csv-parse/sync";
import path from "path";
import { fileURLToPath } from "url";

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const PUBLIC_DIR = path.join(__dirname, "../../public");

async function loadCSV(filename: string) {
  const content = await readFile(path.join(PUBLIC_DIR, filename), "utf-8");
  return parse(content, { columns: true, skip_empty_lines: true, trim: true });
}

export async function ensureBootstrapped() {
  const [existing] = await db.select().from(settings).limit(1);
  if (existing) return;

  try {
    const [clusterData, peerData, modelData, configData] = await Promise.all([
      loadCSV("clusters.csv"),
      loadCSV("peers.csv"),
      loadCSV("models.csv"),
      loadCSV("gateway_config.csv"),
    ]);

    await db.insert(clusters).values(clusterData.map((c: any) => ({
      id: c.id,
      name: c.name,
      description: c.description,
      kind: c.tier_type === "cpu_offload" ? "cpu" : "gpu",
      minVramGb: Number(c.min_vram_gb) || 0,
      minRamGb: Number(c.min_vram_gb) || 0,
      maxPeers: Number(c.max_peers) || 0,
      color: c.tier_type === "apex_aggregator" ? "violet" : c.tier_type === "cpu_offload" ? "emerald" : "indigo",
      createdAt: new Date(),
    })));

    await db.insert(peers).values(peerData.map((p: any) => ({
      id: p.id,
      name: p.node_name,
      region: "us-east",
      kind: p.hardware_type === "cpu" ? "cpu" : p.hardware_type === "hybrid" ? "gpu" : "gpu",
      gpuName: p.gpu_model,
      vramGb: Number(p.vram_total_gb) || 0,
      cpuName: p.gpu_model.includes("CPU") ? p.gpu_model : "AMD EPYC",
      cpuCores: Number(p.cpu_cores) || 0,
      ramGb: Number(p.ram_total_gb) || 0,
      os: "ubuntu-24.04",
      bandwidthMbps: Number(p.bandwidth_mbps) || 1000,
      adminStatus: "active",
      status: p.status || "online",
      clusterId: p.cluster_id ? String(p.cluster_id) : null,
      loadPct: Math.floor(Math.random() * 50) + 10,
      temperatureC: Math.floor(Math.random() * 40) + 35,
      activeJobs: 0,
      lastHeartbeatAt: new Date(),
      isSimulated: true,
      createdAt: new Date(),
    })));

    await db.insert(models).values([
      { id: "model_1", tag: "llama3.1:8b", name: "Llama 3.1 8B", family: "llama", paramsB: 8, quantization: "Q4_K_M", vramGb: 6, ramGb: 8, contextK: 128, description: "General purpose 8B parameter model", tier: "standard", createdAt: new Date() },
      { id: "model_2", tag: "llama3.1:70b", name: "Llama 3.1 70B", family: "llama", paramsB: 70, quantization: "Q4_K_M", vramGb: 40, ramGb: 80, contextK: 128, description: "Large 70B parameter model for complex reasoning", tier: "frontier", createdAt: new Date() },
      { id: "model_3", tag: "qwen2.5:32b", name: "Qwen 2.5 32B", family: "qwen", paramsB: 32, quantization: "Q4_K_M", vramGb: 20, ramGb: 40, contextK: 32, description: "Multilingual 32B parameter model", tier: "large", createdAt: new Date() },
      { id: "model_4", tag: "deepseek-coder:6.7b", name: "Deepseek Coder 6.7B", family: "deepseek", paramsB: 6.7, quantization: "Q4_K_M", vramGb: 4, ramGb: 8, contextK: 16, description: "Code-specialized 6.7B parameter model", tier: "light", createdAt: new Date() },
    ]));
  } catch (err) {
    // CSV files may not exist yet; that's OK for dev
    console.warn("Bootstrap seed data not available:", err);
  }
}
