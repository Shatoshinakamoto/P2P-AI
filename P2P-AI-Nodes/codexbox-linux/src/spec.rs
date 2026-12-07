//! spec.rs -- parsing and validation of the `exec` command line (portable, unit tested).
//!
//! Copied from P2P-AI-Nodes/nativebox/src/spec.rs (same command-line contract, kept identical so the Go
//! runner drives both helpers the same way; change both together).
//!
//! Purpose: the Go sandbox runner (p2psandbox, backend codex-linux) starts every job step as
//! `p2p-codexbox-linux exec [options] -- <program> <argv0> [args...]`. This module turns that command
//! line into an [`ExecSpec`] and refuses anything outside the allow-lists before a single
//! restriction is applied.
//!
//! Trust boundary: the options come from the runner (trusted configuration plus a workspace it
//! created); the program and its arguments come from a gateway-signed job (untrusted, but already
//! resolved to an absolute path by the runner). Validation here is a second line, so a runner bug
//! cannot widen the sandbox.
//!
//! Security controls:
//!   - CWE-20: every option is allow-listed; unknown options, repeats and out-of-range numbers are
//!     refused (fail closed).
//!   - CWE-22: every path must be absolute, valid UTF-8, without NUL, `.` or `..` components, and at
//!     most 4096 bytes, so no rule can be widened by path tricks.
//!   - CWE-770: at most 32 read roots and bounded resource limits.
//!
//! Dependencies: Rust standard library only.

use std::path::{Component, Path, PathBuf};

/// Most read roots one step may name (the runner passes about 12).
pub const MAX_READ_ROOTS: usize = 32;
/// Longest path accepted (Linux PATH_MAX).
pub const MAX_PATH_BYTES: usize = 4096;

/// One confined step, as the runner asked for it.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ExecSpec {
    /// The job's workspace: the only place the step may write (and execute files it wrote).
    pub workspace: PathBuf,
    /// Folders and files the step may read and execute (system libraries, toolchain packs).
    pub read_roots: Vec<PathBuf>,
    /// Address-space limit per process in MiB (RLIMIT_AS); 0 = leave as inherited.
    pub mem_mb: u64,
    /// CPU seconds per process (RLIMIT_CPU); 0 = leave as inherited.
    pub cpu_s: u64,
    /// Processes of this user (RLIMIT_NPROC); 0 = leave as inherited.
    pub nproc: u64,
    /// Open files per process (RLIMIT_NOFILE); 0 = leave as inherited.
    pub nofile: u64,
    /// Largest file the step may write, in MiB (RLIMIT_FSIZE); 0 = leave as inherited.
    pub fsize_mb: u64,
    /// Absolute path of the program to exec.
    pub program: PathBuf,
    /// The program's argv, argv[0] included.
    pub argv: Vec<String>,
}

/// Why a command line was refused. The message is fixed text and never echoes input (CWE-117).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SpecError(pub &'static str);

impl std::fmt::Display for SpecError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(self.0)
    }
}

/// Validates one path: absolute, normal components only, no NUL, bounded length.
///
/// Security: refuses `.`/`..` and relative paths so a rule always names exactly the folder the
/// runner meant (CWE-22).
pub fn check_path(p: &str) -> Result<PathBuf, SpecError> {
    if p.is_empty() || p.len() > MAX_PATH_BYTES || p.contains('\0') || !p.starts_with('/') {
        return Err(SpecError(
            "paths must be absolute, at most 4096 bytes, without NUL",
        ));
    }
    // SECURITY: check the raw segments too; Path::components silently drops "." and "//".
    if p.len() > 1
        && p[1..]
            .split('/')
            .any(|seg| seg.is_empty() || seg == "." || seg == "..")
    {
        return Err(SpecError(
            "paths must not contain ., .. or empty components",
        ));
    }
    let path = Path::new(p);
    for c in path.components() {
        match c {
            Component::RootDir | Component::Normal(_) => {}
            _ => return Err(SpecError("paths must not contain . or .. components")),
        }
    }
    Ok(path.to_path_buf())
}

/// Parses a bounded decimal number for a limit option.
fn number(v: &str, max: u64) -> Result<u64, SpecError> {
    // SECURITY: digits only, so no sign, space or radix prefix slips through (CWE-20).
    if v.is_empty() || v.len() > 12 || !v.bytes().all(|b| b.is_ascii_digit()) {
        return Err(SpecError("limits must be decimal numbers"));
    }
    let n: u64 = v
        .parse()
        .map_err(|_| SpecError("limits must be decimal numbers"))?;
    if n > max {
        return Err(SpecError("a limit is out of range"));
    }
    Ok(n)
}

