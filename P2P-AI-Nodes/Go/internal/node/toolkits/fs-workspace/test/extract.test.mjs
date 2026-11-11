// Unit tests for text extraction and search in the fs-workspace toolkit 1.1.0 (node --test):
// the ZIP reader, format detection, the docx, xlsx, pptx, OpenDocument and HTML handlers,
// and the find_files, file_info, extract_text and search_text (include_documents) tools.
// Documents are built here byte by byte, so hostile archives (bombs, lying headers,
// duplicate names, encryption, ZIP64, DTDs) are tested as well as good ones.
//
// SECURITY: these tests are the evidence for the CWE-409, CWE-611, CWE-776, CWE-1333 and
// CWE-400 controls in zip.mjs, extract.mjs and glob.mjs.

import assert from "node:assert/strict";
import { createHash, randomBytes } from "node:crypto";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, test } from "node:test";
import { crc32, deflateRawSync, deflateSync } from "node:zlib";
import { attr, detect, extractText, htmlText, scanXml } from "../extract.mjs";
import { compileGlob } from "../glob.mjs";
import { PDF_MAX_STREAM_BYTES } from "../pdf.mjs";
import { MAX_EXTRACT_RETURN, TOOLS, callTool } from "../tools.mjs";
import { openZip } from "../zip.mjs";

let root;
const limits = { maxFileBytes: 1 << 20, maxWorkspaceBytes: 8 << 20, maxEntries: 200 };
const ctx = (over = {}) => ({ root, limits, readOnly: false, signal: { aborted: false }, ...over });
const call = (name, args, over) => callTool(name, args, ctx(over));
const rejects = (p, code) => assert.rejects(p, (e) => e.code === code, code);
const throwsCode = (fn, code) => assert.throws(fn, (e) => e.code === code, code);
const sig = { signal: { aborted: false } };

/**
 * makeZip builds a ZIP archive. Each entry: {name, data, method (0 or 8, default 8), flags,
 * and overrides crc, usize, csize, localName, method2 (local header method)}.
 */
function makeZip(entries, { comment = "", trailing = Buffer.alloc(0), zip64Locator = false } = {}) {
  const locals = [];
  const cens = [];
  let offset = 0;
  for (const e of entries) {
    const data = Buffer.isBuffer(e.data) ? e.data : Buffer.from(e.data ?? "", "utf8");
    const method = e.method ?? 8;
    const body = method === 8 ? deflateRawSync(data) : data;
    const name = Buffer.from(e.name, "utf8");
    const lname = Buffer.from(e.localName ?? e.name, "utf8");
    const crc = e.crc ?? crc32(data) >>> 0;
    const usize = e.usize ?? data.length;
    const csize = e.csize ?? body.length;
    const flags = e.flags ?? 0x0800;
    const lh = Buffer.alloc(30);
    lh.writeUInt32LE(0x04034b50, 0);
    lh.writeUInt16LE(20, 4);
    lh.writeUInt16LE(flags, 6);
    lh.writeUInt16LE(e.method2 ?? method, 8);
    lh.writeUInt32LE(crc, 14);
    lh.writeUInt32LE(csize, 18);
    lh.writeUInt32LE(usize, 22);
    lh.writeUInt16LE(lname.length, 26);
    locals.push(lh, lname, body);
    const ch = Buffer.alloc(46);
    ch.writeUInt32LE(0x02014b50, 0);
    ch.writeUInt16LE(20, 4);
    ch.writeUInt16LE(20, 6);
    ch.writeUInt16LE(flags, 8);
    ch.writeUInt16LE(method, 10);
    ch.writeUInt32LE(crc, 16);
    ch.writeUInt32LE(csize, 20);
    ch.writeUInt32LE(usize, 24);
    ch.writeUInt16LE(name.length, 28);
    ch.writeUInt32LE(e.local ?? offset, 42);
    cens.push(ch, name);
    offset += 30 + lname.length + body.length;
  }
  const cd = Buffer.concat(cens);
  const parts = [...locals];
  if (zip64Locator) {
    const loc = Buffer.alloc(20);
    loc.writeUInt32LE(0x07064b50, 0);
    parts.push(cd, loc);
  } else {
    parts.push(cd);
  }
  const eocd = Buffer.alloc(22);
  eocd.writeUInt32LE(0x06054b50, 0);
  eocd.writeUInt16LE(entries.length, 8);
  eocd.writeUInt16LE(entries.length, 10);
  eocd.writeUInt32LE(cd.length, 12);
  eocd.writeUInt32LE(offset, 16);
  const c = Buffer.from(comment, "latin1");
  eocd.writeUInt16LE(c.length, 20);
  return Buffer.concat([...parts, eocd, c, trailing]);
}

