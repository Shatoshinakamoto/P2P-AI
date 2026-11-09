// zip.mjs - a read-only, bounded ZIP reader for text extraction in the fs-workspace toolkit
// (version 1.1.0, MASTER-TODO section 4, slice H2; guide docs/features/text-extraction-and-search.md).
//
// Purpose: Office Open XML (docx, xlsx, pptx) and OpenDocument (odt, ods, odp) files are ZIP
// archives of XML parts. extract.mjs needs a few named parts of such a file; this module
// finds them through the central directory and decompresses them in memory. It never writes
// anything: unpacking archives into the workspace stays with the Go node's archive commands.
//
// Inputs / trust boundaries: the archive bytes come from a workspace file, so they are
// untrusted (a model or a project member may have written them on purpose).
//
// SECURITY controls:
//   - Structure: one End Of Central Directory record that ends exactly at the end of the
//     file, a single disk, no ZIP64, at most ZIP_LIMITS.maxEntries entries, every record and
//     every entry's data inside the file and before the central directory; the local header
//     of a part must repeat its central-directory name and method (CWE-20, CWE-130).
//   - Ambiguity: duplicate entry names refuse the whole file, so two parts with one name
//     cannot show different content to different readers (CWE-436).
//   - Decompression bombs: only stored and deflated entries; each part and the call's total
//     are capped before and while decompressing (zlib maxOutputLength), a high compression
//     ratio is refused, and the output must have exactly the declared size and CRC-32
//     (CWE-409, CWE-400, CWE-354).
//   - Encrypted entries are reported as "encrypted", never guessed at.
//   - Errors carry fixed codes and messages, never entry names or archive bytes (CWE-209).
//
// Dependencies: Node.js built-ins only (node:zlib: inflateRawSync with maxOutputLength,
// crc32 since Node.js 22.2).

import { crc32, inflateRawSync } from "node:zlib";
import { ToolError } from "./paths.mjs";

/** Limits of one archive read. extract.mjs passes these; tests may pass smaller ones. */
export const ZIP_LIMITS = Object.freeze({
  /** Most entries in the central directory. */
  maxEntries: 10000,
  /** Largest decompressed part. */
  maxEntryBytes: 8 * 1024 * 1024,
  /** Most decompressed bytes per archive (all parts read). */
  maxTotalBytes: 24 * 1024 * 1024,
  /** Highest decompressed-to-compressed ratio accepted for parts over 1 MiB. */
  maxRatio: 200,
});

const SIG_EOCD = 0x06054b50;
const SIG_CEN = 0x02014b50;
const SIG_LOC = 0x04034b50;
const SIG_ZIP64_LOCATOR = 0x07064b50;
const EOCD_SIZE = 22;
const CEN_SIZE = 46;
const LOC_SIZE = 30;
const MAX_COMMENT = 0xffff;
const RATIO_FLOOR = 1024 * 1024;

const invalid = () => new ToolError("invalid_format", "the file is not a valid ZIP-based document");

/**
 * findEocd returns the offset of the End Of Central Directory record. The record must end
 * exactly at the end of the file (its comment length included), so trailing data or a fake
 * record inside a comment is not accepted.
 * @param {Buffer} buf whole archive
 * @returns {number}
 */
function findEocd(buf) {
  const low = Math.max(0, buf.length - EOCD_SIZE - MAX_COMMENT);
  for (let i = buf.length - EOCD_SIZE; i >= low; i--) {
    if (buf.readUInt32LE(i) === SIG_EOCD && i + EOCD_SIZE + buf.readUInt16LE(i + 20) === buf.length) return i;
  }
  throw invalid();
}

/**
 * @typedef {object} ZipEntry
 * @property {string} name entry name (UTF-8 when flagged, else Latin-1)
 * @property {number} flags general purpose bit flags
 * @property {number} method 0 stored, 8 deflated
 * @property {number} crc CRC-32 of the decompressed data
 * @property {number} csize compressed size
 * @property {number} usize decompressed size
 * @property {number} local offset of the local file header
 * @property {Buffer} rawName name bytes, compared with the local header
 */

/**
 * openZip parses the central directory of a ZIP archive held in memory.
 *
 * @param {Buffer} buf the whole archive (the caller caps its size)
 * @param {typeof ZIP_LIMITS} [limits]
 * @returns {{names: string[], has(name: string): boolean, entry(name: string): ZipEntry | undefined,
 *            read(name: string): Buffer | null, encrypted: boolean}}
 *   read returns null for a missing entry and throws for a bad one.
 * @throws {ToolError} invalid_format, unsupported_format
 */
