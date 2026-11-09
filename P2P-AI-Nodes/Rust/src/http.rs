//! HTTP client (ureq/rustls): size-capped responses (CWE-770) and NDJSON streaming.
//! SECURITY: certificate verification is always on for https. The gateway client can add a CA file, a client
//! certificate (mTLS) and a leaf pin (`crate::tls`). Redirects are never followed (CWE-601).
use serde_json::Value;
use std::io::{BufRead, BufReader, Read};
use std::time::Duration;

const MAX_RESPONSE: u64 = 64 << 20;

#[derive(Debug)]
pub enum HttpErr {
    Status(u16),
    Other(String),
}

pub struct Client {
    base: String,
    agent: ureq::Agent,
}

impl Client {
    pub fn new(base: &str, timeout: Duration) -> Self {
        Client {
            base: base.trim_end_matches('/').to_string(),
            agent: ureq::AgentBuilder::new()
                .timeout(timeout)
                .redirects(0)
                .build(),
        }
    }

    /// Gateway client with the `tls{...}` settings. With none set it behaves like `new` (built-in roots).
    /// Errors when a TLS file cannot be read or the pin is malformed (the node then refuses to start).
    pub fn new_gateway(
        base: &str,
        timeout: Duration,
        tls: &crate::tls::TlsSettings,
    ) -> Result<Self, String> {
        if !tls.any() {
            return Ok(Self::new(base, timeout));
        }
        let cfg = crate::tls::client_config(tls)?;
        Ok(Client {
            base: base.trim_end_matches('/').to_string(),
            agent: ureq::AgentBuilder::new()
                .timeout(timeout)
                .redirects(0)
                .tls_config(cfg)
                .build(),
        })
    }

    /// Client whose every DNS answer passes the NODE-SPEC 10.1 address policy (provider Ollama only).
    /// SECURITY: ureq connects only to resolver-returned addresses, so metadata/remote hosts are refused (CWE-918).
    pub fn new_with_policy(base: &str, timeout: Duration, allow_remote: bool) -> Self {
        let scheme = if base.starts_with("https://") {
            "https"
        } else {
            "http"
        };
        Client {
            base: base.trim_end_matches('/').to_string(),
            agent: ureq::AgentBuilder::new()
                .timeout(timeout)
                .redirects(0)
                .resolver(crate::netpolicy::PolicyResolver {
                    scheme,
                    allow_remote,
                })
                .build(),
        }
    }

    /// Like `new_with_policy`, but with no whole-request timeout: a read that waits longer than `idle` fails instead
    /// (model pulls, NODE-SPEC 4.1: a download can take hours, a stalled one must not hold the model lock; CWE-400).
    pub fn new_with_policy_idle(base: &str, idle: Duration, allow_remote: bool) -> Self {
        let scheme = if base.starts_with("https://") {
            "https"
        } else {
            "http"
        };
        Client {
            base: base.trim_end_matches('/').to_string(),
            agent: ureq::AgentBuilder::new()
                .timeout_connect(Duration::from_secs(30))
                .timeout_read(idle)
                .timeout_write(Duration::from_secs(60))
                .redirects(0)
                .resolver(crate::netpolicy::PolicyResolver {
                    scheme,
                    allow_remote,
                })
                .build(),
        }
    }

    fn call(
        &self,
        method: &str,
        path: &str,
        body: Option<&Value>,
        bearer: Option<&str>,
    ) -> Result<ureq::Response, HttpErr> {
        let mut r = self
            .agent
            .request(method, &format!("{}{}", self.base, path));
        if let Some(t) = bearer {
            r = r.set("Authorization", &format!("Bearer {t}"));
        }
        let res = match body {
            Some(b) => r.send_json(b),
            None => r.call(),
        };
        let res = res.map_err(|e| match e {
            ureq::Error::Status(c, _) => HttpErr::Status(c),
            ureq::Error::Transport(t) => HttpErr::Other(t.to_string()),
        })?;
        // SECURITY: with redirects(0) ureq hands back a 3xx as a normal response. Treat it as an error, so a
        // redirect body is never read as a gateway or Ollama answer and the target is never followed (CWE-601).
        if (300..400).contains(&res.status()) {
            return Err(HttpErr::Status(res.status()));
        }
        Ok(res)
    }

    pub fn json(
        &self,
        method: &str,
        path: &str,
        body: Option<&Value>,
        bearer: Option<&str>,
    ) -> Result<Value, HttpErr> {
        let res = self.call(method, path, body, bearer)?;
        let mut buf = Vec::new();
        res.into_reader()
            .take(MAX_RESPONSE + 1)
            .read_to_end(&mut buf)
            .map_err(|e| HttpErr::Other(e.to_string()))?;
        if buf.len() as u64 > MAX_RESPONSE {
            return Err(HttpErr::Other("response too large".into()));
        }
        if buf.iter().all(|c| c.is_ascii_whitespace()) {
            return Ok(Value::Object(Default::default()));
        }
        serde_json::from_slice(&buf).map_err(|e| HttpErr::Other(e.to_string()))
    }

    /// Calls f per NDJSON line until EOF or f returns false.
    pub fn stream(
        &self,
        method: &str,
        path: &str,
        body: Option<&Value>,
        mut f: impl FnMut(Value) -> bool,
    ) -> Result<(), HttpErr> {
        let res = self.call(method, path, body, None)?;
        let mut rd = BufReader::new(res.into_reader());
        let mut line = String::new();
        loop {
            line.clear();
            let n = (&mut rd)
                .take(MAX_RESPONSE)
                .read_line(&mut line)
                .map_err(|e| HttpErr::Other(e.to_string()))?;
            if n == 0 {
                return Ok(());
            }
            let t = line.trim();
            if !t.is_empty() {
                let v: Value =
                    serde_json::from_str(t).map_err(|e| HttpErr::Other(e.to_string()))?;
                if !f(v) {
                    return Ok(());
                }
            }
        }
    }
}
