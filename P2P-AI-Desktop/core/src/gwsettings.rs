//! gwsettings -- saved gateway settings for one volunteer setup (Gateway settings page, "Save to this setup").
//!
//! Purpose: the Gateway settings page can check proposed values with the gateway's own rules
//! ([`crate::insight::check_settings`]). This module lets the person keep the values that passed: it reads and writes
//! `gateway-settings.env` in the setup folder (`deploy/volunteer`). `compose.yml` loads that file into the gateway
//! container through an optional `env_file` entry, so the values apply the next time the person presses Start.
//!
//! Inputs and trust boundaries:
//!
//! * The (name, value) pairs from the webview: untrusted. Names are allow-listed ([`crate::insight::setting_key_ok`]);
//!   values are one line with no quote, backslash, `#` or `$` (so Compose's env-file parser and its `${}` substitution
//!   cannot read them in a different way than the gateway check did, CWE-20, CWE-74).
//! * `compose.yml` in the setup folder: read to learn which settings Compose already sets for the gateway. Those are
//!   refused here, because Compose's `environment:` entries win over `env_file` and many of them are security settings
//!   (TLS, secrets as files, P2P-only, private-node block). Refusing them means this page can never look like it
//!   turned one off (CWE-693, NIST CM-6). If the gateway block cannot be found the save fails closed.
//! * `gateway-settings.env`: written only by this module, read back as untrusted text with a size cap.
//!
//! Outputs: the saved pairs, and on save the gateway's verdict on the whole merged set. Nothing is written unless the
//! gateway's `/v1/admin/config/validate` accepts the merged set (NIST CM-3: a change is checked before it is made).
//!
//! Security controls: allow-listed names and bounded values (CWE-20), secret-type settings refused through the
//! gateway's own schema (CWE-522: secrets stay as files in `secrets/`), Compose-managed settings refused (CWE-693),
//! atomic write through a new temporary file and rename (CWE-367), owner-only file mode on Unix (CWE-732), errors that
//! never echo a value (CWE-532).
//!
//! Dependencies: only the standard library and this crate's admin client.

use crate::admin::{Admin, AdminError};
use crate::insight::{check_settings, setting_key_ok, Check};
use serde::Serialize;
use std::fs;
use std::io::Write;
use std::path::Path;

/// The file name in the setup folder. `compose.yml` names the same file; `.gitignore` keeps it out of the repository.
pub const FILE: &str = "gateway-settings.env";
/// Largest saved file read back (64 KiB is far above 128 settings of 512 bytes).
const MAX_FILE: u64 = 64 * 1024;
/// Largest `compose.yml` read (it is about 30 KiB today).
const MAX_COMPOSE: u64 = 512 * 1024;
/// At most this many saved settings, the same bound as one check.
const MAX_SAVED: usize = 128;
/// Longest value, the same bound as one check.
const MAX_VALUE: usize = 512;

/// What this setup has saved, and which settings Compose sets itself.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Saved {
    /// (name with `GATEWAY_`, value), sorted by name.
    pub values: Vec<(String, String)>,
    /// Names `compose.yml` sets for the gateway; these cannot be saved here.
    pub managed: Vec<String>,
}

/// The result of a save.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct SaveResult {
    /// True when the file was written.
    pub saved: bool,
    /// The gateway's verdict on the merged set (valid with no note when the set became empty).
    pub check: Check,
    /// The file's contents after the call (unchanged when `saved` is false).
    pub values: Vec<(String, String)>,
}

/// Puts `GATEWAY_` in front of a name when it is missing and makes it upper case.
fn full_name(k: &str) -> String {
    let k = k.trim().to_ascii_uppercase();
    if k.starts_with("GATEWAY_") {
        k
    } else {
        format!("GATEWAY_{k}")
    }
}

/// A value that Compose's env-file parser reads back exactly as written.
/// SECURITY: no control characters (one line, CWE-93), no quotes or backslash (no escape processing), no `#` (no
/// comment cut) and no `$` (no `${}` substitution, CWE-74); no space at either end (Compose trims it).
pub fn value_ok(v: &str) -> bool {
    v.len() <= MAX_VALUE
        && v.trim() == v
        && !v
            .chars()
            .any(|c| c.is_control() || matches!(c, '"' | '\'' | '\\' | '#' | '$' | '`'))
}

