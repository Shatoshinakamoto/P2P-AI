//! virt -- "Turn on virtualization": what this computer needs before the Windows VM can run, and the fixes the app
//! can make for the person (docs/features/bundled-setup.md, section "Turn on virtualization").
//!
//! Purpose: the app preselects the Windows VM "when this computer can run it" (setup.sh --windows-auto). When setup
//! leaves the VM out it prints `setup: windows-skipped: <code>`; the Setup page then shows the steps from [`steps`]
//! for this operating system, each with a button when the app can do it, and [`fix`] runs that one fixed action.
//!
//! What can and cannot be automated:
//!   * Firmware virtualization (Intel VT-x, AMD-V/SVM) is a firmware setting: steps only, on every OS.
//!   * Windows 11 with Docker Desktop (WSL 2): `nestedVirtualization=true` in `%UserProfile%\.wslconfig` (no admin;
//!     the old file is kept as `.wslconfig.p2p-backup`), `wsl --shutdown` so WSL reads it, and the Virtual Machine
//!     Platform feature (`dism`, run through the Windows UAC prompt, so the person approves the elevation).
//!   * Linux: loading the kvm module and joining the `kvm` group need root; the app runs fixed commands through
//!     `pkexec` (the desktop's own password prompt). Docker Desktop on Linux cannot pass KVM in: steps only.
//!   * macOS: Docker cannot give containers KVM, so the Windows VM never runs there: an explanation, no action.
//!
//! Inputs and trust boundaries: the person's choice of action from the webview (untrusted: an allow-list of four
//! names, nothing else reaches a command), `.wslconfig` (the person's file: size-capped, read as text, rewritten
//! atomically with only one key changed), and fixed programs started with argument lists.
//!
//! Security controls: allow-listed actions mapped to fixed argument lists, never a shell string (CWE-78, CWE-88);
//! elevation only through the operating system's own consent prompt (UAC, polkit), never stored credentials
//! (NIST AC-6, CWE-250); the user name for `usermod` comes from the OS, checked against a strict pattern (CWE-20);
//! the `.wslconfig` edit keeps a backup and changes one key (CWE-1188 safe defaults; reversible); errors name the
//! step, not file contents (CWE-209).
//!
//! Dependencies: the standard library only.

use serde::Serialize;
use std::path::{Path, PathBuf};
use std::process::Command;

/// One step of the "Turn on virtualization" help.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct Step {
    /// Short title, plain text.
    pub title: String,
    /// What to do, plain text.
    pub detail: String,
    /// The action the app can run for this step ([`fix`]), if any.
    pub action: Option<&'static str>,
    /// What this computer looks like now: Some(true) done, Some(false) still needed, None unknown.
    pub done: Option<bool>,
}

/// What [`check`] found, for the Setup page.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct VirtReport {
    /// windows, linux or macos.
    pub os: &'static str,
    /// True when the Windows VM can never run on this OS (macOS).
    pub unsupported: bool,
    /// The steps in order.
    pub steps: Vec<Step>,
}

/// The fixed actions [`fix`] accepts.
pub const ACTIONS: [&str; 4] = ["wsl-nested", "wsl-restart", "windows-features", "linux-kvm"];

/// Most bytes of `.wslconfig` read. SECURITY: bounds memory on a damaged file (CWE-400).
const MAX_WSLCONFIG: u64 = 64 << 10;

/// The reason codes setup prints after `setup: windows-skipped:`, in plain words for the page.
pub fn reason_text(code: &str) -> &'static str {
    match code {
        "kvm-missing" => "Docker has no KVM for containers.",
        "kvm-unwritable" => "Docker has KVM, but containers may not use it.",
        "kvm-nocpu" => "The processor does not show virtualization to Docker; it is probably off in the firmware.",
        "engine" => "Docker is not running Linux containers.",
        "memory" => "Docker has too little memory for the VM; give Docker more memory or lower the VM's memory.",
        _ => "This computer cannot run the Windows VM yet.",
    }
}

/// Reads setup's output for `setup: windows-skipped: <code>` and returns the code (last one wins).
pub fn skipped_reason(output: &str) -> Option<String> {
    output
        .lines()
        .filter_map(|l| l.trim().strip_prefix("setup: windows-skipped: "))
        .map(|c| c.trim().to_string())
        // SECURITY: only codes setup really prints come back (CWE-20).
        .rfind(|c| {
            [
                "kvm-missing",
                "kvm-unwritable",
                "kvm-nocpu",
                "engine",
                "memory",
            ]
            .contains(&c.as_str())
        })
}

