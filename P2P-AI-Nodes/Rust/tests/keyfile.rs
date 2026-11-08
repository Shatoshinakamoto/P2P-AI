//! Identity key file rules (NODE-SPEC 2.1): owner-only creation, tightening on upgrade, refusal of unsafe files.
//! The Unix tests run on Linux and macOS, the Windows tests on Windows only (the owner's PC). The cases mirror
//! P2P-AI-Nodes/CPP/tests/unit.cpp.
use p2pnode::crypto::Identity;
use p2pnode::keyfile::{load_or_create_seed, parse_seed};
use std::path::PathBuf;

/// A fresh, empty scratch directory for one test.
fn scratch(tag: &str) -> PathBuf {
    let d = std::env::temp_dir().join(format!("p2pnode-rs-{tag}-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&d);
    std::fs::create_dir_all(&d).unwrap();
    d
}

#[test]
fn parse_seed_is_strict() {
    assert_eq!(
        parse_seed(format!("{}\r\n \t", "A".repeat(64)).as_bytes()).unwrap(),
        [0xaa; 32]
    );
    for bad in [
        String::new(),
        "a".repeat(62),
        "a".repeat(66),
        format!(" {}", "a".repeat(64)),
        "g".repeat(64),
        format!("{}a", "aa ".repeat(21)),
    ] {
        let e = parse_seed(bad.as_bytes()).unwrap_err();
        assert!(e.contains("64 hex characters"), "{bad:?}: {e}");
    }
}

#[test]
fn identity_uses_key_file() {
    let d = scratch("id");
    let p = d.join("node.key");
    std::fs::write(&p, "a".repeat(64)).unwrap();
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&p, std::fs::Permissions::from_mode(0o600)).unwrap();
    }
    assert_eq!(
        Identity::load_or_create(&p).unwrap().peer_id,
        Identity::new(&[0xaa; 32]).unwrap().peer_id
    );
    std::fs::remove_dir_all(d).unwrap();
}

#[cfg(unix)]
mod unix {
    use super::*;
    use std::os::unix::fs::{MetadataExt, PermissionsExt};

    fn mode(p: &std::path::Path) -> u32 {
        std::fs::metadata(p).unwrap().mode() & 0o7777
    }

    #[test]
    fn created_0600_and_reloaded() {
        let d = scratch("create");
        let p = d.join("node.key");
        // SAFETY: umask has no preconditions; a typical umask must not widen the file.
        let old = unsafe { libc::umask(0o022) };
        let a = load_or_create_seed(&p);
        unsafe { libc::umask(old) };
        let a = a.unwrap();
        assert_eq!(mode(&p), 0o600);
        let body = std::fs::read(&p).unwrap();
        assert_eq!(body.len(), 65);
        assert_eq!(body[64], b'\n');
        assert_eq!(load_or_create_seed(&p).unwrap(), a);
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn tightened_when_group_readable() {
        let d = scratch("tighten");
        let p = d.join("node.key");
        std::fs::write(&p, format!("{}\n", "a".repeat(64))).unwrap();
        std::fs::set_permissions(&p, std::fs::Permissions::from_mode(0o644)).unwrap();
        assert_eq!(load_or_create_seed(&p).unwrap(), [0xaa; 32]);
        assert_eq!(mode(&p), 0o600);
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn refused_when_unsafe_and_owned_by_another_user() {
        let d = scratch("owner");
        let p = d.join("node.key");
        std::fs::write(&p, "a".repeat(64)).unwrap();
        std::fs::set_permissions(&p, std::fs::Permissions::from_mode(0o644)).unwrap();
        if std::os::unix::fs::chown(&p, Some(65534), None).is_err() {
            return; // needs root
        }
        let e = load_or_create_seed(&p).unwrap_err();
        assert!(e.contains("owned by another user"), "{e}");
        assert_eq!(mode(&p), 0o644);
        assert_eq!(std::fs::metadata(&p).unwrap().uid(), 65534);
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn rejects_bad_files() {
        let d = scratch("bad");
        let p = d.join("node.key");
        for body in ["not hex".to_string(), "a".repeat(62), "a".repeat(400)] {
            std::fs::write(&p, &body).unwrap();
            std::fs::set_permissions(&p, std::fs::Permissions::from_mode(0o600)).unwrap();
            assert!(load_or_create_seed(&p).is_err(), "{body:?} accepted");
        }
        assert!(load_or_create_seed(&d).is_err(), "directory accepted");
        // SECURITY: a dangling symlink must not make the node create its key at the link target (CWE-59).
        let (link, target) = (d.join("link.key"), d.join("target.key"));
        std::os::unix::fs::symlink(&target, &link).unwrap();
        assert!(load_or_create_seed(&link).is_err());
        assert!(!target.exists());
        let fifo = d.join("fifo.key");
        let c = std::ffi::CString::new(fifo.to_str().unwrap()).unwrap();
        // SAFETY: valid NUL-terminated path.
        if unsafe { libc::mkfifo(c.as_ptr(), 0o600) } == 0 {
            let e = load_or_create_seed(&fifo).unwrap_err(); // O_NONBLOCK: never blocks on a FIFO
            assert!(e.contains("not a regular file"), "{e}");
        }
        let e = load_or_create_seed(&d.join("missing").join("node.key")).unwrap_err();
        assert!(e.contains("cannot be created"), "{e}");
        std::fs::remove_dir_all(d).unwrap();
    }
}

#[cfg(windows)]
mod windows {
    use super::*;
    use p2pnode::keyfile::readable_by_others;

    #[test]
    fn owner_only_acl() {
        let d = scratch("acl");
        let p = d.join("node.key");
        let a = load_or_create_seed(&p).unwrap();
        assert!(!readable_by_others(&p));
        assert_eq!(load_or_create_seed(&p).unwrap(), a);
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn tightened_when_inherited_acl() {
        let d = scratch("acl-up");
        let p = d.join("node.key");
        std::fs::write(&p, format!("{}\n", "a".repeat(64))).unwrap();
        // Grant Everyone (S-1-1-0) read so the test does not depend on the temp directory's inherited ACL.
        let out = std::process::Command::new("icacls")
            .arg(&p)
            .args(["/grant", "*S-1-1-0:R"])
            .output()
            .unwrap();
        assert!(out.status.success());
        assert!(readable_by_others(&p));
        assert_eq!(load_or_create_seed(&p).unwrap(), [0xaa; 32]);
        assert!(!readable_by_others(&p));
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn rejects_bad_files() {
        let d = scratch("acl-bad");
        assert!(load_or_create_seed(&d).is_err(), "directory accepted");
        let p = d.join("node.key");
        for body in ["not hex".to_string(), "a".repeat(400)] {
            std::fs::write(&p, &body).unwrap();
            assert!(load_or_create_seed(&p).is_err(), "{body:?} accepted");
        }
        // SECURITY: a symlink is refused, not followed (CWE-59); creating one needs Developer Mode or admin rights.
        let (link, target) = (d.join("link.key"), d.join("target.key"));
        std::fs::write(&target, "a".repeat(64)).unwrap();
        if std::os::windows::fs::symlink_file(&target, &link).is_ok() {
            assert!(load_or_create_seed(&link).is_err(), "symlink followed");
        }
        std::fs::remove_dir_all(d).unwrap();
    }
}
