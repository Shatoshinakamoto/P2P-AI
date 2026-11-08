// artifacts_api_test.go covers the artifact registry and ZIP exports, including the
// hostile cases: another key's ids, non-artifact ids on artifact routes, colliding and
// reserved entry names, tampered stored files, quarantined inputs, limits, expiry and
// export concurrency.
package gateway

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/uploads"
)

// simpleUpload stores content through POST /v1/files and returns the file id.
func simpleUpload(t *testing.T, e *env, key, name string, content []byte) string {
	t.Helper()
	body, ct := makeMultipart(t, "file", name, content)
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/files", body)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", ct)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	if r.StatusCode != 201 {
		t.Fatalf("upload %s: %d %s", name, r.StatusCode, raw)
	}
	var j Map
	_ = json.Unmarshal(raw, &j)
	return j["id"].(string)
}

func TestExportZipContentsAndNames(t *testing.T) {
	e, key := uploadTestEnv(t, nil)
	files := map[string][]byte{"Notes.txt": []byte("first\n"), "notes.txt": []byte("second\n"), "CON.txt": []byte("device\n"),
		"SHA256SUMS.txt": []byte("not the manifest\n")}
	var ids []any
	order := []string{"Notes.txt", "notes.txt", "CON.txt", "SHA256SUMS.txt"}
	for _, n := range order {
		ids = append(ids, simpleUpload(t, e, key, n, files[n]))
	}
	r := e.call("POST", "/v1/exports", key, Map{"file_ids": ids, "filename": "my export"})
	if r.status != 201 || r.json["object"] != "artifact" || r.json["source"] != "export" || r.json["filename"] != "my export.zip" ||
		r.json["entries"] != float64(4) || r.json["mime_type"] != "application/zip" {
		t.Fatalf("export: %d %s", r.status, r.text)
	}
	exp := int64(r.json["expires_at"].(float64))
	if d := time.Until(time.Unix(exp, 0)); d < 6*24*time.Hour || d > 8*24*time.Hour {
		t.Fatalf("expiry %v", d)
	}
	aid := r.json["id"].(string)
	dl := e.call("GET", "/v1/artifacts/"+aid+"/download", key, nil)
	if dl.status != 200 || dl.h.Get("ETag") != `"`+r.json["sha256"].(string)+`"` || sha256Hex([]byte(dl.text)) != r.json["sha256"] {
		t.Fatalf("download: %d %v", dl.status, dl.h)
	}
	zr, err := zip.NewReader(bytes.NewReader([]byte(dl.text)), int64(len(dl.text)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		if !f.Mode().IsRegular() || strings.ContainsAny(f.Name, `/\`) {
			t.Fatalf("entry %q mode %v", f.Name, f.Mode())
		}
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(b)
	}
	want := map[string]string{"Notes.txt": "first\n", "notes (2).txt": "second\n", "_CON.txt": "device\n", "SHA256SUMS.txt": "not the manifest\n"}
	for n, c := range want {
		if got[n] != c {
			t.Errorf("entry %q = %q, want %q (all: %v)", n, got[n], c, got)
		}
	}
	sums := got[exportManifestName]
	for n, c := range want {
		if !strings.Contains(sums, sha256Hex([]byte(c))+"  "+n+"\n") {
			t.Errorf("manifest missing %s: %q", n, sums)
		}
	}
	if len(zr.File) != 5 {
		t.Fatalf("entries: %d", len(zr.File))
	}
	// Listed as an artifact; Range works on the artifact route.
	if l := e.call("GET", "/v1/artifacts", key, nil); l.status != 200 || len(l.json["data"].([]any)) != 1 {
		t.Fatalf("list: %d %s", l.status, l.text)
	}
	if rr := e.call("GET", "/v1/artifacts/"+aid+"/download", key, nil, "Range", "bytes=0-1"); rr.status != 206 || rr.text != "PK" {
		t.Fatalf("range: %d %q", rr.status, rr.text)
	}
}

func TestArtifactAccessControl(t *testing.T) {
	e, key := uploadTestEnv(t, nil)
	other := e.userKey(-1)
	fid := simpleUpload(t, e, key, "a.txt", []byte("mine\n"))
	// Another key cannot export my file, and the error does not reveal that it exists.
	if r := e.call("POST", "/v1/exports", other, Map{"file_ids": []any{fid}}); r.status != 404 {
		t.Fatalf("cross-key export: %d %s", r.status, r.text)
	}
	r := e.call("POST", "/v1/exports", key, Map{"file_ids": []any{fid}})
	aid := r.json["id"].(string)
	for _, p := range []string{"/v1/artifacts/" + aid, "/v1/artifacts/" + aid + "/download"} {
		if g := e.call("GET", p, other, nil); g.status != 404 {
			t.Fatalf("cross-key %s: %d", p, g.status)
		}
	}
	if d := e.call("DELETE", "/v1/artifacts/"+aid, other, nil); d.status != 404 {
		t.Fatalf("cross-key delete: %d", d.status)
	}
	// An uploaded file is not an artifact.
	if g := e.call("GET", "/v1/artifacts/"+fid, key, nil); g.status != 404 {
		t.Fatalf("upload via artifact route: %d", g.status)
	}
	if g := e.call("GET", "/v1/artifacts/"+fid+"/download", key, nil); g.status != 404 {
		t.Fatalf("upload download via artifact route: %d", g.status)
	}
	if d := e.call("DELETE", "/v1/artifacts/"+fid, key, nil); d.status != 404 {
		t.Fatalf("upload delete via artifact route: %d", d.status)
	}
	if g := e.call("GET", "/v1/artifacts", "", nil); g.status != 401 {
		t.Fatalf("no key: %d", g.status)
	}
	if d := e.call("DELETE", "/v1/artifacts/"+aid, key, nil); d.status != 200 {
		t.Fatalf("delete: %d", d.status)
	}
	if g := e.call("GET", "/v1/artifacts/"+aid, key, nil); g.status != 404 {
		t.Fatalf("after delete: %d", g.status)
	}
}

func TestExportRefusals(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) { c.ExportMaxFiles = 2 })
	a := simpleUpload(t, e, key, "a.txt", []byte("a\n"))
	b := simpleUpload(t, e, key, "b.txt", []byte("b\n"))
	c := simpleUpload(t, e, key, "c.txt", []byte("c\n"))
	for _, tc := range []struct {
		body Map
		want int
	}{
		{Map{}, 400},
		{Map{"file_ids": []any{}}, 400},
		{Map{"file_ids": []any{a, b, c}}, 400}, // over ExportMaxFiles
		{Map{"file_ids": []any{a, a}}, 400},    // duplicate
		{Map{"file_ids": []any{"../../etc/passwd"}}, 400},
		{Map{"file_ids": []any{strings.Repeat("0", 32)}}, 404},
		{Map{"file_ids": []any{a}, "filename": 7}, 400},
		{Map{"file_ids": []any{a}, "filename": "../.."}, 400},
	} {
		if r := e.call("POST", "/v1/exports", key, tc.body); r.status != tc.want {
			t.Errorf("%v: %d %s", tc.body, r.status, r.text)
		}
	}
	if r := e.call("GET", "/v1/exports", key, nil); r.status != 405 {
		t.Fatalf("GET exports: %d", r.status)
	}
	// A stored file altered on disk is not exported.
	if err := os.WriteFile(filepath.Join(e.gw.Cfg.AttachmentDir, a), []byte("tampered\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.call("POST", "/v1/exports", key, Map{"file_ids": []any{a}}); r.status != 409 || r.json["error"].(map[string]any)["code"] != "integrity_error" {
		t.Fatalf("tampered: %d %s", r.status, r.text)
	}
	// No temp files are left behind by the refused export.
	entries, _ := os.ReadDir(filepath.Join(e.gw.Cfg.AttachmentDir, "staging"))
	for _, en := range entries {
		if strings.HasPrefix(en.Name(), "export-") {
			t.Fatalf("leftover %s", en.Name())
		}
	}
	// Export capacity: with both gateway-wide slots taken, a new export is refused (429).
	e.gw.uploads.exportSlots <- struct{}{}
	e.gw.uploads.exportSlots <- struct{}{}
	if r := e.call("POST", "/v1/exports", key, Map{"file_ids": []any{b}}); r.status != 429 {
		t.Fatalf("busy: %d %s", r.status, r.text)
	}
	<-e.gw.uploads.exportSlots
	<-e.gw.uploads.exportSlots
	if r := e.call("POST", "/v1/exports", key, Map{"file_ids": []any{b}}); r.status != 201 {
		t.Fatalf("after busy: %d %s", r.status, r.text)
	}
}

func TestExportRefusesQuarantinedFile(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) { c.ScanClamdAddr = "tcp:127.0.0.1:1" }) // scanner unreachable
	id := simpleUpload(t, e, key, "a.txt", []byte("hi\n"))
	if r := e.call("POST", "/v1/exports", key, Map{"file_ids": []any{id}}); r.status != 409 {
		t.Fatalf("quarantined export: %d %s", r.status, r.text)
	}
}

func TestRegisterArtifactAndJobFiles(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) { c.UploadMaxFileBytes = 1 << 20 })
	owner := e.gw.Keys.Authenticate(key).ID
	content := []byte("generated report\n")
	rec, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, JobID: "job-abc123", PeerID: strings.Repeat("a", 40), ModelID: "m",
		Filename: "../report.md"}, bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Filename != "report.md" || rec.Source != SourceGenerated || rec.SHA256 != sha256Hex(content) {
		t.Fatalf("record: %+v", rec)
	}
	l := e.call("GET", "/v1/jobs/job-abc123/files", key, nil)
	if l.status != 200 || len(l.json["data"].([]any)) != 1 {
		t.Fatalf("job files: %d %s", l.status, l.text)
	}
	item := l.json["data"].([]any)[0].(map[string]any)
	if item["job_id"] != "job-abc123" || item["peer_id"] != strings.Repeat("a", 40) || item["download_url"] != "/v1/artifacts/"+rec.ID+"/download" {
		t.Fatalf("item: %v", item)
	}
	if l := e.call("GET", "/v1/artifacts?job_id=job-abc123", key, nil); len(l.json["data"].([]any)) != 1 {
		t.Fatalf("filter: %s", l.text)
	}
	if l := e.call("GET", "/v1/artifacts?job_id=../x", key, nil); l.status != 400 {
		t.Fatalf("bad job filter: %d", l.status)
	}
	other := e.userKey(-1)
	if l := e.call("GET", "/v1/jobs/job-abc123/files", other, nil); l.status != 200 || len(l.json["data"].([]any)) != 0 {
		t.Fatalf("other key job files: %s", l.text)
	}
	if dl := e.call("GET", "/v1/artifacts/"+rec.ID+"/download", key, nil); dl.status != 200 || dl.text != string(content) {
		t.Fatalf("download: %d", dl.status)
	}
	// Refusals: disallowed type, disguised content, too large.
	if _, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "x.html"}, strings.NewReader("<html>")); !errors.Is(err, uploads.ErrType) {
		t.Fatalf("html: %v", err)
	}
	if _, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "x.png"}, strings.NewReader("<html><script>")); !errors.Is(err, uploads.ErrType) {
		t.Fatalf("disguised: %v", err)
	}
	if _, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "big.txt"}, bytes.NewReader(bytes.Repeat([]byte("a"), 1<<20+1))); !errors.Is(err, uploads.ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(e.gw.Cfg.AttachmentDir, "staging"))
	for _, en := range entries {
		if strings.HasPrefix(en.Name(), "artifact-") {
			t.Fatalf("leftover %s", en.Name())
		}
	}
}

func TestArtifactExpiry(t *testing.T) {
	e, key := uploadTestEnv(t, nil)
	owner := e.gw.Keys.Authenticate(key).ID
	rec, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "a.txt", TTL: time.Hour}, strings.NewReader("x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if g := e.call("GET", "/v1/artifacts/"+rec.ID, key, nil); g.status != 200 {
		t.Fatalf("before expiry: %d", g.status)
	}
	// Expire it: hidden at once, deleted by the sweep.
	e.gw.AttachmentStore.mu.Lock()
	e.gw.AttachmentStore.items[rec.ID].ExpiresAtUnix = time.Now().Add(-time.Second).Unix()
	e.gw.AttachmentStore.mu.Unlock()
	for _, p := range []string{"/v1/artifacts/" + rec.ID, "/v1/artifacts/" + rec.ID + "/download", "/v1/files/" + rec.ID} {
		if g := e.call("GET", p, key, nil); g.status != 404 {
			t.Fatalf("%s after expiry: %d", p, g.status)
		}
	}
	if l := e.call("GET", "/v1/files", key, nil); len(l.json["data"].([]any)) != 0 {
		t.Fatalf("expired file listed: %s", l.text)
	}
	if n := e.gw.AttachmentStore.Sweep(time.Now()); n != 1 {
		t.Fatalf("swept %d", n)
	}
	if _, err := os.Stat(filepath.Join(e.gw.Cfg.AttachmentDir, rec.ID)); !os.IsNotExist(err) {
		t.Fatal("expired content still on disk")
	}
}

func TestExportConfigValidation(t *testing.T) {
	for k, v := range map[string]string{"GATEWAY_EXPORT_TTL_SEC": "1", "GATEWAY_EXPORT_MAX_FILES": "0"} {
		env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, k: v}
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
}
