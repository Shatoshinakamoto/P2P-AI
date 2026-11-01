// Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
import { spawnSync } from "node:child_process";
import os from "node:os";
import { HARD_MAX_MODELS } from "./config.js";

export interface CatalogModel { name: string; params_b: number; size_gb: number }
export interface Gpu { index?: number; vendor?: string; model?: string; vram_gb: number; vram_free_gb?: number; util_pct?: number; temp_c?: number; backend?: string }
export interface Hardware { cpu_cores: number; ram_gb: number; gpus: Gpu[] }

export const DEFAULT_CATALOG: CatalogModel[] = [
  { name: "llama3.2:1b", params_b: 1.2, size_gb: 1.3 }, { name: "llama3.2:3b", params_b: 3.2, size_gb: 2.0 },
  { name: "qwen2.5:7b", params_b: 7.6, size_gb: 4.7 }, { name: "llama3.1:8b", params_b: 8.0, size_gb: 4.9 },
  { name: "qwen2.5:14b", params_b: 14.8, size_gb: 9.0 }, { name: "qwen2.5:32b", params_b: 32.8, size_gb: 20.0 },
  { name: "llama3.1:70b", params_b: 70.6, size_gb: 40.0 },
];

export function selectModels(hw: Hardware, catalog: CatalogModel[] = DEFAULT_CATALOG, maxModels = 2): string[] {
  const cap = Math.min(maxModels, HARD_MAX_MODELS);
  if (cap <= 0) return [];
  const gpu = Math.max(0, ...hw.gpus.map((g) => g.vram_gb));
  const [budget, limit] = gpu > 0 ? [gpu * 0.9, Infinity] : [hw.ram_gb * 0.5, 14.0];
  const cands = catalog.filter((m) => m.size_gb <= budget && m.params_b <= limit)
    .sort((a, b) => b.params_b - a.params_b || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  if (!cands.length) return [];
  const out = [cands[0].name];
  if (cap >= 2) {
    const remaining = budget - cands[0].size_gb;
    const sec = cands.slice(1).find((m) => m.size_gb <= remaining && m.params_b <= 4.0);
    if (sec) out.push(sec.name);
  }
  return out;
}

export function parseNvidiaSmi(text: string): Gpu[] {
  const gpus: Gpu[] = [];
  for (const line of text.split(/\r?\n/).filter((l) => l.trim())) {
    const p = line.split(",").map((x) => x.trim());
    if (p.length < 5) continue;
    const n = p.slice(1, 5).map(Number);
    if (n.some(Number.isNaN)) continue;
    gpus.push({ index: gpus.length, vendor: "nvidia", model: p[0], vram_gb: n[0] / 1024, vram_free_gb: n[1] / 1024, util_pct: n[2], temp_c: n[3], backend: "cuda" });
  }
  return gpus;
}

export function queryGpus(): Gpu[] {
  try { // SECURITY: fixed argv, no shell (CWE-78)
    const r = spawnSync("nvidia-smi", ["--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits"], { encoding: "utf8", timeout: 5000 });
    return r.status === 0 ? parseNvidiaSmi(r.stdout) : [];
  } catch { return []; }
}

export function detect(o: { cpu_cores?: number; ram_gb?: number; gpus?: Gpu[] } = {}): Hardware {
  const gpus = o.gpus?.length ? o.gpus.map((g, i) => ({ backend: "cuda", ...g, index: i })) : queryGpus();
  return { cpu_cores: o.cpu_cores || os.cpus().length || 1, ram_gb: o.ram_gb || Math.round((os.totalmem() / 2 ** 30) * 100) / 100, gpus };
}

export function cpuUtilPct(): number {
  const l = os.loadavg()[0];
  return Math.min(100, (l / (os.cpus().length || 1)) * 100);
}
