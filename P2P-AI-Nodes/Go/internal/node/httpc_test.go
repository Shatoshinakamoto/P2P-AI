package node

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestOllamaTLSUsesDedicatedCA(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			t.Fatalf("unexpected path %s", r.URL.Path)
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewClient(tc.url, tc.tls, time.Second); err == nil {
				t.Fatal("invalid TLS configuration accepted")
			}
		})
	}
}
