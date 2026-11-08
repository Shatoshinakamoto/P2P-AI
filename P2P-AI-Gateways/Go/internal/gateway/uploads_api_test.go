// uploads_api_test.go exercises the /v1/uploads routes, quarantine and the hardened
// /v1/files download end to end over HTTP, including the hostile cases: another key's
// ids, wrong part sizes, digest mismatch, a disguised file type, quota exhaustion, an
// infected file, an unreachable scanner, and a quarantined file used in chat.
package gateway

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// uploadTestEnv starts a gateway with small upload limits (64 KiB parts, 1 MiB files).
func uploadTestEnv(t *testing.T, mod func(*Config)) (*env, string) {
	t.Helper()
	dir := t.TempDir()
	e := setup(t, func(c *Config) {
		c.AttachmentDir = dir
		c.MaxAttachmentBytes = 1 << 20
		c.UploadPartBytes = 64 << 10
		c.UploadMaxFileBytes = 1 << 20
		c.UploadOwnerQuotaBytes = 2 << 20
		c.UploadStagingQuotaBytes = 4 << 20
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
		if mod != nil {
			mod(c)
		}
	})
	if e.gw.initErr != nil {
		t.Fatal(e.gw.initErr)
	}
	t.Cleanup(e.gw.Close)
	return e, e.userKey(-1)
}

// putPart sends one raw part with its digest header.
func putPart(t *testing.T, e *env, key, id string, n int, body []byte, sha string) resp {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/v1/uploads/%s/parts/%d", e.srv.URL, id, n), bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	if sha != "" {
		req.Header.Set("X-Content-SHA256", sha)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	var j Map
	_ = json.Unmarshal(raw, &j)
	return resp{r.StatusCode, j, string(raw), r.Header}
}

// uploadAll creates a session, sends every part and completes it; it returns the
// completion response.
func uploadAll(t *testing.T, e *env, key, name string, content []byte) resp {
	t.Helper()
	cr := e.call("POST", "/v1/uploads", key, Map{"filename": name, "bytes": len(content), "sha256": sha256Hex(content)})
	if cr.status != 201 {
		t.Fatalf("create: %d %s", cr.status, cr.text)
	}
	id := cr.json["id"].(string)
	ps := int(cr.json["part_size"].(float64))
	for n, off := 1, 0; off < len(content); n, off = n+1, off+ps {
		end := min(off+ps, len(content))
		if r := putPart(t, e, key, id, n, content[off:end], sha256Hex(content[off:end])); r.status != 200 {
			t.Fatalf("part %d: %d %s", n, r.status, r.text)
		}
	}
	return e.call("POST", "/v1/uploads/"+id+"/complete", key, nil)
}