const W = 'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"';
const docx = (body, extra = []) => makeZip([
  { name: "[Content_Types].xml", data: "<Types/>" },
  { name: "word/document.xml", data: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ${W}><w:body>${body}</w:body></w:document>` },
  ...extra,
]);
const xlsx = (sheets, shared) => makeZip([
  { name: "[Content_Types].xml", data: "<Types/>" },
  { name: "xl/workbook.xml", data: `<workbook xmlns:r="r"><sheets>${sheets.map((s, i) => `<sheet name="${s.name}" sheetId="${i + 1}" r:id="rId${i + 1}"/>`).join("")}</sheets></workbook>` },
  { name: "xl/_rels/workbook.xml.rels", data: `<Relationships>${sheets.map((s, i) => `<Relationship Id="rId${i + 1}" Type="ws" Target="worksheets/${s.file}"/>`).join("")}</Relationships>` },
  ...sheets.map((s) => ({ name: `xl/worksheets/${s.file}`, data: `<worksheet><sheetData>${s.xml}</sheetData></worksheet>` })),
  ...(shared ? [{ name: "xl/sharedStrings.xml", data: `<sst>${shared}</sst>` }] : []),
]);

beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "fsx-"));
  await mkdir(join(root, "docs"));
  await writeFile(join(root, "README.md"), "# Demo\nhello world\n");
});
afterEach(async () => {
  await rm(root, { recursive: true, force: true });
});

test("manifest 1.2.0: eleven tools, the three new ones read-only", () => {
  // Later versions only append (1.3.0: the snapshot tools, test/snapshots.test.mjs).
  assert.deepEqual(TOOLS.slice(0, 11).map((t) => t.name), ["list_files", "stat_file", "read_file", "search_text", "find_files", "file_info",
    "extract_text", "write_file", "make_directory", "move_path", "delete_path"]);
  for (const n of ["find_files", "file_info", "extract_text"]) {
    const t = TOOLS.find((x) => x.name === n);
    assert.equal(t.annotations.readOnlyHint, true, n);
    assert.equal(t.inputSchema.additionalProperties, false, n);
  }
  assert.ok(TOOLS.find((t) => t.name === "search_text").inputSchema.properties.include_documents);
});

test("zip: a good archive reads, stored and deflated", () => {
  const z = openZip(makeZip([{ name: "a.txt", data: "hello" }, { name: "b.bin", data: "stored", method: 0 }]));
  assert.deepEqual(z.names, ["a.txt", "b.bin"]);
  assert.equal(z.read("a.txt").toString(), "hello");
  assert.equal(z.read("b.bin").toString(), "stored");
  assert.equal(z.read("missing"), null);
});

test("zip: hostile archives are refused with fixed codes", () => {
  const ok = [{ name: "a.txt", data: "hello" }];
  // Not a ZIP, EOCD not at the very end, a fake EOCD inside the comment does not help.
  throwsCode(() => openZip(Buffer.from("not a zip at all, just text")), "invalid_format");
  throwsCode(() => openZip(makeZip(ok, { trailing: Buffer.from("junk") })), "invalid_format");
  // ZIP64 and duplicate names.
  throwsCode(() => openZip(makeZip(ok, { zip64Locator: true })), "unsupported_format");
  throwsCode(() => openZip(makeZip([{ name: "a.txt", data: "1" }, { name: "a.txt", data: "2" }])), "invalid_format");
  // Too many entries for the limits.
  throwsCode(() => openZip(makeZip([{ name: "a", data: "" }, { name: "b", data: "" }]), { maxEntries: 1, maxEntryBytes: 1 << 20, maxTotalBytes: 1 << 20, maxRatio: 200 }), "resource_exhausted");
  // Entry-level problems show when the entry is read.
  throwsCode(() => openZip(makeZip([{ name: "a", data: "x", flags: 0x0801 }])).read("a"), "encrypted");
  throwsCode(() => openZip(makeZip([{ name: "a", data: "x", method: 0 }].map((e) => ({ ...e, method2: 12 })))).read("a"), "invalid_format");
  throwsCode(() => openZip(makeZip([{ name: "a", data: "hello", crc: 1 }])).read("a"), "invalid_format");
  throwsCode(() => openZip(makeZip([{ name: "a", data: "hello", localName: "b" }])).read("a"), "invalid_format");
  // A header that claims less than the stream inflates to (a lying bomb) is cut off and refused.
  throwsCode(() => openZip(makeZip([{ name: "a", data: "x".repeat(10000), usize: 100 }])).read("a"), "invalid_format");
  // Declared sizes over the limits, or an extreme ratio, are refused before inflating.
  const lim = { maxEntries: 100, maxEntryBytes: 4096, maxTotalBytes: 6000, maxRatio: 200 };
  throwsCode(() => openZip(makeZip([{ name: "a", data: "x".repeat(5000) }]), lim).read("a"), "resource_exhausted");
  const two = openZip(makeZip([{ name: "a", data: "y".repeat(4000) }, { name: "b", data: "z".repeat(4000) }]), lim);
  assert.equal(two.read("a").length, 4000);
  throwsCode(() => two.read("b"), "resource_exhausted");
  throwsCode(() => openZip(makeZip([{ name: "a", data: Buffer.alloc(3 << 20) }])).read("a"), "resource_exhausted");
  // Unsupported compression method in both headers.
  const m = makeZip([{ name: "a", data: "x", method: 0 }]);
  m.writeUInt16LE(12, 8);
  m.writeUInt16LE(12, m.indexOf(Buffer.from([0x50, 0x4b, 0x01, 0x02])) + 10);
  throwsCode(() => openZip(m).read("a"), "unsupported_format");
  // An entry whose local header offset points past the central directory.
  throwsCode(() => openZip(makeZip([{ name: "a", data: "x", local: 5000 }])), "invalid_format");
  // A multi-disk archive (this disk 1 of a set) is refused, not read as if it were whole.
  const disk = makeZip(ok);
  disk.writeUInt16LE(1, disk.length - 22 + 4);
  throwsCode(() => openZip(disk), "unsupported_format");
  // Stored data that runs into the central directory is refused even when its size and CRC-32
  // are made to fit (here they cover the first 16 bytes of the directory, before its CRC field).
  const over = makeZip([{ name: "a", data: "hello", method: 0 }]);
  const cdAt = over.readUInt32LE(over.length - 22 + 16);
  const crc = crc32(Buffer.concat([Buffer.from("hello"), over.subarray(cdAt, cdAt + 16)])) >>> 0;
  over.writeUInt32LE(crc, cdAt + 16);
  over.writeUInt32LE(21, cdAt + 20);
  over.writeUInt32LE(21, cdAt + 24);
  throwsCode(() => openZip(over).read("a"), "invalid_format");
});

test("detect: content decides, the name only picks among text formats", () => {
  const b = (x) => (Buffer.isBuffer(x) ? x : Buffer.from(x, "latin1"));
  const d = (bytes, name, whole = bytes) => detect(b(bytes), name, b(whole));
  assert.equal(d("%PDF-1.7\n...", "a.pdf").format, "pdf");
  assert.equal(d("%PDF-1.7\n/Encrypt 5 0 R", "a.pdf").encrypted, true);
  assert.equal(d("\x89PNG\r\n\x1a\nxxxx", "a.png").kind, "image");
  assert.equal(d("hello world\n", "notes.txt").format, "text");
  assert.equal(d("# T\n", "a.md").format, "markdown");
  assert.equal(d("<!DOCTYPE html><p>x", "page.txt").format, "html");
  assert.equal(d("MZ is a text that starts like a PE file\n", "a.txt").kind, "text");
  assert.equal(d("abc\0def", "a.txt").kind, "binary");
  assert.equal(d(Buffer.from([0xc3, 0x28, 0x41]), "a.txt").kind, "binary");
  assert.equal(d(Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from("hi", "utf16le")]), "a.txt").encoding, "utf-16le");
  assert.equal(d(Buffer.from([0xef, 0xbb, 0xbf, 0x68]), "a.txt").encoding, "utf-8-bom");
  const ole = Buffer.concat([Buffer.from([0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1]), Buffer.from("EncryptedPackage", "utf16le")]);
  assert.equal(detect(ole, "a.docx", ole).encrypted, true);
  assert.equal(detect(docx("<w:p/>"), "a.docx", docx("<w:p/>")).format, "docx");
  const plain = makeZip([{ name: "x.txt", data: "x" }]);
  assert.equal(detect(plain, "a.docx", plain).format, "zip");
  // Office parts without [Content_Types].xml are a plain archive, not a document.
  const noTypes = makeZip([{ name: "word/document.xml", data: `<w:document ${W}><w:body/></w:document>` }]);
  assert.equal(detect(noTypes, "a.docx", noTypes).format, "zip");
  // "MZ" is an executable only when the header it points to says "PE\0\0".
  const mz = Buffer.alloc(0x48);
  mz.write("MZ", 0, "latin1");
  mz.writeUInt32LE(0x40, 0x3c);
  assert.equal(detect(mz, "a.bin", mz).format, "binary");
  mz.write("PE\0\0", 0x40, "latin1");
  assert.equal(detect(mz, "a.bin", mz).format, "pe");
  assert.equal(detect(plain, "a.zip", null).format, "zip");
});

test("docx: paragraphs, tabs and breaks; tab stops, fallbacks, deleted text and field codes left out", () => {
  const body = '<w:p><w:pPr><w:tabs><w:tab w:val="left" w:pos="720"/></w:tabs></w:pPr><w:r><w:t>Hello</w:t></w:r><w:r><w:tab/><w:t xml:space="preserve"> &amp; world</w:t></w:r></w:p>' +
    '<w:p><w:r><w:t>line</w:t><w:br/><w:t>two &#x263A;</w:t></w:r><w:del><w:r><w:delText>gone</w:delText></w:r></w:del>' +
    '<w:r><w:instrText> PAGE </w:instrText></w:r><w:del><w:r><w:tab/><w:br/></w:r></w:del></w:p>' +
    '<w:p><w:moveFrom><w:r><w:t>moved</w:t></w:r></w:moveFrom><w:moveTo><w:r><w:t>moved</w:t></w:r></w:moveTo></w:p>' +
    '<mc:AlternateContent><mc:Choice><w:p><w:r><w:t>box</w:t></w:r></w:p></mc:Choice><mc:Fallback><w:p><w:r><w:t>box</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent>';
  const buf = docx(body, [{ name: "word/footnotes.xml", data: `<w:footnotes ${W}><w:footnote><w:p><w:r><w:t>a note</w:t></w:r></w:p></w:footnote></w:footnotes>` }]);
  const r = extractText(buf, detect(buf, "a.docx", buf), sig);
  assert.equal(r.text, "Hello\t & world\nline\ntwo ☺\nmoved\nbox\na note\n");
  assert.deepEqual(r.parts, [{ label: "document", offset: 0 }, { label: "footnotes", offset: r.text.indexOf("a note") }]);
});

test("xml: DTDs, unbalanced tags and deep nesting are refused; attributes parse", () => {
  const bad = (body) => {
    const b = makeZip([{ name: "[Content_Types].xml", data: "<Types/>" }, { name: "word/document.xml", data: body }]);
    return () => extractText(b, detect(b, "a.docx", b), sig);
  };
  // A DTD is refused as such (the message names it), before any of it is read.
  assert.throws(bad('<?xml version="1.0"?><!DOCTYPE d [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;">]><d>&b;</d>'),
    (e) => e.code === "invalid_format" && /DTD/.test(e.message));
  assert.throws(bad("<d><!ENTITY x SYSTEM 'file:///etc/passwd'></d>"), (e) => e.code === "invalid_format" && /DTD/.test(e.message));
  throwsCode(bad("<a><b></a></b>"), "invalid_format");
  throwsCode(bad("<a><b>"), "invalid_format");
  throwsCode(bad("<a>" + "<x>".repeat(300) + "</x>".repeat(300) + "</a>"), "invalid_format");
  throwsCode(bad("<a><!-- open comment </a>"), "invalid_format");
  // An unknown entity is left as written, never expanded.
  const b = docx("<w:p><w:r><w:t>&unknown; &lt;ok&gt; &#0; &#xD800;</w:t></w:r></w:p>");
  assert.equal(extractText(b, detect(b, "a.docx", b), sig).text, "&unknown; <ok> � �\n");
  assert.equal(attr('c r="B7" t=\'s\' x:id="q&amp;"', "t"), "s");
  assert.equal(attr('c r="B7" t="s"', "r"), "B7");
  assert.equal(attr('sheet sheetId="1" r:id="rId9"', "id", true), "rId9");
  assert.equal(attr('sheet sheetId="1"', "id", true), undefined);
  const seen = [];
  scanXml("<a><![CDATA[<raw>]]></a>", { open() {}, close() {}, text: (t) => seen.push(t) }, sig);
  assert.deepEqual(seen, ["<raw>"]);
});

test("xlsx: sheets in workbook order, shared and inline strings, gaps kept, formulas and phonetics left out", () => {
  const shared = "<si><t>Name</t></si><si><r><t>Ali</t></r><r><t>ce</t></r><rPh><t>X</t></rPh></si>";
  const buf = xlsx([
    { name: "Second", file: "sheet2.xml", xml: '<row r="1"><c r="A1" t="inlineStr"><is><t>only</t></is></c></row>' },
    { name: "First", file: "sheet1.xml", xml: '<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1"><v>42</v></c></row>' +
      '<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" t="b"><v>1</v></c><c r="C2"><f>SUM(A1)</f><v>7</v></c><c r="D2" t="s"><v>99</v></c></row>' +
      '<row r="3"><c r="ZZZ3"><v>far</v></c></row>' },
  ], shared);
  const r = extractText(buf, detect(buf, "a.xlsx", buf), sig);
  assert.equal(r.text, "only\nName\t\t42\nAlice\tTRUE\t7\n");
  assert.deepEqual(r.parts.map((p) => p.label), ["sheet Second", "sheet First"]);
  assert.equal(r.parts[1].offset, "only\n".length);
});

test("docx: a table row is one line with tab-separated cells", () => {
  const cell = (...ps) => `<w:tc>${ps.map((t) => `<w:p><w:r><w:t>${t}</w:t></w:r></w:p>`).join("")}</w:tc>`;
  const buf = docx(`<w:p><w:r><w:t>before</w:t></w:r></w:p><w:tbl><w:tr>${cell("Region")}${cell("Total", "(EUR)")}</w:tr>` +
    `<w:tr>${cell("North")}<w:tc><w:p/></w:tc>${cell("4200")}</w:tr></w:tbl><w:p><w:r><w:t>after</w:t></w:r></w:p>`);
  assert.equal(extractText(buf, detect(buf, "t.docx", buf), sig).text, "before\nRegion\tTotal (EUR)\nNorth\t\t4200\nafter\n");
});

test("pptx: slides in presentation order", () => {
  const slide = (t) => `<p:sld><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>${t}</a:t></a:r></a:p><a:p><a:r><a:t>more</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`;
  const buf = makeZip([
    { name: "[Content_Types].xml", data: "<Types/>" },
    { name: "ppt/presentation.xml", data: '<p:presentation xmlns:r="r"><p:sldIdLst><p:sldId id="256" r:id="rId3"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst></p:presentation>' },
    { name: "ppt/_rels/presentation.xml.rels", data: '<Relationships><Relationship Id="rId2" Target="slides/slide1.xml"/><Relationship Id="rId3" Target="/ppt/slides/slide2.xml"/></Relationships>' },
    { name: "ppt/slides/slide1.xml", data: slide("one") },
    { name: "ppt/slides/slide2.xml", data: slide("two") },
  ]);
  const r = extractText(buf, detect(buf, "deck.pptx", buf), sig);
  assert.equal(r.text, "two\nmore\none\nmore\n");
  assert.deepEqual(r.parts, [{ label: "slide 1", offset: 0 }, { label: "slide 2", offset: 9 }]);
});

test("OpenDocument: text, spreadsheet with repeated cells, and encrypted files", () => {
  const odf = (type, content, extra = []) => makeZip([{ name: "mimetype", data: type, method: 0 }, { name: "content.xml", data: content }, ...extra]);
  const odt = odf("application/vnd.oasis.opendocument.text",
    '<office:document-content><office:automatic-styles><style:style/></office:automatic-styles><office:body><office:text>\n  ' +
    '<text:tracked-changes><text:changed-region><text:deletion><text:p>gone</text:p></text:deletion></text:changed-region></text:tracked-changes>' +
    '<text:h>Title</text:h>\n  <text:p>a<text:s text:c="3"/>b<text:tab/>c<text:line-break/>d<office:annotation><text:p>a comment</text:p></office:annotation></text:p>' +
    '</office:text></office:body></office:document-content>');
  // Tracked deletions and comments are not text of the document.
  assert.equal(extractText(odt, detect(odt, "a.odt", odt), sig).text, "Title\na   b\tc\nd\n");
  const ods = odf("application/vnd.oasis.opendocument.spreadsheet",
    '<office:document-content><office:body><office:spreadsheet><table:table table:name="Data"><table:table-row><table:table-cell><text:p>x</text:p></table:table-cell>' +
    '<table:table-cell table:number-columns-repeated="2"/><table:table-cell><text:p>y</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16384"/></table:table-row></table:table></office:spreadsheet></office:body></office:document-content>');
  const r = extractText(ods, detect(ods, "a.ods", ods), sig);
  assert.equal(r.text, "x\t\t\ty\n");
  assert.deepEqual(r.parts, [{ label: "sheet Data", offset: 0 }]);
  const enc = odf("application/vnd.oasis.opendocument.text", "<x/>", [{ name: "META-INF/manifest.xml", data: "<manifest:manifest><manifest:file-entry><manifest:encryption-data/></manifest:file-entry></manifest:manifest>" }]);
  const de = detect(enc, "s.odt", enc);
  assert.equal(de.encrypted, true);
  throwsCode(() => extractText(enc, de, sig), "encrypted");
});

test("html: readable text only", () => {
  const t = htmlText('<!DOCTYPE html><html><head><title>Page &amp; title</title><style>p{color:red}</style><script>alert("x")</script></head>' +
    '<body><!-- hidden --><h1>Head</h1><p>One   two\n three</p><table><tr><td>a</td><td>b</td></tr></table><pre>  keep\n  this</pre>x &lt; y &copy; &#65;</body></html>');
  assert.equal(t, "Page & title\n\nHead\n\nOne two three\n\na\tb\n\n  keep\n  this\nx < y © A\n");
  assert.ok(!t.includes("alert") && !t.includes("color") && !t.includes("hidden"));
});

test("extract_text tool: paging, hash, parts and explicit errors", async () => {
  const buf = docx("<w:p><w:r><w:t>alpha beta gamma</w:t></w:r></w:p><w:p><w:r><w:t>second\u0007 line\u001b[31m</w:t></w:r></w:p>");
  await writeFile(join(root, "docs", "a.docx"), buf);
  const all = await call("extract_text", { path: "docs/a.docx" });
  assert.equal(all.text, "alpha beta gamma\nsecond line[31m\n");
  assert.equal(all.sha256, createHash("sha256").update(buf).digest("hex"));
  assert.equal(all.format, "docx");
  assert.equal(all.eof, true);
  assert.equal(all.total_chars, all.text.length);
  const page = await call("extract_text", { path: "docs/a.docx", offset: 6, max_chars: 4 });
  assert.deepEqual([page.text, page.chars, page.eof], ["beta", 4, false]);
  await rejects(call("extract_text", { path: "docs/a.docx", offset: 1000 }), "invalid_argument");
  await rejects(call("extract_text", { path: "docs/a.docx", max_chars: MAX_EXTRACT_RETURN + 1 }), "invalid_argument");
  await writeFile(join(root, "r.pdf"), "%PDF-1.4\n%binary\n");
  await rejects(call("extract_text", { path: "r.pdf" }), "unsupported_format");
  await writeFile(join(root, "z.zip"), makeZip([{ name: "a.txt", data: "x" }]));
  await rejects(call("extract_text", { path: "z.zip" }), "unsupported_format");
  await writeFile(join(root, "big.txt"), "x".repeat((1 << 20) + 1));
  await rejects(call("extract_text", { path: "big.txt" }), "resource_exhausted");
  // Damage the compressed document part (the second entry): its CRC-32 no longer matches.
  const bad = Buffer.from(buf);
  const second = bad.indexOf(Buffer.from([0x50, 0x4b, 0x03, 0x04]), 1);
  bad.fill(0x55, second + 30 + "word/document.xml".length + 4, second + 30 + "word/document.xml".length + 14);
  await writeFile(join(root, "bad.docx"), bad);
  await rejects(call("extract_text", { path: "bad.docx" }), "invalid_format");
  await rejects(call("extract_text", { path: "docs" }), "failed_precondition");
  await rejects(call("extract_text", { path: "../x" }), "invalid_argument");
  await rejects(call("extract_text", { path: "README.md" }, { signal: { aborted: true } }), "cancelled");
  // UTF-16 text with a BOM, and the readme as markdown.
  await writeFile(join(root, "u16.txt"), Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from("héllo\r\n", "utf16le")]));
  assert.equal((await call("extract_text", { path: "u16.txt" })).text, "héllo\n");
  assert.equal((await call("extract_text", { path: "README.md" })).format, "markdown");
  // Parallel calls are serialized and all answer.
  const many = await Promise.all([1, 2, 3, 4].map(() => call("extract_text", { path: "docs/a.docx", max_chars: 5 })));
  assert.deepEqual(many.map((m) => m.text), ["alpha", "alpha", "alpha", "alpha"]);
});

test("extract_text tool: a page lists only its own parts; labels are cleaned and cut", async () => {
  const sheets = [1, 2, 3].map((i) => ({ name: i === 2 ? `tab&#9;${"n".repeat(100)}` : `S${i}`, file: `sheet${i}.xml`,
    xml: `<row r="1"><c r="A1" t="inlineStr"><is><t>row${i}</t></is></c></row>` }));
  await writeFile(join(root, "docs", "w.xlsx"), xlsx(sheets));
  const all = await call("extract_text", { path: "docs/w.xlsx" });
  assert.equal(all.text, "row1\nrow2\nrow3\n");
  assert.equal(all.parts_total, 3);
  assert.equal(all.parts[1].label, `sheet tab ${"n".repeat(64 - "sheet tab ".length)}`);
  // "row2\n" is the second sheet only: the page starts in it and no other part has text there.
  const mid = await call("extract_text", { path: "docs/w.xlsx", offset: 5, max_chars: 5 });
  assert.deepEqual([mid.text, mid.parts.map((p) => p.offset), mid.parts_total], ["row2\n", [5], 3]);
  // A page from inside the first sheet into the second lists both.
  const span = await call("extract_text", { path: "docs/w.xlsx", offset: 2, max_chars: 5 });
  assert.deepEqual(span.parts.map((p) => p.offset), [0, 5]);
  assert.equal(span.parts_truncated, undefined);
  // A workbook with more sheets than one answer lists.
  const many = Array.from({ length: 120 }, (_, i) => ({ name: `S${i}`, file: `sheet${i + 1}.xml`, xml: '<row r="1"><c r="A1"><v>1</v></c></row>' }));
  await writeFile(join(root, "docs", "many.xlsx"), xlsx(many));
  const big = await call("extract_text", { path: "docs/many.xlsx" });
  assert.deepEqual([big.parts.length, big.parts_total, big.parts_truncated], [100, 120, true]);
});

