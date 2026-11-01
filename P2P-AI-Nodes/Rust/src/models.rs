//! Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
use crate::config::{Config, HARD_MAX_MODELS};
use std::process::Command;

#[derive(Clone, Debug, PartialEq)]
pub struct CatalogModel {
    pub name: &'static str,
    pub params_b: f64,
    pub size_gb: f64,
}
#[derive(Clone, Debug, Default)]
pub struct Gpu {
    pub vendor: String,
    pub model: String,
    pub vram_gb: f64,
    pub free_gb: f64,
    pub util_pct: f64,
    pub temp_c: f64,
}
#[derive(Clone, Debug, Default)]
pub struct Hardware {
    pub cpu_cores: usize,
    pub ram_gb: f64,
    pub gpus: Vec<Gpu>,
}

pub const DEFAULT_CATALOG: [CatalogModel; 7] = [
    CatalogModel { name: "llama3.2:1b", params_b: 1.2, size_gb: 1.3 },
    CatalogModel { name: "llama3.2:3b", params_b: 3.2, size_gb: 2.0 },
    CatalogModel { name: "qwen2.5:7b", params_b: 7.6, size_gb: 4.7 },
    CatalogModel { name: "llama3.1:8b", params_b: 8.0, size_gb: 4.9 },
    CatalogModel { name: "qwen2.5:14b", params_b: 14.8, size_gb: 9.0 },
    CatalogModel { name: "qwen2.5:32b", params_b: 32.8, size_gb: 20.0 },
    CatalogModel { name: "llama3.1:70b", params_b: 70.6, size_gb: 40.0 },
];

pub fn select_models(hw: &Hardware, catalog: &[CatalogModel], max_models: usize) -> Vec<String> {
    let cap = max_models.min(HARD_MAX_MODELS);
    if cap == 0 {
        return vec![];
    }
    let gpu = hw.gpus.iter().map(|g| g.vram_gb).fold(0.0, f64::max);
    let (budget, limit) = if gpu > 0.0 { (gpu * 0.9, f64::INFINITY) } else { (hw.ram_gb * 0.5, 14.0) };
    let mut c: Vec<&CatalogModel> = catalog.iter().filter(|m| m.size_gb <= budget && m.params_b <= limit).collect();
    c.sort_by(|a, b| b.params_b.partial_cmp(&a.params_b).unwrap().then(a.name.cmp(b.name)));
    let Some(first) = c.first() else { return vec![] };
    let mut out = vec![first.name.to_string()];
    if cap >= 2 {
        let rem = budget - first.size_gb;
        if let Some(sec) = c[1..].iter().find(|m| m.size_gb <= rem && m.params_b <= 4.0) {
            out.push(sec.name.to_string());
        }
    }
    out
}

pub fn parse_nvidia_smi(text: &str) -> Vec<Gpu> {
    let mut gpus = vec![];
    for line in text.lines() {
        let p: Vec<&str> = line.split(',').map(|x| x.trim()).collect();
        if p.len() < 5 {
            continue;
        }
        let n: Vec<f64> = p[1..5].iter().filter_map(|x| x.parse().ok()).collect();
        if n.len() != 4 {
            continue;
        }
        gpus.push(Gpu { vendor: "nvidia".into(), model: p[0].into(), vram_gb: n[0] / 1024.0, free_gb: n[1] / 1024.0, util_pct: n[2], temp_c: n[3] });
    }
    gpus
}

pub fn query_gpus() -> Vec<Gpu> {
    // SECURITY: fixed argv, no shell (CWE-78).
    match Command::new("nvidia-smi").args(["--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu", "--format=csv,noheader,nounits"]).output() {
        Ok(o) if o.status.success() => parse_nvidia_smi(&String::from_utf8_lossy(&o.stdout)),
        _ => vec![],
    }
}

pub fn detect(c: &Config) -> Hardware {
    let gpus = if !c.hw_gpu_vram_gb.is_empty() {
        c.hw_gpu_vram_gb.iter().map(|v| Gpu { vram_gb: *v, free_gb: *v, ..Default::default() }).collect()
    } else {
        query_gpus()
    };
    Hardware {
        cpu_cores: if c.hw_cpu_cores > 0 { c.hw_cpu_cores } else { std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1) },
        ram_gb: if c.hw_ram_gb > 0.0 { c.hw_ram_gb } else { total_ram_gb() },
        gpus,
    }
}

#[cfg(windows)]
pub fn total_ram_gb() -> f64 {
    #[repr(C)]
    struct MemStatusEx {
        length: u32,
        load: u32,
        total_phys: u64,
        avail_phys: u64,
        total_page: u64,
        avail_page: u64,
        total_virtual: u64,
        avail_virtual: u64,
        avail_ext: u64,
    }
    #[link(name = "kernel32")]
    extern "system" {
        fn GlobalMemoryStatusEx(m: *mut MemStatusEx) -> i32;
    }
    let mut m = MemStatusEx { length: std::mem::size_of::<MemStatusEx>() as u32, load: 0, total_phys: 0, avail_phys: 0, total_page: 0, avail_page: 0, total_virtual: 0, avail_virtual: 0, avail_ext: 0 };
    // SAFETY: m is a correctly sized, initialised MEMORYSTATUSEX; the call only writes into it.
    if unsafe { GlobalMemoryStatusEx(&mut m) } == 0 {
        return 0.0;
    }
    m.total_phys as f64 / (1u64 << 30) as f64
}

#[cfg(not(windows))]
pub fn total_ram_gb() -> f64 {
    std::fs::read_to_string("/proc/meminfo")
        .ok()
        .and_then(|t| t.lines().find(|l| l.starts_with("MemTotal:")).and_then(|l| l.split_whitespace().nth(1).and_then(|x| x.parse::<f64>().ok())))
        .map(|kb| kb / (1u64 << 20) as f64)
        .unwrap_or(0.0)
}

/// CPU utilisation proxy; 0.0 means unknown (never blocks).
#[cfg(not(windows))]
pub fn cpu_util_pct() -> f64 {
    std::fs::read_to_string("/proc/loadavg")
        .ok()
        .and_then(|t| t.split_whitespace().next().and_then(|x| x.parse::<f64>().ok()))
        .map(|l| (l / std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1) as f64 * 100.0).min(100.0))
        .unwrap_or(0.0)
}
#[cfg(windows)]
pub fn cpu_util_pct() -> f64 {
    0.0
}