/// The firmware step, worded for the processor maker when known.
fn firmware_step(done: Option<bool>) -> Step {
    Step {
        title: "Turn on virtualization in the firmware".into(),
        detail: "Restart the computer and open its firmware setup (often F2, F10, Del or Esc while it starts). Turn on \
                 Intel VT-x (Intel Virtualization Technology) or AMD-V (SVM Mode), save and restart. The app cannot \
                 change firmware settings."
            .into(),
        action: None,
        done,
    }
}

/// Edits `.wslconfig` text so `[wsl2]` has `nestedVirtualization=true`, keeping every other line.
pub fn with_nested(text: &str) -> String {
    let mut out: Vec<String> = Vec::new();
    let mut in_wsl2 = false;
    let mut seen_section = false;
    let mut set = false;
    for line in text.lines() {
        let t = line.trim();
        if t.starts_with('[') {
            if in_wsl2 && !set {
                out.push("nestedVirtualization=true".into());
                set = true;
            }
            in_wsl2 = t.eq_ignore_ascii_case("[wsl2]");
            seen_section |= in_wsl2;
            out.push(line.to_string());
            continue;
        }
        if in_wsl2 {
            let key = t.split('=').next().unwrap_or("").trim();
            if key.eq_ignore_ascii_case("nestedVirtualization") {
                if !set {
                    out.push("nestedVirtualization=true".into());
                    set = true;
                }
                continue; // a duplicate or the old value is dropped
            }
        }
        out.push(line.to_string());
    }
    if in_wsl2 && !set {
        out.push("nestedVirtualization=true".into());
        set = true;
    }
    if !seen_section && !set {
        if !out.is_empty() {
            out.push(String::new());
        }
        out.push("[wsl2]".into());
        out.push("nestedVirtualization=true".into());
    }
    let mut s = out.join("\r\n");
    s.push_str("\r\n");
    s
}

/// Whether `.wslconfig` text turns nested virtualization off (None: not set, WSL's default is on in Windows 11).
pub fn nested_setting(text: &str) -> Option<bool> {
    let mut in_wsl2 = false;
    let mut v = None;
    for line in text.lines() {
        let t = line.trim();
        if t.starts_with('[') {
            in_wsl2 = t.eq_ignore_ascii_case("[wsl2]");
        } else if in_wsl2 {
            if let Some((k, val)) = t.split_once('=') {
                if k.trim().eq_ignore_ascii_case("nestedVirtualization") {
                    v = Some(val.trim().eq_ignore_ascii_case("true"));
                }
            }
        }
    }
    v
}

fn wslconfig_path() -> Option<PathBuf> {
    let home = PathBuf::from(std::env::var_os("USERPROFILE")?);
    home.is_absolute().then(|| home.join(".wslconfig"))
}

fn read_small(p: &Path) -> Option<String> {
    let m = std::fs::symlink_metadata(p).ok()?;
    if !m.file_type().is_file() || m.len() > MAX_WSLCONFIG {
        return None;
    }
    std::fs::read_to_string(p).ok()
}

/// Runs a fixed program with arguments and returns its trimmed stdout when it exits 0.
fn output(program: &str, args: &[&str]) -> Option<String> {
    let mut c = Command::new(program);
    c.args(args);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        c.creation_flags(0x0800_0000); // CREATE_NO_WINDOW
    }
    let o = c.output().ok()?;
    o.status
        .success()
        .then(|| String::from_utf8_lossy(&o.stdout).trim().to_string())
}

/// Checks this computer and returns the steps for its OS.
pub fn check() -> VirtReport {
    if cfg!(windows) {
        windows_report()
    } else if cfg!(target_os = "macos") {
        macos_report()
    } else {
        linux_report()
    }
}