/// The names `compose.yml` sets in the gateway service's `environment:` block.
///
/// Reads the block from the line `  gateway:` to the next service (a line with two spaces and a name), and collects
/// every `GATEWAY_X:` or `- GATEWAY_X=` entry in it. Returns `None` when there is no gateway service, so the caller
/// fails closed.
pub fn managed_keys(compose: &str) -> Option<Vec<String>> {
    let mut lines = compose.lines();
    lines.find(|l| l.trim_end() == "  gateway:")?;
    let mut out = Vec::new();
    for l in lines {
        // A new top-level service (or a new top-level key) ends the block.
        let indent = l.len() - l.trim_start().len();
        if !l.trim().is_empty() && !l.trim_start().starts_with('#') && indent <= 2 {
            break;
        }
        let t = l.trim_start().trim_start_matches("- ");
        if let Some(end) = t.find([':', '=']) {
            let k = &t[..end];
            if setting_key_ok(k) && !out.iter().any(|x| x == k) {
                out.push(k.to_string());
            }
        }
    }
    out.sort();
    Some(out)
}

/// Parses `gateway-settings.env`. Blank lines and `#` comments are skipped; every other line is `GATEWAY_X=value`.
/// SECURITY: a line that does not fit is an error that names only its line number, never its text (CWE-532).
pub fn parse_saved(text: &str) -> Result<Vec<(String, String)>, AdminError> {
    let mut out: Vec<(String, String)> = Vec::new();
    for l in text.lines() {
        let t = l.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        let (k, v) = t.split_once('=').ok_or(AdminError::Invalid(
            "gateway-settings.env has a line this app cannot read; fix or delete the file",
        ))?;
        if !setting_key_ok(k) || !value_ok(v) {
            return Err(AdminError::Invalid(
                "gateway-settings.env has a line this app cannot read; fix or delete the file",
            ));
        }
        out.retain(|(x, _)| x != k);
        out.push((k.to_string(), v.to_string()));
    }
    if out.len() > MAX_SAVED {
        return Err(AdminError::Invalid(
            "gateway-settings.env holds more than 128 settings",
        ));
    }
    out.sort();
    Ok(out)
}

/// Writes the file text: a header that says what the file is, then one `NAME=value` line each, sorted.
pub fn render(values: &[(String, String)]) -> String {
    let mut s = String::from(
        "# Gateway settings saved by the P2P-AI desktop app (Gateway settings page).\n\
         # compose.yml loads this file into the gateway; settings compose.yml sets itself always win.\n\
         # Every value here passed the gateway's own check before it was saved. Press Start to apply.\n",
    );
    for (k, v) in values {
        s.push_str(k);
        s.push('=');
        s.push_str(v);
        s.push('\n');
    }
    s
}

/// Applies changes to the saved values: an empty value removes the setting, any other value sets it.
/// SECURITY: refuses bad names, unsafe values and names Compose manages, before anything is sent or written.
pub fn merge(
    saved: &[(String, String)],
    changes: &[(String, String)],
    managed: &[String],
) -> Result<Vec<(String, String)>, AdminError> {
    if changes.is_empty() || changes.len() > MAX_SAVED {
        return Err(AdminError::Invalid("give from 1 to 128 settings to save"));
    }
    let mut out = saved.to_vec();
    for (k, v) in changes {
        let k = full_name(k);
        if !setting_key_ok(&k) {
            return Err(AdminError::Invalid(
                "a setting name is capital letters, digits and _ (for example IP_RATE_RPS)",
            ));
        }
        if managed.contains(&k) {
            return Err(AdminError::Invalid(
                "compose.yml already sets one of these settings, so it cannot be saved here (see Setup)",
            ));
        }
        let v = v.trim();
        if !value_ok(v) {
            return Err(AdminError::Invalid(
                "a saved value is one line without quotes, \\, # or $",
            ));
        }
        out.retain(|(x, _)| *x != k);
        if !v.is_empty() {
            out.push((k, v.to_string()));
        }
    }
    if out.len() > MAX_SAVED {
        return Err(AdminError::Invalid("at most 128 settings can be saved"));
    }
    out.sort();
    Ok(out)
}

/// Reads a file of at most `max` bytes; a missing file reads as `None`.
fn read_capped(p: &Path, max: u64, what: &'static str) -> Result<Option<String>, AdminError> {
    match fs::metadata(p) {
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
        Err(_) => return Err(AdminError::Setup(what)),
        // SECURITY: a size cap before reading, so a huge or odd file cannot exhaust memory (CWE-400).
        Ok(m) if !m.is_file() || m.len() > max => return Err(AdminError::Setup(what)),
        Ok(_) => {}
    }
    fs::read_to_string(p)
        .map(Some)
        .map_err(|_| AdminError::Setup(what))
}

