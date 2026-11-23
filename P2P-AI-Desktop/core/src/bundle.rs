//! bundle -- the volunteer setup files the app carries inside its binary, and writing them to the app's data folder
//! (docs/features/bundled-setup.md).
//!
//! Purpose: a volunteer installs the app and presses Set up; there is no repository to download and no folder to
//! find. The build embeds every file on `setup-bundle.list` (build.rs): `deploy/volunteer` (compose files, setup.sh,
//! options.json), the Dockerfiles it builds, and the Go node and Go gateway sources. [`install`] writes them under a
//! data folder that mirrors the repository layout, so `deploy/volunteer/compose.yml`'s build contexts (`../..`) keep
//! working unchanged. setup.sh then writes the keys, certificates and `.env` next to them, in
//! `<data folder>/deploy/volunteer`.
//!
//! The data folder is `%APPDATA%\P2P-AI` on Windows and `~/.p2p-ai` on Linux and macOS ([`default_root`]), or a folder
//! the person chose with "Choose folder" (remembered by [`save_choice`]).
//!
//! Updates: a new app version carries new files. [`install`] compares each file with what the last install wrote
//! (`.p2p-setup-bundle.json`, SHA-256 per file) and
//!   * writes new and changed bundle files,
//!   * keeps a copy, `<name>.local-<old id>`, of a bundle file the person edited before replacing it,
//!   * removes a file an older bundle wrote that the new one no longer has, only when nobody edited it,
//!   * never touches a file that is not a bundle file: `.env`, `secrets/`, `tls/`, `gateway/`, `gateway-settings.env`
//!     and every other file setup.sh or the person made stay as they are.
//!
//! Inputs and trust boundaries: the embedded files are part of the signed app (trusted, but still checked); the data
//! folder is on disk, where anything with the person's rights can change it, so every existing path is checked before
//! it is written (links refused) and the record file is parsed as untrusted JSON with a size cap.
//!
//! Security controls:
//!   * The target must be an absolute path; a chosen folder must be empty or already one of ours (the record file),
//!     so the app never writes over somebody's own files (CWE-73, NIST AC-3).
//!   * No path climbs out of the target: every embedded path is relative with no `..` (checked at build time and here,
//!     CWE-22), and no existing folder or file on the way may be a link (CWE-59).
//!   * Writes are atomic (temporary file in the same folder, flushed, then renamed), so a crash leaves the old file or
//!     the new one, never half a compose file (CWE-367 class of partial-state bugs).
//!   * On Unix the data folder is created owner-only (0700) because setup.sh keeps keys under it (CWE-732, NIST AC-6);
//!     on Windows `%APPDATA%` is in the person's profile, which only they and administrators can read.
//!   * Errors name the step, never file contents (CWE-209).
//!
//! Dependencies: sha2 (already locked for join files), serde/serde_json (the record file).

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::collections::BTreeMap;
use std::fmt;
use std::io::Write as _;
use std::path::{Component, Path, PathBuf};

include!(concat!(env!("OUT_DIR"), "/setup_bundle.rs"));

/// The record file at the top of the data folder.
pub const RECORD: &str = ".p2p-setup-bundle.json";
/// Format tag of the record file.
const FORMAT: &str = "p2p-setup-bundle/1";
/// Most bytes of the record file read back. SECURITY: bounds memory on a damaged or planted file (CWE-400).
const MAX_RECORD: u64 = 1 << 20;
/// The folder, relative to the data folder, that holds setup.sh.
pub const SETUP_SUBDIR: &str = "deploy/volunteer";
/// The file (in the app's config folder) that remembers a folder the person chose.
pub const CHOICE_FILE: &str = "setup-folder.json";