export function openZip(buf, limits = ZIP_LIMITS) {
  if (buf.length < EOCD_SIZE) throw invalid();
  const eocd = findEocd(buf);
  const disk = buf.readUInt16LE(eocd + 4);
  const cdDisk = buf.readUInt16LE(eocd + 6);
  const onDisk = buf.readUInt16LE(eocd + 8);
  const total = buf.readUInt16LE(eocd + 10);
  const cdSize = buf.readUInt32LE(eocd + 12);
  const cdOffset = buf.readUInt32LE(eocd + 16);
  // SECURITY: ZIP64 and multi-disk archives are refused, not half-parsed (CWE-20).
  if (total === 0xffff || cdSize === 0xffffffff || cdOffset === 0xffffffff ||
      (eocd >= 20 && buf.readUInt32LE(eocd - 20) === SIG_ZIP64_LOCATOR)) {
    throw new ToolError("unsupported_format", "ZIP64 archives are not supported");
  }
  if (disk !== 0 || cdDisk !== 0 || onDisk !== total) throw new ToolError("unsupported_format", "multi-part archives are not supported");
  if (total > limits.maxEntries) throw new ToolError("resource_exhausted", "the archive has more entries than this node reads");
  if (cdOffset + cdSize > eocd) throw invalid();

  /** @type {Map<string, ZipEntry>} */
  const entries = new Map();
  let anyEncrypted = false;
  let p = cdOffset;
  for (let i = 0; i < total; i++) {
    if (p + CEN_SIZE > cdOffset + cdSize || buf.readUInt32LE(p) !== SIG_CEN) throw invalid();
    const flags = buf.readUInt16LE(p + 8);
    const method = buf.readUInt16LE(p + 10);
    const crc = buf.readUInt32LE(p + 16);
    const csize = buf.readUInt32LE(p + 20);
    const usize = buf.readUInt32LE(p + 24);
    const nameLen = buf.readUInt16LE(p + 28);
    const extraLen = buf.readUInt16LE(p + 30);
    const commentLen = buf.readUInt16LE(p + 32);
    const local = buf.readUInt32LE(p + 42);
    const end = p + CEN_SIZE + nameLen + extraLen + commentLen;
    if (end > cdOffset + cdSize || nameLen === 0) throw invalid();
    if (csize === 0xffffffff || usize === 0xffffffff || local === 0xffffffff) {
      throw new ToolError("unsupported_format", "ZIP64 archives are not supported");
    }
    if (local + LOC_SIZE > cdOffset) throw invalid();
    const rawName = buf.subarray(p + CEN_SIZE, p + CEN_SIZE + nameLen);
    if (rawName.includes(0)) throw invalid();
    let name;
    if (flags & 0x0800) {
      try {
        name = new TextDecoder("utf-8", { fatal: true }).decode(rawName);
      } catch {
        throw invalid();
      }
    } else {
      name = rawName.toString("latin1");
    }
    // SECURITY: one name, one content (CWE-436).
    if (entries.has(name)) throw new ToolError("invalid_format", "the archive has duplicate entry names");
    if (flags & 0x0001) anyEncrypted = true;
    entries.set(name, { name, flags, method, crc, csize, usize, local, rawName });
    p = end;
  }
  if (p !== cdOffset + cdSize) throw invalid();

  let used = 0;
  return {
    names: [...entries.keys()],
    encrypted: anyEncrypted,
    has: (name) => entries.has(name),
    entry: (name) => entries.get(name),
    /**
     * read decompresses one entry and checks its size and CRC-32.
     * @param {string} name
     * @returns {Buffer | null}
     */
    read(name) {
      const e = entries.get(name);
      if (e === undefined) return null;
      if (e.flags & 0x0001) throw new ToolError("encrypted", "the document is encrypted");
      if (e.method !== 0 && e.method !== 8) throw new ToolError("unsupported_format", "the document uses an unsupported ZIP compression method");
      // SECURITY: the declared size is checked before any work, and the real output is
      // capped at it below, so a lying header cannot make the node inflate more (CWE-409).
      if (e.usize > limits.maxEntryBytes || used + e.usize > limits.maxTotalBytes) {
        throw new ToolError("resource_exhausted", "the document is larger than this node extracts");
      }
      if (e.usize > RATIO_FLOOR && e.usize > limits.maxRatio * e.csize) {
        throw new ToolError("resource_exhausted", "the document is compressed more than this node accepts");
      }
      const lh = e.local;
      if (buf.readUInt32LE(lh) !== SIG_LOC) throw invalid();
      const lNameLen = buf.readUInt16LE(lh + 26);
      const lExtraLen = buf.readUInt16LE(lh + 28);
      if (buf.readUInt16LE(lh + 8) !== e.method || lNameLen !== e.rawName.length) throw invalid();
      const start = lh + LOC_SIZE + lNameLen + lExtraLen;
      // SECURITY: the local header must name the same entry, and the data must lie before the
      // central directory (CWE-130).
      if (start + e.csize > cdOffset || !buf.subarray(lh + LOC_SIZE, lh + LOC_SIZE + lNameLen).equals(e.rawName)) throw invalid();
      const data = buf.subarray(start, start + e.csize);
      let out;
      if (e.method === 0) {
        if (e.csize !== e.usize) throw invalid();
        out = data;
      } else {
        try {
          // maxOutputLength one byte over the declared size: a longer stream throws.
          out = inflateRawSync(data, { maxOutputLength: e.usize + 1 });
        } catch (err) {
          if (err && (err.code === "ERR_BUFFER_TOO_LARGE" || err instanceof RangeError)) {
            throw new ToolError("invalid_format", "a part of the document is longer than its header says");
          }
          throw invalid();
        }
      }
      if (out.length !== e.usize || (crc32(out) >>> 0) !== e.crc) throw invalid();
      used += out.length;
      return out;
    },
  };
}
