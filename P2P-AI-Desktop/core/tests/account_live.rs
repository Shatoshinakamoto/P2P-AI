//! Live test of "Sign in with a P2P-AI account" (src/account.rs) against the real account service, ignored by default
//! (ADR-030 phase A3, desktop).
//!
//! Purpose: proves what the unit tests cannot: the app's native flow (loopback listener, PKCE S256, state, token
//! exchange, refresh with rotation, profile, sessions, password change, the `--accounts-homes` value, sign-out) works
//! with the real `cmd/p2p-accounts`. The test plays the browser: it opens the sign-in page the app built, posts the
//! form with the page's CSRF cookie, and follows the redirect to the app's loopback listener.
//!
//! ```text
//! P2P_LIVE_ACCOUNTS=1 cargo test --test account_live -- --ignored --nocapture
//! ```
//!
//! Needs: Go (the test builds `cmd/p2p-accounts` from ../../P2P-AI-Gateways/Go), or `ACCOUNTS_BIN` pointing at a built
//! binary. Everything runs on 127.0.0.1 with plain HTTP (INSECURE — DEV ONLY), which `home_url` allows only for
//! loopback IP literals. A memory store stands in for the OS keychain.
//! Security: the admin key is random per run, written to a 0600 file in a 0700 temporary folder, and never printed
//! (CWE-532); the folder is removed at the end.

use p2p_desktop_core::account::{self, AccountError, Signed, TokenStore};
use std::cell::RefCell;
use std::net::TcpListener;
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::atomic::AtomicBool;
use std::time::Duration;

/// The OS keychain's stand-in.
#[derive(Default)]
struct Mem(RefCell<Option<String>>);
impl TokenStore for Mem {
    fn load(&self) -> Result<Option<String>, AccountError> {
        Ok(self.0.borrow().clone())
    }
    fn save(&self, v: &str) -> Result<(), AccountError> {
        *self.0.borrow_mut() = Some(v.to_string());
        Ok(())
    }
    fn delete(&self) -> Result<(), AccountError> {
        *self.0.borrow_mut() = None;
        Ok(())
    }
}

struct Svc {
    child: Child,
    work: PathBuf,
}
impl Drop for Svc {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
        let _ = std::fs::remove_dir_all(&self.work);
    }
}

fn free_port() -> u16 {
    TcpListener::bind("127.0.0.1:0")
        .unwrap()
        .local_addr()
        .unwrap()
        .port()
}

fn agent() -> ureq::Agent {
    ureq::Agent::config_builder()
        .http_status_as_error(false)
        .max_redirects(0)
        .proxy(None)
        .timeout_global(Some(Duration::from_secs(10)))
        .build()
        .into()
}

/// Starts the account service; returns it with its URL and admin key.
fn start_service() -> (Svc, String, String) {
    let work = std::env::temp_dir().join(format!("acct-live-{}", account::random_token().unwrap()));
    std::fs::create_dir_all(&work).unwrap();
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&work, std::fs::Permissions::from_mode(0o700)).unwrap();
    }
    let bin = match std::env::var("ACCOUNTS_BIN") {
        Ok(b) => PathBuf::from(b),
        Err(_) => {
            // Windows needs the .exe name: `go build -o` writes exactly the name it is given.
            let out = work.join(format!("p2p-accounts{}", std::env::consts::EXE_SUFFIX));
            let go = PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../P2P-AI-Gateways/Go");
            let st = Command::new("go")
                .args(["build", "-trimpath", "-o"])
                .arg(&out)
                .arg("./cmd/p2p-accounts")
                .current_dir(go)
                .status()
                .expect("go runs");
            assert!(st.success(), "go build cmd/p2p-accounts");
            out
        }
    };
    let key = account::random_token().unwrap();
    let key_file = work.join("admin.key");
    std::fs::write(&key_file, format!("{key}\n")).unwrap();
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&key_file, std::fs::Permissions::from_mode(0o600)).unwrap();
    }
    let port = free_port();
    let url = format!("http://127.0.0.1:{port}");
    // The service's own log, shown if it does not start (it never prints the admin key).
    let log_path = work.join("service.log");
    let log = std::fs::File::create(&log_path).unwrap();
    let mut cmd = Command::new(bin);
    cmd.env_clear()
        .env("ACCOUNTS_LISTEN", format!("127.0.0.1:{port}"))
        .env("ACCOUNTS_ISSUER", &url)
        .env("ACCOUNTS_DATA_DIR", work.join("data"))
        .env("ACCOUNTS_ADMIN_KEY_FILE", &key_file)
        .env("ACCOUNTS_ALLOW_INSECURE_HTTP", "on");
    // On Windows a program started without SystemRoot cannot open sockets (Winsock loads its providers from it),
    // so keep the few system variables Windows programs need; nothing else from the test's environment.
    #[cfg(windows)]
    for k in [
        "SystemRoot",
        "SYSTEMROOT",
        "windir",
        "TEMP",
        "TMP",
        "USERPROFILE",
        "LOCALAPPDATA",
        "APPDATA",
    ] {
        if let Some(v) = std::env::var_os(k) {
            cmd.env(k, v);
        }
    }
    let child = cmd
        .stdout(Stdio::null())
        .stderr(log)
        .spawn()
        .expect("p2p-accounts starts");
    let svc = Svc { child, work };
    // Up to 30 s: on Windows the first start of a freshly built program can wait for the virus scanner.
    for _ in 0..300 {
        if agent()
            .get(&format!("{url}/healthz"))
            .call()
            .map(|r| r.status() == 200)
            .unwrap_or(false)
        {
            return (svc, url, key);
        }
        std::thread::sleep(Duration::from_millis(100));
    }
    let tail = std::fs::read_to_string(&log_path).unwrap_or_default();
    let tail: Vec<&str> = tail.lines().rev().take(40).collect();
    let tail: Vec<&str> = tail.into_iter().rev().collect();
    panic!(
        "the account service did not start; its log:\n{}",
        tail.join("\n")
    );
}