func TestUploadSessionHTTPLifecycle(t *testing.T) {
	e, key := uploadTestEnv(t, nil)
	content := bytes.Repeat([]byte("line of text\n"), 12000) // ~152 KiB, 3 parts
	cr := e.call("POST", "/v1/uploads", key, Map{"filename": "../../etc/notes.md", "bytes": len(content), "sha256": sha256Hex(content), "purpose": "chat_input"})
	if cr.status != 201 || cr.json["part_count"] != float64(3) || cr.json["status"] != "open" {
		t.Fatalf("create: %d %s", cr.status, cr.text)
	}
	if cr.json["filename"] != "notes.md" {
		t.Fatalf("filename not sanitized: %v", cr.json["filename"])
	}
	if strings.Contains(cr.text, "owner") || strings.Contains(cr.text, e.gw.Cfg.AttachmentDir) {
		t.Fatalf("response leaks owner or path: %s", cr.text)
	}
	id := cr.json["id"].(string)
	ps := 64 << 10
	p1, p2, p3 := content[:ps], content[ps:2*ps], content[2*ps:]

	other := e.userKey(-1)
	if r := e.call("GET", "/v1/uploads/"+id, other, nil); r.status != 404 {
		t.Fatalf("cross-key get: %d", r.status)
	}
	if r := putPart(t, e, other, id, 1, p1, sha256Hex(p1)); r.status != 404 {
		t.Fatalf("cross-key put: %d", r.status)
	}
	if r := e.call("POST", "/v1/uploads/"+id+"/complete", other, nil); r.status != 404 {
		t.Fatalf("cross-key complete: %d", r.status)
	}
	if r := e.call("DELETE", "/v1/uploads/"+id, other, nil); r.status != 404 {
		t.Fatalf("cross-key delete: %d", r.status)
	}
	if r := e.call("GET", "/v1/uploads/"+id, "", nil); r.status != 401 {
		t.Fatalf("no key: %d", r.status)
	}

	// Wrong sizes and digests.
	if r := putPart(t, e, key, id, 1, append(append([]byte{}, p1...), 'x'), sha256Hex(p1)); r.status != 413 {
		t.Fatalf("oversized part: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 1, p1[:10], sha256Hex(p1[:10])); r.status != 400 {
		t.Fatalf("short part: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 1, p1, ""); r.status != 400 {
		t.Fatalf("missing digest: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 1, p1, sha256Hex(p2)); r.status != 422 {
		t.Fatalf("bad digest: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 4, p3, sha256Hex(p3)); r.status != 400 {
		t.Fatalf("part out of range: %d %s", r.status, r.text)
	}

	if r := putPart(t, e, key, id, 3, p3, sha256Hex(p3)); r.status != 200 {
		t.Fatalf("part 3: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 1, p1, sha256Hex(p1)); r.status != 200 {
		t.Fatalf("part 1: %d %s", r.status, r.text)
	}
	if r := e.call("POST", "/v1/uploads/"+id+"/complete", key, nil); r.status != 409 {
		t.Fatalf("early complete: %d %s", r.status, r.text)
	}
	if r := putPart(t, e, key, id, 2, p2, sha256Hex(p2)); r.status != 200 || r.json["bytes_received"] != float64(len(content)) {
		t.Fatalf("part 2: %d %s", r.status, r.text)
	}
	// Conflicting retry of a stored part.
	if r := putPart(t, e, key, id, 2, p1, sha256Hex(p1)); r.status != 409 {
		t.Fatalf("conflicting retry: %d %s", r.status, r.text)
	}

	done := e.call("POST", "/v1/uploads/"+id+"/complete", key, nil)
	if done.status != 200 || done.json["status"] != "completed" {
		t.Fatalf("complete: %d %s", done.status, done.text)
	}
	file := done.json["file"].(map[string]any)
	fid := file["id"].(string)
	if file["sha256"] != sha256Hex(content) || file["mime_type"] != "text/markdown; charset=utf-8" ||
		file["state"] != "available" || file["scan_status"] != "not_scanned" {
		t.Fatalf("file record: %v", file)
	}
	again := e.call("POST", "/v1/uploads/"+id+"/complete", key, nil)
	if again.status != 200 || again.json["file_id"] != fid {
		t.Fatalf("idempotent complete: %d %s", again.status, again.text)
	}

	// Range download, HEAD and conditional GET.
	dl := e.call("GET", "/v1/files/"+fid+"/content", key, nil, "Range", "bytes=10-19")
	if dl.status != 206 || dl.text != string(content[10:20]) || dl.h.Get("Content-Range") != fmt.Sprintf("bytes 10-19/%d", len(content)) {
		t.Fatalf("range: %d %q %v", dl.status, dl.text, dl.h)
	}
	if dl.h.Get("ETag") != `"`+sha256Hex(content)+`"` || !strings.HasPrefix(dl.h.Get("Content-Disposition"), "attachment;") ||
		dl.h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(dl.h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download headers: %v", dl.h)
	}
	full := e.call("GET", "/v1/files/"+fid+"/content", key, nil)
	if full.status != 200 || full.text != string(content) {
		t.Fatalf("full: %d", full.status)
	}
	if r := e.call("GET", "/v1/files/"+fid+"/content", key, nil, "If-None-Match", `"`+sha256Hex(content)+`"`); r.status != 304 {
		t.Fatalf("conditional: %d", r.status)
	}
	if r := e.call("GET", "/v1/files/"+fid+"/content", key, nil, "Range", "bytes=999999999-"); r.status != 416 {
		t.Fatalf("unsatisfiable range: %d", r.status)
	}
	hreq, _ := http.NewRequest(http.MethodHead, e.srv.URL+"/v1/files/"+fid+"/content", nil)
	hreq.Header.Set("Authorization", "Bearer "+key)
	hr, err := http.DefaultClient.Do(hreq)
	if err != nil {
		t.Fatal(err)
	}
	hr.Body.Close()
	if hr.StatusCode != 200 || hr.ContentLength != int64(len(content)) {
		t.Fatalf("head: %d %d", hr.StatusCode, hr.ContentLength)
	}
	if r := e.call("GET", "/v1/files/"+fid+"/content", other, nil, "Range", "bytes=0-5"); r.status != 404 {
		t.Fatalf("cross-key range: %d", r.status)
	}

	// Staging data is gone after completion.
	if _, err := os.Stat(filepath.Join(e.gw.Cfg.AttachmentDir, "staging", id)); !os.IsNotExist(err) {
		t.Fatalf("staging dir remains: %v", err)
	}
	// Abort of a fresh session.
	cr2 := e.call("POST", "/v1/uploads", key, Map{"filename": "a.txt", "bytes": 5, "sha256": sha256Hex([]byte("hello"))})
	id2 := cr2.json["id"].(string)
	if r := e.call("DELETE", "/v1/uploads/"+id2, key, nil); r.status != 200 {
		t.Fatalf("abort: %d %s", r.status, r.text)
	}
	if r := e.call("GET", "/v1/uploads/"+id2, key, nil); r.status != 404 {
		t.Fatalf("after abort: %d", r.status)
	}
}

func TestUploadSessionHTTPRefusals(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) { c.UploadMaxOpenSessions = 2 })
	sha := sha256Hex([]byte("x"))
	for _, tc := range []struct {
		body Map
		want int
	}{
		{Map{"filename": "a.html", "bytes": 1, "sha256": sha}, 415},
		{Map{"filename": "a.svg", "bytes": 1, "sha256": sha}, 415},
		{Map{"filename": "a.txt", "bytes": 1.5, "sha256": sha}, 400},
		{Map{"filename": "a.txt", "bytes": "1", "sha256": sha}, 400},
		{Map{"filename": "a.txt", "bytes": 0, "sha256": sha}, 400},
		{Map{"filename": "a.txt", "bytes": 1, "sha256": "zz"}, 400},
		{Map{"filename": "", "bytes": 1, "sha256": sha}, 400},
		{Map{"filename": "a.txt", "bytes": 1, "sha256": sha, "purpose": "../x"}, 400},
		{Map{"filename": "a.txt", "bytes": 1, "sha256": sha, "session_id": "a/b"}, 400},
		{Map{"filename": "a.txt", "bytes": 2 << 20, "sha256": sha}, 413},
	} {
		if r := e.call("POST", "/v1/uploads", key, tc.body); r.status != tc.want {
			t.Errorf("%v: %d %s", tc.body, r.status, r.text)
		}
	}
	// Open-session cap.
	for i := 0; i < 2; i++ {
		if r := e.call("POST", "/v1/uploads", key, Map{"filename": "a.txt", "bytes": 1, "sha256": sha}); r.status != 201 {
			t.Fatalf("create %d: %d", i, r.status)
		}
	}
	if r := e.call("POST", "/v1/uploads", key, Map{"filename": "a.txt", "bytes": 1, "sha256": sha}); r.status != 429 {
		t.Fatalf("session cap: %d %s", r.status, r.text)
	}
	// Disguised type: an ELF binary named .txt fails at completion with 415.
	key2 := e.userKey(-1)
	elf := append([]byte("\x7fELF\x02\x01\x01\x00"), bytes.Repeat([]byte{0}, 100)...)
	if r := uploadAll(t, e, key2, "readme.txt", elf); r.status != 415 {
		t.Fatalf("disguised binary: %d %s", r.status, r.text)
	}
	// Simple multipart upload uses the same allow-list.
	body, ct := makeMultipart(t, "file", "page.html", []byte("<html><script>alert(1)</script></html>"))
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/files", body)
	req.Header.Set("Authorization", "Bearer "+key2)
	req.Header.Set("Content-Type", ct)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 415 {
		t.Fatalf("simple html upload: %d", r.StatusCode)
	}
	// Unknown sub-routes and methods.
	if r := e.call("PATCH", "/v1/uploads", key, nil); r.status != 405 {
		t.Fatalf("patch: %d", r.status)
	}
	if r := e.call("GET", "/v1/uploads/not-an-id", key, nil); r.status != 404 {
		t.Fatalf("bad id: %d", r.status)
	}
}

func TestUploadOwnerQuotaCountsStoredFiles(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) {
		c.UploadOwnerQuotaBytes = 1 << 20
	})
	content := bytes.Repeat([]byte("q"), 700<<10)
	if r := uploadAll(t, e, key, "a.txt", content); r.status != 200 {
		t.Fatalf("first: %d %s", r.status, r.text)
	}
	// 700 KiB stored + 700 KiB requested > 1 MiB quota.
	if r := e.call("POST", "/v1/uploads", key, Map{"filename": "b.txt", "bytes": len(content), "sha256": sha256Hex(content)}); r.status != 429 {
		t.Fatalf("quota: %d %s", r.status, r.text)
	}
}

// fakeClamdServer answers every INSTREAM request with reply until the test ends.
func fakeClamdServer(t *testing.T, reply func(data []byte) string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				cmd := make([]byte, 10)
				if _, err := io.ReadFull(c, cmd); err != nil {
					return
				}
				var data bytes.Buffer
				for {
					var hdr [4]byte
					if _, err := io.ReadFull(c, hdr[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(hdr[:])
					if n == 0 {
						break
					}
					if _, err := io.CopyN(&data, c, int64(n)); err != nil {
						return
					}
				}
				_, _ = c.Write([]byte(reply(data.Bytes()) + "\x00"))
			}(c)
		}
	}()
	return "tcp:" + ln.Addr().String()
}

