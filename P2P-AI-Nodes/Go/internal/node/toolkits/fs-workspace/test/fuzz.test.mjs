// Mutation fuzz tests for the document parsers of the fs-workspace toolkit 1.1.0 (node --test).
//
// Purpose: feed detect() and extractText() (extract.mjs, zip.mjs) thousands of damaged
// documents and check that they fail only in the documented way. Two kinds of damage:
//   - XML-level: the XML parts of good docx, xlsx, pptx, ods, odt and HTML files are mutated
//     (bytes changed, inserted, cut, markup fragments spliced in) and packed again with valid
//     CRCs, so the XML scanner and the format handlers see the damage;
//   - byte-level: the packed archives themselves are mutated, so the ZIP reader sees it.
//
// A third test compares glob.mjs with a reference matcher built from a regular expression (safe
// here: test patterns are short and made by the test) on random patterns and paths.
//
// Invariants checked for every input: detect() never throws; extractText() either returns or
// throws a ToolError with one of the documented codes; returned text has no control
// characters other than tab and newline; part offsets are in order and inside the text; no
// single input takes more than a second.
//
// The generator is a fixed-seed xorshift32, so every run sees the same inputs and a failure
// can be reproduced from the printed iteration. It is test data only, not a secret, so a
// non-cryptographic generator is right here.
//
// SECURITY: evidence for CWE-20, CWE-400, CWE-409, CWE-611, CWE-674 and CWE-150 controls in
// extract.mjs and zip.mjs (robustness against malformed input, NIST SI-10).

import assert from "node:assert/strict";
import { test } from "node:test";
import { crc32, deflateRawSync, deflateSync } from "node:zlib";
import { detect, extractText } from "../extract.mjs";
import { compileGlob } from "../glob.mjs";
import { ToolError } from "../paths.mjs";

const ALLOWED = new Set(["unsupported_format", "encrypted", "invalid_format", "resource_exhausted"]);
const sig = { signal: { aborted: false } };
// FUZZ_SCALE multiplies every iteration count and FUZZ_SEED (an integer) shifts every seed, for long
// manual runs: FUZZ_SCALE=200 FUZZ_SEED=7 node --test test/fuzz.test.mjs. The defaults are the CI run.
const SCALE = Math.max(1, Math.floor(Number(process.env.FUZZ_SCALE) || 1));
const SEED = Math.floor(Number(process.env.FUZZ_SEED) || 0);

/** rng returns a deterministic xorshift32 generator of integers in [0, n). */
function rng(seed) {
  let x = seed >>> 0 || 1;
  return (n) => {
    x ^= x << 13;
    x >>>= 0;
    x ^= x >>> 17;
    x ^= x << 5;
    x >>>= 0;
    return x % n;
  };
}

/** zip packs [name, text] pairs; the first entry is stored, the rest deflated. */
function zip(entries) {
  const locals = [];
  const cens = [];
  let offset = 0;
  entries.forEach(([name, text], i) => {
    const data = Buffer.from(text, "utf8");
    const method = i === 0 ? 0 : 8;
    const comp = method === 0 ? data : deflateRawSync(data);
    const n = Buffer.from(name, "utf8");
    const lh = Buffer.alloc(30);
    lh.writeUInt32LE(0x04034b50, 0);
    lh.writeUInt16LE(20, 4);
    lh.writeUInt16LE(method, 8);
    lh.writeUInt32LE(crc32(data), 14);
    lh.writeUInt32LE(comp.length, 18);
    lh.writeUInt32LE(data.length, 22);
    lh.writeUInt16LE(n.length, 26);
    const ch = Buffer.alloc(46);
    ch.writeUInt32LE(0x02014b50, 0);
    ch.writeUInt16LE(20, 4);
    ch.writeUInt16LE(20, 6);
    ch.writeUInt16LE(method, 10);
    ch.writeUInt32LE(crc32(data), 16);
    ch.writeUInt32LE(comp.length, 20);
    ch.writeUInt32LE(data.length, 24);
    ch.writeUInt16LE(n.length, 28);
    ch.writeUInt32LE(offset, 42);
    locals.push(lh, n, comp);
    cens.push(ch, n);
    offset += 30 + n.length + comp.length;
  });
  const cd = Buffer.concat(cens);
  const eocd = Buffer.alloc(22);
  eocd.writeUInt32LE(0x06054b50, 0);
  eocd.writeUInt16LE(entries.length, 8);
  eocd.writeUInt16LE(entries.length, 10);
  eocd.writeUInt32LE(cd.length, 12);
  eocd.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, cd, eocd]);
}