/// Plays the browser for one sign-in: page, form post, redirect to the app's listener.
fn browser(url: &str, home: &str, email: &str, password: &str) {
    let a = agent();
    let mut page = a.get(url).call().unwrap();
    let cookie = page
        .headers()
        .get_all("set-cookie")
        .iter()
        .filter_map(|v| v.to_str().ok())
        .find(|v| v.starts_with("p2pa_csrf="))
        .map(|v| v.split(';').next().unwrap().to_string())
        .expect("csrf cookie");
    let html = page.body_mut().read_to_string().unwrap();
    let csrf = html
        .split("name=\"csrf\" value=\"")
        .nth(1)
        .and_then(|r| r.split('"').next())
        .expect("csrf field")
        .to_string();
    let query = url.split_once('?').unwrap().1;
    let mut form = query.to_string();
    form.push_str(&format!(
        "&csrf={}&email={}&password={}",
        account::enc(&csrf),
        account::enc(email),
        account::enc(password)
    ));
    let res = a
        .post(&format!("{home}/authorize"))
        .header("Cookie", &cookie)
        .header("Content-Type", "application/x-www-form-urlencoded")
        .send(form)
        .unwrap();
    let loc = res
        .headers()
        .get("location")
        .and_then(|v| v.to_str().ok())
        .expect("redirect to the app")
        .to_string();
    assert!(
        loc.starts_with("http://127.0.0.1:") && loc.contains("/callback?"),
        "redirect goes to the loopback listener"
    );
    let mut done = a.get(&loc).call().unwrap();
    assert_eq!(done.status(), 200);
    assert!(done
        .body_mut()
        .read_to_string()
        .unwrap()
        .contains("You are signed in"));
}

fn sign_in(home: &str, email: &str, password: &str) -> Signed {
    let pending = account::start(home).unwrap();
    assert!(
        pending.url.contains("code_challenge_method=S256")
            && pending.url.contains("client_id=p2p-desktop")
    );
    let url = pending.url.clone();
    let (h, e, p) = (home.to_string(), email.to_string(), password.to_string());
    let b = std::thread::spawn(move || browser(&url, &h, &e, &p));
    let cancel = AtomicBool::new(false);
    let signed = pending
        .finish(&cancel, Duration::from_secs(30))
        .expect("sign-in finishes");
    b.join().unwrap();
    signed
}

