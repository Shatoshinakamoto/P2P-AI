//! Identity, signing and signed-envelope verification (NODE-SPEC sections 2, 3, 3.1).
//! SECURITY: Ed25519 via ed25519-dalek (CWE-327); fixed-order fail-closed verification; bounded replay cache.
use ed25519_dalek::{Signature, Signer, SigningKey, Verifier, VerifyingKey};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::collections::{HashSet, VecDeque};
use std::path::Path;
use std::sync::Mutex;

pub const MAX_TTL: i64 = 300;
pub const MAX_SKEW: i64 = 30;

pub struct Identity {
    key: SigningKey,
    pub public: [u8; 32],
    pub peer_id: String,
}

impl Identity {
    pub fn new(seed: &[u8]) -> Result<Self, String> {
        let seed: [u8; 32] = seed
            .try_into()
            .map_err(|_| "identity key must be 32 bytes".to_string())?;
        let key = SigningKey::from_bytes(&seed);
        let public = key.verifying_key().to_bytes();
        let peer_id = hex::encode(Sha256::digest(public))[..40].to_string();
        Ok(Identity {
            key,
            public,
            peer_id,
        })
    }
    pub fn sign(&self, msg: &[u8]) -> Vec<u8> {
        self.key.sign(msg).to_bytes().to_vec()
    }
    /// Loads the identity from `identity_key_file`, or creates a new one there.
    /// SECURITY: every file check (owner-only permissions or DACL, no links, size, content) is in `keyfile`
    /// (NODE-SPEC 2.1; CWE-732, CWE-59, CWE-367).
    pub fn load_or_create(path: &Path) -> Result<Self, String> {
        let mut seed = crate::keyfile::load_or_create_seed(path)?;
        let id = Self::new(&seed);
        crate::keyfile::wipe(&mut seed);
        id
    }
}

pub fn auth_bytes(cn: &[u8], sn: &[u8], gateway_id: &str) -> Vec<u8> {
    [b"P2PNODE-AUTH-V1".as_slice(), cn, sn, gateway_id.as_bytes()].concat()
}

pub fn envelope_bytes(
    gid: &str,
    issued: i64,
    expires: i64,
    nonce: &[u8],
    payload: &[u8],
) -> Vec<u8> {
    let mut o = b"P2PNODE-CMD-V1".to_vec();
    o.extend((gid.len() as u16).to_be_bytes());
    o.extend(gid.as_bytes());
    o.extend(issued.to_be_bytes());
    o.extend(expires.to_be_bytes());
    o.extend((nonce.len() as u16).to_be_bytes());
    o.extend(nonce);
    o.extend(payload);
    o
}

pub fn verify_signature(public: &[u8], msg: &[u8], sig: &[u8]) -> bool {
    let (Ok(p), Ok(sg)) = (<[u8; 32]>::try_from(public), <[u8; 64]>::try_from(sig)) else {
        return false;
    };
    match VerifyingKey::from_bytes(&p) {
        Ok(vk) => vk.verify(msg, &Signature::from_bytes(&sg)).is_ok(),
        Err(_) => false,
    }
}

pub struct EnvelopeVerifier {
    gateway_id: String,
    public: Vec<u8>,
    seen: Mutex<(HashSet<String>, VecDeque<String>)>,
    cache: usize,
}

impl EnvelopeVerifier {
    pub fn new(gateway_id: &str, public: &[u8]) -> Self {
        Self {
            gateway_id: gateway_id.into(),
            public: public.to_vec(),
            seen: Mutex::new((HashSet::new(), VecDeque::new())),
            cache: 4096,
        }
    }

    /// Order: trusted gateway, TTL, not-from-future, not-expired, signature, replay. Err = error code.
    pub fn verify(&self, env: &Value, now: i64) -> Result<Value, &'static str> {
        const BAD: &str = "invalid_argument";
        let gid = env.get("gateway_id").and_then(|x| x.as_str()).ok_or(BAD)?;
        let issued = env
            .get("issued_at_unix")
            .and_then(|x| x.as_i64())
            .ok_or(BAD)?;
        let expires = env
            .get("expires_at_unix")
            .and_then(|x| x.as_i64())
            .ok_or(BAD)?;
        let nonce_hex = env.get("nonce_hex").and_then(|x| x.as_str()).ok_or(BAD)?;
        let nonce = hex::decode(nonce_hex).map_err(|_| BAD)?;
        let sig = hex::decode(
            env.get("signature_hex")
                .and_then(|x| x.as_str())
                .ok_or(BAD)?,
        )
        .map_err(|_| BAD)?;
        let payload = base64_decode(env.get("payload_b64").and_then(|x| x.as_str()).ok_or(BAD)?)
            .map_err(|_| BAD)?;
        if gid != self.gateway_id {
            return Err("untrusted_gateway");
        }
        // SECURITY: the envelope is not authenticated yet, so the difference must not overflow (CWE-190): plain
        // `expires - issued` panics in a debug build and wraps in a release build for issued = i64::MIN. When
        // expires > issued the true difference is below 2^64, so the wrapping u64 difference is exact.
        if expires <= issued || (expires as u64).wrapping_sub(issued as u64) > MAX_TTL as u64 {
            return Err("ttl_too_long");
        }
        if issued > now + MAX_SKEW {
            return Err("from_future");
        }
        if now >= expires {
            return Err("expired");
        }
        if nonce.len() < 8
            || !verify_signature(
                &self.public,
                &envelope_bytes(gid, issued, expires, &nonce, &payload),
                &sig,
            )
        {
            return Err("bad_signature");
        }
        {
            // SECURITY: key the replay cache on the decoded nonce, not the received text. Hex is case-insensitive, so
            // the same signed envelope with "A1B2..." in place of "a1b2..." would otherwise pass again (CWE-294).
            let key = hex::encode(&nonce);
            let mut g = self.seen.lock().unwrap();
            if g.0.contains(&key) {
                return Err("replay");
            }
            g.0.insert(key.clone());
            g.1.push_back(key);
            while g.1.len() > self.cache {
                if let Some(o) = g.1.pop_front() {
                    g.0.remove(&o);
                }
            }
        }
        match serde_json::from_slice::<Value>(&payload) {
            Ok(v) if v.is_object() => Ok(v),
            _ => Err(BAD),
        }
    }
}

/// Decodes standard (padded) base64. The error is the crate's own `DecodeError`, so callers can map it to their
/// fixed, non-revealing message (they all do).
pub fn base64_decode(s: &str) -> Result<Vec<u8>, base64::DecodeError> {
    use base64::{engine::general_purpose::STANDARD, Engine};
    STANDARD.decode(s)
}
pub fn base64_encode(b: &[u8]) -> String {
    use base64::{engine::general_purpose::STANDARD, Engine};
    STANDARD.encode(b)
}
pub fn sha256_hex(b: &[u8]) -> String {
    hex::encode(Sha256::digest(b))
}
