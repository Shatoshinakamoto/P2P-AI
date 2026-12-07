//! ollama -- installs Ollama on this computer through Ollama's own release installers, and reports whether
//! Ollama answers here (Setup page, docs/features/desktop-app.md "Check this computer" and "Install Ollama").
//!
//! Purpose: a volunteer node can use an Ollama that is already on this computer (host Ollama first, ADR-025),
//! and most volunteers do not have one. The app does not ship a model or a runtime: it downloads one of
//! Ollama's own installers -- `install.ps1` on Windows, `install.sh` on Linux, about 20 KB each -- checks it
//! against a pinned lock, and runs it. Ollama's installer places the program and starts it; this module only
//! checks that 127.0.0.1:11434 answers afterwards and never starts or configures anything else. macOS and other
//! systems get a link to Ollama's official download page instead of an automatic install.
//!
//! The version is pinned, like the setup files: 0.40.21, the newest release when the lock was written. Both
//! installers are in the lock with their SHA-256, so a changed or swapped installer is never run. The Windows
//! installer is per-user Inno Setup and Authenticode-checks what it downloads (install.ps1 itself, for
//! `O=Ollama Inc.`); install.sh on Linux fetches the runtime tarball from ollama.com over TLS with the same
//! pinned version, which is the limit of what the app can verify on its own.
//!
//! Inputs and trust boundaries: the webview may only ask to install -- it supplies no URL, no path and no
//! argument, because the commands take no input. The lock is reviewed repository content; the downloads are
//! untrusted until their SHA-256 matches, and a mismatch deletes them and fails the install (CWE-494,
//! NIST SP 800-218 PS.3, SLSA).
//!
//! Security controls:
//!   * HTTPS only, no proxy, redirects followed up to 3 because GitHub's release URLs 302 to a signed asset URL
//!     (CWE-319, NIST SC-8); the URL comes from the lock, never from input (CWE-918).
//!   * The answer is size-capped and read into memory before anything is written; the SHA-256 of the bytes that
//!     are kept is the pinned one, checked before the file is created (CWE-400).
//!   * The installer runs as a fixed program with a fixed argument list and the installer's own path inside a
//!     temp folder; nothing from the webview reaches a command line (CWE-78, CWE-88).
//!   * Elevation, where the OS needs it, happens in the operating system's own prompt (pkexec on Linux), never
//!     with stored credentials (NIST AC-6, CWE-250). Windows' install.ps1 is per-user and needs no prompt.
//!   * The installer and its folder live in the system temp folder with the process's own permissions and are
//!     removed when the action ends, success or failure (CWE-377, CWE-459).
//!   * Errors name what failed and the installer's exit code, never the contents of a download (CWE-209).
//!
//! Dependencies: the standard library (fixed programs, temp folder, cleanup), ureq 3.5.2 (HTTPS download, already
//! a dependency), sha2 0.10.9 (pinned hashes, already used by the setup bundle), serde (the view). No new crate.

use serde::Serialize;
use sha2::{Digest, Sha256};
use std::io::Write as _;
use std::path::{Path, PathBuf};
use std::process::{Command, Output, Stdio};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use crate::host;

/// The Ollama version this app installs: the newest release when the lock was written (2026-12-04).
pub const VERSION: &str = "0.40.21";

/// The page with Ollama's official installers, for systems the app does not install for (macOS) and as the
/// fallback. A fixed https URL; nothing from the webview reaches it.
pub const OFFICIAL_PAGE: &str = "https://ollama.com/download";

/// The installer lock, one installer per line: `name version file sha256 url`.
///
/// name: windows (`install.ps1`) or linux (`install.sh`). file: the installer's own name, no path. sha256: 64
/// lowercase hex characters of the file as published with the release. url: the release asset, https only.
/// Checked 2026-12-04 against the v0.40.21 release assets (github.com/ollama/ollama/releases/tag/v0.40.21);
/// docs/files/ollama-installer-lock.md records where each hash came from.
pub const LOCK: &str = "\
windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1
linux 0.40.21 install.sh 17659c2456c9e65a3b11056b76da51774911cb822f47bf44f7f3ecc0c40528a8 https://github.com/ollama/ollama/releases/download/v0.40.21/install.sh
";

/// One pinned installer from [`LOCK`].
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Entry {
    /// windows or linux (the OS this installer is for).
    pub os: String,
    /// The Ollama version the installer installs.
    pub version: String,
    /// The installer's file name, e.g. install.ps1.
    pub file: String,
    /// The SHA-256 the downloaded file must have.
    pub sha256: String,
    /// Where to download it from.
    pub url: String,
}