test("file_info tool", async () => {
  await writeFile(join(root, "docs", "a.docx"), docx("<w:p/>"));
  await writeFile(join(root, "fake.docx"), "%PDF-1.4\n");
  await writeFile(join(root, "big.bin"), Buffer.concat([Buffer.from("PK\x03\x04"), Buffer.alloc((1 << 20) + 10)]));
  const a = await call("file_info", { path: "docs/a.docx" });
  assert.equal(a.format, "docx");
  assert.equal(a.kind, "document");
  assert.equal(a.extractable, true);
  assert.equal(a.extension_matches, true);
  assert.equal(a.entries, 2);
  const f = await call("file_info", { path: "fake.docx" });
  assert.deepEqual([f.format, f.extension_matches, f.extractable], ["pdf", false, true]);
  const r = await call("file_info", { path: "README.md" });
  assert.deepEqual([r.kind, r.encoding, r.lines, r.format], ["text", "utf-8", 2, "markdown"]);
  assert.equal(r.sha256, createHash("sha256").update("# Demo\nhello world\n").digest("hex"));
  const b = await call("file_info", { path: "big.bin" });
  assert.deepEqual([b.format, b.too_large_to_extract, b.extractable, b.sha256], ["zip", true, false, undefined]);
  await rejects(call("file_info", { path: "docs" }), "failed_precondition");
  await rejects(call("file_info", { path: "nope" }), "not_found");
});

