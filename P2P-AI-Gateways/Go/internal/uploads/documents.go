// documents.go - the whole-file check for Office Open XML (docx, xlsx, pptx) and OpenDocument
// (odt, ods, odp) uploads in the Go gateway (MASTER-TODO section 4, slice H2; design record
// docs/features/files-workspaces-agents-mcp-design.md D4; guide docs/features/upload-sessions.md).
//
// Purpose: these formats are ZIP archives, so content sniffing alone only proves "a ZIP". Before
// such a file is stored (upload session, simple upload, generated artifact or node workspace
// delta), checkDocument opens the archive's central directory and proves that the file is the
// document its extension names, and that it carries none of the active content Office or
// LibreOffice would run or fetch when someone opens it.
//
// Inputs / trust boundaries: the whole file, from a client, a node or a model (untrusted). Output:
// nil, or an error wrapping ErrType with a fixed reason (never archive names or bytes).
//
// SECURITY controls:
//   - Structure (CWE-434, CWE-436): one End Of Central Directory record that ends exactly at the
//     end of the file (no appended data, so no ZIP polyglot), stored or deflated entries only,
//     no ZIP-encrypted entries, at most maxDocEntries entries, entry names that are relative,
//     clean and unique without regard to case (OPC part names are case-insensitive).
//   - The extension must match the content: the OOXML main part (word/document.xml,
//     xl/workbook.xml or ppt/presentation.xml) must be declared in [Content_Types].xml with the
//     macro-free document content type of that extension, and an OpenDocument file must start
//     with a stored "mimetype" entry naming the type of its extension (ODF 1.2 part 3, 3.3).
//   - Active content is refused (OWASP ASVS V12.2, CWE-829): VBA projects and macro-enabled or
//     ActiveX content types, ActiveX parts, OLE objects (embeddings/*.bin, which can wrap a
//     program), OpenDocument Basic/ and Scripts/ macro libraries, and every relationship with
//     TargetMode="External" other than a hyperlink, so opening the file fetches nothing (remote
//     templates, linked OLE objects as in CVE-2022-30190, linked pictures that leak credentials).
//   - XML: parsed with encoding/xml, which never loads external entities; a DTD (a <!DOCTYPE or
//     <!ENTITY directive) refuses the file (CWE-611, CWE-776).
//   - Bombs (CWE-409, CWE-400): only small XML parts are decompressed ([Content_Types].xml and
//     .rels parts, at most maxDocXMLPart each and maxDocXMLTotal in all), with the declared size
//     checked first and the stream cut one byte over the limit; archive/zip verifies each CRC-32.
//
// Dependencies: Go standard library only (archive/zip, encoding/xml).
package uploads

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	// maxDocEntries is the most archive entries a document may have (the toolkit reads 10000).
	maxDocEntries = 10000
	// maxDocXMLPart is the most bytes one checked XML part may decompress to.
	maxDocXMLPart = 1 << 20
	// maxDocXMLTotal is the most bytes all checked XML parts of one file may decompress to.
	maxDocXMLTotal = 8 << 20
	// maxDocNameLen is the longest entry name accepted.
	maxDocNameLen = 1024
	eocdSize      = 22
	eocdMaxScan   = eocdSize + 0xffff
	sigEOCD       = 0x06054b50
)

// docKind tells the two document families apart.
type docKind int

const (
	docOOXML docKind = iota + 1
	docODF
)

// docRule is what a document extension must contain.
type docRule struct {
	kind docKind
	// mainPart (OOXML) is the part that makes the file this kind of document.
	mainPart string
	// mainType (OOXML) is the only content type accepted for mainPart: the macro-free document,
	// not a template, macro-enabled document or add-in.
	mainType string
	// mimetype (ODF) is the exact content of the "mimetype" entry.
	mimetype string
}