/// Parses a lock like [`LOCK`]. SECURITY: every field is checked for shape before use (CWE-20): five fields, a
/// version starting with a digit of at most 32 characters, a file name with no slash or drive letter, 64
/// lowercase hex characters, and an https URL from a host of letters, digits, dots and dashes. Duplicate names
/// are refused. Errors name the line number only, never the line (CWE-209).
pub fn parse_lock(lock: &str) -> Result<Vec<Entry>, String> {
    let mut entries = Vec::new();
    for (i, line) in lock.lines().enumerate() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let f: Vec<&str> = line.split_whitespace().collect();
        if f.len() != 5 {
            return Err(format!("lock line {} needs five fields", i + 1));
        }
        let (name, version, file, sha, url) = (f[0], f[1], f[2], f[3], f[4]);
        if !is_version(version) {
            return Err(format!("lock line {}: bad version", i + 1));
        }
        if !is_file(file) {
            return Err(format!("lock line {}: bad installer file name", i + 1));
        }
        if !is_sha256(sha) {
            return Err(format!("lock line {}: bad SHA-256", i + 1));
        }
        if !is_url(url) {
            return Err(format!(
                "lock line {}: the url must be https from one host",
                i + 1
            ));
        }
        if !matches!(name, "windows" | "linux") {
            return Err(format!("lock line {}: unknown installer name", i + 1));
        }
        if entries.iter().any(|e: &Entry| e.os == name) {
            return Err(format!("lock line {}: {} is listed twice", i + 1, name));
        }
        entries.push(Entry {
            os: name.to_string(),
            version: version.to_string(),
            file: file.to_string(),
            sha256: sha.to_string(),
            url: url.to_string(),
        });
    }
    if entries.is_empty() {
        return Err("the lock is empty".to_string());
    }
    Ok(entries)
}

/// True for a version string worth pinning: starts with a digit, at most 32 characters, no spaces or paths.
fn is_version(v: &str) -> bool {
    !v.is_empty()
        && v.len() <= 32
        && v.as_bytes()[0].is_ascii_digit()
        && v.bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'.' || b == b'+' || b == b'-')
}

/// True for a bare installer file name: starts with a letter or digit, no slash, no drive letter, at most
/// 128 characters (CWE-22: a name with a path would escape the temp folder).
fn is_file(f: &str) -> bool {
    let b = f.as_bytes();
    !b.is_empty()
        && b.len() <= 128
        && b[0].is_ascii_alphanumeric()
        && b[1..]
            .iter()
            .all(|c| c.is_ascii_alphanumeric() || *c == b'.' || *c == b'_' || *c == b'-')
}

/// True for 64 lowercase hex characters (the shape the publishers and the lock use).
fn is_sha256(s: &str) -> bool {
    s.len() == 64
        && s.bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}

/// True for `https://host/path` with a plain host and a path of path characters only (no query, no fragment,
/// no backslashes, no credentials in the URL).
fn is_url(u: &str) -> bool {
    let Some(rest) = u.strip_prefix("https://") else {
        return false;
    };
    let (host, path) = rest.split_once('/').unwrap_or((rest, ""));
    if host.is_empty()
        || !host
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || c == '.' || c == '-')
    {
        return false;
    }
    // A numeric dotted host (192.0.2.1) or a bracketed IPv6 literal is not a published hostname: an edit
    // that turned the lock into a request for a raw address is refused (CWE-918, CWE-20).
    if host.parse::<std::net::IpAddr>().is_ok() {
        return false;
    }
    !host.is_empty()
        && host.len() <= 253
        && !path.is_empty()
        && path.bytes().all(|b| {
            b.is_ascii_alphanumeric() || matches!(b, b'.' | b'/' | b'_' | b'-' | b'~' | b'+')
        })
}

/// The pinned installer for an OS name; anything not in the lock is refused and the name is not echoed
/// (CWE-20, CWE-209).
pub fn entry_for(os: &str) -> Result<Entry, String> {
    parse_lock(LOCK)?
        .into_iter()
        .find(|e| e.os == os)
        .ok_or_else(|| "this computer's operating system has no installer in the lock".to_string())
}

/// True when `data` hashes to the 64 lowercase hex characters `expected` (CWE-494).
pub fn check_sha256(expected: &str, data: &[u8]) -> bool {
    format!("{:x}", Sha256::digest(data)) == expected
}