#[test]
#[ignore]
fn native_sign_in_against_the_real_account_service() {
    if std::env::var("P2P_LIVE_ACCOUNTS").as_deref() != Ok("1") {
        eprintln!("set P2P_LIVE_ACCOUNTS=1 to run");
        return;
    }
    let (_svc, home, admin) = start_service();
    let email = "desktop-live@example.org";
    let mut res = agent()
        .post(&format!("{home}/v1/admin/accounts"))
        .header("Authorization", &format!("Bearer {admin}"))
        .header("Content-Type", "application/json")
        .send(format!("{{\"email\":\"{email}\",\"name\":\"Desk Top\"}}"))
        .unwrap();
    assert_eq!(res.status(), 201, "account created");
    let created: serde_json::Value =
        serde_json::from_str(&res.body_mut().read_to_string().unwrap()).unwrap();
    let otp = created["one_time_password"].as_str().unwrap().to_string();

    let store = Mem::default();
    let mut s = sign_in(&home, email, &otp);
    s.persist(&store).unwrap();
    assert!(
        s.must_change(),
        "one-time password: the home asks for a new one"
    );
    let p = s.profile(&store).unwrap();
    assert_eq!(p.email, email);
    assert!(p.must_change);
    assert_eq!(
        s.token(&store, "gw-desktop-live", Some("chat")),
        Err(AccountError::MustChange)
    );
    eprintln!("PASS sign-in with a one-time password, profile, gateway token refused until the password changes");

    let new_pw = "desktop live passphrase";
    assert!(matches!(
        s.change_password(&store, "wrong one", new_pw),
        Err(AccountError::Refused(_))
    ));
    s.change_password(&store, &otp, new_pw).unwrap();
    assert!(!s.must_change());
    let before = store.load().unwrap();
    let gw = s.token(&store, "gw-desktop-live", Some("chat")).unwrap();
    assert_eq!(gw.matches('.').count(), 2, "a JWS");
    assert_ne!(
        store.load().unwrap(),
        before,
        "the rotated refresh token is stored"
    );
    assert_eq!(
        s.token(&store, "gw-desktop-live", Some("chat")).unwrap(),
        gw,
        "cached"
    );
    eprintln!("PASS password change, gateway token, refresh rotation stored, cache");

    let value = account::gateway_homes_value(&home).unwrap();
    assert!(value.starts_with(&format!("{home}|")) && value.len() == home.len() + 44);
    eprintln!("PASS --accounts-homes value from /v1/keys");

    // A restart: the sign-in comes back from the store.
    let mut again = Signed::restore(&store).unwrap().expect("restored");
    assert_eq!(again.profile(&store).unwrap().id, p.id);
    eprintln!("PASS sign-in restored from the store");

    // A second install of the same account, then end it from the first.
    let mut other = sign_in(&home, email, new_pw);
    let other_store = Mem::default();
    other.persist(&other_store).unwrap();
    let rows = again.sessions(&store).unwrap();
    assert_eq!(rows.len(), 2, "two desktop sessions");
    assert!(rows.iter().all(|r| r.client == "p2p-desktop"));
    let theirs = rows.iter().find(|r| !r.current).unwrap().id.clone();
    again.end_session(&store, &theirs).unwrap();
    assert_eq!(
        other.token(&other_store, "gw-x-1", Some("chat")),
        Err(AccountError::Ended),
        "ended elsewhere = signed out"
    );
    assert!(matches!(
        again.end_session(&store, "../x"),
        Err(AccountError::Input(_))
    ));
    eprintln!(
        "PASS sessions list, ending another session signs that install out, session id allow-list"
    );

    // Stray requests to the listener are ignored; Cancel stops the wait.
    let pending = account::start(&home).unwrap();
    let port: u16 = pending
        .url
        .split("127.0.0.1%3A")
        .nth(1)
        .unwrap()
        .split("%2F")
        .next()
        .unwrap()
        .parse()
        .unwrap();
    let cancel = std::sync::Arc::new(AtomicBool::new(false));
    let c2 = cancel.clone();
    let forger = std::thread::spawn(move || {
        let st = agent()
            .get(&format!(
                "http://127.0.0.1:{port}/callback?code=abcdefghijk&state=forged"
            ))
            .call()
            .unwrap()
            .status();
        c2.store(true, std::sync::atomic::Ordering::SeqCst);
        st
    });
    assert_eq!(
        pending
            .finish(&cancel, Duration::from_secs(20))
            .unwrap_err(),
        AccountError::Cancelled,
        "the forged callback did not sign in"
    );
    assert_eq!(forger.join().unwrap(), 404);
    eprintln!("PASS forged callback ignored, Cancel stops the sign-in");

    // Keep a copy of the newest stored sign-in, so the check below uses the latest refresh token (an older one would
    // fail from reuse detection even without a revoke).
    let latest = Mem::default();
    latest.save(&store.load().unwrap().unwrap()).unwrap();
    again.sign_out(&store).unwrap();
    assert_eq!(store.load().unwrap(), None);
    let mut copy = Signed::restore(&latest).unwrap().unwrap();
    assert_eq!(
        copy.token(&latest, "gw-y-1", Some("chat")),
        Err(AccountError::Ended),
        "the latest token was revoked at the home"
    );
    eprintln!("PASS sign-out revokes at the home and forgets the sign-in");
}