var docRules = map[string]docRule{
	".docx": {kind: docOOXML, mainPart: "word/document.xml",
		mainType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"},
	".xlsx": {kind: docOOXML, mainPart: "xl/workbook.xml",
		mainType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"},
	".pptx": {kind: docOOXML, mainPart: "ppt/presentation.xml",
		mainType: "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"},
	".odt": {kind: docODF, mimetype: "application/vnd.oasis.opendocument.text"},
	".ods": {kind: docODF, mimetype: "application/vnd.oasis.opendocument.spreadsheet"},
	".odp": {kind: docODF, mimetype: "application/vnd.oasis.opendocument.presentation"},
}

// docErr is the error for a refused document; reason is a fixed phrase from this file.
func docErr(reason string) error {
	return fmt.Errorf("%w: %s", ErrType, reason)
}

// checkDocument checks a whole Office or OpenDocument file against the rule of its extension.
//
// Parameters: ext - lower-case extension with its dot (a docRules key); ra and size - the file.
// Returns nil when the file is a well-formed document of that type without active content.
//
// SECURITY: see the file header; every failure is a refusal (fail closed).
func checkDocument(ext string, ra io.ReaderAt, size int64) error {
	rule, ok := docRules[ext]
	if !ok {
		return docErr("not a document type")
	}
	if err := eocdAtEnd(ra, size); err != nil {
		return err
	}
	zr, err := zip.NewReader(ra, size)
	if errors.Is(err, zip.ErrInsecurePath) {
		return docErr("the document has an invalid part name")
	}
	if err != nil {
		return docErr("not a valid document archive")
	}
	if len(zr.File) == 0 || len(zr.File) > maxDocEntries {
		return docErr("the document has too many or no parts")
	}
	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if err := checkEntryName(f.Name); err != nil {
			return err
		}
		// SECURITY: one name, one part, whatever the case (CWE-436).
		low := strings.ToLower(f.Name)
		if _, dup := byName[low]; dup {
			return docErr("the document has duplicate part names")
		}
		byName[low] = f
		if f.Flags&0x1 != 0 {
			return docErr("the document has encrypted ZIP entries")
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return docErr("the document uses an unsupported compression method")
		}
	}
	budget := int64(maxDocXMLTotal)
	if rule.kind == docOOXML {
		return checkOOXML(rule, zr, byName, &budget)
	}
	return checkODF(rule, zr, byName)
}

// eocdAtEnd checks that the End Of Central Directory record, with its comment, ends exactly at
// the end of the file. archive/zip alone also accepts bytes after it.
//
// SECURITY: no data after the archive, so the file cannot be a ZIP and something else (CWE-436).
func eocdAtEnd(ra io.ReaderAt, size int64) error {
	if size < eocdSize {
		return docErr("not a valid document archive")
	}
	n := int64(eocdMaxScan)
	if size < n {
		n = size
	}
	tail := make([]byte, n)
	if _, err := ra.ReadAt(tail, size-n); err != nil && !errors.Is(err, io.EOF) {
		return docErr("not a valid document archive")
	}
	for i := len(tail) - eocdSize; i >= 0; i-- {
		if binary.LittleEndian.Uint32(tail[i:]) == sigEOCD &&
			i+eocdSize+int(binary.LittleEndian.Uint16(tail[i+20:])) == len(tail) {
			return nil
		}
	}
	return docErr("the document has data after its end")
}

// checkEntryName refuses names that are absolute, escape the archive, hold control characters
// or backslashes, or are very long. Office never writes such names.
//
// SECURITY: a later unpack (the node's archive commands) never sees a traversal name (CWE-22).
func checkEntryName(name string) error {
	// A leading "/" gives an empty first segment, refused below.
	if name == "" || len(name) > maxDocNameLen || strings.ContainsAny(name, "\\:") {
		return docErr("the document has an invalid part name")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return docErr("the document has an invalid part name")
		}
	}
	for _, seg := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return docErr("the document has an invalid part name")
		}
	}
	return nil
}

