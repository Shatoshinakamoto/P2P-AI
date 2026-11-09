// pdf.mjs - bounded text extraction from simple PDF files for the fs-workspace toolkit
// (version 1.2.0, MASTER-TODO section 4; guide docs/features/text-extraction-and-search.md).
//
// Purpose: extract_text and search_text read the text of a PDF whose pages are ordinary content
// streams (no encryption), so a model can read a report, a paper or a generated invoice.
//
// What it does: it finds every "stream" in the file, inflates the FlateDecode (or unfiltered)
// ones within hard limits, and reads the text-showing operators (Tj, TJ, ' and ") between BT and ET
// in each content stream, in file order. Strings are read as bytes in Latin-1 (the WinAnsi range of
// the common simple fonts), or as UTF-16BE-looking hex strings.
//
// What it does not do (a PDF with only those has no extractable text and fails with
// unsupported_format): fonts with their own encodings (ToUnicode maps, CID fonts), text inside
// object streams, other filters (LZW, ASCII85, DCT, JBIG2), scanned pages (OCR), layout and page order
// beyond file order.
//
// Inputs / trust boundaries: the file bytes are untrusted. Nothing in the file is executed: no
// JavaScript, actions, forms, embedded files or fonts are read, and no external reference is followed.
//
// SECURITY controls:
//   - Bounded work (CWE-400, CWE-409, CWE-1333): at most MAX_STREAMS streams, each inflated with a
//     zlib maxOutputLength of MAX_STREAM_BYTES, MAX_INFLATED in all; every scan is a single linear pass
//     (indexOf and character loops, no backtracking regular expressions on file content); the operand
//     list and string nesting are capped; extraction stops at the output cap and on cancellation.
//   - Fail closed: a stream that does not inflate, uses another filter or is not text is skipped; a file
//     with no text fails with a fixed code and message that never echo file content (CWE-209).
//   - Output cleaning is done by Out.add (control characters removed, CWE-150).
//
// Dependencies: Node.js built-ins only (node:zlib).

import { inflateSync } from "node:zlib";
import { ToolError } from "./paths.mjs";

/** Largest number of streams looked at. */
export const PDF_MAX_STREAMS = 20000;
/** Largest size one stream may inflate to (bytes). */
export const PDF_MAX_STREAM_BYTES = 4 * 1024 * 1024;
/** Largest total inflated size of all streams (bytes). */
export const PDF_MAX_INFLATED = 32 * 1024 * 1024;
const MAX_OPERANDS = 4096;
const MAX_STRING = 1 << 20;
const MAX_DICT_LOOKBACK = 2048;
// Filters this reader does not decode: the stream is skipped.
const OTHER_FILTERS = ["LZWDecode", "ASCII85Decode", "ASCIIHexDecode", "RunLengthDecode", "DCTDecode", "JPXDecode",
  "JBIG2Decode", "CCITTFaxDecode", "Crypt"];
// Streams that are never page content.
const NOT_CONTENT = ["/ObjStm", "/XRef", "/Image", "/FontFile", "/Length1", "/EmbeddedFile", "/Predictor", "/Metadata"];

/**
 * pdfText appends the text of a PDF to out.
 *
 * @param {Buffer} buf the whole file
 * @param {{add: (s: string) => void, truncated: boolean}} out the extraction output
 * @param {{signal: {aborted: boolean}}} ctx call context (cancellation)
 * @throws {ToolError} unsupported_format when no text was found, cancelled
 */
export function pdfText(buf, out, ctx) {
  let pos = 0;
  let streams = 0;
  let inflated = 0;
  let found = false;
  const STREAM = Buffer.from("stream");
  while (!out.truncated && streams < PDF_MAX_STREAMS) {
    if (ctx.signal.aborted) throw new ToolError("cancelled", "the call was cancelled");
    const at = buf.indexOf(STREAM, pos);
    if (at < 0) break;
    pos = at + STREAM.length;
    // "endstream" contains "stream"; a real stream keyword follows a dictionary end.
    if (at >= 3 && buf.latin1Slice(at - 3, at) === "end") continue;
    let dictEnd = at;
    while (dictEnd > 0 && (buf[dictEnd - 1] === 0x20 || buf[dictEnd - 1] === 0x0a || buf[dictEnd - 1] === 0x0d)) dictEnd--;
    if (buf.latin1Slice(Math.max(0, dictEnd - 2), dictEnd) !== ">>") continue;
    const from = Math.max(0, dictEnd - MAX_DICT_LOOKBACK);
    const dictAll = buf.latin1Slice(from, dictEnd);
    const dict = dictAll.slice(Math.max(0, dictAll.lastIndexOf("obj")));
    let start = pos;
    if (buf[start] === 0x0d) start++;
    if (buf[start] === 0x0a) start++;
    const end = buf.indexOf("endstream", start);
    if (end < 0) break;
    pos = end + 9;
    streams++;
    if (NOT_CONTENT.some((k) => dict.includes(k)) || OTHER_FILTERS.some((k) => dict.includes(k))) continue;
    let data;
    if (dict.includes("/FlateDecode")) {
      if (inflated >= PDF_MAX_INFLATED) break;
      try {
        // SECURITY: output capped by zlib itself, so a bomb cannot allocate more (CWE-409).
        data = inflateSync(buf.subarray(start, end), { maxOutputLength: Math.min(PDF_MAX_STREAM_BYTES, PDF_MAX_INFLATED - inflated) });
      } catch {
        continue; // damaged, too large or trailing bytes: skip this stream
      }
      inflated += data.length;
    } else if (dict.includes("/Filter")) {
      continue;
    } else {
      data = buf.subarray(start, Math.min(end, start + PDF_MAX_STREAM_BYTES));
    }
    if (contentText(data.latin1Slice(0, data.length), out)) found = true;
  }
  if (!found) {
    throw new ToolError("unsupported_format", "the PDF has no text this node can extract (scanned pages, fonts with their own encoding, or text in object streams)");
  }
}

