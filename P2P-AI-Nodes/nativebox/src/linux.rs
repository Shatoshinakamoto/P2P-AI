//! linux.rs -- the Linux backend `linux-native`: confine this process, then exec the job step.
//!
//! Purpose: replace what the sandbox container gave a job (network_mode none, read-only root,
//! own tmpfs, limits) with kernel features an ordinary user may turn on for itself, so a volunteer
//! without Docker or Podman can still run jobs. No VM, no root, no setuid helper.
//!
//! How it works, in this order (each step is inherited by everything the job starts and cannot be
//! lifted afterwards):
//!   1. Close every inherited file descriptor above stderr (no leaked sockets or files).
//!   2. Best effort: a new user + network + IPC + mount namespace, so the job has no network
//!      interface but loopback, its own SysV IPC and its own empty /tmp and /dev/shm. Refused on some distributions (Ubuntu 24.04 AppArmor rule);
//!      then step 5 still blocks the network.
//!   3. Resource limits (RLIMIT_AS, CPU, NPROC, NOFILE, FSIZE, CORE=0).
//!   4. Landlock: reads and execution only beneath the read roots and the workspace; writes only
//!      beneath the workspace (plus /dev/null and friends); with newer kernels also no TCP
//!      bind/connect, no abstract Unix sockets and no signals outside the sandbox.
//!   5. seccomp-BPF: no new sockets at all (socketpair for pipes stays), no ptrace or reading other
//!      processes' memory, no new namespaces, no io_uring, bpf, keyrings, perf or mount.
//!   6. execve the program in place: same PID, same stdio, same process group (the runner's
//!      timeouts and kills keep working).
//!
//! Trust boundaries: the spec comes from the runner (validated in spec.rs); the program is
//! untrusted job code and only ever starts after every step above succeeded.
//!
//! Security controls (fail closed: any error before step 6 exits 126 and the program never runs):
//!   - CWE-284, NIST AC-3/AC-6: Landlock deny-by-default file access.
//!   - CWE-918, NIST SC-7: seccomp socket ban (+ empty network namespace when allowed).
//!   - CWE-269: no ptrace/process_vm_*, no user namespaces for the job, no_new_privs.
//!   - CWE-400/770, NIST SC-5: rlimits; the runner adds whole-tree limits and kills.
//!   - CWE-403: inherited descriptors closed before exec.
//!   The seccomp rule layout (x32 aliases, socket family rules, io_uring ban) follows OpenAI Codex's
//!   codex-rs/linux-sandbox/src/seccomp.rs (Apache-2.0, rust-v0.174.0); see NOTICE.
//!
//! Dependencies: libc (syscalls), landlock (Landlock project crate, ABI compatibility), seccompiler
//! (Firecracker's BPF compiler).

use crate::spec::ExecSpec;
use landlock::{
    ABI, Access, AccessFs, AccessNet, CompatLevel, Compatible, LandlockStatus, PathBeneath, PathFd,
    Ruleset, RulesetAttr, RulesetCreatedAttr, RulesetStatus, Scope,
};
use seccompiler::{
    BpfProgram, SeccompAction, SeccompCmpArgLen, SeccompCmpOp, SeccompCondition, SeccompFilter,
    SeccompRule, TargetArch,
};
use std::collections::BTreeMap;
use std::ffi::CString;
use std::os::unix::ffi::OsStrExt;
use std::os::unix::fs::MetadataExt;

/// What was actually enforced, for the probe report and the runner's log.
#[derive(Debug, Clone, serde::Serialize)]
pub struct Confinement {
    /// "full" or "partial" Landlock enforcement ("none" never reaches exec: fail closed).
    pub landlock: &'static str,
    /// Kernel Landlock ABI as the crate saw it (0 = unknown).
    pub landlock_abi: i32,
    /// True when the job got its own (empty) network namespace.
    pub netns: bool,
    /// True when /tmp and /dev/shm are the job's own empty tmpfs (else they are not writable).
    pub private_tmp: bool,
    /// True when the seccomp filters are installed (always true once exec runs).
    pub seccomp: bool,
}