// checkOOXML applies the Office Open XML rules: the main part and its content type, no macro or
// ActiveX content types or parts, no OLE objects, and no external relationship but hyperlinks.
func checkOOXML(rule docRule, zr *zip.Reader, byName map[string]*zip.File, budget *int64) error {
	ct, ok := byName["[content_types].xml"]
	if !ok {
		return docErr("the document has no [Content_Types].xml")
	}
	if _, ok := byName[rule.mainPart]; !ok {
		return docErr("the document is not of the type its extension names")
	}
	data, err := readDocPart(ct, budget)
	if err != nil {
		return err
	}
	defaults, overrides, err := parseContentTypes(data)
	if err != nil {
		return err
	}
	// SECURITY: the main part's declared type decides how Office opens the file, so it must be
	// the macro-free document type of this extension (CWE-434).
	if overrides["/"+rule.mainPart] != rule.mainType {
		return docErr("the document is not of the type its extension names")
	}
	for _, t := range append(mapValues(defaults), mapValues(overrides)...) {
		if activeContentType(t) {
			return docErr("the document contains macros or ActiveX controls")
		}
	}
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		base := path.Base(low)
		switch {
		case strings.HasPrefix(base, "vbaproject") || base == "vbadata.xml":
			return docErr("the document contains macros or ActiveX controls")
		case strings.HasPrefix(low, "activex/") || strings.Contains(low, "/activex/"):
			return docErr("the document contains macros or ActiveX controls")
		case strings.Contains(low, "/embeddings/") && strings.HasSuffix(low, ".bin"):
			// SECURITY: an OLE object can wrap a program that runs on a double-click (CWE-829).
			return docErr("the document contains embedded OLE objects")
		}
	}
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		if !strings.HasSuffix(low, ".rels") || !(strings.HasPrefix(low, "_rels/") || strings.Contains(low, "/_rels/")) {
			continue
		}
		data, err := readDocPart(f, budget)
		if err != nil {
			return err
		}
		if err := checkRelationships(data); err != nil {
			return err
		}
	}
	return nil
}

// activeContentType reports a content type that marks macros (a macro-enabled part, a VBA
// project or its signature, VBA data) or ActiveX controls.
func activeContentType(t string) bool {
	low := strings.ToLower(t)
	return strings.Contains(low, "macroenabled") || strings.Contains(low, "vbaproject") ||
		strings.Contains(low, "vbadata") || strings.Contains(low, "activex")
}

// checkODF applies the OpenDocument rules: a stored "mimetype" first entry with the type of the
// extension, a content.xml and a manifest, and no Basic/ or Scripts/ macro library.
func checkODF(rule docRule, zr *zip.Reader, byName map[string]*zip.File) error {
	first := zr.File[0]
	if first.Name != "mimetype" || first.Method != zip.Store || first.UncompressedSize64 != uint64(len(rule.mimetype)) {
		return docErr("the document is not of the type its extension names")
	}
	budget := int64(len(rule.mimetype))
	mt, err := readDocPart(first, &budget)
	if err != nil || string(mt) != rule.mimetype {
		return docErr("the document is not of the type its extension names")
	}
	if _, ok := byName["content.xml"]; !ok {
		return docErr("the document has no content.xml")
	}
	if _, ok := byName["meta-inf/manifest.xml"]; !ok {
		return docErr("the document has no manifest")
	}
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		if strings.HasPrefix(low, "basic/") || strings.HasPrefix(low, "scripts/") {
			return docErr("the document contains macros")
		}
	}
	return nil
}