// waitScan polls a file's metadata until its scan status leaves "pending".
func waitScan(t *testing.T, e *env, key, id string) Map {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r := e.call("GET", "/v1/files/"+id, key, nil)
		if r.json["scan_status"] != "pending" {
			return r.json
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
	return nil
}

func TestUploadQuarantineAndScan(t *testing.T) {
	addr := fakeClamdServer(t, func(data []byte) string {
		if bytes.Contains(data, []byte("EICAR")) {
			return "stream: Eicar-Test-Signature FOUND"
		}
		return "stream: OK"
	})
	e, key := uploadTestEnv(t, func(c *Config) { c.ScanClamdAddr = addr })

	clean := []byte("a perfectly normal text file\n")
	done := uploadAll(t, e, key, "clean.txt", clean)
	if done.status != 200 {
		t.Fatalf("complete: %d %s", done.status, done.text)
	}
	cid := done.json["file_id"].(string)
	if f := waitScan(t, e, key, cid); f["state"] != "available" || f["scan_status"] != "clean" {
		t.Fatalf("clean file: %v", f)
	}
	if r := e.call("GET", "/v1/files/"+cid+"/content", key, nil); r.status != 200 || r.text != string(clean) {
		t.Fatalf("clean download: %d", r.status)
	}

	bad := []byte("X5O!P%@AP EICAR test string\n")
	done = uploadAll(t, e, key, "bad.txt", bad)
	bid := done.json["file_id"].(string)
	if f := waitScan(t, e, key, bid); f["state"] != "rejected" || f["scan_status"] != "infected" {
		t.Fatalf("infected file: %v", f)
	}
	if r := e.call("GET", "/v1/files/"+bid+"/content", key, nil); r.status != 409 {
		t.Fatalf("infected download: %d", r.status)
	}
	if _, err := os.Stat(filepath.Join(e.gw.Cfg.AttachmentDir, bid)); !os.IsNotExist(err) {
		t.Fatal("infected content still on disk")
	}
	// A rejected file cannot be sent to a node either.
	e.addNode("a", 24, nil)
	r := e.call("POST", "/v1/chat/completions", key, Map{"model": "m", "messages": []any{Map{"role": "user", "content": "x"}},
		"attachments": []any{bid}, "stream": false})
	if r.status != 409 {
		t.Fatalf("chat with rejected attachment: %d %s", r.status, r.text)
	}
}

func TestUploadScannerDownKeepsQuarantine(t *testing.T) {
	// Nothing listens on this address: every scan fails.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := "tcp:" + ln.Addr().String()
	ln.Close()
	e, key := uploadTestEnv(t, func(c *Config) { c.ScanClamdAddr = addr })
	body, ct := makeMultipart(t, "file", "notes.txt", []byte("hello"))
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/files", body)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", ct)
	hr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(hr.Body)
	hr.Body.Close()
	var up Map
	_ = json.Unmarshal(raw, &up)
	if hr.StatusCode != 201 || up["state"] != "quarantined" {
		t.Fatalf("upload: %d %s", hr.StatusCode, raw)
	}
	id := up["id"].(string)
	if f := waitScan(t, e, key, id); f["state"] != "quarantined" || f["scan_status"] != "error" {
		t.Fatalf("scanner down: %v", f)
	}
	if r := e.call("GET", "/v1/files/"+id+"/content", key, nil); r.status != 409 {
		t.Fatalf("download while quarantined: %d", r.status)
	}
	if got := e.gw.AttachmentStore.PendingScans(); len(got) != 1 || got[0] != id {
		t.Fatalf("pending scans after error: %v", got)
	}
}