/// Device files a job may read and write (they exist on every system; writing them stores nothing).
const DEV_FILES: &[&str] = &[
    "/dev/null",
    "/dev/zero",
    "/dev/full",
    "/dev/random",
    "/dev/urandom",
    "/dev/tty",
];

/// Closes every descriptor above 2.
///
/// Security: nothing the runner (or whoever started it) held open reaches the job (CWE-403).
fn close_inherited_fds() -> Result<(), &'static str> {
    // SAFETY: close_range takes plain integers and touches only this process's descriptor table.
    let r = unsafe { libc::syscall(libc::SYS_close_range, 3u32, u32::MAX, 0u32) };
    if r == 0 {
        return Ok(());
    }
    // Kernels before 5.9: close one by one up to the descriptor limit.
    // SAFETY: getrlimit writes into a local struct; close on an unused number is harmless.
    let mut rl = libc::rlimit {
        rlim_cur: 0,
        rlim_max: 0,
    };
    if unsafe { libc::getrlimit(libc::RLIMIT_NOFILE, &mut rl) } != 0 {
        return Err("cannot read the descriptor limit");
    }
    let max = rl.rlim_cur.min(65_536) as i32;
    for fd in 3..max {
        unsafe { libc::close(fd) };
    }
    Ok(())
}

/// Writes `data` to a /proc file of this process (uid_map, gid_map, setgroups).
fn write_proc(path: &str, data: &str) -> bool {
    std::fs::write(path, data).is_ok()
}

/// Best effort: move into a new user, network, IPC and mount namespace, keeping our own uid and
/// gid, and give the job its own empty /tmp and /dev/shm (memory-backed, 64 MiB each).
///
/// Returns (netns, private_tmp). On failure nothing changed and the caller goes on: the seccomp
/// socket ban (step 5) blocks the network either way, so this is defence in depth (NIST SC-7);
/// without private folders /tmp and /dev/shm stay unwritable (Landlock), never shared.
/// Precondition: the process is single-threaded (it is: called before any thread exists).
fn enter_namespaces(want_private_tmp: bool) -> (bool, bool) {
    // SAFETY: getuid/getgid cannot fail.
    let (uid, gid) = unsafe { (libc::getuid(), libc::getgid()) };
    // SAFETY: unshare only changes this process's namespaces.
    let flags = libc::CLONE_NEWUSER | libc::CLONE_NEWNET | libc::CLONE_NEWIPC | libc::CLONE_NEWNS;
    if unsafe { libc::unshare(flags) } != 0 {
        return (false, false);
    }
    // Map our ids 1:1 so files keep showing the right owner (git's safe.directory check needs it).
    // SECURITY: setgroups must be denied before an unprivileged gid_map write (kernel rule, CVE-2014-8989).
    let _ = write_proc("/proc/self/setgroups", "deny")
        && write_proc("/proc/self/uid_map", &format!("{uid} {uid} 1\n"))
        && write_proc("/proc/self/gid_map", &format!("{gid} {gid} 1\n"));
    (true, want_private_tmp && private_tmp())
}

