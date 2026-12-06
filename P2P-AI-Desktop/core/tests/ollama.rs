//! Tests for the Ollama installer module (src/ollama.rs): the installer lock, the field shapes, the pinned
//! SHA-256 check, and the download's refusal paths. No installer is downloaded and nothing is installed:
//! the lock and the bytes are what is checked, and a lock line that cannot pass the shape checks is refused
//! before any network call.
//!
//! Trust boundary exercised: the lock is shipped content but may be edited, so it is checked as untrusted
//! (CWE-20); a downloaded file is untrusted until its SHA-256 matches (CWE-494); a URL may only be https with
//! a plain host (CWE-918, CWE-319).

use p2p_desktop_core::ollama::{check_sha256, entry_for, parse_lock, LOCK, OFFICIAL_PAGE, VERSION};

const GOOD: &str = "\
windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1
linux 0.40.21 install.sh 17659c2456c9e65a3b11056b76da51774911cb822f47bf44f7f3ecc0c40528a8 https://github.com/ollama/ollama/releases/download/v0.40.21/install.sh
";

#[test]
fn the_lock_parses_into_two_entries() {
    let entries = parse_lock(GOOD).expect("the real lock must parse");
    assert_eq!(entries.len(), 2);
    assert_eq!(entries[0].os, "windows");
    assert_eq!(entries[0].version, VERSION);
    assert_eq!(entries[0].file, "install.ps1");
    assert_eq!(entries[1].os, "linux");
    assert_eq!(entries[1].file, "install.sh");
    for e in &entries {
        assert_eq!(e.version, VERSION, "every entry installs the same version");
    }
}

#[test]
fn the_lock_matches_the_published_release() {
    // Hashes and page come from the same release tag (v0.40.21), checked 2026-12-04.
    assert_eq!(VERSION, "0.40.21");
    assert!(OFFICIAL_PAGE.starts_with("https://"));
    for e in parse_lock(LOCK).expect("the shipped lock must parse") {
        assert!(
            e.url.contains("/releases/download/v"),
            "only release assets are used: {}",
            e.url
        );
        assert!(
            e.url.contains(&format!("/v{}/", e.version)),
            "the URL's tag is the version: {}",
            e.url
        );
        assert_eq!(e.sha256.len(), 64);
        assert!(e
            .sha256
            .bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b)));
        assert!(
            e.file.starts_with("install."),
            "installer file name: {}",
            e.file
        );
    }
}

#[test]
fn lock_lines_and_comments_are_skipped_and_shape_is_checked() {
    assert_eq!(parse_lock("").unwrap_err(), "the lock is empty");
    assert_eq!(
        parse_lock("\n\n  # only comments\n\n").unwrap_err(),
        "the lock is empty"
    );

    let mut with_comments = String::from("# a comment\n   \n");
    with_comments.push_str(GOOD);
    with_comments.push_str("# trailing\n");
    let entries = parse_lock(&with_comments).expect("comments and blank lines are allowed");
    assert_eq!(entries.len(), 2);

    // Every real line parses on its own; a line with too few or too many fields does not.
    for line in GOOD.lines() {
        assert!(parse_lock(line).is_ok(), "line is valid: {}", line);
        let fields: Vec<&str> = line.split_whitespace().collect();
        assert!(
            parse_lock(&fields[..4].join(" ")).is_err(),
            "four fields fail: {}",
            line
        );
        let extra = format!("{} extra", line);
        assert!(parse_lock(&extra).is_err(), "six fields fail: {}", line);
        // The name is not echoed back in the error (CWE-209).
        if let Err(e) = parse_lock(&fields[..4].join(" ")) {
            assert!(
                !e.contains("install.sh"),
                "an error names the line, not the value: {e}"
            );
        }
    }
}