/// Why the setup files could not be written.
#[derive(Debug, PartialEq, Eq)]
pub enum BundleError {
    /// The folder is not an absolute path, or no home or AppData folder is known.
    NoFolder(&'static str),
    /// The chosen folder already holds other files and is not one of ours.
    NotEmpty,
    /// A folder or file on the way is a link (refused, CWE-59).
    Link(String),
    /// A step failed (create a folder, write or rename a file); the text names the step and the bundle path.
    Io(String),
}

impl fmt::Display for BundleError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            BundleError::NoFolder(why) => write!(f, "no setup folder: {why}"),
            BundleError::NotEmpty => write!(
                f,
                "this folder already holds other files; choose an empty folder or one the app set up before"
            ),
            BundleError::Link(p) => write!(f, "{p} in the setup folder is a link; the app does not write through links"),
            BundleError::Io(what) => write!(f, "the setup files could not be written ({what})"),
        }
    }
}

impl std::error::Error for BundleError {}

/// What [`install`] did, for the app's log and the Setup page.
#[derive(Debug, Serialize, PartialEq, Eq)]
pub struct InstallReport {
    /// The data folder (absolute).
    pub root: String,
    /// `<root>/deploy/volunteer`: the folder the rest of the app calls "the setup folder".
    pub setup_dir: String,
    /// The bundle's id (SHA-256 over every path, mode and content), shown as "setup files version".
    pub bundle_id: String,
    /// True when the folder had no setup files yet.
    pub first_run: bool,
    /// Files written (new or changed).
    pub written: usize,
    /// Files already current.
    pub unchanged: usize,
    /// Files an older bundle wrote that this one no longer has, removed.
    pub removed: usize,
    /// Bundle files the person had edited: the edited copy is kept at `<path>.local-<old id>` (paths as listed).
    pub kept_local: Vec<String>,
}

/// The record of the last install, kept in [`RECORD`].
#[derive(Serialize, Deserialize, Default)]
struct Record {
    format: String,
    id: String,
    /// Bundle path -> SHA-256 hex of the content written.
    files: BTreeMap<String, String>,
}

fn hex(d: &[u8]) -> String {
    d.iter().map(|b| format!("{b:02x}")).collect()
}

fn sha(data: &[u8]) -> String {
    hex(&Sha256::digest(data))
}

/// The bundle's id: SHA-256 over every entry's path, mode and content, in list order.
pub fn bundle_id() -> String {
    let mut h = Sha256::new();
    for (path, mode, data) in FILES {
        h.update(path.as_bytes());
        h.update([0]);
        h.update(mode.to_le_bytes());
        h.update((data.len() as u64).to_le_bytes());
        h.update(data);
    }
    hex(&h.finalize())
}

/// How many files the bundle holds (shown in the app).
pub fn file_count() -> usize {
    FILES.len()
}

/// The default data folder: `%APPDATA%\P2P-AI` on Windows, `~/.p2p-ai` on Linux and macOS.
///
/// # Errors
/// [`BundleError::NoFolder`] when the variable is missing or not an absolute path.
pub fn default_root() -> Result<PathBuf, BundleError> {
    if cfg!(windows) {
        root_from(
            std::env::var_os("APPDATA"),
            "P2P-AI",
            "%APPDATA% is not set",
        )
    } else {
        root_from(std::env::var_os("HOME"), ".p2p-ai", "HOME is not set")
    }
}

fn root_from(
    base: Option<std::ffi::OsString>,
    name: &str,
    why: &'static str,
) -> Result<PathBuf, BundleError> {
    let base = PathBuf::from(base.ok_or(BundleError::NoFolder(why))?);
    // SECURITY: a relative value would make the folder depend on the working directory (CWE-73).
    if !base.is_absolute() {
        return Err(BundleError::NoFolder(why));
    }
    Ok(base.join(name))
}

/// Checks an embedded path: relative, plain components only.
/// SECURITY: path traversal (CWE-22); build.rs checks the same, this is the second line.
fn plain(path: &str) -> bool {
    let p = Path::new(path);
    !path.is_empty()
        && !path.contains('\\')
        && p.components().all(|c| matches!(c, Component::Normal(_)))
}