/// Mounts fresh tmpfs folders over /tmp and /dev/shm inside the job's own mount namespace.
///
/// Security: the job's temporary files are never visible to the desktop or the next job, and the
/// desktop's (browser shared memory, other programs' temp files) never to the job (CWE-377, NIST
/// SC-4). Mounts stay private to the namespace (MS_PRIVATE first) and vanish when the job ends.
fn private_tmp() -> bool {
    let c = |s: &str| CString::new(s).unwrap_or_default();
    let (none, root, tmpfs) = (c("none"), c("/"), c("tmpfs"));
    // SAFETY: mount with valid C strings; only affects this process's private mount namespace.
    unsafe {
        if libc::mount(
            none.as_ptr(),
            root.as_ptr(),
            std::ptr::null(),
            libc::MS_REC | libc::MS_PRIVATE,
            std::ptr::null(),
        ) != 0
        {
            return false;
        }
        for dir in ["/tmp", "/dev/shm"] {
            let (d, opts) = (c(dir), c("size=64m,mode=0700"));
            let fl = libc::MS_NOSUID | libc::MS_NODEV;
            if libc::mount(
                tmpfs.as_ptr(),
                d.as_ptr(),
                tmpfs.as_ptr(),
                fl,
                opts.as_ptr() as *const libc::c_void,
            ) != 0
            {
                return false;
            }
        }
    }
    true
}

/// Sets one resource limit (soft = hard, so the job cannot raise it again).
fn set_limit(res: libc::__rlimit_resource_t, v: u64) -> Result<(), &'static str> {
    let rl = libc::rlimit {
        rlim_cur: v,
        rlim_max: v,
    };
    // SAFETY: setrlimit reads a local struct.
    if unsafe { libc::setrlimit(res, &rl) } != 0 {
        return Err("cannot set a resource limit");
    }
    Ok(())
}

/// Counts the processes (threads count too, as RLIMIT_NPROC does) of this user, from /proc.
fn user_process_count() -> u64 {
    // SAFETY: getuid cannot fail.
    let uid = unsafe { libc::getuid() };
    let mut n: u64 = 0;
    if let Ok(rd) = std::fs::read_dir("/proc") {
        for e in rd.flatten() {
            let name = e.file_name();
            if !name.to_string_lossy().bytes().all(|b| b.is_ascii_digit()) {
                continue;
            }
            if let Ok(md) = std::fs::metadata(e.path()) {
                if md.uid() == uid {
                    let threads = std::fs::read_dir(e.path().join("task"))
                        .map(|t| t.count() as u64)
                        .unwrap_or(1);
                    n = n.saturating_add(threads.max(1));
                }
            }
        }
    }
    n
}

/// Applies the spec's resource limits; no core dumps ever (CWE-528).
fn apply_limits(spec: &ExecSpec) -> Result<(), &'static str> {
    set_limit(libc::RLIMIT_CORE, 0)?;
    let mib = 1024 * 1024;
    if spec.mem_mb > 0 {
        set_limit(libc::RLIMIT_AS, spec.mem_mb.saturating_mul(mib))?;
    }
    if spec.cpu_s > 0 {
        set_limit(libc::RLIMIT_CPU, spec.cpu_s)?;
    }
    if spec.nproc > 0 {
        // RLIMIT_NPROC counts every process of this user, and on a desktop the user's own programs
        // run under the same uid: the job gets its allowance on top of what runs now (CWE-400).
        set_limit(
            libc::RLIMIT_NPROC,
            user_process_count().saturating_add(spec.nproc),
        )?;
    }
    if spec.nofile > 0 {
        set_limit(libc::RLIMIT_NOFILE, spec.nofile)?;
    }
    if spec.fsize_mb > 0 {
        set_limit(libc::RLIMIT_FSIZE, spec.fsize_mb.saturating_mul(mib))?;
    }
    Ok(())
}

/// Checks the workspace: an existing directory (not a symlink) owned by this user.
///
/// Security: the runner made it; refusing anything else stops a confused caller from opening a
/// folder it does not own to the job (CWE-59, CWE-732).
fn check_workspace(spec: &ExecSpec) -> Result<(), &'static str> {
    let md =
        std::fs::symlink_metadata(&spec.workspace).map_err(|_| "the workspace does not exist")?;
    // SAFETY: geteuid cannot fail.
    if !md.is_dir() || md.uid() != unsafe { libc::geteuid() } {
        return Err("the workspace must be a directory owned by this user");
    }
    Ok(())
}