const WS = new Set([0x00, 0x09, 0x0a, 0x0c, 0x0d, 0x20]);
const DELIM = new Set("()<>[]{}/%".split("").map((c) => c.charCodeAt(0)));

/**
 * contentText reads the text operators of one content stream (as a Latin-1 string) and adds
 * the text to out. It returns whether any text was added.
 */
function contentText(s, out) {
  let i = 0;
  let inText = false;
  let any = false;
  let ops = []; // operands since the last operator: strings, numbers
  const emit = (t) => {
    if (t.length === 0) return;
    out.add(t);
    any = true;
  };
  const strings = (spaceGap) => {
    let line = "";
    for (const o of ops) {
      if (typeof o === "string") line += o;
      else if (spaceGap && o < -200) line += " ";
    }
    return line;
  };
  while (i < s.length && !out.truncated) {
    const c = s.charCodeAt(i);
    if (WS.has(c)) {
      i++;
    } else if (c === 0x25) {
      // comment to end of line
      while (i < s.length && s.charCodeAt(i) !== 0x0a && s.charCodeAt(i) !== 0x0d) i++;
    } else if (c === 0x28) {
      const r = literal(s, i);
      i = r.end;
      if (ops.length < MAX_OPERANDS) ops.push(r.text);
    } else if (c === 0x3c && s.charCodeAt(i + 1) !== 0x3c) {
      const close = s.indexOf(">", i + 1);
      const stop = close < 0 ? s.length : Math.min(close, i + 1 + 2 * MAX_STRING);
      if (ops.length < MAX_OPERANDS) ops.push(hexString(s.slice(i + 1, stop)));
      i = close < 0 ? s.length : close + 1;
    } else if (c === 0x3c || c === 0x3e || c === 0x5b || c === 0x5d || c === 0x7b || c === 0x7d || c === 0x29) {
      i += c === 0x3c || c === 0x3e ? (s.charCodeAt(i + 1) === c ? 2 : 1) : 1; // << >> [ ] { } stray )
    } else if (c === 0x2f) {
      i++;
      while (i < s.length && !WS.has(s.charCodeAt(i)) && !DELIM.has(s.charCodeAt(i))) i++;
    } else {
      const from = i;
      while (i < s.length && !WS.has(s.charCodeAt(i)) && !DELIM.has(s.charCodeAt(i))) i++;
      const w = s.slice(from, i);
      if (i === from) {
        i++;
        continue;
      }
      const n = Number(w);
      if (w !== "" && !Number.isNaN(n) && /^[+-]?[0-9.]+$/.test(w.length > 24 ? "x" : w)) {
        if (ops.length < MAX_OPERANDS) ops.push(n);
        continue;
      }
      switch (w) {
        case "BT":
          inText = true;
          break;
        case "ET":
          if (inText) emit("\n");
          inText = false;
          break;
        case "Tj":
        case "TJ":
          if (inText) emit(strings(w === "TJ"));
          break;
        case "'":
        case '"':
          if (inText) {
            emit("\n");
            emit(strings(false));
          }
          break;
        case "Td":
        case "TD":
          // Same line (no vertical move) is a gap, a vertical move is a new line.
          if (inText) emit(ops.length >= 2 && ops[ops.length - 1] === 0 ? " " : "\n");
          break;
        case "T*":
        case "Tm":
          if (inText) emit("\n");
          break;
        default:
      }
      ops = [];
    }
  }
  return any;
}

/** literal reads a (string) at s[i] with its escapes and nested parentheses. */
function literal(s, i) {
  let depth = 0;
  let text = "";
  let n = 0;
  for (; i < s.length && n < MAX_STRING; i++, n++) {
    const ch = s[i];
    if (ch === "\\") {
      const e = s[++i];
      if (e === undefined) break;
      if (e === "n") text += "\n";
      else if (e === "r") text += "\r";
      else if (e === "t") text += "\t";
      else if (e === "b" || e === "f") text += " ";
      else if (e >= "0" && e <= "7") {
        let o = e;
        while (o.length < 3 && s[i + 1] >= "0" && s[i + 1] <= "7") o += s[++i];
        text += String.fromCharCode(parseInt(o, 8) & 0xff);
      } else if (e === "\n" || e === "\r") {
        if (e === "\r" && s[i + 1] === "\n") i++; // line continuation
      } else text += e;
    } else if (ch === "(") {
      if (depth++ > 0) text += ch;
    } else if (ch === ")") {
      if (--depth === 0) return { text, end: i + 1 };
      text += ch;
    } else text += ch;
  }
  return { text, end: Math.min(i, s.length) };
}

/** hexString decodes <48656C6C6F>; 00xx pairs (UTF-16BE of Latin text) keep the low byte. */
function hexString(h) {
  const clean = h.replace(/[^0-9a-fA-F]/g, "");
  let bytes = "";
  for (let k = 0; k + 1 < clean.length; k += 2) bytes += String.fromCharCode(parseInt(clean.slice(k, k + 2), 16));
  if (bytes.length >= 4 && bytes.length % 2 === 0) {
    let utf16 = true;
    for (let k = 0; k < bytes.length; k += 2) if (bytes.charCodeAt(k) !== 0) utf16 = false;
    if (utf16) {
      let low = "";
      for (let k = 1; k < bytes.length; k += 2) low += bytes[k];
      return low;
    }
  }
  return bytes;
}