/// Parses the arguments that follow `exec`.
///
/// Parameters: `args` = everything after the word `exec`, as strings.
/// Returns: the validated [`ExecSpec`], or a fixed-text [`SpecError`].
/// Preconditions: none (pure function; touches no file system).
/// Security: allow-list parser (CWE-20); each option at most once; `--workspace` and a program
/// are required; the program must be absolute (the runner resolves PATH, CWE-426).
pub fn parse_exec(args: &[String]) -> Result<ExecSpec, SpecError> {
    let mut workspace: Option<PathBuf> = None;
    let mut read_roots: Vec<PathBuf> = Vec::new();
    let (mut mem, mut cpu, mut nproc, mut nofile, mut fsize) = (None, None, None, None, None);
    let mut i = 0;
    while i < args.len() {
        let a = args[i].as_str();
        if a == "--" {
            i += 1;
            break;
        }
        let v = args
            .get(i + 1)
            .ok_or(SpecError("an option is missing its value"))?;
        // Limits: memory up to 1 TiB, CPU up to a day, counts and file size bounded.
        let set = |slot: &mut Option<u64>, max: u64| -> Result<(), SpecError> {
            if slot.is_some() {
                return Err(SpecError("an option was given twice"));
            }
            *slot = Some(number(v, max)?);
            Ok(())
        };
        match a {
            "--workspace" => {
                if workspace.is_some() {
                    return Err(SpecError("an option was given twice"));
                }
                workspace = Some(check_path(v)?);
            }
            "--read" => {
                if read_roots.len() >= MAX_READ_ROOTS {
                    return Err(SpecError("too many read roots"));
                }
                read_roots.push(check_path(v)?);
            }
            "--mem-mb" => set(&mut mem, 1 << 20)?,
            "--cpu-s" => set(&mut cpu, 86_400)?,
            "--nproc" => set(&mut nproc, 65_536)?,
            "--nofile" => set(&mut nofile, 65_536)?,
            "--fsize-mb" => set(&mut fsize, 1 << 20)?,
            _ => return Err(SpecError("unknown option")),
        }
        i += 2;
    }
    let workspace = workspace.ok_or(SpecError("--workspace is required"))?;
    if workspace == Path::new("/") {
        return Err(SpecError("the workspace cannot be /"));
    }
    let rest = &args[i.min(args.len())..];
    if rest.len() < 2 {
        return Err(SpecError("give the program and its argv after --"));
    }
    let program = check_path(&rest[0])?;
    let argv: Vec<String> = rest[1..].to_vec();
    if argv.iter().any(|s| s.contains('\0')) {
        return Err(SpecError("arguments must not contain NUL"));
    }
    Ok(ExecSpec {
        workspace,
        read_roots,
        mem_mb: mem.unwrap_or(0),
        cpu_s: cpu.unwrap_or(0),
        nproc: nproc.unwrap_or(0),
        nofile: nofile.unwrap_or(0),
        fsize_mb: fsize.unwrap_or(0),
        program,
        argv,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn s(v: &[&str]) -> Vec<String> {
        v.iter().map(|x| x.to_string()).collect()
    }

    #[test]
    fn parses_a_full_line() {
        let spec = parse_exec(&s(&[
            "--workspace",
            "/w/job1",
            "--read",
            "/usr",
            "--read",
            "/lib",
            "--mem-mb",
            "512",
            "--cpu-s",
            "60",
            "--nproc",
            "128",
            "--nofile",
            "256",
            "--fsize-mb",
            "64",
            "--",
            "/usr/bin/python3",
            "python3",
            "-c",
            "print(1)",
        ]))
        .unwrap();
        assert_eq!(spec.workspace, PathBuf::from("/w/job1"));
        assert_eq!(spec.read_roots.len(), 2);
        assert_eq!(spec.mem_mb, 512);
        assert_eq!(spec.program, PathBuf::from("/usr/bin/python3"));
        assert_eq!(spec.argv, s(&["python3", "-c", "print(1)"]));
    }

    #[test]
    fn refuses_path_tricks() {
        for bad in ["relative", "/a/../b", "/a/./b", "", "/a\0b"] {
            assert!(check_path(bad).is_err(), "{bad:?} accepted");
        }
        assert!(parse_exec(&s(&["--workspace", "/", "--", "/bin/true", "true"])).is_err());
    }

    #[test]
    fn refuses_unknown_repeated_and_out_of_range() {
        assert!(
            parse_exec(&s(&[
                "--net",
                "on",
                "--workspace",
                "/w",
                "--",
                "/bin/true",
                "true"
            ]))
            .is_err()
        );
        assert!(
            parse_exec(&s(&[
                "--workspace",
                "/w",
                "--workspace",
                "/x",
                "--",
                "/bin/true",
                "t"
            ]))
            .is_err()
        );
        assert!(
            parse_exec(&s(&[
                "--workspace",
                "/w",
                "--mem-mb",
                "-1",
                "--",
                "/bin/true",
                "t"
            ]))
            .is_err()
        );
        assert!(
            parse_exec(&s(&[
                "--workspace",
                "/w",
                "--cpu-s",
                "999999",
                "--",
                "/bin/true",
                "t"
            ]))
            .is_err()
        );
        assert!(
            parse_exec(&s(&[
                "--workspace",
                "/w",
                "--mem-mb",
                "0x10",
                "--",
                "/bin/true",
                "t"
            ]))
            .is_err()
        );
    }

    #[test]
    fn needs_workspace_and_absolute_program() {
        assert!(parse_exec(&s(&["--", "/bin/true", "true"])).is_err());
        assert!(parse_exec(&s(&["--workspace", "/w", "--", "true", "true"])).is_err());
        assert!(parse_exec(&s(&["--workspace", "/w", "--", "/bin/true"])).is_err());
    }

    #[test]
    fn caps_read_roots() {
        let mut v = s(&["--workspace", "/w"]);
        for _ in 0..=MAX_READ_ROOTS {
            v.push("--read".into());
            v.push("/usr".into());
        }
        v.extend(s(&["--", "/bin/true", "true"]));
        assert!(parse_exec(&v).is_err());
    }
}