test("find_files tool and glob syntax", async () => {
  await mkdir(join(root, "src", "pkg", "deep"), { recursive: true });
  for (const p of ["src/main.go", "src/main_test.go", "src/pkg/a.go", "src/pkg/deep/b_test.go", "docs/Guide.MD"]) await writeFile(join(root, p), "x");
  const names = async (args) => (await call("find_files", args)).matches.map((m) => m.path);
  assert.deepEqual(await names({ pattern: "*_test.go" }), ["src/main_test.go", "src/pkg/deep/b_test.go"]);
  assert.deepEqual(await names({ pattern: "src/**/*.go" }), ["src/main.go", "src/main_test.go", "src/pkg/a.go", "src/pkg/deep/b_test.go"]);
  assert.deepEqual(await names({ pattern: "**/deep/*" }), ["src/pkg/deep/b_test.go"]);
  assert.deepEqual(await names({ pattern: "*.md" }), ["README.md"]);
  assert.deepEqual(await names({ pattern: "*.md", case_sensitive: false }), ["README.md", "docs/Guide.MD"]);
  assert.deepEqual(await names({ pattern: "pkg/?.go", path: "src" }), ["src/pkg/a.go"]);
  const t = await call("find_files", { pattern: "*", max_results: 2 });
  assert.equal(t.matches.length, 2);
  assert.equal(t.truncated, true);
  for (const bad of ["../*", "/etc/*", "a\\b", "a**b/c", "a//b", "./x", "x\u0001"]) await rejects(call("find_files", { pattern: bad }), "invalid_argument");
  await rejects(call("find_files", { pattern: "x".repeat(257) }), "invalid_argument");
  await rejects(call("find_files", { pattern: "*", path: "README.md" }), "failed_precondition");
  // A pattern built to backtrack finishes at once (no regular expressions).
  const m = compileGlob("*a*a*a*a*a*a*a*a*a*a*b", true);
  const start = Date.now();
  assert.equal(m("a".repeat(4000)), false);
  assert.ok(Date.now() - start < 1000);
  assert.equal(compileGlob("**", true)("a/b/c"), true);
  assert.equal(compileGlob("a/**/c", true)("a/c"), true);
  assert.equal(compileGlob("a/**/c", true)("a/b/x/c"), true);
  assert.equal(compileGlob("a/**/c", true)("a/b/x/d"), false);
});