/// Applies the Landlock ruleset (step 4). Returns the enforcement level and ABI.
///
/// Security: deny by default for every file right the kernel knows (ABI v10 requested, the crate
/// keeps what the kernel supports); TCP bind/connect handled with no allowed port (ABI 4+);
/// abstract Unix sockets and signals scoped to the sandbox (ABI 6+). NotEnforced fails closed.
fn apply_landlock(spec: &ExecSpec, private_tmp: bool) -> Result<(&'static str, i32), &'static str> {
    let abi = ABI::V10;
    let read = AccessFs::from_read(abi) | AccessFs::Execute;
    let all = AccessFs::from_all(abi);
    let mut rs = Ruleset::default()
        .set_compatibility(CompatLevel::BestEffort)
        .handle_access(all)
        .map_err(|_| "landlock: cannot handle file access")?
        .handle_access(AccessNet::BindTcp | AccessNet::ConnectTcp)
        .map_err(|_| "landlock: cannot handle network access")?
        .scope(Scope::AbstractUnixSocket | Scope::Signal)
        .map_err(|_| "landlock: cannot scope")?
        .create()
        .map_err(|_| "landlock: cannot create the ruleset")?;
    for root in &spec.read_roots {
        // A read root that does not exist on this machine (say /lib32) is skipped, not an error.
        if let Ok(fd) = PathFd::new(root) {
            let acc = if std::fs::metadata(root).map(|m| m.is_dir()).unwrap_or(false) {
                read
            } else {
                read & AccessFs::from_file(abi)
            };
            rs = rs
                .add_rule(PathBeneath::new(fd, acc))
                .map_err(|_| "landlock: cannot add a read root")?;
        }
    }
    for dev in DEV_FILES {
        if let Ok(fd) = PathFd::new(dev) {
            let acc = (AccessFs::ReadFile
                | AccessFs::WriteFile
                | AccessFs::Truncate
                | AccessFs::IoctlDev)
                & AccessFs::from_file(abi);
            rs = rs
                .add_rule(PathBeneath::new(fd, acc))
                .map_err(|_| "landlock: cannot add a device")?;
        }
    }
    if private_tmp {
        // The job's own tmpfs folders (private_tmp): full rights, nothing else lives there.
        for dir in ["/tmp", "/dev/shm"] {
            let fd = PathFd::new(dir).map_err(|_| "landlock: cannot open a private folder")?;
            rs = rs
                .add_rule(PathBeneath::new(fd, all))
                .map_err(|_| "landlock: cannot add a private folder")?;
        }
    }
    let ws = PathFd::new(&spec.workspace).map_err(|_| "landlock: cannot open the workspace")?;
    rs = rs
        .add_rule(PathBeneath::new(ws, all))
        .map_err(|_| "landlock: cannot add the workspace")?;
    let st = rs
        .restrict_self()
        .map_err(|_| "landlock: restrict_self failed")?;
    let abi_num = match st.landlock {
        LandlockStatus::Available { effective_abi, .. } => effective_abi as i32,
        _ => 0,
    };
    match st.ruleset {
        RulesetStatus::FullyEnforced => Ok(("full", abi_num)),
        RulesetStatus::PartiallyEnforced => Ok(("partial", abi_num)),
        // SECURITY: no Landlock = no file isolation; never run the job (fail closed).
        RulesetStatus::NotEnforced => {
            Err("landlock is not available on this kernel (Linux 5.13+ with Landlock enabled)")
        }
    }
}

type Rules = BTreeMap<i64, Vec<SeccompRule>>;

/// Adds rules for syscall `nr`, plus its x32 aliases on x86_64 (x32 shares the x86_64 audit
/// arch, so the arch check alone does not cover it; same approach as Codex's seccomp.rs).
fn add(rules: &mut Rules, nr: i64, r: Vec<SeccompRule>) {
    #[cfg(target_arch = "x86_64")]
    {
        const X32: i64 = 0x4000_0000;
        rules.insert(nr | X32, r.clone());
        let x32_nr = match nr {
            libc::SYS_ptrace => Some(521),
            libc::SYS_process_vm_readv => Some(539),
            libc::SYS_process_vm_writev => Some(540),
            _ => None,
        };
        if let Some(x) = x32_nr {
            rules.insert(x | X32, r.clone());
            rules.insert(x, r.clone());
        }
    }
    rules.insert(nr, r);
}

fn deny(rules: &mut Rules, nr: i64) {
    add(rules, nr, vec![]); // empty rule list = always matches
}

fn arch() -> TargetArch {
    if cfg!(target_arch = "aarch64") {
        TargetArch::aarch64
    } else {
        TargetArch::x86_64
    }
}

/// Builds the main filter (EPERM on match) and the clone3 filter (ENOSYS, so libc falls back to
/// clone, whose flags the main filter can inspect).
fn build_filters() -> Result<(BpfProgram, BpfProgram), &'static str> {
    let e = |_| "seccomp: cannot build a rule";
    let mut rules: Rules = BTreeMap::new();
    // SECURITY: no new sockets of any family; socketpair(AF_UNIX) stays for pipes between a job's
    // own processes (CWE-918, NIST SC-7). Blocks D-Bus, docker.sock, X11, the LAN and loopback.
    deny(&mut rules, libc::SYS_socket);
    let non_unix = SeccompRule::new(vec![
        SeccompCondition::new(
            0,
            SeccompCmpArgLen::Dword,
            SeccompCmpOp::Ne,
            libc::AF_UNIX as u64,
        )
        .map_err(e)?,
    ])
    .map_err(e)?;
    add(&mut rules, libc::SYS_socketpair, vec![non_unix]);
    for nr in [
        libc::SYS_connect,
        libc::SYS_bind,
        libc::SYS_listen,
        libc::SYS_accept,
        libc::SYS_accept4,
    ] {
        deny(&mut rules, nr);
    }
    // SECURITY: no debugging or memory access of other processes (CWE-269).
    for nr in [
        libc::SYS_ptrace,
        libc::SYS_process_vm_readv,
        libc::SYS_process_vm_writev,
    ] {
        deny(&mut rules, nr);
    }
    // SECURITY: kernel attack surface a build or test never needs (CWE-1188): io_uring (can make
    // sockets without socket()), bpf, perf, userfaultfd, keyrings, mounts, namespaces, modules.
    for nr in [
        libc::SYS_io_uring_setup,
        libc::SYS_io_uring_enter,
        libc::SYS_io_uring_register,
        libc::SYS_bpf,
        libc::SYS_perf_event_open,
        libc::SYS_userfaultfd,
        libc::SYS_add_key,
        libc::SYS_request_key,
        libc::SYS_keyctl,
        libc::SYS_mount,
        libc::SYS_umount2,
        libc::SYS_pivot_root,
        libc::SYS_unshare,
        libc::SYS_setns,
        libc::SYS_init_module,
        libc::SYS_finit_module,
        libc::SYS_delete_module,
        libc::SYS_kexec_load,
        libc::SYS_reboot,
        libc::SYS_swapon,
        libc::SYS_swapoff,
        libc::SYS_open_by_handle_at,
        libc::SYS_name_to_handle_at,
        libc::SYS_fsopen,
        libc::SYS_fsmount,
        libc::SYS_move_mount,
        libc::SYS_open_tree,
    ] {
        deny(&mut rules, nr);
    }
    // SECURITY: clone() may not create namespaces either (one rule per flag; rules are OR-ed).
    let mut clone_rules = Vec::new();
    for flag in [
        libc::CLONE_NEWUSER,
        libc::CLONE_NEWNS,
        libc::CLONE_NEWNET,
        libc::CLONE_NEWPID,
        libc::CLONE_NEWIPC,
        libc::CLONE_NEWUTS,
        libc::CLONE_NEWCGROUP,
    ] {
        let f = flag as u64;
        clone_rules.push(
            SeccompRule::new(vec![
                SeccompCondition::new(0, SeccompCmpArgLen::Qword, SeccompCmpOp::MaskedEq(f), f)
                    .map_err(e)?,
            ])
            .map_err(e)?,
        );
    }
    add(&mut rules, libc::SYS_clone, clone_rules);
    let main = SeccompFilter::new(
        rules,
        SeccompAction::Allow,
        SeccompAction::Errno(libc::EPERM as u32),
        arch(),
    )
    .map_err(|_| "seccomp: cannot build the filter")?;
    let mut c3: Rules = BTreeMap::new();
    deny(&mut c3, libc::SYS_clone3);
    let clone3 = SeccompFilter::new(
        c3,
        SeccompAction::Allow,
        SeccompAction::Errno(libc::ENOSYS as u32),
        arch(),
    )
    .map_err(|_| "seccomp: cannot build the clone3 filter")?;
    Ok((
        main.try_into()
            .map_err(|_| "seccomp: cannot compile the filter")?,
        clone3
            .try_into()
            .map_err(|_| "seccomp: cannot compile the clone3 filter")?,
    ))
}

