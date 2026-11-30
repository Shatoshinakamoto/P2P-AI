//! netblock.rs -- P2P-AI's own Windows Filtering Platform (WFP) block for the Codex offline
//! sandbox account, so `codex-elevated` jobs cannot reach loopback (127.0.0.0/8, ::1) services.
//!
//! Why (found on the PC, 2026-11-30): Codex's setup adds Windows Firewall rules that block the
//! account's loopback TCP/UDP, but Windows Firewall exempts loopback traffic, so a job could still
//! connect to every service listening on 127.0.0.1 (Ollama, the gateway, the runner, desktop
//! apps). Non-loopback traffic is blocked by Codex's rules (checked: "Bad access"). Earlier probes
//! that reported loopback as blocked were wrong: without `SystemRoot` in the job's environment
//! Winsock failed to load (WSAEPROVIDERFAILEDINIT), so nothing could connect at all, and a job
//! could set `SystemRoot` itself. docs/SECURITY-LOG.md, 2026-11-30.
//!
//! What: persistent WFP filters, in our own provider and sublayer (highest sublayer weight),
//! that BLOCK every outbound connect (ALE_AUTH_CONNECT v4/v6) and every inbound accept
//! (ALE_AUTH_RECV_ACCEPT v4/v6) of sockets owned by the account `CodexSandboxOffline`, loopback
//! included. The filters clear the action right (FWPM_FILTER_FLAG_CLEAR_ACTION_RIGHT), so a permit
//! in a lower-weight sublayer, such as the firewall's loopback exemption, cannot override them.
//! The account is offline by design (contract.rs refuses `network: true`), so blocking all of its
//! connects loses nothing.
//!
//! Inputs and trust boundaries: no input from requests. `install` and `remove` need an elevated
//! (administrator) process: `p2p-winbox-codex --setup` starts `--install-netblock` with a UAC
//! prompt; `--uninstall --yes` (run as administrator) removes the filters.
//!
//! Security controls: NIST SC-7 (boundary protection), AC-4 (information flow), AC-6 (the account
//! is matched by SID through an ALE_USER_ID security descriptor, not by process name); one WFP
//! transaction, so a failure leaves the old state (fail closed: the runner's start-up network
//! probe refuses codex-elevated while loopback is reachable).
//!
//! Based on codex-rs/windows-sandbox-rs/src/wfp.rs (github.com/openai/codex, tag rust-v0.172.0,
//! Copyright 2025 OpenAI, Apache-2.0; vendor/codex/LICENSE and NOTICE): the engine, transaction
//! and user-condition code follows it; the provider, sublayer, filter set and keys are ours.
//!
//! Dependencies: windows-sys (Microsoft's raw bindings, already used by the Codex crates).

use std::ffi::OsStr;
use std::mem::zeroed;
use std::os::windows::ffi::OsStrExt;
use std::ptr::{null, null_mut};
use windows_sys::Win32::Foundation::{
    CloseHandle, FWP_E_ALREADY_EXISTS, FWP_E_FILTER_NOT_FOUND, FWP_E_NOT_FOUND,
    FWP_E_PROVIDER_NOT_FOUND, FWP_E_SUBLAYER_NOT_FOUND, HANDLE, HLOCAL, LocalFree,
};
use windows_sys::Win32::NetworkManagement::WindowsFilteringPlatform::{
    FWP_ACTION_BLOCK, FWP_ACTRL_MATCH_FILTER, FWP_BYTE_BLOB, FWP_CONDITION_VALUE0,
    FWP_CONDITION_VALUE0_0, FWP_EMPTY, FWP_MATCH_EQUAL, FWP_SECURITY_DESCRIPTOR_TYPE, FWP_UINT8,
    FWP_VALUE0, FWP_VALUE0_0, FWPM_ACTION0, FWPM_ACTION0_0, FWPM_CONDITION_ALE_USER_ID,
    FWPM_DISPLAY_DATA0, FWPM_FILTER_CONDITION0, FWPM_FILTER_FLAG_CLEAR_ACTION_RIGHT,
    FWPM_FILTER_FLAG_PERSISTENT, FWPM_FILTER0, FWPM_FILTER0_0, FWPM_LAYER_ALE_AUTH_CONNECT_V4,
    FWPM_LAYER_ALE_AUTH_CONNECT_V6, FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V4,
    FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V6, FWPM_PROVIDER_FLAG_PERSISTENT, FWPM_PROVIDER0,
    FWPM_SESSION0, FWPM_SUBLAYER_FLAG_PERSISTENT, FWPM_SUBLAYER0, FwpmEngineClose0,
    FwpmEngineOpen0, FwpmFilterAdd0, FwpmFilterDeleteByKey0, FwpmProviderAdd0,
    FwpmProviderDeleteByKey0, FwpmSubLayerAdd0, FwpmSubLayerDeleteByKey0, FwpmTransactionAbort0,
    FwpmTransactionBegin0, FwpmTransactionCommit0,
};
use windows_sys::Win32::Security::Authorization::{
    BuildExplicitAccessWithNameW, BuildSecurityDescriptorW, EXPLICIT_ACCESS_W, GRANT_ACCESS,
};
use windows_sys::Win32::Security::{
    GetTokenInformation, PSECURITY_DESCRIPTOR, TOKEN_ELEVATION, TOKEN_QUERY, TokenElevation,
};
use windows_sys::Win32::System::Rpc::RPC_C_AUTHN_DEFAULT;
use windows_sys::Win32::System::Threading::{
    GetCurrentProcess, GetExitCodeProcess, INFINITE, OpenProcessToken, WaitForSingleObject,
};
use windows_sys::Win32::UI::Shell::{
    SEE_MASK_NOASYNC, SEE_MASK_NOCLOSEPROCESS, SHELLEXECUTEINFOW, ShellExecuteExW,
};
use windows_sys::Win32::UI::WindowsAndMessaging::SW_HIDE;
use windows_sys::core::GUID;

