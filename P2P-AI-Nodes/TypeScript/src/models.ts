// Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import { HARD_MAX_MODELS } from "./config.js";

export interface CatalogModel { name: string; params_b: number; size_gb: number }
export interface Gpu { index?: number; vendor?: string; model?: string; vram_gb: number; vram_free_gb?: number; util_pct?: number; temp_c?: number; backend?: string; driver?: string }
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
  const gpus = [
    ...parseNvidiaSmi(run("nvidia-smi", ["--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits"])),
    ...parseRocmSmi(run("rocm-smi", ["--showproductname", "--showmeminfo", "vram", "--showuse", "--showtemp", "--csv"])),
  ];
  return gpus.map((g, i) => ({ ...g, index: i }));
}

// SECURITY: fixed argv, no shell, 5 s timeout (CWE-78 / CWE-400).
function run(cmd: string, args: string[]): string {
  try { const r = spawnSync(cmd, args, { encoding: "utf8", timeout: 5000 }); return r.status === 0 ? r.stdout : ""; } catch { return ""; }
}

export function vendorFromText(s: string): string {
  const t = s.toLowerCase();
  if (t.includes("nvidia")) return "nvidia";
  if (["amd", "advanced micro", "radeon", "ati "].some((k) => t.includes(k))) return "amd";
  if (t.includes("intel")) return "intel";
  if (t.includes("apple")) return "apple";
  return "other";
}

export function defaultBackend(vendor: string): string {
  return ({ nvidia: "cuda", amd: "rocm", apple: "metal" } as Record<string, string>)[vendor] ?? "vulkan";
}

/** Parses `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` (header-driven). */
export function parseRocmSmi(text: string): Gpu[] {
  const lines = text.split(/\r?\n/).filter((l) => l.trim());
  if (lines.length < 2) return [];
  const head = lines[0].split(",").map((h) => h.trim().toLowerCase());
  const col = (s: string) => head.findIndex((h) => h.includes(s));
  const [cn, ct, cu, cuse, ctemp] = [col("card series"), col("vram total memory"), col("vram total used"), col("gpu use"), col("temperature")];
  if (ct < 0) return [];
  const gpus: Gpu[] = [];
  for (const line of lines.slice(1)) {
    const p = line.split(",").map((x) => x.trim());
    const total = Number(p[ct]) / 2 ** 30, used = cu >= 0 ? Number(p[cu]) / 2 ** 30 : 0;
    if (!Number.isFinite(total) || !Number.isFinite(used) || p[ct] === undefined || p[ct] === "") continue;
    gpus.push({ index: gpus.length, vendor: "amd", model: cn >= 0 ? p[cn] : "AMD GPU", vram_gb: total, vram_free_gb: Math.max(0, total - used),
      util_pct: cuse >= 0 ? Number(p[cuse]) || 0 : 0, temp_c: ctemp >= 0 ? Number(p[ctemp]) || 0 : 0, backend: "rocm" });
  }
  return gpus;
}

export const WMI_ARGS = ["-NoProfile", "-NonInteractive", "-Command",
  "Get-CimInstance Win32_VideoController | ForEach-Object { '{0}|{1}|{2}|{3}' -f $_.Name,$_.AdapterRAM,$_.AdapterCompatibility,$_.DriverVersion }"];

/** Parses 'name|adapter_ram_bytes|vendor|driver'. WMI AdapterRAM is 32-bit (<=4 GiB) so VRAM is under-reported; use the config override for exact values. */
export function parseWmi(text: string): Gpu[] {
  const gpus: Gpu[] = [];
  for (const line of text.split(/\r?\n/)) {
    const p = line.split("|").map((x) => x.trim());
    if (p.length < 4 || !p[0] || /basic display|remote display|virtual/i.test(p[0])) continue;
    const ram = Number(p[1]) || 0;
    gpus.push({ index: gpus.length, vendor: vendorFromText(`${p[2]} ${p[0]}`), model: p[0], vram_gb: ram / 2 ** 30, vram_free_gb: ram / 2 ** 30, util_pct: 0, temp_c: 0, backend: "directml", driver: p[3] });
  }
  return gpus;
}

