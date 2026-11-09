//! RAM readings for resource admission (NODE-SPEC section 8.2, vectors `meminfo`) and the free-memory total used by
//! the LOAD_MODEL fit check (section 4).
//!
//! Inputs: `/proc/meminfo` text (Linux), `vm_stat` output (macOS), `GlobalMemoryStatusEx` (Windows). All of it is
//! local, but it is parsed strictly anyway.
//! Security: strict line grammar, a 2^53 bound and overflow-checked arithmetic (CWE-20, CWE-190), so odd input can't
//! produce a huge or negative reading that would switch the memory check off or on by mistake. Unknown readings (-1)
//! skip the memory check instead of blocking all work; the CPU, GPU and temperature limits still apply.
//! Dependencies: std only (plus one kernel32 import on Windows).
use crate::models::Gpu;

/// Values at or above 2^53 are refused, so every language gets the same exact integers.
const LIMIT: i64 = 1 << 53;

/// Parses 1..`max_len` ASCII digits (no sign, spaces or exponent).
fn digits(s: &str, max_len: usize) -> Option<i64> {
    if s.is_empty() || s.len() > max_len || !s.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    s.parse().ok() // at most 15 digits: always fits
}

/// `/proc/meminfo` text -> (`MemTotal`, `MemAvailable`) in bytes, first occurrence, `<Name>: <digits> kB`.
/// Either value is -1 when missing or malformed.
pub fn parse_meminfo(text: &str) -> (i64, i64) {
    let (mut total, mut avail) = (None, None);
    for line in text.split('\n') {
        let f: Vec<&str> = line.split_whitespace().collect();
        let slot = match f.first() {
            Some(&"MemTotal:") => &mut total,
            Some(&"MemAvailable:") => &mut avail,
            _ => continue,
        };
        if slot.is_some() {
            continue; // first occurrence wins
        }
        let v = if f.len() == 3 && f[2] == "kB" {
            digits(f[1], 15)
                .and_then(|n| n.checked_mul(1024))
                .filter(|b| *b < LIMIT)
                .unwrap_or(-1)
        } else {
            -1
        };
        *slot = Some(v);
    }
    (total.unwrap_or(-1), avail.unwrap_or(-1))
}

/// macOS `vm_stat` text -> (`Pages free` + `Pages inactive` + `Pages speculative`) x page size, or -1.
pub fn parse_vm_stat(text: &str) -> i64 {
    let mut lines = text.split('\n');
    let head = lines.next().unwrap_or("");
    const P: &str = "(page size of ";
    let Some(i) = head.find(P) else { return -1 };
    let rest = &head[i + P.len()..];
    let page = match rest.find(" bytes)") {
        Some(j) if j > 0 => digits(&rest[..j], 7),
        _ => None,
    };
    let Some(page) = page.filter(|p| (1..=1_048_576).contains(p)) else {
        return -1;
    };
    let names = ["Pages free", "Pages inactive", "Pages speculative"];
    let mut vals: [Option<i64>; 3] = [None; 3];
    for line in lines {
        let Some(k) = line.find(':') else { continue };
        let name = line[..k].trim();
        let Some(idx) = names.iter().position(|n| *n == name) else {
            continue;
        };
        if vals[idx].is_some() {
            continue; // a later duplicate
        }
        let v = line[k + 1..].trim();
        match digits(v.strip_suffix('.').unwrap_or(v), 15) {
            Some(n) => vals[idx] = Some(n),
            None => return -1,
        }
    }
    let mut sum: i64 = 0;
    for v in vals {
        match v {
            Some(n) => sum += n, // three values below 10^15: no overflow
            None => return -1,
        }
    }
    // SECURITY: checked multiply; sum * page can exceed i64 (CWE-190).
    sum.checked_mul(page).filter(|b| *b < LIMIT).unwrap_or(-1)
}

/// (total, available) bytes -> (`ram_util_pct`, available); (0, -1) when unknown. Available is clamped to total.
pub fn ram_reading(total: i64, available: i64) -> (f64, i64) {
    if total <= 0 || available < 0 {
        return (0.0, -1);
    }
    let a = available.min(total);
    (100.0 * (total - a) as f64 / total as f64, a)
}

/// Available RAM, capped at `ram_cap` (the RAM the node reports) when > 0, plus the live free VRAM of cuda/rocm GPUs
/// (NODE-SPEC section 4); -1 when RAM is unknown. Static VRAM values (Apple unified memory, Windows WMI) are not live
/// readings, so they are not counted.
pub fn mem_free_bytes(available: i64, ram_cap: i64, live: &[Gpu]) -> i64 {
    if available < 0 {
        return -1;
    }
    let available = if ram_cap > 0 {
        available.min(ram_cap)
    } else {
        available
    };
    let vram: i64 = live
        .iter()
        .filter(|g| (g.backend == "cuda" || g.backend == "rocm") && g.free_gb > 0.0)
        .map(|g| (g.free_gb * (1u64 << 30) as f64) as i64)
        .sum();
    available.saturating_add(vram)
}

/// `GlobalMemoryStatusEx` (`ullTotalPhys`, `ullAvailPhys`), or None when the call fails.
#[cfg(windows)]
pub fn windows_memory() -> Option<(u64, u64)> {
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
    let mut m = MemStatusEx {
        length: std::mem::size_of::<MemStatusEx>() as u32,
        load: 0,
        total_phys: 0,
        avail_phys: 0,
        total_page: 0,
        avail_page: 0,
        total_virtual: 0,
        avail_virtual: 0,
        avail_ext: 0,
    };
    // SAFETY: m is a correctly sized, initialised MEMORYSTATUSEX; the call only writes into it.
    if unsafe { GlobalMemoryStatusEx(&mut m) } == 0 {
        return None;
    }
    Some((m.total_phys, m.avail_phys))
}

/// Live (`ram_util_pct`, available bytes) for this host (NODE-SPEC 8.2); (0, -1) when unknown.
#[cfg(windows)]
pub fn ram_status(_total_hint: i64) -> (f64, i64) {
    match windows_memory() {
        Some((t, a)) if t < LIMIT as u64 && a < LIMIT as u64 => ram_reading(t as i64, a as i64),
        _ => (0.0, -1),
    }
}

/// Live (`ram_util_pct`, available bytes) for this host (NODE-SPEC 8.2); (0, -1) when unknown. `total_hint` is the
/// detected RAM, used as the total on macOS. SECURITY: `vm_stat` runs with a fixed argv and no shell (CWE-78);
/// `/proc/meminfo` is read with a 64 KiB cap (CWE-400).
#[cfg(not(windows))]
pub fn ram_status(total_hint: i64) -> (f64, i64) {
    use std::io::Read;
    if cfg!(target_os = "macos") {
        return ram_reading(
            total_hint,
            parse_vm_stat(&crate::models::run_tool("vm_stat", &[])),
        );
    }
    let mut buf = Vec::new();
    let read =
        std::fs::File::open("/proc/meminfo").and_then(|f| f.take(1 << 16).read_to_end(&mut buf));
    if read.is_err() {
        return (0.0, -1);
    }
    let (t, a) = parse_meminfo(&String::from_utf8_lossy(&buf));
    ram_reading(t, a)
}