/// The Codex offline sandbox account (codex-windows-sandbox's OFFLINE_USERNAME); the only
/// account `codex-elevated` jobs run as here (contract.rs refuses `network: true`).
pub const OFFLINE_ACCOUNT: &str = "CodexSandboxOffline";

// SECURITY: stable keys owned by P2P-AI (random, generated 2026-11-30), separate from Codex's
// own WFP namespace so Codex's setup and uninstall never touch these filters and the reverse.
const PROVIDER_KEY: GUID = GUID::from_u128(0x7c535e02_ee5b_406e_bdd2_e638b6bf44ce);
const SUBLAYER_KEY: GUID = GUID::from_u128(0xcb9b487f_0ad3_4520_997a_800f1da44e9d);
const NAME: &str = "P2P-AI Codex sandbox network block";

/// One filter: its stable key, display name and WFP layer. Every filter has one condition:
/// the socket's owner is the offline account.
struct Spec {
    key: GUID,
    name: &'static str,
    layer: GUID,
}

const FILTERS: &[Spec] = &[
    Spec {
        key: GUID::from_u128(0x3bd02761_5c8c_4fe3_98a1_aebd5823c636),
        name: "p2p_codex_offline_block_connect_v4",
        layer: FWPM_LAYER_ALE_AUTH_CONNECT_V4,
    },
    Spec {
        key: GUID::from_u128(0x5dd06b69_1fee_4fac_92b1_6871a5336d12),
        name: "p2p_codex_offline_block_connect_v6",
        layer: FWPM_LAYER_ALE_AUTH_CONNECT_V6,
    },
    Spec {
        key: GUID::from_u128(0x594fcaec_32c5_4617_8d31_b9e3c2eb2a54),
        name: "p2p_codex_offline_block_accept_v4",
        layer: FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V4,
    },
    Spec {
        key: GUID::from_u128(0x3a017c5c_b40a_4d73_a1dd_3fc474ec2acd),
        name: "p2p_codex_offline_block_accept_v6",
        layer: FWPM_LAYER_ALE_AUTH_RECV_ACCEPT_V6,
    },
];

/// True when this process runs elevated (administrator token). Used to refuse `install` and
/// `remove` early with a clear message instead of a WFP access error.
pub fn is_elevated() -> bool {
    // SAFETY: plain Win32 calls on our own process token; the handle is closed below.
    unsafe {
        let mut token: HANDLE = null_mut();
        if OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &mut token) == 0 {
            return false;
        }
        let mut elevation: TOKEN_ELEVATION = zeroed();
        let mut len = 0u32;
        let ok = GetTokenInformation(
            token,
            TokenElevation,
            &mut elevation as *mut _ as *mut _,
            size_of::<TOKEN_ELEVATION>() as u32,
            &mut len,
        );
        CloseHandle(token);
        ok != 0 && elevation.TokenIsElevated != 0
    }
}