test("search_text with include_documents finds text in documents, with part and offset", async () => {
  await writeFile(join(root, "docs", "a.docx"), docx("<w:p><w:r><w:t>nothing here</w:t></w:r></w:p><w:p><w:r><w:t>the hello line</w:t></w:r></w:p>"));
  await writeFile(join(root, "docs", "b.xlsx"), xlsx([{ name: "S1", file: "sheet1.xml", xml: '<row r="1"><c r="A1" t="inlineStr"><is><t>Hello cell</t></is></c></row>' }]));
  await writeFile(join(root, "docs", "c.docx"), Buffer.concat([Buffer.from("PK\x03\x04"), Buffer.from("broken")]));
  const plain = await call("search_text", { query: "hello", case_sensitive: false });
  assert.deepEqual(plain.hits.map((h) => h.path), ["README.md"]);
  assert.equal(plain.documents_scanned, undefined);
  const r = await call("search_text", { query: "hello", case_sensitive: false, include_documents: true });
  assert.deepEqual(r.hits.map((h) => [h.path, h.part, h.offset]), [["README.md", undefined, undefined], ["docs/a.docx", "document", 17], ["docs/b.xlsx", "sheet S1", 0]]);
  assert.equal(r.hits[1].preview, "the hello line");
  assert.deepEqual([r.documents_scanned, r.documents_skipped], [3, 1]);
  const page = await call("extract_text", { path: "docs/a.docx", offset: r.hits[1].offset, max_chars: 5 });
  assert.equal(page.text, "hello");
});