/// A temp folder that removes itself when it is dropped, unless it was kept (CWE-377, CWE-459).
struct Temp {
    path: PathBuf,
    keep: bool,
}

impl Temp {
    fn new(tag: &str) -> Result<Temp, String> {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0);
        let path =
            std::env::temp_dir().join(format!("p2p-ollama-{tag}-{}-{nanos}", std::process::id()));
        std::fs::create_dir(&path)
            .map_err(|_| "could not create a temporary folder for the installer".to_string())?;
        Ok(Temp { path, keep: false })
    }

    /// Stops the self-removal; the folder is then the caller's to remove.
    fn keep(&mut self) {
        self.keep = true;
    }
}

impl Drop for Temp {
    fn drop(&mut self) {
        if !self.keep {
            let _ = std::fs::remove_dir_all(&self.path);
        }
    }
}

/// Removes a folder when the action ends, success or failure (CWE-459).
struct CleanupDir(PathBuf);

impl Drop for CleanupDir {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.0);
    }
}

/// Most bytes of one installer download. SECURITY: bounds memory on a server that answers much more
/// (CWE-400); the pinned installers are 16-23 KB.
const MAX_INSTALLER: u64 = 4 << 20;
/// Time limit for the whole download (connect, redirects, body). SECURITY: a stalled server cannot hang the app.
const DOWNLOAD_TIMEOUT: Duration = Duration::from_secs(120);

/// Downloads and verifies one pinned installer into a fresh temp folder and returns its path.
///
/// The caller owns the folder and removes it (install does, with a guard that also covers a later failure).
/// On any error the folder is removed again, so a failed download leaves nothing behind.
///
/// Errors: the download failed, the answer was not HTTP 200, the bytes were too large, or the SHA-256 differs
/// from the pinned one (then the file is not created at all).
pub fn download_entry(e: &Entry) -> Result<PathBuf, String> {
    let mut t = Temp::new(&e.file)?;
    // SECURITY: the URL is the lock's, https only, and the agent refuses anything else (CWE-918, CWE-319).
    let agent: ureq::Agent = ureq::Agent::config_builder()
        .https_only(true)
        .proxy(None)
        .max_redirects(3) // GitHub 302s release assets to a signed URL
        .http_status_as_error(false)
        .timeout_global(Some(DOWNLOAD_TIMEOUT))
        .build()
        .into();
    let mut res = match agent.get(&e.url).call() {
        Ok(r) => r,
        Err(err) => return Err(format!("downloading {} failed: {err}", e.file)),
    };
    let status = res.status().as_u16();
    if status != 200 {
        return Err(format!("downloading {} returned HTTP {status}", e.file));
    }
    let body = Vec::new();
    // SECURITY: the cap is enforced by the reader, so a server that answers much more is stopped there (CWE-400).
    res.body_mut()
        .with_config()
        .limit(MAX_INSTALLER)
        .read_to_vec()
        .map_err(|_| "the installer download was cut short".to_string())?;
    if !check_sha256(&e.sha256, &body) {
        return Err(format!(
            "{} does not have the pinned SHA-256; nothing was kept",
            e.file
        ));
    }
    let path = t.path.join(&e.file);
    // SECURITY: create_new cannot reuse or follow a path, and the bytes written are exactly the ones hashed.
    let mut o = std::fs::OpenOptions::new();
    o.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        o.mode(0o600);
    }
    let mut f = o
        .open(&path)
        .map_err(|_| "the installer could not be saved".to_string())?;
    if f.write_all(&body).is_err() || f.sync_all().is_err() {
        drop(f);
        return Err("the installer could not be saved".to_string());
    }
    drop(f);
    t.keep();
    Ok(path)
}

/// The last few lines of an installer's output, for a failure sentence only.
/// SECURITY: control characters become newlines (log injection, CWE-117) and the text is capped (CWE-400).
fn short_tail(out: &Output) -> String {
    let mut t = String::from_utf8_lossy(&out.stderr).to_string();
    let o = String::from_utf8_lossy(&out.stdout);
    if !o.is_empty() {
        if !t.is_empty() {
            t.push('\n');
        }
        t.push_str(&o);
    }
    let clean: String = t
        .chars()
        .map(|c| if c.is_control() { '\n' } else { c })
        .collect();
    let last: Vec<&str> = clean.lines().rev().take(3).collect();
    let mut s = last.join(" ");
    if s.chars().count() > 300 {
        s = s.chars().skip(s.chars().count() - 300).collect();
    }
    s
}