fn windows_report() -> VirtReport {
    // SECURITY: a fixed PowerShell command with no outside input (CWE-78).
    let fw = output(
        "powershell.exe",
        &[
            "-NoProfile",
            "-NonInteractive",
            "-Command",
            "$p=(Get-CimInstance Win32_Processor|Select -First 1).VirtualizationFirmwareEnabled;\
             $h=(Get-CimInstance Win32_ComputerSystem).HypervisorPresent; \"$p $h\"",
        ],
    );
    // When a hypervisor already runs (WSL 2, Hyper-V), Windows reports the firmware flag as False; the hypervisor
    // being present proves virtualization is on.
    let firmware = fw.map(|s| s.split_whitespace().any(|w| w.eq_ignore_ascii_case("true")));
    let nested = wslconfig_path()
        .and_then(|p| read_small(&p))
        .and_then(|t| nested_setting(&t));
    VirtReport {
        os: "windows",
        unsupported: false,
        steps: vec![
            firmware_step(firmware),
            Step {
                title: "Turn on the Virtual Machine Platform".into(),
                detail: "Docker Desktop's WSL 2 engine needs the Windows feature Virtual Machine Platform. The button \
                         turns it on through the Windows administrator prompt; restart Windows afterwards."
                    .into(),
                action: Some("windows-features"),
                done: None,
            },
            Step {
                title: "Let WSL 2 pass virtualization to Docker".into(),
                detail: "Docker's engine runs in WSL 2, which gives containers KVM only with nested virtualization on. \
                         The button sets nestedVirtualization=true in your .wslconfig and keeps a backup of the old \
                         file. Windows 10 cannot do this; use Windows 11."
                    .into(),
                action: Some("wsl-nested"),
                done: Some(nested != Some(false)),
            },
            Step {
                title: "Restart WSL and Docker Desktop".into(),
                detail: "The button runs wsl --shutdown, which stops every WSL distribution, including Docker. Then quit \
                         and start Docker Desktop and press Set up again."
                    .into(),
                action: Some("wsl-restart"),
                done: None,
            },
        ],
    }
}

fn linux_report() -> VirtReport {
    let cpu = std::fs::read_to_string("/proc/cpuinfo")
        .ok()
        .map(|c| c.split_whitespace().any(|w| w == "vmx" || w == "svm"));
    let kvm = Path::new("/dev/kvm").exists();
    // Opening /dev/kvm for writing makes no VM; it only tests the permission, the same test dockur makes.
    let writable = kvm
        && std::fs::OpenOptions::new()
            .write(true)
            .open("/dev/kvm")
            .is_ok();
    VirtReport {
        os: "linux",
        unsupported: false,
        steps: vec![
            firmware_step(cpu),
            Step {
                title: "Load KVM and let your user use it".into(),
                detail: "The button loads the kvm module for your processor (kvm_intel or kvm_amd) and adds you to the \
                         kvm group, through your desktop's password prompt. Sign out and in afterwards. Or run: sudo \
                         modprobe kvm_amd (or kvm_intel) and sudo usermod -aG kvm $USER."
                    .into(),
                action: Some("linux-kvm"),
                done: Some(writable),
            },
            Step {
                title: "Use Docker Engine, not Docker Desktop".into(),
                detail: "Docker Desktop on Linux runs containers in its own VM without KVM. Docker Engine (or rootless \
                         Podman) runs them on this computer, where /dev/kvm is."
                    .into(),
                action: None,
                done: None,
            },
        ],
    }
}

fn macos_report() -> VirtReport {
    VirtReport {
        os: "macos",
        unsupported: true,
        steps: vec![Step {
            title: "The Windows VM does not run on a Mac".into(),
            detail: "Docker on macOS cannot give containers KVM, so this computer offers Linux jobs only, and jobs that \
                     ask for macOS run as a labelled Linux baseline. Untick the Windows VM to hide this message."
                .into(),
            action: None,
            done: None,
        }],
    }
}