test("extract: the character cap cuts the text and marks it truncated", () => {
  const b = Buffer.from("hello world, more text");
  const r = extractText(b, detect(b, "a.txt", b), sig, 5);
  assert.deepEqual([r.text, r.truncated], ["hello", true]);
  const d = docx("<w:p><w:r><w:t>first paragraph</w:t></w:r></w:p><w:p><w:r><w:t>second</w:t></w:r></w:p>");
  const rd = extractText(d, detect(d, "a.docx", d), sig, 8);
  assert.deepEqual([rd.text, rd.truncated], ["first pa", true]);
  const whole = extractText(b, detect(b, "a.txt", b), sig);
  assert.equal(whole.truncated, false);
});

test("extract_text tool: a page never ends on half of a surrogate pair", async () => {
  await writeFile(join(root, "emoji.txt"), "a\u{1F600}b");
  const p1 = await call("extract_text", { path: "emoji.txt", max_chars: 2 });
  assert.deepEqual([p1.text, p1.chars, p1.eof], ["a", 1, false]);
  const p2 = await call("extract_text", { path: "emoji.txt", offset: p1.chars, max_chars: 2 });
  assert.deepEqual([p2.text, p2.eof], ["\u{1F600}", false]);
});

/**
 * stackSignal is a cancellation signal for tests: it reads as aborted only when asked from
 * inside the XML scanner, so a cancellation lands in the middle of a document's parse while
 * every other check of the call (the walk, the file read) sees it as not aborted. Each read
 * is also logged with its label, for the ordering test below.
 */