func TestUploadConfigValidation(t *testing.T) {
	base := map[string]string{"GATEWAY_ADMIN_KEY": adminKey}
	for k, v := range map[string]string{
		"GATEWAY_UPLOAD_PART_BYTES":         "1",
		"GATEWAY_UPLOAD_SESSION_TTL_SEC":    "1",
		"GATEWAY_UPLOAD_ALLOWED_EXTENSIONS": "txt,html",
		"GATEWAY_SCAN_CLAMD_ADDR":           "http://scanner",
		"GATEWAY_UPLOAD_OWNER_QUOTA_BYTES":  "10",
		"GATEWAY_UPLOAD_MAX_FILE_BYTES":     "1099511627776", // 1 TiB needs > 10000 parts
	} {
		env := map[string]string{k: v}
		for bk, bv := range base {
			env[bk] = bv
		}
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_UPLOAD_ALLOWED_EXTENSIONS": "txt, pdf",
		"GATEWAY_SCAN_CLAMD_ADDR": "unix:/run/clamd.sock", "GATEWAY_UPLOAD_PART_BYTES": "1048576"}
	c, err := ConfigFromEnv(func(s string) string { return env[s] })
	if err != nil || len(c.UploadAllowedExtensions) != 2 || c.UploadPartBytes != 1<<20 {
		t.Fatalf("valid config: %v %+v", err, c.UploadAllowedExtensions)
	}
}
