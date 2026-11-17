//! setup_info -- what `setup.sh` made for this computer, shown on the Setup page: the addresses, the sign-ins and the
//! keys (Pheonix 2026-11-17: "the web admin password and email and few other things as well should be visible").
//!
//! Purpose: setup writes the settings into `.env` and every secret into `secrets/` (one file each, from the OS
//! CSPRNG). Until now the app showed none of it, so a person who ticked Website had to find
//! `secrets/website_admin_password` in a file browser. [`summary`] lists every item with its plain value (addresses,
//! e-mail, names) or, for a secret, only whether its file exists. [`read_secret`] reads one secret when the person
//! presses Show or Copy.
//!
//! Inputs and trust boundaries: the setup folder was checked by the shell (absolute, has setup.sh and options.json).
//! `.env` is untrusted text: only listed keys are read and each value is cleaned and cut (CWE-20, CWE-117). A secret
//! is named by an id from the fixed list [`SECRETS`], never by a path from the page, so nothing outside
//! `secrets/` can be read (CWE-22, CWE-73). Two secrets are never handed to the page: the gateway's signing key and
//! the website's data key, which no person needs to type anywhere; the page only says they exist and where.
//! Security: secret values cross to the page only on an explicit Show or Copy (CWE-200); a secret file must be a
//! regular file of at most 4 KiB of printable ASCII, else it is refused (CWE-400, CWE-20); errors never contain a
//! value (CWE-209, CWE-532). Nothing is written.
//! Dependencies: serde only (already in the crate).

use serde::Serialize;
use std::collections::BTreeMap;
use std::path::Path;

/// Longest secret file read (setup's are 43 to 64 characters). SECURITY: CWE-400.
const MAX_SECRET: u64 = 4096;
/// Longest `.env` value kept for display.
const MAX_VALUE: usize = 300;

/// A secret setup makes: its id (also its file name in `secrets/`), what it is, and whether the page may show it.
pub struct SecretDef {
    pub id: &'static str,
    pub label: &'static str,
    pub note: &'static str,
    /// False for keys no person needs to see; their value never leaves Rust.
    pub showable: bool,
}

/// Every secret file `setup.sh` writes. SECURITY: the only names [`read_secret`] accepts (CWE-22).
pub const SECRETS: [REDACTED:secret]; 6] = [
    SecretDef {
        id: "website_admin_password",
        label: "Website admin password",
        note: "Sign in to the website with the admin e-mail and this password.",
        showable: true,
    },
    SecretDef {
        id: "admin_key",
        label: "Gateway admin key",
        note: "Full control of your gateway: API keys, nodes and settings. Keep it private.",
        showable: true,
    },
    SecretDef {
        id: "enroll_token",
        label: "Node enrollment token",
        note: "Lets a node join your gateway. Send it to node operators privately, never in a public channel.",
        showable: true,
    },
    SecretDef {
        id: "windows_password",
        label: "Windows VM password",
        note: "The Windows VM's own account (user p2p). Only needed to look inside the VM.",
        showable: true,
    },
    SecretDef {
        id: "signing_key",
        label: "Gateway signing key",
        note: "Signs every command your gateway sends. Never shown; keep the secrets folder backed up.",
        showable: false,
    },
    SecretDef {
        id: "website_data_key",
        label: "Website data key",
        note: "Encrypts the website's stored data. Never shown; without it that data cannot be read, so back it up.",
        showable: false,
    },
];

/// One line of the Setup page's "Sign-ins and keys" panel.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct InfoItem {
    pub label: String,
    /// The value for a plain item; empty for a secret.
    pub value: String,
    pub note: String,
    /// For a secret: its id (for Show and Copy); empty for a plain item.
    pub secret: String,
    /// For a secret: its file exists.
    pub present: bool,
    /// For a secret: the page may show it.
    pub showable: bool,
}

/// What [`summary`] gives the page: the items and the folder secrets live in.
#[derive(Debug, Clone, Serialize, PartialEq, Default)]
pub struct SetupInfo {
    pub items: Vec<InfoItem>,
    /// The `secrets` folder, to back up or open.
    pub secrets_dir: String,
    /// False before the first Set up (no `.env` yet).
    pub set_up: bool,
}

/// Why a secret could not be read. Never contains its value.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum SecretError {
    Unknown,
    NotShown,
    Missing,
    Damaged,
}

impl std::fmt::Display for SecretError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(match self {
            SecretError:[REDACTED:secret] => "no such secret in this setup",
            SecretError:[REDACTED:secret] => "this key is never shown; back up the secrets folder instead",
            SecretError:[REDACTED:secret] => "this setup has no such file yet; run Set up",
            SecretError:[REDACTED:secret] => "the file is not one setup wrote (too large or not plain text)",
        })
    }
}

/// Cleans a `.env` value for display: no control characters, at most [`MAX_VALUE`] characters (CWE-117).
fn clean(v: &str) -> String {
    v.trim()
        .trim_matches('"')
        .chars()
        .filter(|c| !c.is_control())
        .take(MAX_VALUE)
        .collect()
}