// readDocPart decompresses one small part, within the part limit and the file's budget.
//
// SECURITY: the declared size is checked first and the stream is cut one byte over the limit,
// so a lying header cannot make the gateway inflate more; reading to the end lets archive/zip
// refuse a stream longer or shorter than the declared size and verify the CRC-32 (CWE-409,
// CWE-354).
func readDocPart(f *zip.File, budget *int64) ([]byte, error) {
	limit := int64(maxDocXMLPart)
	if *budget < limit {
		limit = *budget
	}
	if f.UncompressedSize64 > uint64(limit) {
		return nil, docErr("a part of the document is too large to check")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, docErr("a part of the document cannot be read")
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, docErr("a part of the document cannot be read")
	}
	*budget -= int64(len(data))
	return data, nil
}

// xmlTokens walks an XML part and calls fn for each start element. A directive (DTD, entity
// declaration) refuses the part, and so does XML that is not well-formed.
func xmlTokens(data []byte, fn func(xml.StartElement) error) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return docErr("a part of the document is not well-formed XML")
		}
		switch t := tok.(type) {
		case xml.Directive:
			// SECURITY: no DTDs at all (CWE-611, CWE-776).
			return docErr("the document contains a DTD")
		case xml.StartElement:
			if err := fn(t); err != nil {
				return err
			}
		}
	}
}

// attrValue returns the value of the unqualified attribute with this name, or "". An attribute
// in a namespace (x:Type) is a different attribute to Office, so it never stands for this one.
//
// SECURITY: a prefixed twin placed before the real attribute must not be read instead of it,
// or an external OLE link could pass as a hyperlink (parser differential, CWE-436).
func attrValue(e xml.StartElement, local string) string {
	for _, a := range e.Attr {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// ambiguousAttrs reports an element that carries one of these attribute names more than once,
// in any namespace. Office reads one of them and Go may read another, so the part is refused.
//
// SECURITY: fail closed on attributes that two parsers could read differently (CWE-436).
func ambiguousAttrs(e xml.StartElement, locals ...string) bool {
	for _, l := range locals {
		n := 0
		for _, a := range e.Attr {
			if a.Name.Local == l {
				n++
			}
		}
		if n > 1 {
			return true
		}
	}
	return false
}

// parseContentTypes reads [Content_Types].xml: extension defaults and part overrides (part
// names lower-cased, as OPC compares them without case).
func parseContentTypes(data []byte) (defaults, overrides map[string]string, err error) {
	defaults, overrides = map[string]string{}, map[string]string{}
	err = xmlTokens(data, func(e xml.StartElement) error {
		var m map[string]string
		var key string
		switch e.Name.Local {
		case "Default":
			m, key = defaults, strings.ToLower(attrValue(e, "Extension"))
		case "Override":
			m, key = overrides, strings.ToLower(attrValue(e, "PartName"))
		default:
			return nil
		}
		if ambiguousAttrs(e, "Extension", "PartName", "ContentType") {
			return docErr("the document has ambiguous XML attributes")
		}
		// SECURITY: OPC allows one type per extension or part. A second, different declaration
		// would hide the first from the checks below, which read the map (CWE-436).
		if old, dup := m[key]; dup && old != attrValue(e, "ContentType") {
			return docErr("the document has conflicting content types")
		}
		m[key] = attrValue(e, "ContentType")
		return nil
	})
	return defaults, overrides, err
}

// checkRelationships refuses a .rels part with an external relationship that is not a
// hyperlink: Office would fetch it (a template, an OLE object, a frame, a picture) on open.
//
// SECURITY: opening the file fetches nothing from anywhere (CWE-829, CWE-918).
func checkRelationships(data []byte) error {
	return xmlTokens(data, func(e xml.StartElement) error {
		if e.Name.Local != "Relationship" {
			return nil
		}
		if ambiguousAttrs(e, "Type", "TargetMode") {
			return docErr("the document has ambiguous XML attributes")
		}
		if !strings.EqualFold(attrValue(e, "TargetMode"), "External") {
			return nil
		}
		if !strings.HasSuffix(attrValue(e, "Type"), "/hyperlink") {
			return docErr("the document loads external content")
		}
		return nil
	})
}

// mapValues returns the values of a map (order does not matter to the callers).
func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
