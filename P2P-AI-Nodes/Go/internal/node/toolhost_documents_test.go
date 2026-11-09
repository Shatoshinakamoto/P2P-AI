package node

// toolhost_documents_test.go covers the fs-workspace 1.1.0 tools (find_files, file_info,
// extract_text, and search_text with include_documents; MASTER-TODO section 4, slice H2;
// guide docs/features/text-extraction-and-search.md) through the signed workspace_tool
// command and the real toolkit under the Node.js permission model.
//
// The documents are written with Go's archive/zip, which (unlike the toolkit's own test
// builder) streams entries with data descriptors and zero sizes in the local headers, as
// many real office suites and zip tools do; the toolkit must read them from the central
// directory.
//
// Hostile cases: a traversal path and the workspace root where a file is required (refused
// by the node before the toolkit sees them), an encrypted entry, a zip bomb, a glob with
// "..", and a document whose text is searched but never echoed beyond its preview.

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipFiles builds a ZIP archive from name/content pairs in order, each entry deflated.
// flags, when non-zero, is ORed into every entry's general purpose flags (bit 0 marks an
// entry as encrypted).
func zipFiles(t *testing.T, flags uint16, kv ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i+1 < len(kv); i += 2 {
		f, err := w.CreateHeader(&zip.FileHeader{Name: kv[i], Method: zip.Deflate, Flags: flags})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(kv[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const testDocx = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
	`<w:p><w:r><w:t>Quarterly revenue grew &amp; costs fell.</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t xml:space="preserve">Second </w:t></w:r><w:r><w:t>paragraph.</w:t></w:r></w:p>` +
	`</w:body></w:document>`

func TestWorkspaceToolDocuments(t *testing.T) {
	gw, n, root := setupTools(t, "", nil)
	ws := filepath.Join(root, "ws1")
	if err := os.MkdirAll(filepath.Join(ws, "docs", "old"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(rel string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(ws, rel), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/report.docx", zipFiles(t, 0, "[Content_Types].xml", "<Types/>", "word/document.xml", testDocx))
	write("docs/old/sales.xlsx", zipFiles(t, 0,
		"[Content_Types].xml", "<Types/>",
		"xl/workbook.xml", `<workbook xmlns:r="r"><sheets><sheet name="Q3" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Type="ws" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1"><v>42</v></c></row></sheetData></worksheet>`,
		"xl/sharedStrings.xml", `<sst><si><t>revenue</t></si></sst>`))
	write("docs/locked.docx", zipFiles(t, 1, "[Content_Types].xml", "<Types/>", "word/document.xml", testDocx))
	// 9 MiB of one byte: larger than one entry may inflate to, and far above the ratio cap.
	write("docs/bomb.docx", zipFiles(t, 0, "[Content_Types].xml", "<Types/>", "word/document.xml", strings.Repeat("a", 9<<20)))
	write("notes.txt", []byte("revenue notes\n"))
	// A ZIP without [Content_Types].xml is an archive, not a Word document, whatever its name.
	write("docs/plain.docx", zipFiles(t, 0, "word/document.xml", testDocx))

	seq := 0
	runTool := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		seq++
		return run(t, gw, n, "d"+strings.Repeat("z", seq), "workspace_tool", toolBody("ws1", tool, args))
	}
	structured := func(res map[string]any) map[string]any {
		t.Helper()
		s, ok := res["structured"].(map[string]any)
		if res["ok"] != true || res["is_error"] != false || !ok {
			t.Fatalf("result: %v", res)
		}
		return s
	}
	// A tool error is ok:true, is_error:true, with the toolkit's code in structured.error.
	toolErr := func(res map[string]any, code string) {
		t.Helper()
		s, _ := res["structured"].(map[string]any)
		e, _ := s["error"].(map[string]any)
		if res["ok"] != true || res["is_error"] != true || e["code"] != code {
			t.Fatalf("want tool error %s: %v", code, res)
		}
	}

	// find_files: a name pattern matches in any folder; a path pattern is anchored.
	s := structured(runTool("find_files", map[string]any{"pattern": "*.DOCX", "case_sensitive": false}))
	if m := s["matches"].([]any); len(m) != 4 {
		t.Fatalf("find *.docx: %v", s)
	}
	s = structured(runTool("find_files", map[string]any{"pattern": "**/*.xlsx", "path": "docs"}))
	if m := s["matches"].([]any); len(m) != 1 || m[0].(map[string]any)["path"] != "docs/old/sales.xlsx" {
		t.Fatalf("find **/*.xlsx: %v", s)
	}
	toolErr(runTool("find_files", map[string]any{"pattern": "../*"}), "invalid_argument")

	// file_info: the format comes from the content.
	s = structured(runTool("file_info", map[string]any{"path": "docs/report.docx"}))
	if s["format"] != "docx" || s["extractable"] != true || s["extension_matches"] != true || len(s["sha256"].(string)) != 64 {
		t.Fatalf("file_info docx: %v", s)
	}
	s = structured(runTool("file_info", map[string]any{"path": "docs/locked.docx"}))
	if s["encrypted"] != true {
		t.Fatalf("file_info encrypted: %v", s)
	}

	// extract_text: the text of a Word document and of a sheet, with the sheet's label.
	s = structured(runTool("extract_text", map[string]any{"path": "docs/report.docx"}))
	if txt := s["text"].(string); txt != "Quarterly revenue grew & costs fell.\nSecond paragraph.\n" || s["eof"] != true {
		t.Fatalf("extract docx: %q (%v)", txt, s)
	}
	s = structured(runTool("extract_text", map[string]any{"path": "docs/report.docx", "offset": 10, "max_chars": 7}))
	if s["text"] != "revenue" || s["eof"] != false {
		t.Fatalf("extract page: %v", s)
	}
	s = structured(runTool("extract_text", map[string]any{"path": "docs/old/sales.xlsx"}))
	// Cells are tab-separated; the sheet name is a part label, not part of the text.
	parts, _ := s["parts"].([]any)
	if s["text"] != "revenue\t42\n" || len(parts) != 1 || parts[0].(map[string]any)["label"] != "sheet Q3" {
		t.Fatalf("extract xlsx: %v", s)
	}
	toolErr(runTool("extract_text", map[string]any{"path": "docs/locked.docx"}), "encrypted")
	toolErr(runTool("extract_text", map[string]any{"path": "docs/bomb.docx"}), "resource_exhausted")
	s = structured(runTool("file_info", map[string]any{"path": "docs/plain.docx"}))
	if s["format"] != "zip" || s["extractable"] != false || s["extension_matches"] != false {
		t.Fatalf("file_info plain zip: %v", s)
	}
	toolErr(runTool("extract_text", map[string]any{"path": "docs/plain.docx"}), "unsupported_format")

	// search_text: documents only with include_documents; the bad ones are skipped, not fatal.
	s = structured(runTool("search_text", map[string]any{"query": "revenue"}))
	if h := s["hits"].([]any); len(h) != 1 || s["documents_scanned"] != nil {
		t.Fatalf("search without documents: %v", s)
	}
	s = structured(runTool("search_text", map[string]any{"query": "revenue", "include_documents": true}))
	paths := map[string]bool{}
	for _, h := range s["hits"].([]any) {
		paths[h.(map[string]any)["path"].(string)] = true
	}
	if !paths["notes.txt"] || !paths["docs/report.docx"] || !paths["docs/old/sales.xlsx"] || len(paths) != 3 {
		t.Fatalf("search with documents: %v", s)
	}
	if s["documents_scanned"] != float64(5) || s["documents_skipped"] != float64(3) {
		t.Fatalf("document counts: %v", s)
	}

	// The node's own path checks run first: no traversal, and these tools need a file.
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"find_files", map[string]any{"pattern": "*", "path": "../ws1"}},
		{"file_info", map[string]any{"path": ""}},
		{"extract_text", map[string]any{"path": ""}},
		{"extract_text", map[string]any{"path": "/etc/passwd"}},
		{"file_info", map[string]any{"path": "docs/../../x"}},
	} {
		res := runTool(c.tool, c.args)
		if res["ok"] != false || syncErrCode(res) != "invalid_argument" {
			t.Fatalf("%s %v: %v", c.tool, c.args, res)
		}
	}
}

// TestWorkspaceToolDocumentsReadOnly checks that the new tools are read tools: a read-only
// node still offers and runs them.
func TestWorkspaceToolDocumentsReadOnly(t *testing.T) {
	gw, n, root := setupTools(t, "", map[string]any{"read_only": true})
	if err := os.MkdirAll(filepath.Join(root, "ws1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ws1", "a.docx"), zipFiles(t, 0, "[Content_Types].xml", "<Types/>", "word/document.xml", testDocx), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, tool := range []string{"find_files", "file_info", "extract_text"} {
		args := map[string]any{"path": "a.docx"}
		if tool == "find_files" {
			args = map[string]any{"pattern": "*.docx"}
		}
		res := run(t, gw, n, "ro"+strings.Repeat("q", i+1), "workspace_tool", toolBody("ws1", tool, args))
		if res["ok"] != true || res["is_error"] != false {
			t.Fatalf("%s on a read-only node: %v", tool, res)
		}
	}
}
