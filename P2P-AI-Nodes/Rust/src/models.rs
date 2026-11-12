//! Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
use crate::config::{Config, HARD_MAX_MODELS};
use std::io::Read;
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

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
    pub backend: String,
    pub driver: String,
}
#[derive(Clone, Debug, Default)]
pub struct Hardware {
    pub cpu_cores: usize,
    pub ram_gb: f64,
    pub gpus: Vec<Gpu>,
}

pub const DEFAULT_CATALOG: [CatalogModel; 7] = [
    CatalogModel {
        name: "llama3.2:1b",
        params_b: 1.2,
        size_gb: 1.3,
    },
    CatalogModel {
        name: "llama3.2:3b",
        params_b: 3.2,
        size_gb: 2.0,
    },
    CatalogModel {
        name: "qwen2.5:7b",
        params_b: 7.6,
        size_gb: 4.7,
    },
    CatalogModel {
        name: "llama3.1:8b",
        params_b: 8.0,
        size_gb: 4.9,
    },
    CatalogModel {
        name: "qwen2.5:14b",
        params_b: 14.8,
        size_gb: 9.0,
    },
    CatalogModel {
        name: "qwen2.5:32b",
        params_b: 32.8,
        size_gb: 20.0,
    },
    CatalogModel {
        name: "llama3.1:70b",
        params_b: 70.6,
        size_gb: 40.0,
    },
];

pub fn select_models(hw: &Hardware, catalog: &[CatalogModel], max_models: usize) -> Vec<String> {
    let cap = max_models.min(HARD_MAX_MODELS);
    if cap == 0 {
        return vec![];
    }
    let gpu = hw.gpus.iter().map(|g| g.vram_gb).fold(0.0, f64::max);
    let (budget, limit) = if gpu > 0.0 {
        (gpu * 0.9, f64::INFINITY)
    } else {
        (hw.ram_gb * 0.5, 14.0)
    };
    let mut c: Vec<&CatalogModel> = catalog
        .iter()
        .filter(|m| m.size_gb <= budget && m.params_b <= limit)
        .collect();
    c.sort_by(|a, b| {
        b.params_b
            .partial_cmp(&a.params_b)
            .unwrap()
            .then(a.name.cmp(b.name))
    });
    let Some(first) = c.first() else {
        return vec![];
    };
    let mut out = vec![first.name.to_string()];
    if cap >= 2 {
        let rem = budget - first.size_gb;
        if let Some(sec) = c[1..]
            .iter()
            .find(|m| m.size_gb <= rem && m.params_b <= 4.0)
        {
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
        gpus.push(Gpu {
            vendor: "nvidia".into(),
            model: p[0].into(),
            vram_gb: n[0] / 1024.0,
            free_gb: n[1] / 1024.0,
            util_pct: n[2],
            temp_c: n[3],
            backend: "cuda".into(),
            driver: String::new(),
        });
    }
    gpus
}

/// How long a local hardware tool (nvidia-smi, rocm-smi, PowerShell WMI, vm_stat) may run: the same 5 s as the Go,
/// Python and TypeScript nodes.
pub const TOOL_TIMEOUT: Duration = Duration::from_secs(5);
/// The most output kept from one tool run (the C++ node's bound): enough for many GPUs, never unbounded memory.
pub const TOOL_MAX_OUTPUT: u64 = 1 << 20;

/// Run a local hardware tool and return its standard output, or "" when it is missing, fails or is too slow.
///
/// `name` and `args` are fixed strings from this crate, never input from the network. The caller is the heartbeat
/// and the self-training idle check, so a hanging vendor tool (a stuck GPU driver can do that) must not stall them.
///
/// SECURITY: fixed argv, no shell (CWE-78). The child runs at most `timeout` and is then killed and reaped
/// (CWE-400: a hung tool cannot block the node; no zombie is left). Its stdout is read on a helper thread so a full
/// pipe cannot deadlock the wait, and at most `TOOL_MAX_OUTPUT` bytes are kept (CWE-770). Stdin and stderr are null,
/// so the tool cannot wait on input and its messages never reach the node's log.
pub fn run_tool_within(name: &str, args: &[&str], timeout: Duration) -> String {
    let mut child = match Command::new(name)
        .args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
    {
        Ok(c) => c,
        Err(_) => return String::new(),
    };
    let mut stdout = match child.stdout.take() {
        Some(s) => s,
        None => {
            let _ = child.kill();
            let _ = child.wait();
            return String::new();
        }
    };
    let reader = std::thread::spawn(move || {
        let mut buf = Vec::new();
        // Read up to the bound, then drain the rest so the child never blocks on a full pipe.
        let _ = (&mut stdout).take(TOOL_MAX_OUTPUT).read_to_end(&mut buf);
        let _ = std::io::copy(&mut stdout, &mut std::io::sink());
        buf
    });
    let deadline = Instant::now() + timeout;
    let status = loop {
        match child.try_wait() {
            Ok(Some(st)) => break Some(st),
            Ok(None) if Instant::now() < deadline => std::thread::sleep(Duration::from_millis(20)),
            _ => {
                // SECURITY: too slow (or the wait failed): kill and reap, report nothing (fail closed).
                let _ = child.kill();
                let _ = child.wait();
                break None;
            }
        }
    };
    // The pipe closes when the child exits or is killed, so the reader ends. A grandchild the tool started could
    // still hold the pipe open; the reader thread is then left to finish on its own instead of blocking the node.
    let out = match status {
        Some(st) if st.success() => {
            let (tx, rx) = std::sync::mpsc::channel();
            std::thread::spawn(move || {
                let _ = tx.send(reader.join().unwrap_or_default());
            });
            rx.recv_timeout(Duration::from_secs(1)).unwrap_or_default()
        }
        _ => Vec::new(),
    };
    String::from_utf8_lossy(&out).into_owned()
}

/// `run_tool_within` with the standard `TOOL_TIMEOUT`.
pub fn run_tool(name: &str, args: &[&str]) -> String {
    run_tool_within(name, args, TOOL_TIMEOUT)
}

pub fn query_gpus() -> Vec<Gpu> {
    let mut gpus = parse_nvidia_smi(&run_tool(
        "nvidia-smi",
        &[
            "--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu",
            "--format=csv,noheader,nounits",
        ],
    ));
    gpus.extend(parse_rocm_smi(&run_tool(
        "rocm-smi",
        &[
            "--showproductname",
            "--showmeminfo",
            "vram",
            "--showuse",
            "--showtemp",
            "--csv",
        ],
    )));
    gpus
}

pub fn vendor_from_text(s: &str) -> &'static str {
    let t = s.to_lowercase();
    if t.contains("nvidia") {
        "nvidia"
    } else if ["amd", "advanced micro", "radeon", "ati "]
        .iter()
        .any(|k| t.contains(k))
    {
        "amd"
    } else if t.contains("intel") {
        "intel"
    } else if t.contains("apple") {
        "apple"
    } else {
        "other"
    }
}

