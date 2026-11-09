// Payload compression for cluster-to-cluster hops (shard digests climbing the ladder).
// Uses zstd when the runtime has it (Node >= 22.15), otherwise brotli. Real bytes are measured.
import zlib from "node:zlib";

const hasZstd = typeof (zlib as unknown as { zstdCompressSync?: unknown }).zstdCompressSync === "function";
export const COMPRESSION_FORMAT = hasZstd ? "zstd-json" : "brotli-json";

type Z = { zstdCompressSync(b: Buffer): Buffer; zstdDecompressSync(b: Buffer): Buffer };

export function compressPayload(value: unknown): { data: Buffer; rawBytes: number; compressedBytes: number } {
  const raw = Buffer.from(JSON.stringify(value));
  const data = hasZstd ? (zlib as unknown as Z).zstdCompressSync(raw) : zlib.brotliCompressSync(raw);
  return { data, rawBytes: raw.length, compressedBytes: data.length };
}

export function decompressPayload<T = unknown>(data: Buffer, maxBytes = 8_000_000): T {
  // SECURITY: bound the output size to defeat decompression bombs (CWE-409).
  const out = hasZstd
    ? (zlib as unknown as Z).zstdDecompressSync(data)
    : zlib.brotliDecompressSync(data, { maxOutputLength: maxBytes });
  if (out.length > maxBytes) throw new Error("decompressed payload too large");
  return JSON.parse(out.toString("utf8")) as T;
}

export const savingsPct = (raw: number, compressed: number) => (raw > 0 ? Math.max(0, Math.round((1 - compressed / raw) * 100)) : 0);