fn managed_in(dir: &Path) -> Result<Vec<String>, AdminError> {
    let text = read_capped(
        &dir.join("compose.yml"),
        MAX_COMPOSE,
        "compose.yml cannot be read",
    )?
    .ok_or(AdminError::Setup(
        "compose.yml is missing from the setup folder",
    ))?;
    // SECURITY: fail closed when the gateway block is not where it should be (CWE-636).
    managed_keys(&text).ok_or(AdminError::Setup(
        "compose.yml has no gateway service; this setup cannot save gateway settings",
    ))
}

/// Reads this setup's saved settings and the Compose-managed names. A missing file means nothing is saved.
pub fn read(dir: &Path) -> Result<Saved, AdminError> {
    let managed = managed_in(dir)?;
    let values = match read_capped(
        &dir.join(FILE),
        MAX_FILE,
        "gateway-settings.env cannot be read",
    )? {
        Some(t) => parse_saved(&t)?,
        None => Vec::new(),
    };
    Ok(Saved { values, managed })
}

/// Writes the file atomically: a new temporary file in the same folder, flushed, then renamed over the old one.
fn write_atomic(dir: &Path, text: &str) -> Result<(), AdminError> {
    let tmp = dir.join(format!(".{FILE}.{}.tmp", std::process::id()));
    let mut o = fs::OpenOptions::new();
    // SECURITY: create_new refuses an existing path, so a planted file or link is never written through (CWE-59).
    o.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        // SECURITY: owner-only, like the rest of the setup folder's written files (CWE-732).
        o.mode(0o600);
    }
    let res = o.open(&tmp).and_then(|mut f| {
        f.write_all(text.as_bytes())?;
        f.sync_all()
    });
    // SECURITY: rename replaces the file in one step, so Compose never reads half a file (CWE-367).
    let res = res.and_then(|_| fs::rename(&tmp, dir.join(FILE)));
    if res.is_err() {
        let _ = fs::remove_file(&tmp);
        return Err(AdminError::Setup(
            "gateway-settings.env could not be written; nothing changed",
        ));
    }
    Ok(())
}