/** Apple Silicon: unified memory; ~75% of RAM is GPU-addressable (estimate). */
export function appleGpu(platform: string, arch: string, ramGb: number): Gpu[] {
  if (platform !== "darwin" || arch !== "arm64") return [];
  const v = Math.round(ramGb * 0.75 * 100) / 100;
  return [{ index: 0, vendor: "apple", model: "Apple Silicon GPU", vram_gb: v, vram_free_gb: v, util_pct: 0, temp_c: 0, backend: "metal" }];
}

export function detect(o: { cpu_cores?: number; ram_gb?: number; gpus?: Gpu[] } = {}): Hardware {
  const ram = o.ram_gb || Math.round((os.totalmem() / 2 ** 30) * 100) / 100;
  let gpus: Gpu[] = [];
  if (o.gpus?.length) gpus = o.gpus.map((g, i) => ({ ...g, backend: g.backend || defaultBackend(g.vendor ?? ""), index: i }));
  else if (process.env.P2P_NODE_GPU_PROBE !== "0") { // =0 disables probing (deterministic CI / CPU-only operation)
    gpus = queryGpus();
    if (!gpus.length && process.platform === "win32") gpus = parseWmi(run("powershell", WMI_ARGS));
    if (!gpus.length) gpus = appleGpu(process.platform, process.arch, ram);
  }
  return { cpu_cores: o.cpu_cores || os.cpus().length || 1, ram_gb: ram, gpus };
}

/** Cumulative CPU counters (NODE-SPEC 8.1): kernel includes idle, GetSystemTimes semantics. */
export interface CpuTimes { idle: number; kernel: number; user: number }

/**
 * Busy percent between two samples, or -1 when the pair gives no valid reading (no time passed, a counter went
 * backwards, idle > total). SECURITY: invalid samples never produce a reading, so a counter reset cannot report
 * a fake 0 % to the overload policy (CWE-20).
 */
export function cpuUtilFromTimes(prev: CpuTimes, cur: CpuTimes): number {
  if (cur.idle < prev.idle || cur.kernel < prev.kernel || cur.user < prev.user) return -1;
  const idle = cur.idle - prev.idle;
  const total = cur.kernel - prev.kernel + (cur.user - prev.user);
  if (total === 0 || idle > total) return -1;
  return 100 * (1 - idle / total);
}

/** Keeps the previous sample and the last good reading; samples at most once per second. */
export class CpuSampler {
  private prev: CpuTimes | null = null; private at = 0; private last = 0;
  constructor(private read: () => CpuTimes | null) {}
  pct(nowMs: number): number {
    if (this.prev && nowMs - this.at < 1000) return this.last;
    const t = this.read();
    if (!t) return this.last;
    if (this.prev) { const v = cpuUtilFromTimes(this.prev, t); if (v >= 0) this.last = v; }
    this.prev = t; this.at = nowMs;
    return this.last;
  }
}

/** Sum of os.cpus() times mapped to GetSystemTimes shape (ms units; only ratios matter). */
export function osCpuTimes(): CpuTimes | null {
  const cs = os.cpus();
  if (!cs.length) return null;
  let idle = 0, kernel = 0, user = 0;
  for (const c of cs) { idle += c.times.idle; kernel += c.times.sys + c.times.irq + c.times.idle; user += c.times.user + c.times.nice; }
  return { idle, kernel, user };
}

const winCpu = process.platform === "win32" ? new CpuSampler(osCpuTimes) : null;
winCpu?.pct(Date.now()); // first sample at start, so the first heartbeat already has a reading

/**
 * CPU utilisation (NODE-SPEC 8.1). Windows: os.cpus() deltas (os.loadavg() is always 0 there); elsewhere load
 * average / cores. 0 means unknown. SECURITY: a real Windows value lets the overload policy refuse work.
 */
export function cpuUtilPct(): number {
  if (winCpu) return winCpu.pct(Date.now());
  const l = os.loadavg()[0];
  return Math.min(100, (l / (os.cpus().length || 1)) * 100);
}

// ---- RAM use for resource admission (NODE-SPEC 8.2, vectors `meminfo`) ----
const LIMIT = 2 ** 53; // values at or above 2^53 are refused, so every language gets the same exact integers

/** Non-negative decimal integer of 1..maxLen ASCII digits, else null (no sign, spaces or exponent). */
function digits(s: string, maxLen = 15): number | null {
  return s.length >= 1 && s.length <= maxLen && /^[0-9]+$/.test(s) ? Number(s) : null;
}