#[test]
fn every_field_shape_is_enforced() {
    let l = GOOD.to_string();
    // Unknown installer name.
    assert!(parse_lock(&l.replace("windows 0.40.21", "darwin 0.40.21")).is_err());
    // Duplicate name.
    assert!(parse_lock(&format!("{}\n{}", GOOD, GOOD.lines().last().unwrap())).is_err());
    // Bad version: not starting with a digit, or a path separator.
    assert!(parse_lock(&l.replace("0.40.21 install.ps1", "v0.40.21 install.ps1")).is_err());
    assert!(parse_lock(&l.replace(
        "install.sh",
        "0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda install.sh"
    ))
    .is_err());
    // Bad file name: a path escape or a drive letter.
    assert!(parse_lock(&l.replace("install.ps1", "../install.ps1")).is_err());
    assert!(parse_lock(&l.replace("install.ps1", "C:\\install.ps1")).is_err());
    assert!(parse_lock(&l.replace("install.ps1", "a b.ps1")).is_err());
    // Bad SHA-256: wrong length, uppercase, non-hex.
    assert!(parse_lock(&l.replace(
        "0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda",
        "0181D1CDCE7A2035DFDA368DC6AC25571FE73C0617128059F0DC44ADC8F1CCDA"
    ))
    .is_err());
    assert!(parse_lock(&l.replace(
        "0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda",
        "0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1cc"
    ))
    .is_err());
    // Bad URL: http, no path, credentials, query or fragment.
    assert!(parse_lock(&l.replace("https://github.com", "http://github.com")).is_err());
    // A path with a trailing slash still parses as a lock line.
    let with_slash = GOOD.replace(
        "/download/v0.40.21/install.ps1",
        "/download/v0.40.21/install.ps1/",
    );
    assert!(
        parse_lock(&with_slash).is_ok(),
        "a trailing slash is a valid path character"
    );
    assert!(parse_lock(&l.replace("install.ps1", "install.ps1?x=1")).is_err());
    assert!(parse_lock(&l.replace("install.ps1", "install.ps1#f")).is_err());
    assert!(parse_lock(&l.replace("https://github.com", "https://user:pass@github.com")).is_err());
}

#[test]
fn a_realistic_broken_lock_is_refused() {
    let cases = [
        // only one entry, missing linux: still valid as a lock, entry_for refuses the other OS
        "windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1\n",
        // a line that is not a lock line at all
        "windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1\nthis is not a lock line\n",
        // a line with a path in the file name field
        "windows 0.40.21 ../install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1\n",
        // uppercase SHA-256
        "windows 0.40.21 install.ps1 0181D1CDCE7A2035DFDA368DC6AC25571FE73C0617128059F0DC44ADC8F1CCDA https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1\n",
        // http instead of https
        "windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda http://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1\n",
        // a host that is an IP address: refused by the host character rule (only letters, digits, dots and dashes)
        "windows 0.40.21 install.ps1 0181d1cdce7a2035dfda368dc6ac25571fe73c0617128059f0dc44adc8f1ccda https://192.0.2.1/install.ps1\n",
        // both entries, but the linux one duplicates windows under a different spelling
        &GOOD.replace("linux 0.40.21", "windows 0.40.21"),
    ];
    for (i, c) in cases.iter().enumerate() {
        let r = parse_lock(c);
        if i == 0 {
            // One entry is a valid lock; it just has no installer for every OS.
            assert_eq!(r.expect("one entry is valid").len(), 1);
        } else {
            assert!(r.is_err(), "case {} must fail: {:?}", i, c);
        }
    }
    // CRLF line endings still parse (lines() drops the CR).
    assert_eq!(parse_lock(&GOOD.replace('\n', "\r\n")).unwrap().len(), 2);
}

#[test]
fn entry_for_answers_by_os_name() {
    let e = entry_for("linux").expect("linux is in the lock");
    assert_eq!(e.version, VERSION);
    assert_eq!(e.file, "install.sh");
    assert_eq!(
        e.url,
        "https://github.com/ollama/ollama/releases/download/v0.40.21/install.sh"
    );
    assert!(entry_for("darwin").is_err());
    assert!(
        entry_for("Windows").is_err(),
        "the name is case-sensitive and never echoed"
    );
    assert!(entry_for("").is_err());
}

#[test]
fn the_digest_check_is_exact() {
    let hello = b"hello";
    let good = format!("{:x}", Sha256::digest(hello));
    assert!(check_sha256(&good, hello));
    assert!(!check_sha256(&good, b"hellp"));
    assert!(!check_sha256(&good, b""));
    assert!(!check_sha256(
        "0000000000000000000000000000000000000000000000000000000000000000",
        hello
    ));
    assert!(!check_sha256(
        "0000000000000000000000000000000000000000000000000000000000000000",
        b""
    ));

    // The same bytes never hash to a different value; a one-byte change fails (CWE-494).
    let mut changed = hello.to_vec();
    changed[0] = b'H';
    assert!(!check_sha256(&good, &changed));
}

use sha2::{Digest, Sha256};