/// Compute runtime implied by a vendor: cuda | rocm | metal | vulkan.
pub fn default_backend(vendor: &str) -> &'static str {
    match vendor {
        "nvidia" => "cuda",
        "amd" => "rocm",
        "apple" => "metal",
        _ => "vulkan",
    }
}

/// Parses `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` (header-driven).
pub fn parse_rocm_smi(text: &str) -> Vec<Gpu> {
    let lines: Vec<&str> = text
        .lines()
        .map(|l| l.trim())
        .filter(|l| !l.is_empty())
        .collect();
    if lines.len() < 2 {
        return vec![];
    }
    let head: Vec<String> = lines[0]
        .split(',')
        .map(|h| h.trim().to_lowercase())
        .collect();
    let col = |s: &str| head.iter().position(|h| h.contains(s));
    let (cn, ct, cu, cuse, ctemp) = (
        col("card series"),
        col("vram total memory"),
        col("vram total used"),
        col("gpu use"),
        col("temperature"),
    );
    let Some(ct) = ct else { return vec![] };
    let num = |p: &[&str], i: Option<usize>| -> Option<f64> {
        match i {
            None => Some(0.0),
            Some(i) => p
                .get(i)?
                .trim()
                .parse::<f64>()
                .ok()
                .filter(|v| v.is_finite()),
        }
    };
    let gib = (1u64 << 30) as f64;
    let mut gpus = vec![];
    for line in &lines[1..] {
        let p: Vec<&str> = line.split(',').collect();
        let (Some(total), Some(used), Some(use_), Some(temp)) = (
            num(&p, Some(ct)),
            num(&p, cu),
            num(&p, cuse),
            num(&p, ctemp),
        ) else {
            continue;
        };
        let model = cn
            .and_then(|i| p.get(i))
            .map(|s| s.trim().to_string())
            .unwrap_or_else(|| "AMD GPU".into());
        gpus.push(Gpu {
            vendor: "amd".into(),
            model,
            vram_gb: total / gib,
            free_gb: (total - used).max(0.0) / gib,
            util_pct: use_,
            temp_c: temp,
            backend: "rocm".into(),
            driver: String::new(),
        });
    }
    gpus
}

