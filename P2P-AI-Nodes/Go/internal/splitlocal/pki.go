package splitlocal

// pki.go -- the split helper's own small certificate authority, made once by `p2psplit init`.
//
// Purpose: the two stages talk mTLS (each needs a certificate with its SPIFFE peer id), and the gateway container
//   calls the head node over HTTPS at host.docker.internal. All three certificates come from one CA that exists
//   only in memory while init runs: its private key is never written anywhere, so no further certificate can be
//   issued from it (CWE-798, NIST SC-12). Running init again makes a new CA.
// Outputs: PEM files written by the caller: ca.pem, head.pem/head.key, tail.pem/tail.key, https.pem/https.key.
// Security controls:
//   - P-256 ECDSA keys from crypto/rand, SHA-256 signatures (FIPS 186-5, SP 800-131A; NIST SC-13).
//   - Name constraints on the CA (marked critical): it can only vouch for host.docker.internal and
//     host.containers.internal and the loopback range (DNS and IP constraints). The gateway adds
//     this CA to its trust store (SSL_CERT_DIR), and the constraints keep it from ever vouching for another site
//     even if a certificate were forged with it (CWE-295, RFC 5280 4.2.1.10).
//   - pathlen 0, key usage limited to signing certificates; leaves are not CAs and carry only the usages they need.
//   - Random 128-bit serial numbers (CA/B BR 7.1).
// Dependencies: Go standard library only.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/url"
	"time"
)

// HTTPSNames are the DNS names the gateway container uses for this computer (Docker and Podman).
var HTTPSNames = []string{"host.docker.internal", "host.containers.internal"}

// certLife is how long the certificates are valid. Init can be run again at any time to renew them.
const certLife = 2 * 365 * 24 * time.Hour

// Issued holds the PEM output of one init run. The CA key is not in it.
type Issued struct {
	CA                 []byte
	HeadCert, HeadKey  []byte
	TailCert, TailKey  []byte
	HTTPSCert, HTTPKey []byte
}

func serial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
}

func keyPEM(k *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// IssuePKI makes the CA and the three leaf certificates. trustDomain is the SPIFFE trust domain of the stages,
// headID and tailID their peer ids.
func IssuePKI(trustDomain, headID, tailID string) (*Issued, error) {
	now := time.Now().Add(-5 * time.Minute) // small allowance for clock differences
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, errors.New("cannot make the CA key")
	}
	sn, err := serial()
	if err != nil {
		return nil, err
	}
	_, loop, _ := net.ParseCIDR("127.0.0.0/8")
	ca := &x509.Certificate{
		SerialNumber:          sn,
		Subject:               pkix.Name{CommonName: "P2P-AI split helper CA (this computer only)"},
		NotBefore:             now,
		NotAfter:              now.Add(certLife),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		// SECURITY: the CA may only vouch for these names (critical name constraints, CWE-295).
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         HTTPSNames,
		PermittedIPRanges:           []*net.IPNet{loop},
		// No URI name constraint (ADR-038 E5): rustls/webpki, which the NEXUS stage uses, refuses any CA with a URI
		// constraint (it does not implement them, fail closed). The constraint was defence in depth only: the CA
		// key is discarded right after init (below), so no further certificate can be issued from it, and the
		// stages accept only the two SPIFFE ids written into their trust files.
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, errors.New("cannot make the CA certificate")
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return nil, err
	}
	leaf := func(cn string, dns []string, ips []net.IP, uris []*url.URL, eku []x509.ExtKeyUsage) ([]byte, []byte, error) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, nil, err
		}
		sn, err := serial()
		if err != nil {
			return nil, nil, err
		}
		t := &x509.Certificate{
			SerialNumber: sn, Subject: pkix.Name{CommonName: cn}, NotBefore: now, NotAfter: now.Add(certLife),
			BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: eku,
			DNSNames: dns, IPAddresses: ips, URIs: uris,
		}
		der, err := x509.CreateCertificate(rand.Reader, t, caCert, &k.PublicKey, caKey)
		if err != nil {
			return nil, nil, err
		}
		kp, err := keyPEM(k)
		if err != nil {
			return nil, nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), kp, nil
	}
	both := []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}
	lo := []net.IP{net.IPv4(127, 0, 0, 1)}
	out := &Issued{CA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})}
	spiffe := func(id string) []*url.URL {
		return []*url.URL{{Scheme: "spiffe", Host: trustDomain, Path: "/peer/" + id}}
	}
	if out.HeadCert, out.HeadKey, err = leaf(headID, nil, lo, spiffe(headID), both); err != nil {
		return nil, errors.New("cannot make the head certificate")
	}
	if out.TailCert, out.TailKey, err = leaf(tailID, nil, lo, spiffe(tailID), both); err != nil {
		return nil, errors.New("cannot make the tail certificate")
	}
	if out.HTTPSCert, out.HTTPKey, err = leaf("split head node", HTTPSNames, nil, nil,
		[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}); err != nil {
		return nil, errors.New("cannot make the HTTPS certificate")
	}
	// SECURITY: caKey goes out of scope here and is never serialized (CWE-798).
	return out, nil
}
