package node

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOllamaTLSUsesDedicatedCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	}))
	defer server.Close()

	cert := server.Certificate()
	if cert == nil {
		t.Fatal("test server certificate missing")
	}
	if _, err := x509.ParseCertificate(cert.Raw); err != nil {
		t.Fatal(err)
	}
	caPath := filepath.Join(t.TempDir(), "ollama-ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}

	if NewOllamaMustNotTrustUnknownCA(t, server.URL) {
		t.Fatal("default client unexpectedly trusted test CA")
	}
	ol, err := NewOllamaWithTLS(server.URL, TLSConfig{CAFile: caPath})
	if err != nil {
		t.Fatal(err)
	}
	if !ol.Alive() {
		t.Fatal("Ollama request failed with configured CA")
	}
}

func NewOllamaMustNotTrustUnknownCA(t *testing.T, endpoint string) bool {
	t.Helper()
	ol, err := NewOllama(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	return ol.Alive()
}

func TestHTTPClientDoesNotFollowRedirects(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()

	client, err := NewClient(redirect.URL, TLSConfig{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.JSON(http.MethodPost, "/api/chat", map[string]any{"prompt": "private"}, map[string]string{"Authorization": "Bearer secret"})
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusTemporaryRedirect {
		t.Fatalf("expected redirect response to be returned, got %v", err)
	}
	if got := targetHits.Load(); got != 0 {
		t.Fatalf("redirect target received %d requests", got)
	}
}

func TestTLSConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		url  string
		tls  TLSConfig
	}{
		{"tls over plaintext", "http://127.0.0.1:11434", TLSConfig{CAFile: "ca.pem"}},
		{"key without certificate", "https://ollama.example", TLSConfig{ClientKeyFile: "client.key"}},
		{"malformed pin", "https://ollama.example", TLSConfig{PinSHA256: "not-a-pin"}},
		{"malformed backup pin", "https://ollama.example", TLSConfig{PinSHA256: strings.Repeat("a", 64) + ",bad"}},
		{"empty pin entry", "https://ollama.example", TLSConfig{PinSHA256: strings.Repeat("a", 64) + ","}},
		{"too many pins", "https://ollama.example", TLSConfig{PinSHA256: strings.Repeat(strings.Repeat("a", 64)+",", 4) + strings.Repeat("a", 64)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewClient(tc.url, tc.tls, time.Second); err == nil {
				t.Fatal("invalid TLS configuration accepted")
			}
		})
	}
}

// TestBackupPins: pin_sha256 may list the current certificate and backups (NODE-SPEC 10).
// Any listed pin passes; a list without the server's leaf fails, and the chain check still
// runs (a matching pin never replaces it).
func TestBackupPins(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	}))
	defer server.Close()
	cert := server.Certificate()
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(cert.Raw)
	leaf := hex.EncodeToString(sum[:])
	other := strings.Repeat("0", 64)
	colons := strings.ToUpper(leaf[:2]) + ":" + leaf[2:]
	for _, tc := range []struct {
		name, pins string
		ca         string
		ok         bool
	}{
		{"single pin", leaf, caPath, true},
		{"leaf is the backup", other + ", " + colons, caPath, true},
		{"leaf is the current one", leaf + "," + other, caPath, true},
		{"leaf not listed", other + "," + strings.Repeat("1", 64), caPath, false},
		{"pin matches but the chain is not trusted", leaf, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ol, err := NewOllamaWithTLS(server.URL, TLSConfig{CAFile: tc.ca, PinSHA256: tc.pins})
			if err != nil {
				t.Fatal(err)
			}
			if ol.Alive() != tc.ok {
				t.Fatalf("pins %q: alive=%v, want %v", tc.pins, !tc.ok, tc.ok)
			}
		})
	}
}