pub const WMI_ARGS: [&str; 4] = ["-NoProfile", "-NonInteractive", "-Command",
    "Get-CimInstance Win32_VideoController | ForEach-Object { '{0}|{1}|{2}|{3}' -f $_.Name,$_.AdapterRAM,$_.AdapterCompatibility,$_.DriverVersion }"];

/// Parses 'name|adapter_ram_bytes|vendor|driver'. WMI AdapterRAM is 32-bit (<=4 GiB): it under-reports big cards
/// (conservative for tiering); use the config hardware override for exact VRAM.
pub fn parse_wmi(text: &str) -> Vec<Gpu> {
    let mut gpus = vec![];
    for line in text.lines() {
        let p: Vec<&str> = line.trim().split('|').collect();
        if p.len() < 4 || p[0].trim().is_empty() {
            continue;
        }
        let n = p[0].to_lowercase();
        if n.contains("basic display") || n.contains("remote display") || n.contains("virtual") {
            continue;
        }
        let gb = p[1].trim().parse::<f64>().unwrap_or(0.0) / (1u64 << 30) as f64;
        gpus.push(Gpu {
            vendor: vendor_from_text(&format!("{} {}", p[2], p[0])).into(),
            model: p[0].trim().into(),
            vram_gb: gb,
            free_gb: gb,
            util_pct: 0.0,
            temp_c: 0.0,
            backend: "directml".into(),
            driver: p[3].trim().into(),
        });
    }
    gpus
}

/// Apple Silicon: unified memory; ~75% of RAM is GPU-addressable (estimate).
pub fn apple_gpu(os: &str, arch: &str, ram_gb: f64) -> Vec<Gpu> {
    if os != "macos" || arch != "aarch64" {
        return vec![];
    }
    let v = (ram_gb * 0.75 * 100.0).round() / 100.0;
    vec![Gpu {
        vendor: "apple".into(),
        model: "Apple Silicon GPU".into(),
        vram_gb: v,
        free_gb: v,
        backend: "metal".into(),
        ..Default::default()
    }]
}

pub fn detect(c: &Config) -> Hardware {
    let ram_gb = if c.hw_ram_gb > 0.0 {
        c.hw_ram_gb
    } else {
        total_ram_gb()
    };
    let gpus = if !c.hw_gpu_vram_gb.is_empty() {
        c.hw_gpu_vram_gb
            .iter()
            .enumerate()
            .map(|(i, v)| {
                let vendor = c.hw_gpu_vendors.get(i).cloned().unwrap_or_default();
                Gpu {
                    backend: default_backend(&vendor).into(),
                    model: c.hw_gpu_models.get(i).cloned().unwrap_or_default(),
                    vendor,
                    vram_gb: *v,
                    free_gb: *v,
                    ..Default::default()
                }
            })
            .collect()
    } else if std::env::var("P2P_NODE_GPU_PROBE").as_deref() == Ok("0") {
        vec![] // =0 disables probing (CI / CPU-only)
    } else {
        let mut g = query_gpus();
        if g.is_empty() && cfg!(windows) {
            g = parse_wmi(&run_tool("powershell", &WMI_ARGS));
        }
        if g.is_empty() {
            g = apple_gpu(std::env::consts::OS, std::env::consts::ARCH, ram_gb);
        }
        g
    };
    Hardware {
        cpu_cores: if c.hw_cpu_cores > 0 {
            c.hw_cpu_cores
        } else {
            std::thread::available_parallelism()
                .map(|n| n.get())
                .unwrap_or(1)
        },
        ram_gb,
        gpus,
    }
}

#[cfg(windows)]
pub fn total_ram_gb() -> f64 {
    crate::mem::windows_memory()
        .map(|(t, _)| t as f64 / (1u64 << 30) as f64)
        .unwrap_or(0.0)
}

#[cfg(not(windows))]
pub fn total_ram_gb() -> f64 {
    std::fs::read_to_string("/proc/meminfo")
        .ok()
        .and_then(|t| {
            t.lines()
                .find(|l| l.starts_with("MemTotal:"))
                .and_then(|l| {
                    l.split_whitespace()
                        .nth(1)
                        .and_then(|x| x.parse::<f64>().ok())
                })
        })
        .map(|kb| kb / (1u64 << 20) as f64)
        .unwrap_or(0.0)
}

