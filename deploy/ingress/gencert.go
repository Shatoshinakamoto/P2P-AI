// gencert.go -- `ingress gencert`: creates a LOCAL certificate authority and one server certificate
// signed by it, for the single-host "everything" bundle (docs/features/everything-bundle.md).
//
// Purpose: lets an operator serve the web app and the API over HTTPS on their own machine without
// openssl or any download: the same pinned ingress image that terminates TLS can also make the
// certificate. Output layout under --dir:
//
//	ca/ca.pem       the CA certificate (public; import it into the browser/OS trust store)
//	ca/ca.key       the CA private key, mode 0600. Keep it out of the server mount; delete it if no
//	                further certificates are needed.
//	server/tls.crt  the server certificate (leaf, then CA), mounted read-only into the ingress
//	server/tls.key  the server private key, mode 0600
//
// Inputs: --dir, --names (comma list of DNS names and IP addresses, allow-listed below), --days.
// Security: ECDSA P-256 keys from crypto/rand (NIST SP 800-57, SC-12, SC-13), SHA-256 signatures,
// CA limited to signing server certificates (MaxPathLen 0, key usage CertSign), leaf limited to
// server authentication, key files created 0600 with O_EXCL so an existing key is never
// overwritten or read through a symlink (CWE-732, CWE-59), names validated (CWE-20).
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// dnsNameRE allows letters, digits, dots and hyphens, 1-253 characters (host names only).
var dnsNameRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// parseNames splits a comma list into DNS names and IPs. At least one name is required, at most 16.
func parseNames(list string) ([]string, []net.IP, error) {
	var dns []string
	var ips []net.IP
	for _, n := range strings.Split(list, ",") {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if ip := net.ParseIP(n); ip != nil {
			ips = append(ips, ip)
		} else if dnsNameRE.MatchString(n) && !strings.Contains(n, "..") {
			dns = append(dns, n)
		} else {
			return nil, nil, fmt.Errorf("invalid name %q", n)
		}
	}
	if len(dns)+len(ips) == 0 || len(dns)+len(ips) > 16 {
		return nil, nil, errors.New("give 1 to 16 names")
	}
	return dns, ips, nil
}

// writeNew creates path with the given mode and refuses to touch an existing file or symlink.
func writeNew(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func serial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
}

// generateLocalCA writes the CA and the server certificate under dir (see the file header).
func generateLocalCA(dir, names string, days int, now time.Time) error {
	dns, ips, err := parseNames(names)
	if err != nil {
		return err
	}
	if days < 1 || days > 397 {
		return errors.New("days must be 1 to 397 (browsers refuse longer server certificates)")
	}
	for _, sub := range []string{"ca", "server"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caSerial, err := serial()
	if err != nil {
		return err
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          caSerial,
		Subject:               pkix.Name{CommonName: "P2P-AI local CA", Organization: []string{"P2P-AI local"}},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(0, 0, 825),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	// The leaf is signed with the parsed CA certificate, not the template: only the parsed certificate
	// carries the Subject Key Identifier that Go generated, and Go copies it into the leaf's Authority Key
	// Identifier. SECURITY: RFC 5280 4.2.1.1 requires that extension in every certificate a CA issues, and
	// strict verifiers (OpenSSL X509_STRICT, the Python 3.13+ default context) refuse a leaf without it, which
	// would push operators toward turning verification off (CWE-295).
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leafSerial, err := serial()
	if err != nil {
		return err
	}
	cn := "localhost"
	if len(dns) > 0 {
		cn = dns[0]
	}
	leafTmpl := &x509.Certificate{
		SerialNumber:          leafSerial,
		Subject:               pkix.Name{CommonName: cn},
		DNSNames:              dns,
		IPAddresses:           ips,
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(0, 0, days),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	pemOf := func(typ string, der []byte) []byte { return pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}) }
	keyPEM := func(k *ecdsa.PrivateKey) ([]byte, error) {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return nil, err
		}
		return pemOf("PRIVATE KEY", der), nil
	}
	caKeyPEM, err := keyPEM(caKey)
	if err != nil {
		return err
	}
	leafKeyPEM, err := keyPEM(leafKey)
	if err != nil {
		return err
	}
	chain := append(pemOf("CERTIFICATE", leafDER), pemOf("CERTIFICATE", caDER)...)
	// SECURITY: private keys 0600; certificates are public (0644). O_EXCL: never overwrite.
	for _, w := range []struct {
		path string
		data []byte
		mode os.FileMode
	}{
		{filepath.Join(dir, "ca", "ca.key"), caKeyPEM, 0o600},
		{filepath.Join(dir, "ca", "ca.pem"), pemOf("CERTIFICATE", caDER), 0o644},
		{filepath.Join(dir, "server", "tls.key"), leafKeyPEM, 0o600},
		{filepath.Join(dir, "server", "tls.crt"), chain, 0o644},
	} {
		if err := writeNew(w.path, w.data, w.mode); err != nil {
			return fmt.Errorf("%s: %w (remove the folder to start over)", w.path, err)
		}
	}
	return nil
}