/// Refuses `p` when it exists and is a link (or a Windows junction, which `symlink_metadata` also reports).
fn no_link(p: &Path, shown: &str) -> Result<bool, BundleError> {
    match std::fs::symlink_metadata(p) {
        Ok(m) if m.file_type().is_symlink() => Err(BundleError::Link(shown.to_string())),
        Ok(_) => Ok(true),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(false),
        Err(_) => Err(BundleError::Io(format!("check {shown}"))),
    }
}

/// Creates `dir` (one level) owner-only on Unix.
fn make_dir(dir: &Path, shown: &str) -> Result<(), BundleError> {
    // `mut` is needed only for the Unix mode below; Windows builds would warn (unused_mut) without the allow.
    #[cfg_attr(not(unix), allow(unused_mut))]
    let mut b = std::fs::DirBuilder::new();
    #[cfg(unix)]
    {
        use std::os::unix::fs::DirBuilderExt;
        // SECURITY: owner-only; keys are written under this folder later (CWE-732).
        b.mode(0o700);
    }
    match b.create(dir) {
        Ok(()) => Ok(()),
        Err(e) if e.kind() == std::io::ErrorKind::AlreadyExists && dir.is_dir() => Ok(()),
        Err(_) => Err(BundleError::Io(format!("create folder {shown}"))),
    }
}

/// Makes every folder from `root` down to `rel`'s parent, refusing links on the way.
fn make_parents(root: &Path, rel: &str) -> Result<PathBuf, BundleError> {
    let mut cur = root.to_path_buf();
    let parts: Vec<&str> = rel.split('/').collect();
    let mut shown = String::new();
    for part in &parts[..parts.len() - 1] {
        cur.push(part);
        if !shown.is_empty() {
            shown.push('/');
        }
        shown.push_str(part);
        if !no_link(&cur, &shown)? {
            make_dir(&cur, &shown)?;
        } else if !cur.is_dir() {
            return Err(BundleError::Io(format!("{shown} is not a folder")));
        }
    }
    Ok(cur.join(parts[parts.len() - 1]))
}

/// Writes `data` to `dest` atomically with `mode` (Unix).
fn write_atomic(dest: &Path, data: &[u8], mode: u32, shown: &str) -> Result<(), BundleError> {
    let dir = dest
        .parent()
        .ok_or_else(|| BundleError::Io(format!("write {shown}")))?;
    let name = dest
        .file_name()
        .map(|n| n.to_string_lossy().to_string())
        .unwrap_or_default();
    let tmp = dir.join(format!(".{name}.p2p-tmp-{}", std::process::id()));
    let err = || BundleError::Io(format!("write {shown}"));
    let mut o = std::fs::OpenOptions::new();
    // SECURITY: create_new never follows or reuses an existing file at the temporary name (CWE-59, CWE-377).
    o.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        o.mode(mode);
    }
    #[cfg(not(unix))]
    let _ = mode;
    let _ = std::fs::remove_file(&tmp); // a leftover from a crashed run of this same process id
    let mut f = o.open(&tmp).map_err(|_| err())?;
    let done = f.write_all(data).and_then(|_| f.sync_all());
    drop(f);
    if done.is_err() {
        let _ = std::fs::remove_file(&tmp);
        return Err(err());
    }
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        // The process umask may have narrowed the mode given at create; scripts must stay executable.
        let _ = std::fs::set_permissions(&tmp, std::fs::Permissions::from_mode(mode));
    }
    std::fs::rename(&tmp, dest).map_err(|_| {
        let _ = std::fs::remove_file(&tmp);
        err()
    })
}

