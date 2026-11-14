// certreload.go -- the gateway's TLS certificate, reloaded from disk when the files change.
//
// Purpose: GATEWAY_TLS_CERT and GATEWAY_TLS_KEY used to be read once at start, so a short-lived
// certificate (ACME, an internal CA with 24-hour certificates, cert-manager) needed a restart
// on every renewal. The three TLS listeners (API, node attachment, federation hub) now share one
// certReloader whose GetCertificate re-checks the two files at most every certCheckInterval and
// loads the new pair when either file's modification time or size changed.
//
// Inputs: the two PEM files named by the operator (trusted configuration, not client input).
// Outputs: the *tls.Certificate served in each new handshake. Connections already open keep the
// certificate they were made with.
//
// Security:
//   - the first load must succeed, or the listener does not start (fail closed, CWE-636);
//   - a broken or half-written new pair (the cert and key do not match, bad PEM) is refused by
//     tls.LoadX509KeyPair; the last good pair stays in service and the failure is logged once per
//     file change, so a bad renewal never takes the gateway down or serves a mismatched key
//     (NIST SC-12, SC-17, CWE-295);
//   - the file stat runs at most once per interval and only from the handshake path, so a client
//     cannot make the gateway re-read the files faster than that (CWE-400);
//   - TLS 1.2 minimum stays in every listener's tls.Config (NIST SC-8, SP 800-52r2).
//
// Dependencies: standard library only (crypto/tls, crypto/x509, os, sync).
package gateway

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"os"
	"sync"
	"time"
)

// certCheckInterval is how often a handshake may re-stat the certificate files. A var so tests
// can shorten it.
var certCheckInterval = 10 * time.Second

// fileStamp is what decides that a file changed: modification time and size.
type fileStamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) (fileStamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{mod: st.ModTime(), size: st.Size()}, nil
}

// certReloader serves the current certificate and swaps in a new one when the files change.
type certReloader struct {
	certFile, keyFile string

	mu        sync.Mutex
	cert      *tls.Certificate
	certStamp fileStamp
	keyStamp  fileStamp
	badStamp  [2]fileStamp // stamps of a pair that failed to load (logged once, retried on change)
	lastCheck time.Time
}

// newCertReloader loads the pair once. An error here stops the listener (fail closed).
func newCertReloader(certFile, keyFile string) (*certReloader, error) {
	if certFile == "" || keyFile == "" {
		return nil, errors.New("GATEWAY_TLS_CERT and GATEWAY_TLS_KEY are both required")
	}
	r := &certReloader{certFile: certFile, keyFile: keyFile}
	cs, err := stampOf(certFile)
	if err != nil {
		return nil, err
	}
	ks, err := stampOf(keyFile)
	if err != nil {
		return nil, err
	}
	c, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	r.cert, r.certStamp, r.keyStamp, r.lastCheck = &c, cs, ks, time.Now()
	logCertLoaded("loaded", &c)
	return r, nil
}

// logCertLoaded logs the leaf's subject and expiry (public data, no key material).
func logCertLoaded(verb string, c *tls.Certificate) {
	if len(c.Certificate) == 0 {
		return
	}
	if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil {
		log.Printf("tls certificate %s (subject=%q not_after=%s)", verb, leaf.Subject.CommonName, leaf.NotAfter.UTC().Format(time.RFC3339))
	}
}

// maybeReload re-stats the files when the interval has passed and loads a changed pair.
// The caller holds r.mu.
func (r *certReloader) maybeReload(now time.Time) {
	if now.Sub(r.lastCheck) < certCheckInterval {
		return
	}
	r.lastCheck = now
	cs, err1 := stampOf(r.certFile)
	ks, err2 := stampOf(r.keyFile)
	if err1 != nil || err2 != nil {
		// A file is missing for a moment (a renewal tool replacing it): keep serving the last good pair.
		return
	}
	if cs == r.certStamp && ks == r.keyStamp {
		return
	}
	if r.badStamp == [2]fileStamp{cs, ks} {
		return // this exact pair already failed; wait for the next change
	}
	c, err := tls.LoadX509KeyPair(r.certFile, r.keyFile)
	if err != nil {
		// SECURITY: a bad renewal keeps the last good pair in service (fail safe, no outage).
		r.badStamp = [2]fileStamp{cs, ks}
		log.Printf("tls certificate reload failed, keeping the current one: %v", err)
		return
	}
	r.cert, r.certStamp, r.keyStamp, r.badStamp = &c, cs, ks, [2]fileStamp{}
	logCertLoaded("reloaded", &c)
}

// GetCertificate is the tls.Config hook: the current pair, refreshed when the files changed.
func (r *certReloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.maybeReload(time.Now())
	return r.cert, nil
}

// serverTLSConfig is the tls.Config every gateway TLS listener uses: TLS 1.2 minimum and the
// shared reloading certificate. The reloader is made once, on the first call.
//
// SECURITY: TLS 1.2 minimum (NIST SC-8, SP 800-52r2); a first-load failure is returned so the
// listener refuses to start (fail closed).
func (g *Gateway) serverTLSConfig() (*tls.Config, error) {
	g.certOnce.Do(func() { g.certs, g.certErr = newCertReloader(g.Cfg.TLSCert, g.Cfg.TLSKey) })
	if g.certErr != nil {
		return nil, g.certErr
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: g.certs.GetCertificate}, nil
}