/**
 * `/proc/meminfo` text -> `[total_bytes, available_bytes]`; -1 for a missing or malformed value.
 * SECURITY: strict `<Name>: <digits> kB` lines and a 2^53 bound, so odd input can't produce a huge or negative
 * reading that would switch the memory check off or on by mistake (CWE-20, CWE-190).
 */
export function parseMeminfo(text: string): [number, number] {
  const found = new Map<string, number>();
  for (const line of text.split("\n")) {
    const f = line.split(/\s+/).filter((x) => x !== "");
    if (!f.length || (f[0] !== "MemTotal:" && f[0] !== "MemAvailable:") || found.has(f[0])) continue;
    const n = f.length === 3 && f[2] === "kB" ? digits(f[1]) : null;
    found.set(f[0], n !== null && n * 1024 < LIMIT ? n * 1024 : -1);
  }
  return [found.get("MemTotal:") ?? -1, found.get("MemAvailable:") ?? -1];
}

/** macOS `vm_stat` text -> available bytes ((free + inactive + speculative) x page size), or -1. */
export function parseVmStat(text: string): number {
  const lines = text.split("\n");
  const head = lines[0];
  const i = head.indexOf("(page size of ");
  if (i < 0) return -1;
  const rest = head.slice(i + "(page size of ".length);
  const j = rest.indexOf(" bytes)");
  const page = j > 0 ? digits(rest.slice(0, j), 7) : null;
  if (page === null || page < 1 || page > 1048576) return -1;
  const want = new Map<string, number | null>([["Pages free", null], ["Pages inactive", null], ["Pages speculative", null]]);
  for (const line of lines.slice(1)) {
    const k = line.indexOf(":");
    if (k < 0) continue;
    const name = line.slice(0, k).trim();
    let val = line.slice(k + 1).trim();
    if (!want.has(name) || want.get(name) !== null) continue;
    if (val.endsWith(".")) val = val.slice(0, -1);
    const n = digits(val);
    if (n === null) return -1;
    want.set(name, n);
  }
  let sum = 0;
  for (const v of want.values()) { if (v === null) return -1; sum += v; }
  const avail = sum * page;
  return avail < LIMIT ? avail : -1;
}

/** `[ram_util_pct, available_bytes]`; `[0, -1]` when unknown. Available is clamped to total. */
export function ramReading(total: number, available: number): [number, number] {
  if (total <= 0 || available < 0) return [0, -1];
  const a = Math.min(available, total);
  return [(100 * (total - a)) / total, a];
}

/**
 * Live `[ram_util_pct, available_bytes]` for this host (NODE-SPEC 8.2); `[0, -1]` when unknown. Windows: os.totalmem()
 * and os.freemem(), which libuv reads from GlobalMemoryStatusEx (ullTotalPhys, ullAvailPhys). macOS: `vm_stat` with
 * the detected RAM as total. Linux: /proc/meminfo. SECURITY: fixed argv, no shell (CWE-78); a failure means
 * "unknown", which never blocks work by itself.
 */
export function ramStatus(totalHintBytes: number): [number, number] {
  try {
    if (process.platform === "win32") return ramReading(os.totalmem(), os.freemem());
    if (process.platform === "darwin") return ramReading(Math.trunc(totalHintBytes), parseVmStat(run("vm_stat", [])));
    const fd = fs.openSync("/proc/meminfo", "r");
    try {
      const buf = Buffer.alloc(1 << 16);
      const n = fs.readSync(fd, buf, 0, buf.length, 0);
      return ramReading(...parseMeminfo(buf.subarray(0, n).toString("latin1")));
    } finally { fs.closeSync(fd); }
  } catch { return [0, -1]; }
}

/** Available RAM (capped at the reported RAM when > 0) plus live free VRAM of cuda/rocm GPUs (NODE-SPEC 4); -1 = unknown. */
export function memFreeBytes(available: number, ramCapBytes: number, liveGpus: Gpu[]): number {
  if (available < 0) return -1;
  if (ramCapBytes > 0) available = Math.min(available, Math.trunc(ramCapBytes));
  const vram = liveGpus.filter((g) => g.backend === "cuda" || g.backend === "rocm")
    .reduce((a, g) => a + Math.trunc((g.vram_free_gb ?? 0) * 2 ** 30), 0);
  return available + Math.max(0, vram);
}