/// The last value of each key in a `.env` text, as Compose reads it.
fn pairs(env: &str) -> BTreeMap<&str, &str> {
    let mut m = BTreeMap::new();
    for line in env
        .lines()
        .filter(|l| l.len() <= 4096 && !l.starts_with('#'))
    {
        if let Some((k, v)) = line.split_once('=') {
            m.insert(k.trim(), v.trim());
        }
    }
    m
}

/// Lists what setup made, from `.env` text and which secret files exist (`exists(id)`).
///
/// Plain items appear only when they apply (the website's address only with the website overlay, the node address
/// only on a gateway serving nodes). Secrets appear when their file exists, or when the setup should have made them.
pub fn summary(env: &str, secrets_dir: &str, exists: impl Fn(&str) -> bool) -> SetupInfo {
    let p = pairs(env);
    let get = |k: &str| p.get(k).map(|v| clean(v)).unwrap_or_default();
    let files = get("COMPOSE_FILE");
    let has = |f: &str| files.split([':', ';']).any(|x| x.trim() == f);
    let profiles = get("COMPOSE_PROFILES");
    let gateway = profiles.split(',').any(|x| x.trim() == "gateway");
    let website = has("compose.website.yml");
    let windows = has("compose.windows.yml");
    let mut items = Vec::new();
    let mut plain = |label: &str, value: String, note: &str| {
        if !value.is_empty() {
            items.push(InfoItem {
                label: label.into(),
                value,
                note: note.into(),
                secret: [REDACTED:secret],
                present: false,
                showable: false,
            });
        }
    };
    if website {
        plain(
            "Website",
            "http://localhost:3000".into(),
            "This computer only.",
        );
        plain(
            "Website admin e-mail",
            get("WEBSITE_ADMIN_EMAIL"),
            "The website's first admin account.",
        );
    }
    if gateway {
        plain(
            "Gateway API",
            "https://127.0.0.1:8080".into(),
            "HTTPS, this computer only. Its CA certificate is tls/ca/ca.pem in the setup folder.",
        );
        plain(
            "Gateway id",
            get("P2P_GATEWAY_ID"),
            "Node operators need it to join.",
        );
        let host = get("P2P_PUBLIC_HOST");
        if !host.is_empty() {
            plain(
                "Address for nodes",
                format!("https://{host}:8090"),
                "Where other computers' nodes connect (TLS; new nodes need your approval).",
            );
        }
    } else {
        plain(
            "Gateway this node joins",
            get("P2P_GATEWAY_NODE_URL"),
            "Set from the join file.",
        );
        plain("Gateway id", get("P2P_GATEWAY_ID"), "");
    }
    if get("P2P_NODE_SCALE") != "0" {
        plain("Node name", get("P2P_NODE_NAME"), "");
        plain("Models served", get("P2P_NODE_MODELS"), "");
    }
    if windows {
        plain(
            "Windows VM user",
            "p2p".into(),
            "With the Windows VM password below.",
        );
    }
    for s in &SECRETS {
        let expected = match s.id {
            "website_admin_password" | "website_data_key" => website,
            "windows_password" => windows,
            "admin_key" | "signing_key" | "enroll_token" => gateway,
            _ => false,
        };
        let present = exists(s.id);
        if expected || present {
            items.push(InfoItem {
                label: s.label.into(),
                value: String::new(),
                note: s.note.into(),
                secret: [REDACTED:secret],
                present,
                showable: s.showable,
            });
        }
    }
    SetupInfo {
        items,
        secrets_dir: [REDACTED:secret],
        set_up: !p.is_empty(),
    }
}