const W = 'xmlns:w="w"';
const SEEDS = {
  "a.docx": [["[Content_Types].xml", "<Types/>"],
    ["word/document.xml", `<?xml version="1.0"?><w:document ${W}><w:body><w:p><w:r><w:t xml:space="preserve">Hello &amp; </w:t></w:r><w:r><w:tab/><w:t>world &#x263A;</w:t></w:r></w:p><w:p><w:r><w:t>two</w:t><w:br/></w:r></w:p></w:body></w:document>`],
    ["word/footnotes.xml", `<w:footnotes ${W}><w:footnote><w:p><w:r><w:t>note</w:t></w:r></w:p></w:footnote></w:footnotes>`]],
  "a.xlsx": [["[Content_Types].xml", "<Types/>"],
    ["xl/workbook.xml", '<workbook xmlns:r="r"><sheets><sheet name="One" sheetId="1" r:id="rId1"/><sheet name="Two" sheetId="2" r:id="rId2"/></sheets></workbook>'],
    ["xl/_rels/workbook.xml.rels", '<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="/xl/worksheets/sheet2.xml"/></Relationships>'],
    ["xl/worksheets/sheet1.xml", '<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1"><v>4.5</v></c><c r="D1" t="b"><v>1</v></c></row></sheetData></worksheet>'],
    ["xl/worksheets/sheet2.xml", '<worksheet><sheetData><row r="2"><c r="B2" t="inlineStr"><is><t>inline</t></is></c><c r="E2" t="str"><f>A1</f><v>x</v></c></row></sheetData></worksheet>'],
    ["xl/sharedStrings.xml", "<sst><si><t>shared</t><rPh><t>skip</t></rPh></si></sst>"]],
  "a.pptx": [["[Content_Types].xml", "<Types/>"],
    ["ppt/presentation.xml", '<p:presentation xmlns:r="r"><p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst></p:presentation>'],
    ["ppt/_rels/presentation.xml.rels", '<Relationships><Relationship Id="rId2" Target="slides/slide1.xml"/></Relationships>'],
    ["ppt/slides/slide1.xml", "<p:sld><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>slide text</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>"]],
  "a.ods": [["mimetype", "application/vnd.oasis.opendocument.spreadsheet"],
    ["content.xml", '<office:document-content><office:body><office:spreadsheet><table:table table:name="Data"><table:table-row><table:table-cell><text:p>x<text:s text:c="2"/>y</text:p></table:table-cell><table:table-cell table:number-columns-repeated="3"/><table:table-cell><text:p>z</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet></office:body></office:document-content>']],
  "a.odt": [["mimetype", "application/vnd.oasis.opendocument.text"],
    ["content.xml", "<office:document-content><office:body><office:text><text:h>Title</text:h><text:p>a<text:tab/>b<text:line-break/>c</text:p></office:text></office:body></office:document-content>"]],
};
const HTML = '<!doctype html><html><head><style>p{}</style><script>x()</script></head><body><h1>T &amp; t</h1><p>a<br>b</p><table><tr><td>1</td><td>2</td></tr></table><pre>  keep\n  this</pre></body></html>';

/** Fragments spliced into XML: markup that has broken parsers before. */
const SPLICE = ["<", ">", "</", "/>", "&", "&amp;", "&#0;", "&#x1b;", "&#xD800;", "&#99999999;", "&bogus;", "<!DOCTYPE x>",
  '<!ENTITY a "b">', "<![CDATA[x]]>", "<?pi x?>", "<!-- c -->", '"', "'", "=", " r:id=\"rId9\"", ' table:number-columns-repeated="99999999"',
  ' text:c="99999999"', ' r="ZZZZZZZ1"', "<w:t>", "</w:t>", "<a:t>", "<t>", "<v>", "</v>", "\u0000", "﻿", "\ud800", "\u001b[31m"];