/// Installs (or re-installs) the block filters for `OFFLINE_ACCOUNT`. Idempotent: old copies
/// are deleted first, all inside one transaction.
///
/// Errors: not elevated, the account does not exist (run Codex's setup first), or a WFP call
/// failed (the message names the call and its error code, never a path).
pub fn install() -> Result<usize, String> {
    if !is_elevated() {
        return Err(
            "installing the network block needs an administrator (elevated) process".into(),
        );
    }
    let engine = Engine::open(INFINITE)?;
    let mut txn = engine.begin()?;
    ensure_provider(engine.handle)?;
    ensure_sublayer(engine.handle)?;
    // SECURITY: the condition matches the account's SID through a security descriptor
    // (ALE_USER_ID); BuildSecurityDescriptorW fails if the account name does not resolve.
    let user = UserCondition::for_account(OFFLINE_ACCOUNT)?;
    for spec in FILTERS {
        delete_filter(engine.handle, &spec.key)?;
        add_filter(engine.handle, spec, &user)?;
    }
    txn.commit()?;
    Ok(FILTERS.len())
}

/// Starts this same program elevated (UAC prompt) with `--install-netblock` and waits for it.
/// Called by `p2p-winbox-codex --setup` after Codex's own setup.
///
/// Security: the elevated process is our own executable (`current_exe`) with one fixed
/// argument; no request data crosses into it (CWE-250: only the WFP step runs elevated).
pub fn install_elevated() -> Result<(), String> {
    let exe = std::env::current_exe().map_err(|e| format!("cannot find this program: {e}"))?;
    let file: Vec<u16> = exe
        .as_os_str()
        .encode_wide()
        .chain(std::iter::once(0))
        .collect();
    let verb = wide("runas");
    let params = wide("--install-netblock");
    // SAFETY: SHELLEXECUTEINFOW is plain data; every pointer in it outlives the call.
    let mut info: SHELLEXECUTEINFOW = unsafe { zeroed() };
    info.cbSize = size_of::<SHELLEXECUTEINFOW>() as u32;
    info.fMask = SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC;
    info.lpVerb = verb.as_ptr();
    info.lpFile = file.as_ptr();
    info.lpParameters = params.as_ptr();
    info.nShow = SW_HIDE;
    if unsafe { ShellExecuteExW(&mut info) } == 0 || info.hProcess.is_null() {
        return Err("the administrator prompt for the network block was declined or failed".into());
    }
    let mut code = 1u32;
    // SAFETY: hProcess is ours (SEE_MASK_NOCLOSEPROCESS) and closed once.
    unsafe {
        WaitForSingleObject(info.hProcess, INFINITE);
        GetExitCodeProcess(info.hProcess, &mut code);
        CloseHandle(info.hProcess);
    }
    if code == 0 {
        Ok(())
    } else {
        Err(format!("installing the network block failed (exit {code})"))
    }
}

/// Removes the filters, our sublayer and our provider. Missing objects are not an error.
pub fn remove() -> Result<(), String> {
    if !is_elevated() {
        return Err("removing the network block needs an administrator (elevated) process".into());
    }
    let engine = Engine::open(1_000)?;
    let mut txn = engine.begin()?;
    for spec in FILTERS {
        delete_filter(engine.handle, &spec.key)?;
    }
    // SAFETY: valid engine handle inside an open transaction; keys are constants.
    let sub = unsafe { FwpmSubLayerDeleteByKey0(engine.handle, &SUBLAYER_KEY) };
    ok_or(
        sub,
        "FwpmSubLayerDeleteByKey0",
        &[FWP_E_SUBLAYER_NOT_FOUND as u32, FWP_E_NOT_FOUND as u32],
    )?;
    let prov = unsafe { FwpmProviderDeleteByKey0(engine.handle, &PROVIDER_KEY) };
    ok_or(
        prov,
        "FwpmProviderDeleteByKey0",
        &[FWP_E_PROVIDER_NOT_FOUND as u32, FWP_E_NOT_FOUND as u32],
    )?;
    txn.commit()
}

fn wide(s: &str) -> Vec<u16> {
    OsStr::new(s)
        .encode_wide()
        .chain(std::iter::once(0))
        .collect()
}

fn ok_or(result: u32, op: &str, allowed: &[u32]) -> Result<(), String> {
    if result == 0 || allowed.contains(&result) {
        Ok(())
    } else {
        Err(format!("{op} failed: 0x{result:08X}"))
    }
}