fn read_record(root: &Path) -> Result<Option<Record>, BundleError> {
    let p = root.join(RECORD);
    if !no_link(&p, RECORD)? {
        return Ok(None);
    }
    let meta = std::fs::metadata(&p).map_err(|_| BundleError::Io("read the record file".into()))?;
    if meta.len() > MAX_RECORD {
        return Err(BundleError::Io("the record file is too large".into()));
    }
    let text =
        std::fs::read_to_string(&p).map_err(|_| BundleError::Io("read the record file".into()))?;
    // SECURITY: a damaged record is treated as "no record" for removals (nothing gets deleted) but the folder is
    // still recognised as ours (fail safe: keep files rather than remove them).
    let rec: Record = serde_json::from_str(&text).unwrap_or_default();
    Ok(Some(rec))
}

/// Writes the embedded setup files into `root` (see the module notes for the update rules).
///
/// * `root` -- the data folder, absolute. Created when missing (owner-only on Unix). When it exists it must be empty
///   or hold [`RECORD`].
///
/// # Errors
/// [`BundleError`] when the folder is unusable or a write fails; files written before the failure stay (each one is
/// whole), and the next run finishes the job.
///
/// Security: see the module notes (CWE-22, CWE-59, CWE-73, CWE-732).
pub fn install(root: &Path) -> Result<InstallReport, BundleError> {
    install_files(root, FILES)
}

fn install_files(root: &Path, files: &[(&str, u32, &[u8])]) -> Result<InstallReport, BundleError> {
    if !root.is_absolute() {
        return Err(BundleError::NoFolder("the folder must be a full path"));
    }
    if let Some(parent) = root.parent() {
        if !parent.is_dir() {
            std::fs::create_dir_all(parent)
                .map_err(|_| BundleError::Io("create the parent folder".into()))?;
        }
    }
    let exists = no_link(root, "the folder")?;
    let old = if exists {
        if !root.is_dir() {
            return Err(BundleError::NoFolder("that path is a file, not a folder"));
        }
        match read_record(root)? {
            Some(r) => Some(r),
            None => {
                // SECURITY: never write into a folder of someone else's files (CWE-73).
                let mut it = std::fs::read_dir(root)
                    .map_err(|_| BundleError::Io("read the folder".into()))?;
                if it.next().is_some() {
                    return Err(BundleError::NotEmpty);
                }
                None
            }
        }
    } else {
        make_dir(root, "the folder")?;
        None
    };
    let first_run = old.is_none();
    let old = old.unwrap_or_default();
    let old_tag: String = old
        .id
        .chars()
        .take(8)
        .filter(|c| c.is_ascii_hexdigit())
        .collect();
    let old_tag = if old_tag.is_empty() {
        "old".to_string()
    } else {
        old_tag
    };

    let mut id = Sha256::new();
    let mut rec = Record {
        format: FORMAT.into(),
        ..Record::default()
    };
    let mut report = InstallReport {
        root: root.to_string_lossy().to_string(),
        // Joined one component at a time so Windows shows `deploy\volunteer`, not a mixed `deploy/volunteer`.
        setup_dir: SETUP_SUBDIR
            .split('/')
            .fold(root.to_path_buf(), |p, c| p.join(c))
            .to_string_lossy()
            .to_string(),
        bundle_id: String::new(),
        first_run,
        written: 0,
        unchanged: 0,
        removed: 0,
        kept_local: Vec::new(),
    };
    for (path, mode, data) in files {
        if !plain(path) {
            return Err(BundleError::Io(format!("bad bundle path {path}")));
        }
        id.update(path.as_bytes());
        id.update([0]);
        id.update(mode.to_le_bytes());
        id.update((data.len() as u64).to_le_bytes());
        id.update(data);
        let new_sha = sha(data);
        let dest = make_parents(root, path)?;
        if no_link(&dest, path)? {
            if !dest.is_file() {
                return Err(BundleError::Io(format!("{path} is not a file")));
            }
            let have = std::fs::read(&dest).map_err(|_| BundleError::Io(format!("read {path}")))?;
            let have_sha = sha(&have);
            if have_sha == new_sha {
                report.unchanged += 1;
                rec.files.insert(path.to_string(), new_sha);
                continue;
            }
            // Edited by the person (differs from what we wrote last time, or we never wrote it): keep their copy.
            if old.files.get(*path) != Some(&have_sha) {
                // A free name: `.local-<old id>`, then `-2`, `-3`, ... so an earlier kept copy is never overwritten.
                let mut keep = format!("{path}.local-{old_tag}");
                let mut n = 1;
                while no_link(&root.join(&keep), &keep)? {
                    n += 1;
                    if n > 100 {
                        return Err(BundleError::Io(format!("keep an edited copy of {path}")));
                    }
                    keep = format!("{path}.local-{old_tag}-{n}");
                }
                std::fs::rename(&dest, root.join(&keep))
                    .map_err(|_| BundleError::Io(format!("keep {keep}")))?;
                report.kept_local.push(keep);
            }
        }
        write_atomic(&dest, data, *mode, path)?;
        report.written += 1;
        rec.files.insert(path.to_string(), new_sha);
    }
    // Files an older bundle wrote that this one dropped: removed only when unedited.
    for (path, old_sha) in &old.files {
        if rec.files.contains_key(path) || !plain(path) {
            continue;
        }
        let p = root.join(path);
        // SECURITY: the parents are checked for links before anything is removed (CWE-59).
        let parents_ok = {
            let mut cur = root.to_path_buf();
            let parts: Vec<&str> = path.split('/').collect();
            let mut ok = true;
            for part in &parts[..parts.len() - 1] {
                cur.push(part);
                if !matches!(no_link(&cur, path), Ok(true)) {
                    ok = false;
                    break;
                }
            }
            ok
        };
        if parents_ok && matches!(no_link(&p, path), Ok(true)) && p.is_file() {
            if let Ok(have) = std::fs::read(&p) {
                if &sha(&have) == old_sha && std::fs::remove_file(&p).is_ok() {
                    report.removed += 1;
                }
            }
        }
    }
    report.bundle_id = hex(&id.finalize());
    rec.id = report.bundle_id.clone();
    let text = serde_json::to_vec_pretty(&rec)
        .map_err(|_| BundleError::Io("write the record file".into()))?;
    // The record goes last: an interrupted run leaves the old record, so the next run redoes the comparison.
    write_atomic(&root.join(RECORD), &text, 0o600, RECORD)?;
    Ok(report)
}