/** mutateText damages a string in 1 to 4 places. */
function mutateText(s, r) {
  let out = s;
  for (let k = 1 + r(4); k > 0; k--) {
    const at = r(out.length + 1);
    switch (r(5)) {
      case 0: out = out.slice(0, at) + SPLICE[r(SPLICE.length)] + out.slice(at); break;
      case 1: out = out.slice(0, at) + out.slice(at + 1 + r(8)); break;
      case 2: out = out.slice(0, at) + String.fromCharCode(r(128)) + out.slice(at + 1); break;
      case 3: out = out.slice(0, at); break;
      default: {
        const from = r(out.length + 1);
        out = out.slice(0, at) + out.slice(from, from + r(40)) + out.slice(at);
      }
    }
  }
  return out;
}

/** mutateBytes damages a buffer in 1 to 8 places. */
function mutateBytes(b, r) {
  let out = Buffer.from(b);
  for (let k = 1 + r(8); k > 0; k--) {
    const at = r(out.length);
    switch (r(4)) {
      case 0: out[at] = r(256); break;
      case 1: out[at] ^= 1 << r(8); break;
      case 2: out = Buffer.concat([out.subarray(0, at), Buffer.from([r(256), r(256)]), out.subarray(at)]); break;
      default: out = out.subarray(0, Math.max(1, at)); break;
    }
  }
  return out;
}

/** check runs one input through detect and extractText and asserts the invariants. */
function check(buf, name, label) {
  const t0 = Date.now();
  let det;
  assert.doesNotThrow(() => { det = detect(buf, name, buf); }, `${label}: detect threw`);
  try {
    const r = extractText(buf, det, sig);
    assert.equal(typeof r.text, "string", label);
    assert.ok(!/[\u0000-\u0008\u000b-\u001f\u007f-\u009f]/.test(r.text), `${label}: control character in text`);
    let last = 0;
    for (const p of r.parts) {
      assert.ok(p.offset >= last && p.offset <= r.text.length, `${label}: part offset ${p.offset}`);
      assert.ok(!/[\u0000-\u001f]/.test(p.label) && Array.from(p.label).length <= 64, `${label}: label`);
      last = p.offset;
    }
  } catch (e) {
    if (e instanceof assert.AssertionError) throw e;
    assert.ok(e instanceof ToolError && ALLOWED.has(e.code), `${label}: unexpected ${e && e.constructor && e.constructor.name} ${e && (e.code || e.message)}`);
  }
  assert.ok(Date.now() - t0 < 1000, `${label}: took ${Date.now() - t0} ms`);
}

test("fuzz: the seeds themselves extract", () => {
  for (const [name, entries] of Object.entries(SEEDS)) {
    const buf = zip(entries);
    const r = extractText(buf, detect(buf, name, buf), sig);
    assert.ok(r.text.length > 0, name);
  }
  const h = Buffer.from(HTML);
  assert.match(extractText(h, detect(h, "a.html", h), sig).text, /T & t/);
});

test("fuzz: XML-level damage fails only with documented codes", () => {
  const r = rng((0x5eed1 + SEED * 7919) >>> 0);
  let i = 0;
  for (const [name, entries] of Object.entries(SEEDS)) {
    for (let n = 0; n < 1000 * SCALE; n++, i++) {
      // Damage one XML part (never the stored mimetype of OpenDocument, which picks the format).
      const which = 1 + r(entries.length - 1);
      const damaged = entries.map(([p, t], j) => [p, j === which ? mutateText(t, r) : t]);
      check(zip(damaged), name, `xml #${i} ${name} part ${entries[which][0]}`);
    }
  }
  for (let n = 0; n < 1000 * SCALE; n++, i++) {
    const h = Buffer.from(mutateText(HTML, r));
    check(h, "a.html", `html #${i}`);
  }
});

test("fuzz: byte-level damage to the archives fails only with documented codes", () => {
  const r = rng((0xb17e5 + SEED * 7919) >>> 0);
  let i = 0;
  for (const [name, entries] of Object.entries(SEEDS)) {
    const good = zip(entries);
    for (let n = 0; n < 600 * SCALE; n++, i++) check(mutateBytes(good, r), name, `bytes #${i} ${name}`);
  }
});