/// An open WFP engine session, closed on drop.
struct Engine {
    handle: HANDLE,
}

impl Engine {
    fn open(txn_wait_ms: u32) -> Result<Self, String> {
        let name = wide(NAME);
        // SAFETY: zeroed FWPM_SESSION0 is a valid "all defaults" session; name outlives the call.
        let mut session: FWPM_SESSION0 = unsafe { zeroed() };
        session.displayData = FWPM_DISPLAY_DATA0 {
            name: name.as_ptr() as *mut _,
            description: null_mut(),
        };
        session.txnWaitTimeoutInMSec = txn_wait_ms;
        let mut handle: HANDLE = null_mut();
        let r = unsafe {
            FwpmEngineOpen0(
                null(),
                RPC_C_AUTHN_DEFAULT as u32,
                null(),
                &session,
                &mut handle,
            )
        };
        ok_or(r, "FwpmEngineOpen0", &[])?;
        Ok(Self { handle })
    }

    fn begin(&self) -> Result<Txn<'_>, String> {
        let r = unsafe { FwpmTransactionBegin0(self.handle, 0) };
        ok_or(r, "FwpmTransactionBegin0", &[])?;
        Ok(Txn {
            engine: self,
            committed: false,
        })
    }
}

impl Drop for Engine {
    fn drop(&mut self) {
        // SAFETY: the handle came from FwpmEngineOpen0 and is closed once.
        unsafe { FwpmEngineClose0(self.handle) };
    }
}

/// A WFP transaction; aborted on drop unless committed (no half-installed filter set).
struct Txn<'a> {
    engine: &'a Engine,
    committed: bool,
}

impl Txn<'_> {
    fn commit(&mut self) -> Result<(), String> {
        let r = unsafe { FwpmTransactionCommit0(self.engine.handle) };
        ok_or(r, "FwpmTransactionCommit0", &[])?;
        self.committed = true;
        Ok(())
    }
}

impl Drop for Txn<'_> {
    fn drop(&mut self) {
        if !self.committed {
            // SAFETY: aborting an open transaction on a valid engine handle.
            unsafe { FwpmTransactionAbort0(self.engine.handle) };
        }
    }
}

/// The ALE_USER_ID condition value: a security descriptor granting FWP_ACTRL_MATCH_FILTER to
/// the account, which WFP matches against the socket owner's token.
struct UserCondition {
    sd: PSECURITY_DESCRIPTOR,
    blob: FWP_BYTE_BLOB,
}

impl UserCondition {
    fn for_account(account: &str) -> Result<Self, String> {
        let name = wide(account);
        // SAFETY: EXPLICIT_ACCESS_W is plain data; name outlives BuildSecurityDescriptorW.
        let mut access: EXPLICIT_ACCESS_W = unsafe { zeroed() };
        unsafe {
            BuildExplicitAccessWithNameW(
                &mut access,
                name.as_ptr(),
                FWP_ACTRL_MATCH_FILTER,
                GRANT_ACCESS,
                0,
            )
        };
        let mut sd: PSECURITY_DESCRIPTOR = null_mut();
        let mut len = 0u32;
        let r = unsafe {
            BuildSecurityDescriptorW(
                null(),
                null(),
                1,
                &access,
                0,
                null(),
                null_mut(),
                &mut len,
                &mut sd,
            )
        };
        if r != 0 {
            return Err(format!(
                "the account {account} was not found (0x{r:08X}); run p2p-winbox-codex --setup first"
            ));
        }
        Ok(Self {
            sd,
            blob: FWP_BYTE_BLOB {
                size: len,
                data: sd as *mut u8,
            },
        })
    }
}

impl Drop for UserCondition {
    fn drop(&mut self) {
        if !self.sd.is_null() {
            // SAFETY: BuildSecurityDescriptorW allocated it with LocalAlloc.
            unsafe { LocalFree(self.sd as HLOCAL) };
        }
    }
}

fn empty_blob() -> FWP_BYTE_BLOB {
    FWP_BYTE_BLOB {
        size: 0,
        data: null_mut(),
    }
}

fn ensure_provider(engine: HANDLE) -> Result<(), String> {
    let name = wide(NAME);
    let provider = FWPM_PROVIDER0 {
        providerKey: PROVIDER_KEY,
        displayData: FWPM_DISPLAY_DATA0 {
            name: name.as_ptr() as *mut _,
            description: null_mut(),
        },
        flags: FWPM_PROVIDER_FLAG_PERSISTENT,
        providerData: empty_blob(),
        serviceName: null_mut(),
    };
    let r = unsafe { FwpmProviderAdd0(engine, &provider, null_mut()) };
    ok_or(r, "FwpmProviderAdd0", &[FWP_E_ALREADY_EXISTS as u32])
}