/// The folder the person chose, from `<config_dir>/setup-folder.json`, or None for the default.
///
/// The file is untrusted text: size-capped, and a value that is not an absolute path is ignored (CWE-20, CWE-73).
pub fn load_choice(config_dir: &Path) -> Option<PathBuf> {
    let p = config_dir.join(CHOICE_FILE);
    let meta = std::fs::symlink_metadata(&p).ok()?;
    if !meta.file_type().is_file() || meta.len() > 64 << 10 {
        return None;
    }
    let v: serde_json::Value = serde_json::from_str(&std::fs::read_to_string(&p).ok()?).ok()?;
    let s = v.get("root")?.as_str()?;
    let root = PathBuf::from(s);
    root.is_absolute().then_some(root)
}

/// Remembers `root` (None: go back to the default) in `<config_dir>/setup-folder.json`.
///
/// # Errors
/// [`BundleError::Io`] when the file cannot be written.
pub fn save_choice(config_dir: &Path, root: Option<&Path>) -> Result<(), BundleError> {
    std::fs::create_dir_all(config_dir)
        .map_err(|_| BundleError::Io("create the app's config folder".into()))?;
    let p = config_dir.join(CHOICE_FILE);
    match root {
        None => {
            let _ = std::fs::remove_file(&p);
            Ok(())
        }
        Some(r) => {
            if !r.is_absolute() {
                return Err(BundleError::NoFolder("the folder must be a full path"));
            }
            let text = serde_json::to_vec(&serde_json::json!({ "root": r.to_string_lossy() }))
                .map_err(|_| BundleError::Io("write the folder choice".into()))?;
            no_link(&p, CHOICE_FILE)?;
            write_atomic(&p, &text, 0o600, CHOICE_FILE)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tmp(name: &str) -> PathBuf {
        let d = std::env::temp_dir().join(format!("p2p-bundle-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&d);
        d
    }

    const V1: &[(&str, u32, &[u8])] = &[
        ("deploy/volunteer/setup.sh", 0o755, b"#!/bin/sh\necho 1\n"),
        (
            "deploy/volunteer/compose.yml",
            0o644,
            b"name: p2p-volunteer\n",
        ),
        ("deploy/old.txt", 0o644, b"old\n"),
    ];
    const V2: &[(&str, u32, &[u8])] = &[
        ("deploy/volunteer/setup.sh", 0o755, b"#!/bin/sh\necho 2\n"),
        (
            "deploy/volunteer/compose.yml",
            0o644,
            b"name: p2p-volunteer\n# v2\n",
        ),
    ];

    #[test]
    fn embedded_bundle_has_the_setup() {
        let paths: Vec<&str> = FILES.iter().map(|f| f.0).collect();
        for want in [
            "deploy/volunteer/setup.sh",
            "deploy/volunteer/setup.ps1",
            "deploy/volunteer/options.json",
            "deploy/volunteer/compose.yml",
            "deploy/Dockerfile.node.go",
            "deploy/Dockerfile.gateway.go",
            "P2P-AI-Nodes/Go/go.mod",
            "P2P-AI-Gateways/Go/go.mod",
        ] {
            assert!(paths.contains(&want), "{want} missing from the bundle");
        }
        // SECURITY: no generated secret or deprecated node source may ship (CWE-200).
        assert!(paths
            .iter()
            .all(|p| !p.contains("/secrets/") && !p.ends_with("/.env")));
        assert!(paths.iter().all(|p| !p.starts_with("P2P-AI-Nodes/Python/")));
        assert!(paths.iter().all(|p| plain(p)));
        assert_eq!(bundle_id().len(), 64);
    }

    #[test]
    fn first_install_then_update_keeps_generated_and_edited_files() {
        let root = tmp("update");
        let r1 = install_files(&root, V1).unwrap();
        assert!(r1.first_run);
        assert_eq!(r1.written, 3);
        assert!(root.join(RECORD).is_file());
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let m = std::fs::metadata(root.join("deploy/volunteer/setup.sh"))
                .unwrap()
                .permissions()
                .mode();
            assert_eq!(m & 0o777, 0o755);
            let m = std::fs::metadata(&root).unwrap().permissions().mode();
            assert_eq!(m & 0o077, 0, "data folder must be owner-only");
        }
        // setup.sh's own output: never a bundle file, must survive updates.
        std::fs::create_dir_all(root.join("deploy/volunteer/secrets")).unwrap();
        std::fs::write(root.join("deploy/volunteer/secrets/admin_key"), b"k").unwrap();
        std::fs::write(root.join("deploy/volunteer/.env"), b"A=1\n").unwrap();
        // The person edits compose.yml.
        std::fs::write(root.join("deploy/volunteer/compose.yml"), b"mine\n").unwrap();

        let again = install_files(&root, V1).unwrap();
        assert!(!again.first_run);
        assert_eq!(again.written, 1, "only the edited file is rewritten");
        assert_eq!(again.kept_local.len(), 1);
        std::fs::write(root.join("deploy/volunteer/compose.yml"), b"mine again\n").unwrap();

        let r2 = install_files(&root, V2).unwrap();
        assert_eq!(r2.removed, 1);
        assert!(!root.join("deploy/old.txt").exists());
        assert_eq!(
            std::fs::read(root.join("deploy/volunteer/setup.sh")).unwrap(),
            b"#!/bin/sh\necho 2\n"
        );
        assert_eq!(
            std::fs::read(root.join("deploy/volunteer/secrets/admin_key")).unwrap(),
            b"k"
        );
        assert_eq!(
            std::fs::read(root.join("deploy/volunteer/.env")).unwrap(),
            b"A=1\n"
        );
        assert_eq!(r2.kept_local.len(), 1);
        assert_eq!(
            std::fs::read(root.join(&r2.kept_local[0])).unwrap(),
            b"mine again\n"
        );
        let r3 = install_files(&root, V2).unwrap();
        assert_eq!((r3.written, r3.unchanged, r3.removed), (0, 2, 0));
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn edited_file_an_old_bundle_dropped_is_kept() {
        let root = tmp("dropped");
        install_files(&root, V1).unwrap();
        std::fs::write(root.join("deploy/old.txt"), b"edited\n").unwrap();
        let r = install_files(&root, V2).unwrap();
        assert_eq!(r.removed, 0);
        assert!(root.join("deploy/old.txt").exists());
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn refuses_foreign_folder_relative_path_and_bad_paths() {
        let root = tmp("foreign");
        std::fs::create_dir_all(&root).unwrap();
        std::fs::write(root.join("their-file.txt"), b"x").unwrap();
        assert_eq!(install_files(&root, V1).unwrap_err(), BundleError::NotEmpty);
        assert!(matches!(
            install_files(Path::new("rel/dir"), V1),
            Err(BundleError::NoFolder(_))
        ));
        let bad: &[(&str, u32, &[u8])] = &[("../escape", 0o644, b"x")];
        let empty = tmp("bad");
        assert!(install_files(&empty, bad).is_err());
        assert!(!empty.parent().unwrap().join("escape").exists());
        let _ = std::fs::remove_dir_all(&root);
        let _ = std::fs::remove_dir_all(&empty);
    }

    #[cfg(unix)]
    #[test]
    fn refuses_links_on_the_way() {
        let root = tmp("link");
        let outside = tmp("link-outside");
        std::fs::create_dir_all(&outside).unwrap();
        install_files(&root, V2).unwrap();
        std::fs::remove_dir_all(root.join("deploy/volunteer")).unwrap();
        std::os::unix::fs::symlink(&outside, root.join("deploy/volunteer")).unwrap();
        assert!(matches!(
            install_files(&root, V2),
            Err(BundleError::Link(_))
        ));
        assert!(
            std::fs::read_dir(&outside).unwrap().next().is_none(),
            "nothing written through the link"
        );
        let _ = std::fs::remove_dir_all(&root);
        let _ = std::fs::remove_dir_all(&outside);
    }

    #[test]
    fn folder_choice_round_trip() {
        let cfg = tmp("choice");
        assert_eq!(load_choice(&cfg), None);
        let chosen = std::env::temp_dir().join("somewhere");
        save_choice(&cfg, Some(&chosen)).unwrap();
        assert_eq!(load_choice(&cfg), Some(chosen));
        std::fs::write(cfg.join(CHOICE_FILE), br#"{"root":"relative/path"}"#).unwrap();
        assert_eq!(load_choice(&cfg), None, "a relative path is ignored");
        save_choice(&cfg, None).unwrap();
        assert_eq!(load_choice(&cfg), None);
        let _ = std::fs::remove_dir_all(&cfg);
    }

    #[test]
    fn default_root_shape() {
        assert!(matches!(
            root_from(None, "x", "unset"),
            Err(BundleError::NoFolder(_))
        ));
        assert!(matches!(
            root_from(Some("rel".into()), "x", "rel"),
            Err(BundleError::NoFolder(_))
        ));
        let base = std::env::temp_dir();
        assert_eq!(
            root_from(Some(base.clone().into()), ".p2p-ai", "").unwrap(),
            base.join(".p2p-ai")
        );
    }
}
