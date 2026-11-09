// documents_test.go - tests for the whole-file check of Office Open XML and OpenDocument
// uploads (documents.go): good documents of each type, and hostile ones (wrong type for the
// extension, macros, ActiveX, OLE objects, external content, DTDs, ZIP tricks, bombs).
//
// SECURITY: these tests are the evidence for the CWE-434, CWE-829, CWE-611, CWE-409 and
// CWE-436 controls of documents.go. Every archive is built here; no fixture files.
package uploads

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

// ent is one archive entry for mkZip.
type ent struct {
	name   string
	data   string
	method uint16 // zip.Deflate when 0; stored means zip.Store
	flags  uint16
}

// mkZip builds an archive with archive/zip (which does not refuse odd names or flags, so the
// hostile cases can be written).
func mkZip(t testing.TB, ents ...ent) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	w.RegisterCompressor(99, func(out io.Writer) (io.WriteCloser, error) { return nopWriteCloser{out}, nil })
	for _, e := range ents {
		m := e.method
		switch m {
		case 0:
			m = zip.Deflate
		case stored:
			m = zip.Store
		}
		fw, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: m, Flags: e.flags})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

const (
	stored   = 0xffff
	docxMain = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	relsNS   = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
	relDoc   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

// contentTypes returns a [Content_Types].xml with the given main part override and defaults.
func contentTypes(part, typ string, extra string) ent {
	return ent{name: "[Content_Types].xml", data: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` + extra +
		`<Override PartName="/` + part + `" ContentType="` + typ + `"/></Types>`}
}

// rels returns a .rels part holding the given relationships.
func rels(name string, rs ...string) ent {
	return ent{name: name, data: `<?xml version="1.0" encoding="UTF-8"?><Relationships ` + relsNS + `>` + strings.Join(rs, "") + `</Relationships>`}
}

func rel(id, typ, target, mode string) string {
	m := ""
	if mode != "" {
		m = ` TargetMode="` + mode + `"`
	}
	return `<Relationship Id="` + id + `" Type="` + relDoc + typ + `" Target="` + target + `"` + m + `/>`
}

// docx returns the entries of a small, good Word document plus extra entries.
func docx(extra ...ent) []ent {
	return append([]ent{
		contentTypes("word/document.xml", docxMain, ""),
		rels("_rels/.rels", rel("rId1", "officeDocument", "word/document.xml", "")),
		{name: "word/document.xml", data: `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>hi</w:t></w:r></w:p></w:body></w:document>`},
		rels("word/_rels/document.xml.rels", rel("rId2", "hyperlink", "https://example.org/", "External"), rel("rId3", "image", "media/image1.png", "")),
	}, extra...)
}

// odf returns the entries of a small, good OpenDocument file of the given type.
func odf(mimetype string, extra ...ent) []ent {
	return append([]ent{
		{name: "mimetype", data: mimetype, method: stored},
		{name: "content.xml", data: `<office:document-content><office:body><office:text><text:p>hi</text:p></office:text></office:body></office:document-content>`},
		{name: "META-INF/manifest.xml", data: `<manifest:manifest><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mimetype + `"/></manifest:manifest>`},
	}, extra...)
}

func checkDoc(t *testing.T, name string, b []byte) (string, error) {
	t.Helper()
	p, err := NewPolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	return p.CheckFile(name, b, bytes.NewReader(b), int64(len(b)))
}

func wantRefused(t *testing.T, what, name string, b []byte, reason string) {
	t.Helper()
	_, err := checkDoc(t, name, b)
	if !errors.Is(err, ErrType) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("%s: got %v, want ErrType with %q", what, err, reason)
	}
}