/// Runs steps 1-5. After Ok the process is confined for good; the caller execs the program.
///
/// Security: fail closed (every Err means the program must not run); see the module header.
pub fn confine(spec: &ExecSpec) -> Result<Confinement, &'static str> {
    if !cfg!(any(target_arch = "x86_64", target_arch = "aarch64")) {
        return Err("only x86_64 and aarch64 are supported");
    }
    check_workspace(spec)?;
    close_inherited_fds()?;
    // A workspace or read root under /tmp or /dev/shm would be hidden by the private tmpfs, so then
    // those two stay as they are (and unwritable, Landlock) instead.
    let under = |p: &std::path::Path| p.starts_with("/tmp") || p.starts_with("/dev/shm");
    let want = !under(&spec.workspace) && !spec.read_roots.iter().any(|r| under(r));
    let (netns, private_tmp) = enter_namespaces(want);
    apply_limits(spec)?;
    // SECURITY: no_new_privs before Landlock and seccomp (both need it, CWE-250).
    // SAFETY: prctl with integer arguments.
    if unsafe { libc::prctl(libc::PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) } != 0 {
        return Err("cannot set no_new_privs");
    }
    let (landlock, landlock_abi) = apply_landlock(spec, private_tmp)?;
    let (main, clone3) = build_filters()?;
    seccompiler::apply_filter(&main).map_err(|_| "seccomp: cannot install the filter")?;
    seccompiler::apply_filter(&clone3).map_err(|_| "seccomp: cannot install the clone3 filter")?;
    Ok(Confinement {
        landlock,
        landlock_abi,
        netns,
        private_tmp,
        seccomp: true,
    })
}

/// Replaces this process with the program (step 6). Returns only on failure (exit 127 then).
///
/// The environment is passed through unchanged: the runner already built the job's fixed
/// environment (runner.go environ) before starting this helper.
pub fn exec(spec: &ExecSpec) -> &'static str {
    let prog = match CString::new(spec.program.as_os_str().as_bytes()) {
        Ok(p) => p,
        Err(_) => return "the program path is not valid",
    };
    let argv: Vec<CString> = match spec
        .argv
        .iter()
        .map(|a| CString::new(a.as_bytes()))
        .collect()
    {
        Ok(v) => v,
        Err(_) => return "an argument is not valid",
    };
    let mut ptrs: Vec<*const libc::c_char> = argv.iter().map(|a| a.as_ptr()).collect();
    ptrs.push(std::ptr::null());
    // SAFETY: prog and argv outlive the call; environ is this process's own environment.
    unsafe {
        unsafe extern "C" {
            static environ: *const *const libc::c_char;
        }
        libc::execve(prog.as_ptr(), ptrs.as_ptr(), environ);
    }
    "the program could not be started"
}