/// Reads one secret of the setup folder `dir` for Show or Copy.
///
/// `id` must be one of [`SECRETS`] with `showable` set; the file must be a regular file (not a link) of at most
/// [`MAX_SECRET`] bytes of printable ASCII. Returns the value without its line end.
/// Security: the path is built only from a fixed name (CWE-22, CWE-73); symbolic links are refused so the folder
/// cannot point elsewhere (CWE-59); errors never contain the value (CWE-209).
pub fn read_secret(dir: &Path, id: &str) -> Result<String, SecretError> {
    let def = SECRETS
        .iter()
        .find(|s| s.id == id)
        .ok_or(SecretError:[REDACTED:secret];
    if !def.showable {
        return Err(SecretError:[REDACTED:secret];
    }
    let path = dir.join("secrets").join(def.id);
    let meta = std::fs::symlink_metadata(&path).map_err(|_| SecretError:[REDACTED:secret];
    if !meta.file_type().is_file() || meta.len() > MAX_SECRET {
        return Err(SecretError:[REDACTED:secret];
    }
    let raw = std::fs::read(&path).map_err(|_| SecretError:[REDACTED:secret];
    let text = String::from_utf8(raw).map_err(|_| SecretError:[REDACTED:secret];
    let v = text.trim_end_matches(['\r', '\n']);
    if v.is_empty() || !v.chars().all(|c| c.is_ascii_graphic()) {
        return Err(SecretError:[REDACTED:secret];
    }
    Ok(v.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    const ENV: &str = "COMPOSE_FILE=compose.yml:compose.website.yml:compose.windows.yml\nCOMPOSE_PROFILES=gateway,probe\n\
        P2P_NODE_SCALE=1\nP2P_NODE_NAME=alice-pc\nP2P_GATEWAY_ID=home-gw\nP2P_PUBLIC_HOST=gw.example.org\n\
        P2P_NODE_MODELS=qwen2.5:7b\nWEBSITE_ADMIN_EMAIL=[REDACTED:email]\x1b[2J\n";

    #[test]
    fn summary_lists_what_applies_and_never_a_secret_value() {
        let i = summary(ENV, "D:\\s\\secrets", |id| id != "windows_password");
        let get = |l: &str| i.items.iter().find(|x| x.label == l).cloned();
        assert_eq!(get("Website").unwrap().value, "http://localhost:3000");
        // SECURITY: control characters from .env are dropped (CWE-117).
        assert_eq!(
            get("Website admin e-mail").unwrap().value,
            "[REDACTED:email][2J"
        );
        assert_eq!(
            get("Address for nodes").unwrap().value,
            "https://gw.example.org:8090"
        );
        assert_eq!(get("Windows VM user").unwrap().value, "p2p");
        let pw = get("Website admin password").unwrap();
        assert!(pw.present && pw.showable && pw.value.is_empty());
        let win = get("Windows VM password").unwrap();
        assert!(!win.present, "expected but not made yet");
        assert!(!get("Gateway signing key").unwrap().showable);
        assert!(i
            .items
            .iter()
            .all(|x| x.secret.is_empty() || x.value.is_empty()));
        assert!(i.set_up);

        // A node joining someone else's gateway: no gateway secrets, no website.
        let n = summary(
            "COMPOSE_FILE=compose.yml:compose.remote-gateway.yml\nCOMPOSE_PROFILES=probe\nP2P_NODE_SCALE=1\n\
             P2P_GATEWAY_NODE_URL=https://gw.example.org:8090\nP2P_GATEWAY_ID=gw\n",
            "",
            |_| false,
        );
        assert!(n.items.iter().all(|x| x.secret.is_empty()));
        assert!(n.items.iter().any(|x| x.label == "Gateway this node joins"));
        assert!(!summary("", "", |_| false).set_up);
    }

    #[test]
    fn read_secret_takes_only_listed_names_and_plain_files() {
        let d = std::env::temp_dir().join(format!("p2p-setupinfo-{}", std::process::id()));
        let s = d.join("secrets");
        std::fs::create_dir_all(&s).unwrap();
        std::fs::write(s.join("website_admin_password"), "Abc_def-123\n").unwrap();
        std::fs::write(s.join("signing_key"), "never").unwrap();
        std::fs::write(s.join("admin_key"), "bad\u{1b}value").unwrap();
        std::fs::write(s.join("enroll_token"), "x".repeat(5000)).unwrap();
        assert_eq!(
            read_secret(&d, "website_admin_password").unwrap(),
            "Abc_def-123"
        );
        // SECURITY: no path, no other file, no hidden key, no damaged file (CWE-22, CWE-200, CWE-400).
        for bad in [
            "../secrets/admin_key",
            "secrets/admin_key",
            "",
            "tls.key",
            "ca.key",
        ] {
            assert_eq!(read_secret(&d, bad), Err(SecretError:[REDACTED:secret], "{bad}");
        }
        assert_eq!(read_secret(&d, "signing_key"), Err(SecretError:[REDACTED:secret];
        assert_eq!(
            read_secret(&d, "website_data_key"),
            Err(SecretError:[REDACTED:secret]
        );
        assert_eq!(read_secret(&d, "admin_key"), Err(SecretError:[REDACTED:secret];
        assert_eq!(read_secret(&d, "enroll_token"), Err(SecretError:[REDACTED:secret];
        assert_eq!(
            read_secret(&d, "windows_password"),
            Err(SecretError:[REDACTED:secret]
        );
        #[cfg(unix)]
        {
            std::fs::write(d.join("outside"), "outside-secret").unwrap();
            std::os::unix::fs::symlink(d.join("outside"), s.join("windows_password")).unwrap();
            assert_eq!(
                read_secret(&d, "windows_password"),
                Err(SecretError:[REDACTED:secret]
            );
        }
        // No error message contains a value.
        for e in [
            SecretError:[REDACTED:secret],
            SecretError:[REDACTED:secret],
            SecretError:[REDACTED:secret],
            SecretError:[REDACTED:secret],
        ] {
            assert!(!e.to_string().contains("Abc"));
        }
        std::fs::remove_dir_all(&d).unwrap();
    }
}