function stackSignal(label, log, abortInScan) {
  return {
    get aborted() {
      const inScan = new Error().stack.includes("scanXml");
      log?.push(`${label}:${inScan ? "scan" : "other"}`);
      return abortInScan && inScan;
    },
  };
}
// A document part with enough elements that the scanner checks for cancellation several times
// (it checks every 65536 steps). The paragraphs hold random hex, so the part does not compress
// past the ratio limit (a repeated element would be refused as a bomb).
const longDocx = () => docx(Array.from({ length: 40000 }, () => `<w:p><w:r><w:t>${randomBytes(8).toString("hex")}</w:t></w:r></w:p>`).join("") +
  "<w:p><w:r><w:t>needle</w:t></w:r></w:p>");

test("search_text: a cancellation during a document's parse ends the call, it is not a skipped document", async () => {
  // The document is the only file the walk reaches after the readme, so nothing after it
  // could notice the cancellation instead.
  await writeFile(join(root, "docs", "long.docx"), longDocx());
  await rejects(call("search_text", { query: "needle", include_documents: true }, { signal: stackSignal("s", null, true) }), "cancelled");
  // Without the cancellation the same search finds the text.
  const r = await call("search_text", { query: "needle", include_documents: true });
  assert.deepEqual([r.hits.map((h) => h.path), r.documents_scanned, r.documents_skipped], [["docs/long.docx"], 1, 0]);
});