/// Runs one fixed action for the person and returns a plain sentence of what happened.
///
/// # Errors
/// A plain sentence when the action is unknown, not for this OS, or failed.
///
/// Security: allow-list of [`ACTIONS`] (CWE-20); fixed programs and argument lists (CWE-78, CWE-88); elevation only
/// through UAC or polkit, which ask the person (NIST AC-6).
pub fn fix(action: &str) -> Result<String, String> {
    if !ACTIONS.contains(&action) {
        return Err("unknown action".into());
    }
    match (action, cfg!(windows), cfg!(target_os = "linux")) {
        ("wsl-nested", true, _) => {
            let p = wslconfig_path().ok_or("your user folder is not known")?;
            if std::fs::symlink_metadata(&p).is_ok_and(|m| m.file_type().is_symlink()) {
                return Err(".wslconfig is a link; edit it yourself".into());
            }
            let old = if p.exists() {
                read_small(&p).ok_or(".wslconfig could not be read (too large or not a file)")?
            } else {
                String::new()
            };
            let backup = p.with_file_name(".wslconfig.p2p-backup");
            if !old.is_empty() && !backup.exists() {
                std::fs::write(&backup, &old)
                    .map_err(|_| "the backup of .wslconfig could not be written")?;
            }
            let tmp = p.with_file_name(".wslconfig.p2p-tmp");
            std::fs::write(&tmp, with_nested(&old))
                .map_err(|_| ".wslconfig could not be written")?;
            std::fs::rename(&tmp, &p).map_err(|_| ".wslconfig could not be written")?;
            Ok(
                "Nested virtualization is on in .wslconfig. Now restart WSL and Docker Desktop."
                    .into(),
            )
        }
        ("wsl-restart", true, _) => {
            output("wsl.exe", &["--shutdown"]).ok_or("wsl --shutdown failed")?;
            Ok("WSL stopped. Quit and start Docker Desktop, then press Set up again.".into())
        }
        ("windows-features", true, _) => {
            // SECURITY: Start-Process -Verb RunAs shows the UAC prompt; the elevated command is fixed text.
            let mut c = Command::new("powershell.exe");
            c.args([
                "-NoProfile",
                "-NonInteractive",
                "-Command",
                "Start-Process -FilePath dism.exe -Verb RunAs -Wait -ArgumentList \
                 '/online','/enable-feature','/featurename:VirtualMachinePlatform','/all','/norestart'",
            ]);
            let ok = c.status().map(|s| s.success()).unwrap_or(false);
            if ok {
                Ok("Virtual Machine Platform is turned on (or was already). Restart Windows when convenient.".into())
            } else {
                Err("the feature was not turned on (the administrator prompt was declined or failed)".into())
            }
        }
        ("linux-kvm", _, true) => {
            let user = std::env::var("USER").unwrap_or_default();
            // SECURITY: a POSIX user name only, so it cannot become a second option (CWE-88).
            let ok_user = !user.is_empty()
                && user.len() <= 32
                && !user.starts_with('-')
                && user
                    .chars()
                    .all(|c| c.is_ascii_alphanumeric() || "._-".contains(c));
            if !ok_user {
                return Err("your user name could not be read".into());
            }
            let cpu = std::fs::read_to_string("/proc/cpuinfo").unwrap_or_default();
            let module = if cpu.split_whitespace().any(|w| w == "svm") {
                "kvm_amd"
            } else {
                "kvm_intel"
            };
            let m = Command::new("pkexec").args(["modprobe", module]).status();
            if !m.map(|s| s.success()).unwrap_or(false) {
                return Err(format!(
                    "loading {module} failed or was declined (sudo modprobe {module})"
                ));
            }
            let g = Command::new("pkexec")
                .args(["usermod", "-aG", "kvm", &user])
                .status();
            if !g.map(|s| s.success()).unwrap_or(false) {
                return Err(
                    "joining the kvm group failed or was declined (sudo usermod -aG kvm $USER)"
                        .into(),
                );
            }
            Ok(format!("{module} is loaded and you are in the kvm group. Sign out and in, then press Set up again."))
        }
        _ => Err("this step cannot be done by the app on this computer".into()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn nested_edit_keeps_other_lines() {
        assert_eq!(with_nested(""), "[wsl2]\r\nnestedVirtualization=true\r\n");
        let t = "[wsl2]\r\nmemory=8GB\r\nnestedVirtualization=false\r\n[experimental]\r\nx=1\r\n";
        let n = with_nested(t);
        assert_eq!(
            n,
            "[wsl2]\r\nmemory=8GB\r\nnestedVirtualization=true\r\n[experimental]\r\nx=1\r\n"
        );
        assert_eq!(nested_setting(t), Some(false));
        assert_eq!(nested_setting(&n), Some(true));
        let other = "[experimental]\nx=1\n";
        assert_eq!(
            with_nested(other),
            "[experimental]\r\nx=1\r\n\r\n[wsl2]\r\nnestedVirtualization=true\r\n"
        );
        let wsl_last = "[boot]\nsystemd=true\n[WSL2]\nmemory=4GB\n";
        assert!(with_nested(wsl_last)
            .ends_with("[WSL2]\r\nmemory=4GB\r\nnestedVirtualization=true\r\n"));
        assert_eq!(nested_setting("memory=4GB\n"), None);
    }

    #[test]
    fn reasons_come_only_from_known_codes() {
        let log = "setup: building\nsetup: windows-skipped: kvm-missing\nsetup: the Windows VM is left out\n";
        assert_eq!(skipped_reason(log).as_deref(), Some("kvm-missing"));
        assert_eq!(skipped_reason("setup: windows-skipped: rm -rf /"), None);
        assert_eq!(skipped_reason("nothing"), None);
        assert!(reason_text("memory").contains("memory"));
    }

    #[test]
    fn unknown_and_foreign_actions_are_refused() {
        assert!(fix("rm").is_err());
        if !cfg!(windows) {
            assert!(fix("wsl-restart").is_err());
        }
        let r = check();
        assert!(!r.steps.is_empty());
        for s in &r.steps {
            assert!(s.action.is_none_or(|a| ACTIONS.contains(&a)));
        }
    }
}