func TestDocumentsGood(t *testing.T) {
	xlsx := []ent{contentTypes("xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", ""),
		{name: "xl/workbook.xml", data: `<workbook/>`}, rels("xl/_rels/workbook.xml.rels", rel("rId1", "worksheet", "worksheets/sheet1.xml", "")),
		{name: "xl/worksheets/sheet1.xml", data: `<worksheet/>`}}
	pptx := []ent{contentTypes("ppt/presentation.xml", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml", ""),
		{name: "ppt/presentation.xml", data: `<p:presentation xmlns:p="p"/>`}}
	cases := []struct {
		name string
		b    []byte
		want string
	}{
		{"a.docx", mkZip(t, docx()...), "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		// An embedded workbook (a chart's data) is a document, not an OLE object.
		{"chart.DOCX", mkZip(t, docx(ent{name: "word/embeddings/Microsoft_Excel_Worksheet.xlsx", data: "PK"})...), "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"b.xlsx", mkZip(t, xlsx...), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"c.pptx", mkZip(t, pptx...), "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		{"d.odt", mkZip(t, odf("application/vnd.oasis.opendocument.text")...), "application/vnd.oasis.opendocument.text"},
		{"e.ods", mkZip(t, odf("application/vnd.oasis.opendocument.spreadsheet")...), "application/vnd.oasis.opendocument.spreadsheet"},
		{"f.odp", mkZip(t, odf("application/vnd.oasis.opendocument.presentation", ent{name: "Pictures/", data: ""})...), "application/vnd.oasis.opendocument.presentation"},
	}
	for _, c := range cases {
		got, err := checkDoc(t, c.name, c.b)
		if err != nil || got != c.want {
			t.Fatalf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestDocumentsTypeMustMatchExtension(t *testing.T) {
	d := mkZip(t, docx()...)
	wantRefused(t, "docx named xlsx", "a.xlsx", d, "not of the type its extension names")
	wantRefused(t, "docx named odt", "a.odt", d, "not of the type its extension names")
	wantRefused(t, "plain zip named docx", "a.docx", mkZip(t, ent{name: "a.txt", data: "x"}), "no [Content_Types].xml")
	wantRefused(t, "main part declared as a template", "a.docx", mkZip(t, append([]ent{contentTypes("word/document.xml",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.template.main+xml", "")}, docx()[1:]...)...), "not of the type")
	wantRefused(t, "main part declared but missing", "a.docx", mkZip(t, docx()[0], docx()[1]), "not of the type")
	wantRefused(t, "main part not declared", "a.docx", mkZip(t, append([]ent{contentTypes("word/other.xml", docxMain, "")}, docx()[1:]...)...), "not of the type")
	odt := mkZip(t, odf("application/vnd.oasis.opendocument.text")...)
	wantRefused(t, "odt named ods", "a.ods", odt, "not of the type its extension names")
	wantRefused(t, "odt named docx", "a.docx", odt, "no [Content_Types].xml")
	// The mimetype entry must be first and stored, as ODF requires.
	wantRefused(t, "mimetype deflated", "a.odt", mkZip(t, append([]ent{{name: "mimetype", data: "application/vnd.oasis.opendocument.text", method: zip.Deflate}}, odf("x")[1:]...)...), "not of the type")
	wantRefused(t, "a stored entry with the right text but another name first", "a.odt", mkZip(t, append([]ent{{name: "x",
		data: "application/vnd.oasis.opendocument.text", method: stored}}, odf("application/vnd.oasis.opendocument.text")...)...), "not of the type")
	wantRefused(t, "mimetype not first", "a.odt", mkZip(t, append(odf("application/vnd.oasis.opendocument.text")[1:], odf("application/vnd.oasis.opendocument.text")[0])...), "not of the type")
	wantRefused(t, "no content.xml", "a.odt", mkZip(t, odf("application/vnd.oasis.opendocument.text")[0], odf("application/vnd.oasis.opendocument.text")[2]), "no content.xml")
	wantRefused(t, "no manifest", "a.odt", mkZip(t, odf("application/vnd.oasis.opendocument.text")[:2]...), "no manifest")
	// A PDF or text named .docx fails the sniffing rule before any of this.
	if _, err := checkDoc(t, "a.docx", []byte("%PDF-1.7\n")); !errors.Is(err, ErrType) {
		t.Fatalf("pdf named docx: %v", err)
	}
}

func TestDocumentsActiveContentRefused(t *testing.T) {
	macro := "the document contains macros or ActiveX controls"
	wantRefused(t, "macro-enabled main part", "a.docx", mkZip(t, append([]ent{contentTypes("word/document.xml",
		"application/vnd.ms-word.document.macroEnabled.main+xml", "")}, docx()[1:]...)...), "not of the type")
	wantRefused(t, "vba project content type", "a.docx", mkZip(t, append([]ent{contentTypes("word/document.xml", docxMain,
		`<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>`)}, docx()[1:]...)...), macro)
	// Each marker of active content in a content type, on a part other than the main one.
	for _, typ := range []string{"application/vnd.ms-excel.sheet.macroEnabled.main+xml", "application/vnd.ms-office.vbaProjectSignature",
		"application/vnd.ms-word.vbaData+xml", "application/vnd.ms-office.activeX"} {
		wantRefused(t, "content type "+typ, "a.docx", mkZip(t, append([]ent{contentTypes("word/document.xml", docxMain,
			`<Override PartName="/word/extra.xml" ContentType="`+typ+`"/>`)}, docx()[1:]...)...), macro)
	}
	wantRefused(t, "vba project part", "a.docx", mkZip(t, docx(ent{name: "word/vbaProject.bin", data: "x"})...), macro)
	wantRefused(t, "vba data part", "a.xlsx", mkZip(t, contentTypes("xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", ""),
		ent{name: "xl/workbook.xml", data: "<workbook/>"}, ent{name: "xl/vbaData.xml", data: "<x/>"}), macro)
	wantRefused(t, "activeX part", "a.docx", mkZip(t, docx(ent{name: "word/activeX/activeX1.xml", data: "<ax/>"})...), macro)
	wantRefused(t, "activeX content type", "a.docx", mkZip(t, append([]ent{contentTypes("word/document.xml", docxMain,
		`<Default Extension="ax" ContentType="application/vnd.ms-office.activeX+xml"/>`)}, docx()[1:]...)...), macro)
	wantRefused(t, "OLE object", "a.pptx", mkZip(t, contentTypes("ppt/presentation.xml", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml", ""),
		ent{name: "ppt/presentation.xml", data: "<p/>"}, ent{name: "ppt/embeddings/oleObject1.bin", data: "x"}), "embedded OLE objects")
	ext := "the document loads external content"
	// A remote template, a linked OLE object (the CVE-2022-30190 delivery) and a linked picture.
	wantRefused(t, "remote template", "a.docx", mkZip(t, docx(rels("word/_rels/settings.xml.rels",
		rel("rId1", "attachedTemplate", "https://example.invalid/t.dotm", "External")))...), ext)
	wantRefused(t, "linked OLE object", "a.docx", mkZip(t, append(docx()[:3], rels("word/_rels/document.xml.rels",
		rel("rId9", "oleObject", "https://example.invalid/x.html!", "External")))...), ext)
	wantRefused(t, "linked picture, any case of TargetMode", "a.docx", mkZip(t, docx(rels("word/_rels/header1.xml.rels",
		rel("rId1", "image", `\\host\share\p.png`, "external")))...), ext)
	odtMime := "application/vnd.oasis.opendocument.text"
	wantRefused(t, "ODF Basic macros", "a.odt", mkZip(t, odf(odtMime, ent{name: "Basic/Standard/Module1.xml", data: "<m/>"})...), "contains macros")
	wantRefused(t, "ODF scripts", "a.odt", mkZip(t, odf(odtMime, ent{name: "Scripts/python/run.py", data: "x"})...), "contains macros")
}

func TestDocumentsXMLAndZipTricksRefused(t *testing.T) {
	wantRefused(t, "DTD in content types", "a.docx", mkZip(t, append([]ent{{name: "[Content_Types].xml",
		data: `<?xml version="1.0"?><!DOCTYPE Types [<!ENTITY x SYSTEM "file:///etc/passwd">]><Types>&x;</Types>`}}, docx()[1:]...)...), "DTD")
	wantRefused(t, "DTD in a rels part", "a.docx", mkZip(t, append(docx()[:3], ent{name: "word/_rels/document.xml.rels",
		data: `<!DOCTYPE r><Relationships/>`})...), "DTD")
	wantRefused(t, "broken XML", "a.docx", mkZip(t, append([]ent{{name: "[Content_Types].xml", data: `<Types><Override`}}, docx()[1:]...)...), "not well-formed")
	good := mkZip(t, docx()...)
	wantRefused(t, "data after the archive", "a.docx", append(append([]byte{}, good...), []byte("<html>")...), "data after its end")
	wantRefused(t, "duplicate names by case", "a.docx", mkZip(t, docx(ent{name: "Word/Document.xml", data: "<x/>"})...), "duplicate part names")
	for _, n := range []string{"../evil.xml", "/abs.xml", `word\x.xml`, "a//b.xml", "word/./x.xml", "c:x", "a\x01b"} {
		wantRefused(t, "bad name "+n, "a.docx", mkZip(t, docx(ent{name: n, data: "x"})...), "invalid part name")
	}
	wantRefused(t, "encrypted entry", "a.docx", mkZip(t, docx(ent{name: "word/x.xml", data: "x", flags: 0x1})...), "encrypted ZIP entries")
	wantRefused(t, "unknown method", "a.docx", mkZip(t, docx(ent{name: "word/x.xml", data: "x", method: 99})...), "unsupported compression")
	// A part too large to check (a bomb in a .rels part) is refused before it is inflated whole.
	big := rels("word/_rels/document.xml.rels") // replaced below with a padded one
	big.data = `<Relationships>` + strings.Repeat(" ", maxDocXMLPart) + `</Relationships>`
	wantRefused(t, "huge rels part", "a.docx", mkZip(t, append(docx()[:3], big)...), "too large to check")
	// A header that says a part is shorter than it inflates to.
	lie := mkZip(t, docx()...)
	first := bytes.Index(lie, []byte("PK\x01\x02")) // the central header of [Content_Types].xml
	if first < 0 {
		t.Fatal("no central directory header")
	}
	lie[first+24] = 5 // uncompressed size of [Content_Types].xml: 5 bytes (little endian, low byte)
	lie[first+25], lie[first+26], lie[first+27] = 0, 0, 0
	wantRefused(t, "lying size", "a.docx", lie, "cannot be read")
	wantRefused(t, "not an archive", "a.docx", []byte("PK\x03\x04 but nothing else"), "")
	// More entries than a document may have.
	many := docx()
	for i := 0; i <= maxDocEntries; i++ {
		many = append(many, ent{name: "word/media/x" + strconv.Itoa(i), data: "", method: stored})
	}
	wantRefused(t, "too many entries", "a.docx", mkZip(t, many...), "too many or no parts")
}

func TestDocumentsInsecurePathSetting(t *testing.T) {
	// With GODEBUG=zipinsecurepath=0, archive/zip itself reports a ".." name; it is still the
	// same refusal.
	t.Setenv("GODEBUG", "zipinsecurepath=0")
	wantRefused(t, "dotdot name, strict archive/zip", "a.docx", mkZip(t, docx(ent{name: "../evil.xml", data: "x"})...), "invalid part name")
}

func TestDocumentsNeedTheWholeFileCheck(t *testing.T) {
	p, _ := NewPolicy(nil)
	// SECURITY: Check (first bytes only) never accepts a document type (fail closed).
	if _, err := p.Check("a.docx", mkZip(t, docx()...)); !errors.Is(err, ErrType) {
		t.Fatalf("Check accepted a docx: %v", err)
	}
	// CheckPath opens the file only for document types.
	if m, err := p.CheckPath("a.txt", []byte("hello"), "/nonexistent/file"); err != nil || !strings.HasPrefix(m, "text/plain") {
		t.Fatalf("CheckPath on text: %q %v", m, err)
	}
	if _, err := p.CheckPath("a.docx", []byte("PK\x03\x04"), "/nonexistent/file"); err == nil {
		t.Fatal("CheckPath on a missing document file passed")
	}
	// A narrowed allow-list without the type refuses it by extension.
	n, _ := NewPolicy([]string{".txt"})
	if _, err := n.CheckFile("a.docx", mkZip(t, docx()...), nil, 0); !errors.Is(err, ErrType) {
		t.Fatalf("narrowed policy accepted docx: %v", err)
	}
	for _, e := range []string{".docx", ".xlsx", ".pptx", ".odt", ".ods", ".odp"} {
		if _, ok := knownTypes[e]; !ok {
			t.Fatalf("%s not in the table", e)
		}
	}
}

// TestDocumentsParserDifferentials covers XML that Go and Office could read differently: a
// prefixed twin of Type or TargetMode, a repeated attribute, and a second content type for a
// part. Each used to hide an external OLE link or an active content type from the checks.
func TestDocumentsParserDifferentials(t *testing.T) {
	ns := ` xmlns:x="urn:x"`
	rl := func(attrs string) ent {
		return ent{name: "word/_rels/document.xml.rels", data: `<Relationships` + ns + `><Relationship Id="r1" Target="https://example.invalid/o" ` + attrs + `/></Relationships>`}
	}
	ole := relDoc + "oleObject"
	hyper := relDoc + "hyperlink"
	amb := "ambiguous XML attributes"
	wantRefused(t, "prefixed hyperlink Type before the real Type", "a.docx", mkZip(t, append(docx()[:3], rl(`x:Type="`+hyper+`" Type="`+ole+`" TargetMode="External"`))...), amb)
	wantRefused(t, "prefixed Internal before the real TargetMode", "a.docx", mkZip(t, append(docx()[:3], rl(`Type="`+ole+`" x:TargetMode="Internal" TargetMode="External"`))...), amb)
	wantRefused(t, "repeated Type", "a.docx", mkZip(t, append(docx()[:3], rl(`Type="`+hyper+`" Type="`+ole+`" TargetMode="External"`))...), amb)
	// A prefixed TargetMode alone is not the real attribute: the link is internal to Office.
	if _, err := checkDoc(t, "a.docx", mkZip(t, append(docx()[:3], rl(`Type="`+ole+`" x:TargetMode="External"`))...)); err != nil {
		t.Fatalf("prefixed TargetMode alone: %v", err)
	}
	override := func(typ string) string {
		return `<Override PartName="/word/document.xml" ContentType="` + typ + `"/>`
	}
	dupCT := func(first, second string) ent {
		e := contentTypes("word/document.xml", docxMain, "")
		e.data = strings.Replace(e.data, `<Override PartName="/word/document.xml" ContentType="`+docxMain+`"/>`, first+second, 1)
		return e
	}
	macro := "application/vnd.ms-word.document.macroEnabled.main+xml"
	wantRefused(t, "macro type hidden by a later override", "a.docx", mkZip(t, append([]ent{dupCT(override(macro), override(docxMain))}, docx()[1:]...)...), "conflicting content types")
	wantRefused(t, "main type first, macro type hidden", "a.docx", mkZip(t, append([]ent{dupCT(override(docxMain), override(macro))}, docx()[1:]...)...), "conflicting content types")
	if _, err := checkDoc(t, "a.docx", mkZip(t, append([]ent{dupCT(override(docxMain), override(docxMain))}, docx()[1:]...)...)); err != nil {
		t.Fatalf("identical duplicate override: %v", err)
	}
}