/// Runs one installer with a fixed program and argument list.
///
/// Security: the program and every argument are fixed here; the only value is the installer's own path in a
/// temp folder this module created (CWE-78, CWE-88). stdin is closed, so a prompt can never hang the app
/// (CWE-400). Windows' install.ps1 is per-user and needs no elevation; install.sh needs root and pkexec shows
/// the desktop's own prompt (NIST AC-6, as virt.rs does for KVM). Output is kept only for a failure sentence.
fn run_installer(e: &Entry, installer: &Path) -> Result<(), String> {
    let mut c = if cfg!(windows) {
        let mut c = Command::new("powershell.exe");
        c.args([
            "-NoProfile",
            "-NonInteractive",
            "-ExecutionPolicy",
            "Bypass",
            "-File",
        ]);
        c
    } else if cfg!(target_os = "linux") {
        let mut c = Command::new("pkexec");
        c.arg("sh");
        c
    } else {
        return Err("this computer's operating system has no installer in the lock".to_string());
    };
    c.arg(installer)
        .env("OLLAMA_VERSION", &e.version)
        .stdin(Stdio::null());
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        c.creation_flags(0x0800_0000); // CREATE_NO_WINDOW
    }
    let out = c
        .output()
        .map_err(|_| "the installer could not be started".to_string())?;
    if out.status.success() {
        return Ok(());
    }
    let code = match out.status.code() {
        Some(c) => c.to_string(),
        None => "it was stopped".to_string(),
    };
    Err(format!(
        "the installer did not finish successfully (exit code {code}): {}",
        short_tail(&out)
    ))
}

/// Asks Ollama for up to `secs` seconds, half a second at a time, and returns the version once it answers.
fn wait_for_ollama(secs: u64) -> Option<String> {
    let deadline = std::time::Instant::now() + Duration::from_secs(secs);
    loop {
        if let Some(v) = host::ollama_version(host::OLLAMA_ADDR) {
            return Some(v);
        }
        if std::time::Instant::now() >= deadline {
            return None;
        }
        std::thread::sleep(Duration::from_millis(500));
    }
}

/// What the Setup page shows for Ollama right now.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct Status {
    /// windows, linux or macos.
    pub os: String,
    /// True when Ollama answers on 127.0.0.1:11434 now.
    pub installed: bool,
    /// The version it answered with, when it answers.
    pub version: Option<String>,
    /// True when this app can run Ollama's installer here (Windows or Linux).
    pub can_install: bool,
    /// The official download page, for systems this app does not install for (macOS). A fixed https URL.
    pub download_url: String,
}

impl Status {
    /// Reads this computer's Ollama answer and what the app can do about it (CWE-400: the answer is capped by
    /// host::ollama_version, and only a loopback address is asked).
    pub fn check() -> Status {
        let os = if cfg!(windows) {
            "windows"
        } else if cfg!(target_os = "linux") {
            "linux"
        } else {
            "macos"
        };
        let version = host::ollama_version(host::OLLAMA_ADDR);
        Status {
            os: os.to_string(),
            installed: version.is_some(),
            version,
            can_install: matches!(os, "windows" | "linux"),
            download_url: OFFICIAL_PAGE.to_string(),
        }
    }
}

/// Installs Ollama with the pinned installer for this computer and returns a plain sentence.
///
/// The command takes no input: the OS, the version, the installer and the URL all come from the lock or from
/// cfg (CWE-20, CWE-918). On Windows the installer is per-user and needs no prompt; on Linux it needs root and
/// pkexec asks the person through the desktop. An Err means Ollama is not installed and the text says why; an
/// Ok means the installer finished, with or without Ollama answering yet.
pub fn install() -> Result<String, String> {
    let os = if cfg!(windows) {
        "windows"
    } else if cfg!(target_os = "linux") {
        "linux"
    } else {
        return Ok(
            "This computer's operating system has no installer in the app. Install Ollama from the official download page instead."
                .to_string(),
        );
    };
    let e = entry_for(os)?;
    let installer = download_entry(&e)?;
    let dir = installer
        .parent()
        .ok_or_else(|| "the installer's folder has no parent".to_string())?
        .to_path_buf();
    let _guard = CleanupDir(dir);
    run_installer(&e, &installer)?;
    match wait_for_ollama(15) {
        Some(v) => Ok(format!(
            "Ollama {v} is installed and answers on 127.0.0.1:11434."
        )),
        None => Ok(
            "Ollama's installer finished, but Ollama has not answered on 127.0.0.1:11434 yet. \
                    Start Ollama, then press Check again."
                .to_string(),
        ),
    }
}
