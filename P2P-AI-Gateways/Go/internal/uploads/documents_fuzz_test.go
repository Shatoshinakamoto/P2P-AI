// documents_fuzz_test.go - coverage-guided Go fuzz tests of the Office and OpenDocument whole-file
// check (documents.go), MASTER-TODO section 4. The seed corpora run with `go test`; fuzz with
//
//	go test ./internal/uploads -run '^$' -fuzz '^FuzzCheckDocument$' -fuzztime 60s
//
// SECURITY: these tests hold the CWE-434, CWE-436 and CWE-829 controls of documents.go to
// invariants stated here, apart from the code: the check never panics or hangs, refuses only with
// ErrType and a fixed phrase, and a file it accepts has no external link that is not a hyperlink
// and no active content type, as read independently (other parser pass, all elements).
package uploads

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

var fuzzDocExts = []string{".docx", ".xlsx", ".pptx", ".odt", ".ods", ".odp"}

// fuzzReasons are the refusal phrases of documents.go (an error with anything else fails).
func fuzzReasons() map[string]bool {
	m := map[string]bool{}
	for _, r := range []string{"a part of the document cannot be read", "a part of the document is not well-formed XML",
		"a part of the document is too large to check", "not a document type", "not a valid document archive",
		"the document contains a DTD", "the document contains embedded OLE objects", "the document contains macros or ActiveX controls",
		"the document contains macros", "the document has an invalid part name", "the document has data after its end",
		"the document has duplicate part names", "the document has encrypted ZIP entries", "the document has no [Content_Types].xml",
		"the document has no content.xml", "the document has no manifest", "the document has too many or no parts",
		"the document is not of the type its extension names", "the document loads external content",
		"the document uses an unsupported compression method", "the document has ambiguous XML attributes",
		"the document has conflicting content types"} {
		m[ErrType.Error()+": "+r] = true
	}
	return m
}

// refAcceptedOK reads every XML part of an accepted archive again and reports what a consumer
// that honours unqualified attributes only would act on.
func refAcceptedOK(t *testing.T, ext string, b []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("accepted %s that archive/zip cannot open: %v", ext, err)
	}
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		isRels := strings.HasSuffix(low, ".rels") && (strings.HasPrefix(low, "_rels/") || strings.Contains(low, "/_rels/"))
		if !isRels && low != "[content_types].xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("accepted %s with an unreadable %s part", ext, "xml")
		}
		data, _ := io.ReadAll(io.LimitReader(rc, maxDocXMLPart+1))
		rc.Close()
		d := xml.NewDecoder(bytes.NewReader(data))
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			e, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			attr := func(n string) (string, bool) {
				for _, a := range e.Attr {
					if a.Name.Space == "" && a.Name.Local == n {
						return a.Value, true
					}
				}
				return "", false
			}
			if isRels && e.Name.Local == "Relationship" {
				mode, _ := attr("TargetMode")
				typ, _ := attr("Type")
				if strings.EqualFold(mode, "External") && !strings.HasSuffix(typ, "/hyperlink") {
					t.Fatalf("accepted %s with an external %q relationship", ext, typ)
				}
			}
			if !isRels && (e.Name.Local == "Default" || e.Name.Local == "Override") {
				ct, _ := attr("ContentType")
				if activeContentType(ct) {
					t.Fatalf("accepted %s with active content type %q", ext, ct)
				}
			}
		}
	}
}

func fuzzCheck(t *testing.T, ext string, b []byte) {
	t.Helper()
	start := time.Now()
	err := checkDocument(ext, bytes.NewReader(b), int64(len(b)))
	if time.Since(start) > 5*time.Second {
		t.Fatalf("check took %v", time.Since(start))
	}
	if err != nil {
		if !errors.Is(err, ErrType) || !fuzzReasons()[err.Error()] {
			t.Fatalf("refusal is not ErrType with a fixed reason: %q", err)
		}
		return
	}
	refAcceptedOK(t, ext, b)
}

// FuzzCheckDocument mutates whole archives (good ones and hostile ones are the seeds).
func FuzzCheckDocument(f *testing.F) {
	seed := func(sel uint8, ents []ent) { f.Add(sel, mkZip(f, ents...)) }
	seed(0, docx())
	seed(3, odf("application/vnd.oasis.opendocument.text"))
	seed(0, docx(rels("word/_rels/settings.xml.rels", rel("rId1", "oleObject", "https://example.invalid/x", "External"))))
	seed(0, append(docx()[:3], ent{name: "word/_rels/document.xml.rels", data: `<Relationships xmlns:x="urn:x"><Relationship Id="r" x:Type="` + relDoc + `hyperlink" Type="` + relDoc + `oleObject" Target="u" TargetMode="External"/></Relationships>`}))
	f.Fuzz(func(t *testing.T, sel uint8, b []byte) {
		fuzzCheck(t, fuzzDocExts[int(sel)%len(fuzzDocExts)], b)
	})
}

// FuzzCheckDocumentParts builds a well-formed archive around fuzzed XML parts, so the fuzzer
// reaches the XML and relationship checks past the ZIP structure (CRCs are valid).
func FuzzCheckDocumentParts(f *testing.F) {
	f.Add(uint8(0), `<Override PartName="/x.xml" ContentType="application/x"/>`, rel("rId9", "image", "a.png", ""))
	f.Add(uint8(0), `<Override PartName="/word/document.xml" ContentType="application/vnd.ms-word.document.macroEnabled.main+xml"/>`, rel("rId9", "oleObject", "https://example.invalid/", "External"))
	f.Add(uint8(0), ``, `<Relationship xmlns:x="urn:x" x:Type="`+relDoc+`hyperlink" Type="`+relDoc+`oleObject" Target="u" TargetMode="External"/>`)
	f.Fuzz(func(t *testing.T, sel uint8, ctExtra, relExtra string) {
		ct := contentTypes("word/document.xml", docxMain, ctExtra)
		ents := []ent{ct, docx()[1], docx()[2], {name: "word/_rels/document.xml.rels", data: `<Relationships ` + relsNS + `>` + relExtra + `</Relationships>`}}
		fuzzCheck(t, ".docx", mkZip(t, ents...))
	})
}