test("search_text: at most 50 documents are opened per call; the rest are counted as skipped", async () => {
  for (let i = 0; i < 53; i++) await writeFile(join(root, "docs", `d${String(i).padStart(2, "0")}.docx`), docx("<w:p><w:r><w:t>needle</w:t></w:r></w:p>"));
  const r = await call("search_text", { query: "needle", include_documents: true, max_results: 100 });
  assert.deepEqual([r.documents_scanned, r.documents_skipped, r.hits.length], [50, 3, 50]);
});

test("extract_text tool: parallel calls parse one document at a time", async () => {
  await writeFile(join(root, "docs", "long.docx"), longDocx());
  const log = [];
  const labels = ["A", "B", "C"];
  const rs = await Promise.all(labels.map((l) => call("extract_text", { path: "docs/long.docx", max_chars: 4 }, { signal: stackSignal(l, log, false) })));
  assert.equal(new Set(rs.map((r) => r.text)).size, 1);
  assert.equal(rs[0].chars, 4);
  // Every call's checks (its file read and its parse) form one run in the log: no call reads
  // or parses while another one's document is being parsed.
  const order = log.map((e) => e.split(":")[0]).filter((l, i, a) => i === 0 || a[i - 1] !== l);
  assert.equal(order.length, labels.length, `calls interleaved: ${order.join(" ")}`);
  assert.ok(log.filter((e) => e.endsWith(":scan")).length >= 3 * labels.length);
});

// PDF: simple content streams (pdf.mjs).
const pdfWith = (streams, dictExtra = "") => Buffer.concat([Buffer.from("%PDF-1.4\n"), ...streams.flatMap((st, k) => [
  Buffer.from(`${k + 1} 0 obj\n<< /Filter /FlateDecode /Length ${st.length} ${dictExtra} >>\nstream\n`), st, Buffer.from("\nendstream\nendobj\n")]), Buffer.from("%%EOF\n")]);
const flate = (txt) => deflateSync(Buffer.from(txt, "latin1"));

test("PDF: text operators, escapes, kerning gaps and hex strings", async () => {
  const page = "BT /F1 12 Tf 72 700 Td (Hello \\(PDF\\) world) Tj 0 -14 Td [(Ke) -300 (rn) 20 (ed)] TJ T* <0041004200430044> Tj ET";
  const buf = pdfWith([flate(page)]);
  const det = detect(buf.subarray(0, 8192), "a.pdf", buf);
  assert.equal(det.extractable, true);
  const r = extractText(buf, det, sig);
  assert.ok(r.text.includes("Hello (PDF) world"), r.text);
  assert.ok(r.text.includes("Ke rned"), r.text);
  assert.ok(r.text.includes("ABCD"), r.text);
  assert.equal(r.truncated, false);
  // Unfiltered stream, and the search finds text in a PDF.
  await writeFile(join(root, "plain.pdf"), Buffer.from("%PDF-1.4\n1 0 obj\n<< /Length 30 >>\nstream\nBT (needle-in-pdf) Tj ET\nendstream\nendobj\n"));
  const hit = await call("search_text", { query: "needle-in-pdf", include_documents: true });
  assert.equal(hit.hits.length, 1);
});

test("PDF: no text, encrypted, other filters, bombs and damage fail closed", () => {
  const ex = (b) => extractText(b, detect(b.subarray(0, 8192), "a.pdf", b), sig);
  throwsCode(() => ex(Buffer.from("%PDF-1.4\n%binary\n")), "unsupported_format");
  throwsCode(() => ex(pdfWith([flate("q 1 0 0 1 0 0 cm Q")])), "unsupported_format"); // a stream without text
  throwsCode(() => ex(Buffer.from("%PDF-1.4\n/Encrypt 5 0 R\n")), "encrypted");
  throwsCode(() => ex(pdfWith([flate("BT (x) Tj ET")], "/Filter [/ASCII85Decode /FlateDecode]")), "unsupported_format");
  throwsCode(() => ex(pdfWith([Buffer.from("not zlib at all")])), "unsupported_format");
  // A stream that inflates past the limit is skipped, not inflated.
  throwsCode(() => ex(pdfWith([deflateSync(Buffer.alloc(PDF_MAX_STREAM_BYTES + 1, 0x20))])), "unsupported_format");
  // The output cap truncates instead of failing.
  const big = "BT (" + "word ".repeat(4000) + ") Tj ET";
  const b = pdfWith([flate(big)]);
  const r = extractText(b, detect(b.subarray(0, 8192), "a.pdf", b), sig, 1000);
  assert.equal(r.truncated, true);
  assert.equal(r.text.length, 1000);
  // Cancellation.
  throwsCode(() => extractText(b, detect(b.subarray(0, 8192), "a.pdf", b), { signal: { aborted: true } }), "cancelled");
});
