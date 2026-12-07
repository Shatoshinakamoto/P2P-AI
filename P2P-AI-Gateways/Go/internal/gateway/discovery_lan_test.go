// discovery_lan_test.go: LAN discovery, gateway side (ADR-026 option B): settings, the signed advert on the node
// port, and the multicast DNS answer (on a loopback socket). Security tests: the pin is required, a LAN-only gateway
// takes no directories, the interface name is allow-listed, and the advert route is 404 while LAN discovery is off.
package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/lanfind"
)

func lanCfg(t *testing.T) Config {
	c := discCfg()
	dir := t.TempDir()
	c.TLSCert, c.TLSKey = filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	writePair(t, c.TLSCert, c.TLSKey, "gw.example.org")
	c.DiscoveryAdvertise, c.DiscoveryDirectories, c.DiscoveryLAN, c.DiscoveryTLSPin = "off", nil, "on", "auto"
	c.DiscoveryPublicURL, c.DiscoveryAttachURL = "https://192.168.1.10:8080", "https://192.168.1.10:8090"
	return c
}

func TestLANDiscoveryConfig(t *testing.T) {
	good := lanCfg(t)
	if err := validDiscoveryConfig(&good); err != nil {
		t.Fatalf("LAN-only config refused: %v", err)
	}
	both := lanCfg(t)
	both.DiscoveryAdvertise, both.DiscoveryDirectories = "on", []string{"https://dir.example.org"}
	both.DiscoveryPublicURL, both.DiscoveryAttachURL = "https://gw.example.org", "https://gw.example.org:8090"
	if err := validDiscoveryConfig(&both); err != nil {
		t.Fatalf("LAN beside advertising refused: %v", err)
	}
	bad := map[string]func(c *Config){
		"no pin":              func(c *Config) { c.DiscoveryTLSPin = "off" },
		"bad switch":          func(c *Config) { c.DiscoveryLAN = "yes" },
		"bad interface":       func(c *Config) { c.DiscoveryLANIface = "eth0; rm -rf /" },
		"long interface":      func(c *Config) { c.DiscoveryLANIface = strings.Repeat("e", 16) },
		"directories alone":   func(c *Config) { c.DiscoveryDirectories = []string{"https://dir.example.org"} },
		"hub url alone":       func(c *Config) { c.DiscoveryHubURL = "https://hub.example.org" },
		"http lan url":        func(c *Config) { c.DiscoveryPublicURL = "http://192.168.1.10:8080" },
		"metadata lan url":    func(c *Config) { c.DiscoveryAttachURL = "https://169.254.169.254:8090" },
		"query in lan url":    func(c *Config) { c.DiscoveryAttachURL = "https://192.168.1.10:8090/?x=1" },
		"no key file":         func(c *Config) { c.DiscoveryKeyFile = "" },
		"interface, lan off":  func(c *Config) { c.DiscoveryLAN, c.DiscoveryLANIface = "off", "eth0" },
		"advertise, bad urls": func(c *Config) { c.DiscoveryAdvertise, c.DiscoveryDirectories = "on", []string{"https://dir.example.org"} },
	}
	for name, mod := range bad {
		c := lanCfg(t)
		mod(&c)
		if err := validDiscoveryConfig(&c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_DISCOVERY_LAN": "ON", "GATEWAY_DISCOVERY_LAN_IFACE": "eth0"}
	pc, err := parseEnv(func(k string) string { return env[k] })
	if err != nil || pc.DiscoveryLAN != "on" || pc.DiscoveryLANIface != "eth0" {
		t.Fatalf("parsed %q %q (%v)", pc.DiscoveryLAN, pc.DiscoveryLANIface, err)
	}
}

func TestLANDiscoveryServesTheAdvertAndAnswers(t *testing.T) {
	off := setupAttach(t, nil)
	if r, err := http.Get(off.node.URL + "/v1/discovery/advert"); err != nil || r.StatusCode != 404 {
		t.Fatalf("advert route open while LAN discovery is off: %v %v", r, err)
	}
	base := lanCfg(t)
	ae := setupAttach(t, func(c *Config) {
		c.TLSCert, c.TLSKey, c.DiscoveryTLSPin, c.DiscoveryLAN = base.TLSCert, base.TLSKey, "auto", "on"
		c.DiscoveryKeyFile = filepath.Join(t.TempDir(), "disc-key")
		c.DiscoveryPublicURL, c.DiscoveryAttachURL = base.DiscoveryPublicURL, base.DiscoveryAttachURL
		c.DiscoveryEnrollment = "closed"
	})
	if ae.gw.disc == nil {
		t.Fatal("LAN-only discovery did not create the advert key")
	}
	r, err := http.Get(ae.node.URL + "/v1/discovery/advert")
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("advert route: %v %v", r, err)
	}
	raw, _ := io.ReadAll(r.Body)
	r.Body.Close()
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m["gateway_id"] != ae.gw.disc.id || len(m["tls_pin_sha256"].(string)) != 64 || m["sig"] == "" {
		t.Fatalf("advert: %s", raw)
	}
	// The same advert is served again within the cache time (one signature per minute at most).
	r2, _ := http.Get(ae.node.URL + "/v1/discovery/advert")
	raw2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if string(raw2) != string(raw) {
		t.Fatal("advert re-signed inside the cache time")
	}
	// The multicast DNS answer, on a loopback socket instead of UDP 5353.
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if err := ae.gw.serveLANDiscovery(pc, 8090); err != nil {
		t.Fatal(err)
	}
	q, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer q.Close()
	found, err := lanfind.Query(context.Background(), q, pc.LocalAddr(), 500*time.Millisecond, 4)
	if err != nil || len(found) != 1 || found[0].GatewayID != ae.gw.disc.id || found[0].Port != 8090 {
		t.Fatalf("LAN answer: %+v %v", found, err)
	}
}
