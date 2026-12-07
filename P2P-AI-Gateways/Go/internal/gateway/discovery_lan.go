package gateway

// discovery_lan.go: LAN discovery, the gateway side (ADR-026 option B, 2026-12-07, docs/features/lan-discovery.md).
// With GATEWAY_DISCOVERY_LAN=on the gateway (1) answers one multicast DNS question, PTR _p2p-ai._tcp.local., with its
// discovery gateway id and node port (package lanfind, shared with the Go node), and (2) serves its current signed
// advert on the node port at GET /v1/discovery/advert. Nodes with node.json "discovery_lan": true find it there,
// check the advert's signature and that the certificate on that connection matches the signed pin, and join it
// directly on the LAN. It works beside GATEWAY_DISCOVERY_ADVERTISE=on (a public gateway that nodes on its own LAN
// reach without hairpin NAT) or alone (a LAN-only gateway that publishes nowhere).
//
// Inputs / trust boundaries: mDNS packets from the LAN and requests to the node port are untrusted; the settings are
// operator input checked by validLANConfig. Outputs: small DNS answers to local askers, the signed advert (public
// data: the same record a directory would hold).
//
// Security controls: off by default (NIST CM-7); needs GATEWAY_DISCOVERY_TLS_PIN=auto, because a LAN node trusts the
// gateway by the signed pin (CWE-295, CWE-345); answers only local source addresses, by unicast, rate-limited
// (lanfind: CWE-406, CWE-400); the advert route is public information behind the node port's pre-auth limits and
// 404s while LAN discovery is off, so a gateway that did not opt in reveals nothing (CWE-200); the interface name is
// allow-listed (CWE-20). The advert is cached for lanAdvertTTL so a flood of requests does not mean a flood of
// signatures (CWE-400).
//
// Dependencies: github.com/shatoshinakamoto/p2p-ai-nodes/go/lanfind (this repository's Go node module).

import (
	"context"
	"errors"
	"log"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/lanfind"
)

// lanAdvertTTL is how long a signed advert is reused for /v1/discovery/advert.
const lanAdvertTTL = 60 * time.Second

var lanIfaceRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,15}$`)

// validLANConfig checks GATEWAY_DISCOVERY_LAN and _IFACE. On needs the node port, a discovery key and the advertised
// pin (the rest of the advert is checked by validDiscoveryConfig).
func validLANConfig(c *Config) error {
	switch c.DiscoveryLAN {
	case "", "off":
		if c.DiscoveryLANIface != "" {
			return errors.New("GATEWAY_DISCOVERY_LAN_IFACE needs GATEWAY_DISCOVERY_LAN=on")
		}
		return nil
	case "on":
	default:
		return errors.New("GATEWAY_DISCOVERY_LAN must be off or on")
	}
	if c.DiscoveryLANIface != "" && !lanIfaceRe.MatchString(c.DiscoveryLANIface) {
		return errors.New("GATEWAY_DISCOVERY_LAN_IFACE must be a network interface name (letters, digits, . _ -, at most 15)")
	}
	// SECURITY: a LAN node trusts this gateway by the pin in its signed advert, so the pin is required (CWE-295).
	if c.DiscoveryTLSPin != "auto" {
		return errors.New("GATEWAY_DISCOVERY_LAN=on needs GATEWAY_DISCOVERY_TLS_PIN=auto (LAN nodes trust the signed certificate pin)")
	}
	return nil
}

// validLANAdvertURL accepts an https URL without user info, query or fragment whose host is a name or an IPv4
// address, private ones included: the URLs of a LAN-only gateway's advert, which is never published to a directory.
// Nodes use the address that answered on the LAN, not these URLs, to connect.
func validLANAdvertURL(raw string) bool {
	if raw == "" || len(raw) > 256 || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Opaque != "" ||
		strings.Contains(raw, "[") {
		return false
	}
	h := u.Hostname()
	if ip := net.ParseIP(h); ip != nil {
		return ip.To4() != nil && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.Equal(net.IPv4(169, 254, 169, 254))
	}
	return h != "" && strings.Trim(strings.ToLower(h), "abcdefghijklmnopqrstuvwxyz0123456789.-") == ""
}

// lanAdvertCache holds the last signed advert for the advert route.
type lanAdvertCache struct {
	mu   sync.Mutex
	text string
	at   time.Time
}

// lanAdvert returns the current signed advert text for GET /v1/discovery/advert, reusing one for lanAdvertTTL.
// Errors (as an API error) while LAN discovery is off or the advert cannot be made.
func (g *Gateway) lanAdvert() (string, *apiErr) {
	if g.disc == nil || g.Cfg.DiscoveryLAN != "on" {
		return "", newErr(404, "LAN discovery is off", "not_found")
	}
	c := &g.lanCache
	c.mu.Lock()
	defer c.mu.Unlock()
	now := g.disc.now()
	if c.text != "" && now.Sub(c.at) < lanAdvertTTL && now.Sub(c.at) >= 0 {
		return c.text, nil
	}
	if g.NodePublicKeyHex() == "" {
		return "", newErr(503, "the node port is not up yet", "unavailable")
	}
	models, nodes := g.disc.summary()
	text, err := g.disc.advertText(now.Unix(), models, nodes)
	if err != nil || len(text) > 4096 {
		log.Printf("discovery lan: advert not served (%v, %d bytes)", err, len(text))
		return "", newErr(503, "advert unavailable", "unavailable")
	}
	c.text, c.at = text, now
	return text, nil
}

// startLANDiscovery opens the mDNS socket and answers LAN discovery questions until the gateway stops. Nothing
// happens while GATEWAY_DISCOVERY_LAN is off.
// Errors: the socket could not be opened (another responder without SO_REUSEADDR, or no multicast interface).
func (g *Gateway) startLANDiscovery() error {
	if g.disc == nil || g.Cfg.DiscoveryLAN != "on" {
		return nil
	}
	port, err := strconv.Atoi(nodeListenPort(g.Cfg.NodeListen))
	if err != nil {
		return errors.New("GATEWAY_DISCOVERY_LAN: the node port is not a number")
	}
	var ifi *net.Interface
	if g.Cfg.DiscoveryLANIface != "" {
		if ifi, err = net.InterfaceByName(g.Cfg.DiscoveryLANIface); err != nil {
			return errors.New("GATEWAY_DISCOVERY_LAN_IFACE: no such interface")
		}
	}
	pc, err := net.ListenMulticastUDP("udp4", ifi, lanfind.GroupV4)
	if err != nil {
		return errors.New("GATEWAY_DISCOVERY_LAN: cannot listen for multicast DNS on UDP 5353")
	}
	return g.serveLANDiscovery(pc, port)
}

// serveLANDiscovery answers on pc (the multicast socket, or a test's loopback socket) until the gateway stops.
func (g *Gateway) serveLANDiscovery(pc net.PacketConn, port int) error {
	info := lanfind.Info{GatewayID: g.disc.id, Port: port}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-g.stop
		cancel()
		_ = pc.Close()
	}()
	go func() {
		if err := lanfind.Serve(ctx, pc, info, log.Printf); err != nil && ctx.Err() == nil {
			log.Printf("discovery lan: answering stopped: %v", err)
		}
	}()
	log.Printf("discovery lan: answering on the LAN (gateway_id=%s, node port %d)", g.disc.id, port)
	return nil
}
