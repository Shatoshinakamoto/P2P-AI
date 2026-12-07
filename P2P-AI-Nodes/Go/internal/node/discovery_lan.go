package node

// discovery_lan.go: LAN discovery for the Go node (ADR-026 option B, 2026-12-07, docs/features/lan-discovery.md).
// With node.json "discovery_lan": true (discovery suggest or auto), Discover also asks the local network once over
// multicast DNS (package lanfind) which gateways are here, fetches each one's signed advert straight from it
// (GET https://<LAN address>:<node port>/v1/discovery/advert), and adds those that check out, reached at their LAN
// address. A gateway on the same LAN is then found and joined without a directory and without hairpin NAT.
//
// Inputs / trust boundaries: mDNS answers and the fetched adverts are untrusted LAN input. Outputs: discovery entries
// whose attach and probe URLs are the answering address and port.
//
// Security controls:
//   - An mDNS answer is only a hint. A gateway is kept only when its advert passes verifyAdvert (Ed25519 signature,
//     strict shape, expiry), names the same gateway id as the answer, carries a signed TLS pin (tls_pin_sha256), and
//     the certificate the gateway served on that very connection has exactly that pin (constant time). A LAN device
//     that spoofs answers cannot pass this without the gateway's discovery key (CWE-345, CWE-295, CWE-290).
//   - Every connection goes only to the answer's source address and port, which must be a loopback, private or
//     link-local address (never the metadata address); the dialer refuses anything else, and nothing in a record
//     can redirect it (CWE-918). No redirects are followed (CWE-601).
//   - Bounded: at most lanMaxGateways answers, a 1.5 s listen window, 4 KiB adverts, 5 s connect and 10 s request
//     timeouts (CWE-400).
//   - The advert fetch skips chain verification on purpose (SECURITY-WARNING below) because the pin is not known
//     yet; the pin check after verifyAdvert closes that gap before any entry is used.
//   - Off by default (NIST CM-7); "off" discovery with discovery_lan is refused, not ignored (CWE-1188).
//
// Dependencies: this module's lanfind package (golang.org/x/net/dns/dnsmessage) and the Go standard library.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/lanfind"
)

const (
	lanMaxGateways = 16
	lanListen      = 1500 * time.Millisecond
)

// lanGroup is where the question goes: the mDNS group, or a test's loopback responder.
var lanGroup net.Addr = lanfind.GroupV4

// lanClient returns an HTTP client that can only reach ip:port (the answer's source), with no redirects, short
// timeouts and no keep-alives. tlsCfg sets the TLS rules (pin-only after the advert, or the capture config before).
// Security: the dial control compares the exact address and port, so DNS, redirects or a record cannot steer the
// connection anywhere else (CWE-918, CWE-601).
func lanClient(ip net.IP, port int, tlsCfg *tls.Config) *http.Client {
	want := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		if address != want {
			return errors.New("address not allowed")
		}
		return nil
	}}
	tr := &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 5 * time.Second, DisableKeepAlives: true,
		MaxResponseHeaderBytes: 16 << 10, TLSClientConfig: tlsCfg, Proxy: nil}
	return &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// lanAdvert fetches and checks one gateway's advert from its LAN address. It returns the advert with its attach
// and probe URLs set to the LAN address (relays cleared: the path is direct), or a short reason.
func lanAdvert(ctx context.Context, f lanfind.Found, now func() time.Time) (*advert, string) {
	var (
		mu       sync.Mutex
		seenLeaf string
	)
	// SECURITY-WARNING: chain and name checks are skipped for this one GET because the gateway's pin is not known
	// yet (a LAN gateway usually has its own private CA). The served leaf is recorded and must equal the pin inside
	// the signed advert below, so a device that intercepts the connection is caught (CWE-295 handled by the pin).
	capture := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true, //nolint:gosec // pin checked after the signature, see above
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			mu.Lock()
			seenLeaf = hex.EncodeToString(sum[:])
			mu.Unlock()
			return nil
		}}
	base := f.BaseURL()
	body, err := getLimited(ctx, lanClient(f.IP, f.Port, capture), base+"/v1/discovery/advert", adMaxBytes)
	if err != nil {
		return nil, "lan: advert not fetched"
	}
	// A LAN gateway may name private addresses in its own advert (it is not published to directories), so the
	// endpoint rules allow them here; the entry uses the answering address anyway.
	a, reason := verifyAdvert(string(body), now().Unix(), true)
	if a == nil {
		return nil, "lan: " + reason
	}
	mu.Lock()
	leaf := seenLeaf
	mu.Unlock()
	switch {
	case a.GatewayID != f.GatewayID:
		return nil, "lan: advert is for another gateway"
	case a.TLSPin == "":
		return nil, "lan: advert has no certificate pin"
	case subtle.ConstantTimeCompare([]byte(a.TLSPin), []byte(leaf)) != 1:
		// SECURITY: the certificate on this connection is not the one the gateway signed (CWE-295, CWE-345).
		return nil, "lan: certificate does not match the signed pin"
	}
	a.Attach = base + "/"
	a.Probe = base + "/v1/probe"
	a.Relays, a.Rendezvous = nil, nil
	a.lan = f
	return a, ""
}

// lanAdverts asks the LAN once and returns the gateways whose adverts check out, by advert id. Reasons for refused
// answers go into rejected under "lan:<id>" (never record text).
func lanAdverts(ctx context.Context, now func() time.Time, rejected map[string]string) map[string]*advert {
	out := map[string]*advert{}
	pc, err := net.ListenUDP("udp4", nil)
	if err != nil {
		rejected["lan"] = "cannot open a UDP socket"
		return out
	}
	defer pc.Close()
	found, err := lanfind.Query(ctx, pc, lanGroup, lanListen, lanMaxGateways)
	if err != nil {
		rejected["lan"] = "question not sent"
		return out
	}
	for _, f := range found {
		if _, dup := out[f.GatewayID]; dup {
			continue // the first address that answered and checked out wins
		}
		a, reason := lanAdvert(ctx, f, now)
		if a == nil {
			rejected["lan:"+f.GatewayID] = reason
			continue
		}
		out[f.GatewayID] = a
	}
	return out
}

// lanProbeClient is the client probeMedian uses for a LAN entry: only its address, trust by the signed pin (added
// by probeMedian through pinnedProbeClient).
func lanProbeClient(a *advert) *http.Client {
	return lanClient(a.lan.IP, a.lan.Port, &tls.Config{MinVersion: tls.VersionTLS12})
}

// errLANNeedsDiscovery is returned by validateDiscoveryConfig for discovery_lan without suggest or auto.
var errLANNeedsDiscovery = errors.New("discovery_lan needs discovery suggest or auto")