/// CPU utilisation proxy; 0.0 means unknown (never blocks).
#[cfg(not(windows))]
pub fn cpu_util_pct() -> f64 {
    std::fs::read_to_string("/proc/loadavg")
        .ok()
        .and_then(|t| {
            t.split_whitespace()
                .next()
                .and_then(|x| x.parse::<f64>().ok())
        })
        .map(|l| {
            (l / std::thread::available_parallelism()
                .map(|n| n.get())
                .unwrap_or(1) as f64
                * 100.0)
                .min(100.0)
        })
        .unwrap_or(0.0)
}
/// Cumulative CPU counters in 100 ns ticks; `kernel` includes `idle` (Windows `GetSystemTimes` semantics).
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct CpuTimes {
    pub idle: u64,
    pub kernel: u64,
    pub user: u64,
}

/// Busy percent between two samples (NODE-SPEC 8.1, vectors `cpu_util_windows`), or `None` when the pair gives
/// no valid reading (no time passed, a counter went backwards, idle > total).
/// SECURITY: invalid samples never produce a reading, so a counter reset cannot report a fake 0 % (CWE-20).
pub fn cpu_util_from_times(prev: CpuTimes, cur: CpuTimes) -> Option<f64> {
    if cur.idle < prev.idle || cur.kernel < prev.kernel || cur.user < prev.user {
        return None;
    }
    let idle = cur.idle - prev.idle;
    let total = (cur.kernel - prev.kernel) + (cur.user - prev.user);
    if total == 0 || idle > total {
        return None;
    }
    Some(100.0 * (1.0 - idle as f64 / total as f64))
}

/// Keeps the previous sample and the last good reading; samples at most once per second.
pub struct CpuSampler {
    prev: Option<(CpuTimes, std::time::Instant)>,
    last: f64,
}

impl CpuSampler {
    pub const fn new() -> Self {
        CpuSampler {
            prev: None,
            last: 0.0,
        }
    }
    /// Feed the sampler; `read` returns the current counters (None on failure). Returns the busy percent,
    /// 0.0 until two samples at least 1 s apart exist.
    pub fn pct(&mut self, now: std::time::Instant, read: impl FnOnce() -> Option<CpuTimes>) -> f64 {
        if let Some((_, at)) = self.prev {
            if now.duration_since(at) < std::time::Duration::from_secs(1) {
                return self.last;
            }
        }
        let Some(t) = read() else { return self.last };
        if let Some((p, _)) = self.prev {
            if let Some(v) = cpu_util_from_times(p, t) {
                self.last = v;
            }
        }
        self.prev = Some((t, now));
        self.last
    }
}

impl Default for CpuSampler {
    fn default() -> Self {
        Self::new()
    }
}

#[cfg(windows)]
mod win_cpu {
    use super::{CpuSampler, CpuTimes};
    use std::sync::Mutex;

    #[repr(C)]
    #[derive(Default)]
    struct FileTime {
        low: u32,
        high: u32,
    }

    #[link(name = "kernel32")]
    extern "system" {
        fn GetSystemTimes(idle: *mut FileTime, kernel: *mut FileTime, user: *mut FileTime) -> i32;
    }

    fn read() -> Option<CpuTimes> {
        let (mut i, mut k, mut u) = (
            FileTime::default(),
            FileTime::default(),
            FileTime::default(),
        );
        // SAFETY: three valid, writable FILETIME out-pointers, as the Win32 API requires.
        let ok = unsafe { GetSystemTimes(&mut i, &mut k, &mut u) };
        if ok == 0 {
            return None;
        }
        let ft = |f: &FileTime| (u64::from(f.high) << 32) | u64::from(f.low);
        Some(CpuTimes {
            idle: ft(&i),
            kernel: ft(&k),
            user: ft(&u),
        })
    }

    // SECURITY: shared sampler state behind a mutex (heartbeat and policy threads read it, CWE-362).
    static SAMPLER: Mutex<CpuSampler> = Mutex::new(CpuSampler::new());

    pub fn pct() -> f64 {
        let mut s = SAMPLER.lock().unwrap_or_else(|e| e.into_inner());
        s.pct(std::time::Instant::now(), read)
    }
}

/// Windows busy percent from `GetSystemTimes` deltas (NODE-SPEC 8.1); 0.0 until the second sample.
/// SECURITY: a real value lets the local overload policy refuse work on a saturated machine.
#[cfg(windows)]
pub fn cpu_util_pct() -> f64 {
    win_cpu::pct()
}

/// Take the first CPU sample at start so the first heartbeat already has a reading (no-op off Windows).
pub fn prime_cpu_util() {
    let _ = cpu_util_pct();
}
