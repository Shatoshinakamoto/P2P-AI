//! gzip+base64 compression with a hard decompression cap (SECURITY: decompression-bomb defence, CWE-409).
use crate::crypto::{base64_decode, base64_encode};
use flate2::{read::GzDecoder, write::GzEncoder, Compression};
use std::io::{Read, Write};

pub fn compress_b64(b: &[u8]) -> String {
    let mut e = GzEncoder::new(Vec::new(), Compression::default());
    e.write_all(b).unwrap();
    base64_encode(&e.finish().unwrap())
}

pub fn decompress_b64(s: &str, limit: usize) -> Result<Vec<u8>, String> {
    let raw = base64_decode(s).map_err(|_| "bad base64".to_string())?;
    let mut out = Vec::new();
    GzDecoder::new(raw.as_slice())
        .take(limit as u64 + 1)
        .read_to_end(&mut out)
        .map_err(|_| "bad gzip".to_string())?;
    if out.len() > limit {
        return Err("decompressed size exceeds limit".into());
    }
    Ok(out)
}