/// Merges `changes` into the saved settings, asks the gateway to check the whole merged set, and writes the file only
/// when the gateway accepts it.
/// SECURITY: secret-type settings are refused by [`check_settings`] through the gateway's schema (CWE-522); the write
/// happens only after a valid verdict (NIST CM-3).
pub fn save(a: &Admin, dir: &Path, changes: &[(String, String)]) -> Result<SaveResult, AdminError> {
    let cur = read(dir)?;
    let merged = merge(&cur.values, changes, &cur.managed)?;
    // Removed settings go to the check as empty values, so the gateway judges the removal too (with overlay the
    // running value would otherwise stand in for it).
    let mut to_check = merged.clone();
    for (k, _) in &cur.values {
        if !merged.iter().any(|(m, _)| m == k) {
            to_check.push((k.clone(), String::new()));
        }
    }
    let check = if to_check.is_empty() {
        Check {
            valid: true,
            key: String::new(),
            error: String::new(),
            note: String::new(),
        }
    } else {
        check_settings(a, &to_check)?
    };
    if !check.valid {
        return Ok(SaveResult {
            saved: false,
            check,
            values: cur.values,
        });
    }
    write_atomic(dir, &render(&merged))?;
    Ok(SaveResult {
        saved: true,
        check,
        values: merged,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    const COMPOSE: &str = "services:\n  ollama:\n    environment:\n      GATEWAY_NOT_OURS: x\n  gateway:\n    image: g\n    env_file:\n      - path: gateway-settings.env\n        required: false\n    environment:\n      GATEWAY_LISTEN: 0.0.0.0:8080\n      # a comment\n      GATEWAY_P2P_ONLY: \"true\"\n\n      GATEWAY_NODE_TRUST: ${GATEWAY_NODE_TRUST:-trusted}\n    command:\n      - GATEWAY_LIST=1\n  p2p-node:\n    environment:\n      GATEWAY_OTHER: y\n";

    fn p(k: &str, v: &str) -> (String, String) {
        (k.to_string(), v.to_string())
    }

    #[test]
    fn managed_keys_reads_only_the_gateway_block() {
        let m = managed_keys(COMPOSE).unwrap();
        assert_eq!(
            m,
            vec![
                "GATEWAY_LIST",
                "GATEWAY_LISTEN",
                "GATEWAY_NODE_TRUST",
                "GATEWAY_P2P_ONLY"
            ]
        );
        assert!(managed_keys("services:\n  web:\n    image: x\n").is_none());
    }

    #[test]
    fn managed_keys_covers_the_real_compose_security_settings() {
        let real = include_str!("../../../deploy/volunteer/compose.yml");
        let m = managed_keys(real).unwrap();
        for k in [
            "GATEWAY_P2P_ONLY",
            "GATEWAY_ALLOW_PRIVATE_NODES",
            "GATEWAY_TLS_CERT",
            "GATEWAY_ADMIN_KEY_FILE",
            "GATEWAY_AGENT_RUNS",
            "GATEWAY_EXEC",
        ] {
            assert!(m.iter().any(|x| x == k), "{k} should be managed");
        }
        // The real compose file loads the saved file into the gateway.
        assert!(real.contains("path: gateway-settings.env"));
    }

    #[test]
    fn values_that_compose_would_read_differently_are_refused() {
        for bad in [
            "a\"b", "a'b", "a\\b", "a#b", "${X}", "a`b", " a", "a ", "a\nb", "a\rb",
        ] {
            assert!(!value_ok(bad), "{bad:?}");
        }
        assert!(value_ok("10"));
        assert!(value_ok("a,b c:1/2"));
        assert!(!value_ok(&"x".repeat(513)));
    }

    #[test]
    fn merge_sets_removes_and_refuses() {
        let managed = vec!["GATEWAY_P2P_ONLY".to_string()];
        let saved = vec![p("GATEWAY_A", "1"), p("GATEWAY_B", "2")];
        let m = merge(
            &saved,
            &[p("b", ""), p("ip_rate_rps", "5"), p("GATEWAY_A", "3")],
            &managed,
        )
        .unwrap();
        assert_eq!(m, vec![p("GATEWAY_A", "3"), p("GATEWAY_IP_RATE_RPS", "5")]);
        assert!(merge(&saved, &[p("P2P_ONLY", "false")], &managed).is_err());
        assert!(merge(&saved, &[p("bad-name", "1")], &managed).is_err());
        assert!(merge(&saved, &[p("A", "${HOME}")], &managed).is_err());
        assert!(merge(&saved, &[], &managed).is_err());
    }

    #[test]
    fn render_and_parse_round_trip() {
        let v = vec![p("GATEWAY_A", "1"), p("GATEWAY_B", "x,y")];
        assert_eq!(parse_saved(&render(&v)).unwrap(), v);
        assert!(parse_saved("GATEWAY_A=\"1\"\n").is_err());
        assert!(parse_saved("not a line\n").is_err());
        assert!(parse_saved("OTHER=1\n").is_err());
        // A repeated name keeps the last value, like Compose.
        assert_eq!(
            parse_saved("GATEWAY_A=1\nGATEWAY_A=2\n").unwrap(),
            vec![p("GATEWAY_A", "2")]
        );
    }

    #[test]
    fn read_and_write_in_a_folder() {
        let dir = std::env::temp_dir().join(format!("gwsettings-test-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        // No compose.yml: fail closed.
        assert!(read(&dir).is_err());
        fs::write(dir.join("compose.yml"), COMPOSE).unwrap();
        let r = read(&dir).unwrap();
        assert!(r.values.is_empty());
        assert!(r.managed.contains(&"GATEWAY_P2P_ONLY".to_string()));
        write_atomic(&dir, &render(&[p("GATEWAY_A", "1")])).unwrap();
        assert_eq!(read(&dir).unwrap().values, vec![p("GATEWAY_A", "1")]);
        // No temporary file is left behind.
        let left: Vec<_> = fs::read_dir(&dir)
            .unwrap()
            .filter_map(|e| e.ok())
            .filter(|e| e.file_name().to_string_lossy().ends_with(".tmp"))
            .collect();
        assert!(left.is_empty());
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = fs::metadata(dir.join(FILE)).unwrap().permissions().mode();
            assert_eq!(mode & 0o777, 0o600);
        }
        fs::remove_dir_all(&dir).unwrap();
    }
}
