//! engine -- which container engine (Docker or Podman) the desktop app runs (container engines W3, 2026-11-21).
//!
//! Purpose: the app runs `compose`, `version` and the NAT check itself, besides `setup.sh`. Those calls must use the
//! engine the setup was made with, so a Podman setup is not started or checked with Docker. `setup.sh` writes the
//! engine it picked to the setup's `.env` as `P2P_CONTAINER_ENGINE=docker|podman`; this module reads it back and
//! falls back to the same setting in the app's environment (docs/features/container-engines.md).
//!
//! Inputs and trust boundaries:
//! * The setup folder's `.env` (written by setup.sh, but a file on disk anyone with the user's rights can edit) and
//!   the process environment: both untrusted text.
//!
//! Outputs: [`Engine`], whose [`Engine::command`] is one of two fixed program names.
//!
//! Security controls: an allow-list of two names; anything else, including a path, extra words or shell text, is
//! ignored and never becomes a program or an argument (CWE-78, CWE-88). Values are never echoed (CWE-117).
//!
//! Dependencies: standard library only.

/// The name of the setting in `.env` and in the environment (the same name setup.sh and the Python tools use).
pub const ENV_NAME: &str = "P2P_CONTAINER_ENGINE";

/// A container engine the app may run.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Engine {
    Docker,
    Podman,
}

impl Engine {
    /// The program to run. SECURITY: a fixed name, never text from a file or the environment (CWE-78).
    pub fn command(self) -> &'static str {
        match self {
            Engine::Docker => "docker",
            Engine::Podman => "podman",
        }
    }

    /// The name people read ("Docker", "Podman").
    pub fn label(self) -> &'static str {
        match self {
            Engine::Docker => "Docker",
            Engine::Podman => "Podman",
        }
    }

    /// The order `auto` tries engines in: Docker first, then Podman (owner's choice E1, 2026-11-21).
    pub const AUTO_ORDER: [Engine; 2] = [Engine::Docker, Engine::Podman];
}

/// Parses one setting value.
///
/// Returns `Some(engine)` for `docker` or `podman` (any case, surrounding spaces allowed), and `None` for `auto`,
/// an empty value or anything else. SECURITY: anything outside the allow-list counts as "not set", so a bad value
/// can only lead to the `auto` order, never to another program (CWE-20, CWE-78).
pub fn parse(value: &str) -> Option<Engine> {
    match value.trim().trim_matches('"').to_ascii_lowercase().as_str() {
        "docker" => Some(Engine::Docker),
        "podman" => Some(Engine::Podman),
        _ => None,
    }
}

/// The engine a setup's `.env` names (`P2P_CONTAINER_ENGINE=`, the last line wins as in Compose), if any.
pub fn from_env_file(env: &str) -> Option<Engine> {
    let prefix = format!("{ENV_NAME}=");
    env.lines()
        .rev()
        .find_map(|l| l.trim().strip_prefix(prefix.as_str()))
        .and_then(parse)
}

/// The engine to use: the setup's `.env` first (it says what the setup was made with), then the app's own
/// environment value. `None` means `auto`: the caller tries [`Engine::AUTO_ORDER`].
pub fn configured(env_file: &str, process_value: Option<&str>) -> Option<Engine> {
    from_env_file(env_file).or_else(|| process_value.and_then(parse))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn allow_list_only() {
        assert_eq!(parse("docker"), Some(Engine::Docker));
        assert_eq!(parse(" Podman "), Some(Engine::Podman));
        assert_eq!(parse("\"podman\""), Some(Engine::Podman));
        for bad in [
            "",
            "auto",
            "/usr/bin/docker",
            "docker --privileged",
            "podman;id",
            "nerdctl",
            "../podman",
            "sh -c id",
        ] {
            assert_eq!(parse(bad), None, "{bad:?} must not pick an engine");
        }
    }

    #[test]
    fn env_file_last_line_wins_and_bad_values_fall_back() {
        assert_eq!(
            from_env_file("A=1\nP2P_CONTAINER_ENGINE=docker\nP2P_CONTAINER_ENGINE=podman\n"),
            Some(Engine::Podman)
        );
        assert_eq!(from_env_file("P2P_CONTAINER_ENGINE=/bin/sh\n"), None);
        assert_eq!(from_env_file("# P2P_CONTAINER_ENGINE=podman\n"), None);
        assert_eq!(from_env_file(""), None);
    }

    #[test]
    fn env_file_before_process_environment() {
        assert_eq!(
            configured("P2P_CONTAINER_ENGINE=podman\n", Some("docker")),
            Some(Engine::Podman)
        );
        assert_eq!(configured("", Some("podman")), Some(Engine::Podman));
        assert_eq!(configured("", Some("auto")), None);
        assert_eq!(configured("", None), None);
    }

    #[test]
    fn fixed_commands() {
        assert_eq!(Engine::Docker.command(), "docker");
        assert_eq!(Engine::Podman.command(), "podman");
        assert_eq!(Engine::AUTO_ORDER[0], Engine::Docker);
    }
}