test("fuzz: damaged PDFs (content text and bytes) fail only with documented codes", () => {
  const r = rng((0x9df5 + SEED * 7919) >>> 0);
  const content = "BT /F1 12 Tf 72 700 Td (Hello \\(fuzz\\) world) Tj [(Ke) -300 (rn)] TJ T* <00410042> Tj ET";
  const pdf = (c, deflate) => Buffer.concat([Buffer.from("%PDF-1.4\n1 0 obj\n<< /Filter /FlateDecode /Length 1 >>\nstream\n"),
    deflate ? deflateSync(Buffer.from(c, "latin1")) : Buffer.from(c, "latin1"), Buffer.from("\nendstream\nendobj\n%%EOF\n")]);
  const good = pdf(content, true);
  assert.match(extractText(good, detect(good, "a.pdf", good), sig).text, /Hello \(fuzz\) world/);
  for (let n = 0; n < 1500 * SCALE; n++) check(pdf(mutateText(content, r), true), "a.pdf", `pdf text #${n}`);
  for (let n = 0; n < 1500 * SCALE; n++) check(mutateBytes(good, r), "a.pdf", `pdf bytes #${n}`);
  for (let n = 0; n < 500 * SCALE; n++) {
    const plain = Buffer.from(mutateText("%PDF-1.4\n1 0 obj\n<< /Length 1 >>\nstream\n" + content + "\nendstream\nendobj\n", r), "latin1");
    check(plain, "a.pdf", `pdf plain #${n}`);
  }
});

/**
 * reference builds the expected matcher of a glob pattern as a regular expression: "*" is
 * any characters within a name, "?" one character, a "**" segment any number of folders, and
 * a pattern without "/" is matched against the last name only.
 */
function reference(pattern) {
  const esc = (c) => c.replace(/[.+^${}()|[\]\\]/g, "\\$&");
  const seg = (s) => Array.from(s).map((c) => (c === "*" ? "[^/]*" : c === "?" ? "[^/]" : esc(c))).join("");
  const segs = pattern.split("/");
  if (segs.length === 1) {
    const re = new RegExp(`^${seg(segs[0])}$`, "u");
    return (rel) => re.test(rel.slice(rel.lastIndexOf("/") + 1));
  }
  const ANY_FOLDERS = "(?:[^/]*/)*";
  let src = "";
  segs.forEach((s, i) => {
    const last = i === segs.length - 1;
    if (s !== "**") src += seg(s) + (last ? "" : "/");
    else if (!last) src += ANY_FOLDERS;
    // A trailing "**" matches anything below, and the folder itself ("a/**" matches "a").
    else if (src === "" || src.endsWith(ANY_FOLDERS)) src += ".*";
    else src = src.slice(0, -1) + "(?:/.*)?";
  });
  const re = new RegExp(`^${src}$`, "u");
  return (rel) => re.test(rel);
}

test("fuzz: glob patterns match like the reference matcher", () => {
  const r = rng((0x610b + SEED * 7919) >>> 0);
  const atoms = ["a", "b", "\u00e9", "*", "?", "**", "/", "/", "ab", "*a", "b?"];
  let compared = 0;
  for (let i = 0; i < 4000; i++) {
    let pat = "";
    for (let k = 1 + r(6); k > 0; k--) pat += atoms[r(atoms.length)];
    let match;
    try {
      match = compileGlob(pat, true);
    } catch (e) {
      assert.ok(e instanceof ToolError && e.code === "invalid_argument", `pattern ${JSON.stringify(pat)}: ${e}`);
      continue;
    }
    const ref = reference(pat);
    for (let j = 0; j < 8; j++) {
      const names = [];
      for (let k = 1 + r(4); k > 0; k--) names.push(["a", "b", "ab", "ba", "aab", "\u00e9", "a\u00e9"][r(7)]);
      const rel = names.join("/");
      assert.equal(match(rel), ref(rel), `pattern ${JSON.stringify(pat)} path ${JSON.stringify(rel)}`);
      compared++;
    }
  }
  assert.ok(compared > 5000, `only ${compared} comparisons`);
});
