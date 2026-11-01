// gzip with hard decompression cap (NODE-SPEC section 6). SECURITY: CWE-409 bomb defence via maxOutputLength.
import { createHash } from "node:crypto";
import { gunzipSync, gzipSync } from "node:zlib";

export class CompressionError extends Error {}

export const compressB64 = (data: Buffer): string => gzipSync(data).toString("base64");
export const sha256Hex = (data: Buffer | string): string => createHash("sha256").update(data).digest("hex");

export function decompressB64(b64: string, limit: number): Buffer {
  if (typeof b64 !== "string" || !/^[A-Za-z0-9+/]*={0,2}$/.test(b64) || b64.length % 4 !== 0) throw new CompressionError("bad base64");
  try {
    return gunzipSync(Buffer.from(b64, "base64"), { maxOutputLength: limit });
  } catch (e: any) {
    if (e?.code === "ERR_BUFFER_TOO_LARGE") throw new CompressionError("decompressed size exceeds limit");
    throw new CompressionError("bad gzip");
  }
}
