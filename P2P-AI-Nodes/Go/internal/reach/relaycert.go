package reach

// relaycert.go: the self-signed certificate of a volunteer relay (2026-12-07, docs/features/volunteer-relay.md).
// A volunteer with a public address or a forwarded port can run a relay for gateways behind NAT without a domain
// name or a public CA: the relay makes one P-256 key and a self-signed certificate once, keeps them owner-only in its
// state folder, and publishes its URL as https://<host>:<port>/pin/<SHA-256 of the certificate>. Gateways and nodes
// that dial it trust that one certificate (relayTLS); the pin travels inside the gateway's signed advert, so a
// directory cannot swap it.
//
// Inputs: the state folder (operator input) and the relay's public host name or IP address.
// Outputs: the TLS certificate and its pin.
// Security controls: key from crypto/rand (CWE-338), P-256 ECDSA (FIPS 186-5); files created with O_EXCL and mode
// 0600 in a folder that must not be writable by others, read back with size caps (CWE-732, CWE-59, CWE-400); a
// name that does not match the stored certificate is refused rather than silently reissued (the pin would change and
// every advert naming it would break, so a new pin is an explicit operator act: delete the folder). Dependencies: Go
// standard library.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"
)

const (
	relayCertFile = "relay-cert.pem"
	relayKeyFile  = "relay-key.pem"
	// relayCertYears: a pinned certificate is checked by its hash, not its dates, so it lives long; a new one means
	// a new pin and new adverts.
	relayCertYears = 10
	maxPEMBytes    = 16 << 10
)

// CertPin is the SHA-256 (64 lowercase hex) of a DER certificate, the value a pinned relay URL carries.
func CertPin(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// PinnedRelayURL is the URL gateways and nodes use for a self-signed relay: https://host:port/pin/<pin>.
func PinnedRelayURL(host string, port int, pin string) string {
	return "https://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/pin/" + pin
}

// LoadOrCreateRelayCert returns the relay's self-signed certificate for name (a host name or an IP address) from dir,
// creating dir, the key and the certificate on first use. It returns the certificate and its pin.
//
// Errors: dir unusable (writable by others, not a folder), files unreadable, or a stored certificate for another name.
func LoadOrCreateRelayCert(dir, name string) (tls.Certificate, string, error) {
	if dir == "" || name == "" || len(name) > 253 {
		return tls.Certificate{}, "", errors.New("reach: relay certificate needs a folder and a name")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return tls.Certificate{}, "", errors.New("reach: cannot create the relay state folder")
	}
	st, err := os.Lstat(dir)
	// SECURITY: the folder must be a real folder that others cannot write (CWE-732, CWE-59).
	if err != nil || !st.IsDir() || (runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0) {
		return tls.Certificate{}, "", errors.New("reach: the relay state folder must be a folder not writable by others")
	}
	certPath, keyPath := filepath.Join(dir, relayCertFile), filepath.Join(dir, relayKeyFile)
	if _, err := os.Lstat(certPath); errors.Is(err, os.ErrNotExist) {
		if err := createRelayCert(certPath, keyPath, name); err != nil {
			return tls.Certificate{}, "", err
		}
	}
	certPEM, err1 := readCapped(certPath)
	keyPEM, err2 := readCapped(keyPath)
	if err1 != nil || err2 != nil {
		return tls.Certificate{}, "", errors.New("reach: cannot read the relay certificate or key")
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil || len(cert.Certificate) == 0 {
		return tls.Certificate{}, "", errors.New("reach: the relay certificate or key is not valid")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil || !certNames(leaf, name) {
		return tls.Certificate{}, "", errors.New("reach: the stored relay certificate is for another name; delete the state folder to make a new one (its pin changes)")
	}
	return cert, CertPin(cert.Certificate[0]), nil
}

// certNames reports whether leaf names exactly name (as an IP SAN for an address, a DNS SAN otherwise).
func certNames(leaf *x509.Certificate, name string) bool {
	if ip := net.ParseIP(name); ip != nil {
		return slices.ContainsFunc(leaf.IPAddresses, ip.Equal)
	}
	return slices.Contains(leaf.DNSNames, name)
}

func createRelayCert(certPath, keyPath, name string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader) // SECURITY: CSPRNG (CWE-338)
	if err != nil {
		return errors.New("reach: random source failed")
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return errors.New("reach: random source failed")
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "p2p-ai volunteer relay"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(relayCertYears, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(name); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{name}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return errors.New("reach: cannot make the relay certificate")
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return errors.New("reach: cannot encode the relay key")
	}
	// Key first: a crash between the two leaves no certificate, so the next start makes both again.
	if err := writeNew(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder})); err != nil {
		return err
	}
	return writeNew(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// writeNew creates path owner-only and refuses to replace anything (O_EXCL; SECURITY: CWE-59, CWE-732). A leftover
// key file from an interrupted start is replaced, because its certificate was never written or published.
func writeNew(path string, data []byte) error {
	if filepath.Base(path) == relayKeyFile {
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.New("reach: cannot create " + filepath.Base(path))
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		return errors.New("reach: cannot write " + filepath.Base(path))
	}
	return nil
}

func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxPEMBytes+1))
	if err != nil || len(b) > maxPEMBytes {
		return nil, errors.New("too large")
	}
	return b, nil
}