fn ensure_sublayer(engine: HANDLE) -> Result<(), String> {
    let name = wide(NAME);
    let provider_key = PROVIDER_KEY;
    let sublayer = FWPM_SUBLAYER0 {
        subLayerKey: SUBLAYER_KEY,
        displayData: FWPM_DISPLAY_DATA0 {
            name: name.as_ptr() as *mut _,
            description: null_mut(),
        },
        flags: FWPM_SUBLAYER_FLAG_PERSISTENT,
        providerKey: &provider_key as *const _ as *mut _,
        providerData: empty_blob(),
        // SECURITY: the highest sublayer weight, so this sublayer is evaluated first.
        weight: 0xFFFF,
    };
    let r = unsafe { FwpmSubLayerAdd0(engine, &sublayer, null_mut()) };
    ok_or(r, "FwpmSubLayerAdd0", &[FWP_E_ALREADY_EXISTS as u32])
}

fn add_filter(engine: HANDLE, spec: &Spec, user: &UserCondition) -> Result<(), String> {
    let name = wide(spec.name);
    let provider_key = PROVIDER_KEY;
    let mut cond = [FWPM_FILTER_CONDITION0 {
        fieldKey: FWPM_CONDITION_ALE_USER_ID,
        matchType: FWP_MATCH_EQUAL,
        conditionValue: FWP_CONDITION_VALUE0 {
            r#type: FWP_SECURITY_DESCRIPTOR_TYPE,
            Anonymous: FWP_CONDITION_VALUE0_0 {
                sd: &user.blob as *const _ as *mut _,
            },
        },
    }];
    let filter = FWPM_FILTER0 {
        filterKey: spec.key,
        displayData: FWPM_DISPLAY_DATA0 {
            name: name.as_ptr() as *mut _,
            description: null_mut(),
        },
        // SECURITY: persistent (survives reboots) and a hard block that lower-weight sublayers
        // cannot turn into a permit (CLEAR_ACTION_RIGHT).
        flags: FWPM_FILTER_FLAG_PERSISTENT | FWPM_FILTER_FLAG_CLEAR_ACTION_RIGHT,
        providerKey: &provider_key as *const _ as *mut _,
        providerData: empty_blob(),
        layerKey: spec.layer,
        subLayerKey: SUBLAYER_KEY,
        // The highest weight inside the sublayer.
        weight: FWP_VALUE0 {
            r#type: FWP_UINT8,
            Anonymous: FWP_VALUE0_0 { uint8: 15 },
        },
        numFilterConditions: cond.len() as u32,
        filterCondition: cond.as_mut_ptr(),
        action: FWPM_ACTION0 {
            r#type: FWP_ACTION_BLOCK,
            Anonymous: FWPM_ACTION0_0 {
                filterType: GUID::from_u128(0),
            },
        },
        Anonymous: FWPM_FILTER0_0 { rawContext: 0 },
        reserved: null_mut(),
        filterId: 0,
        effectiveWeight: FWP_VALUE0 {
            r#type: FWP_EMPTY,
            Anonymous: unsafe { zeroed() },
        },
    };
    let mut id = 0u64;
    let r = unsafe { FwpmFilterAdd0(engine, &filter, null_mut(), &mut id) };
    ok_or(r, &format!("FwpmFilterAdd0({})", spec.name), &[])
}

fn delete_filter(engine: HANDLE, key: &GUID) -> Result<(), String> {
    let r = unsafe { FwpmFilterDeleteByKey0(engine, key) };
    ok_or(
        r,
        "FwpmFilterDeleteByKey0",
        &[FWP_E_FILTER_NOT_FOUND as u32, FWP_E_NOT_FOUND as u32],
    )
}

#[cfg(test)]
mod tests {
    use super::FILTERS;
    use std::collections::BTreeSet;

    #[test]
    fn filter_keys_and_names_are_unique() {
        let keys: BTreeSet<_> = FILTERS.iter().map(|s| s.key.data1).collect();
        let names: BTreeSet<_> = FILTERS.iter().map(|s| s.name).collect();
        assert_eq!(keys.len(), FILTERS.len());
        assert_eq!(names.len(), FILTERS.len());
    }
}
