package gateway

// client_ip_test.go -- tests of the client address behind trusted proxies (client_ip.go): spoofed headers from
// untrusted clients, the rightmost-untrusted rule, malformed and oversized headers, and the settings checks.

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func gwWithProxies(t *testing.T, proxies, header string) *Gateway {
	t.Helper()
	env := map[string]string{"GATEWAY_TRUSTED_PROXIES": proxies, "GATEWAY_CLIENT_IP_HEADER": header}
	c, err := parseEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return &Gateway{Cfg: c}
}

func TestClientIPDefaultIgnoresHeaders(t *testing.T) {
	// SECURITY: with no trusted proxy a client cannot pick its own address (CWE-348).
	g := gwWithProxies(t, "", "")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.7:4000"
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.Header.Set("CF-Connecting-IP", "203.0.113.9")
	if got := g.clientIP(r); got != "198.51.100.7" {
		t.Fatalf("got %q", got)
	}
}

func TestClientIPForwardedFor(t *testing.T) {
	g := gwWithProxies(t, "172.31.0.0/24, 10.0.0.5", "x-forwarded-for")
	cases := []struct{ remote, xff, want string }{
		{"172.31.0.2:1", "203.0.113.9", "203.0.113.9"},                                 // trusted proxy forwards a client
		{"172.31.0.2:1", "1.1.1.1, 203.0.113.9", "203.0.113.9"},                        // a client-typed entry in front is ignored
		{"172.31.0.2:1", "203.0.113.9, 10.0.0.5", "203.0.113.9"},                       // two trusted hops
		{"198.51.100.7:1", "203.0.113.9", "198.51.100.7"},                              // untrusted sender: header ignored
		{"172.31.0.2:1", "not-an-ip", "172.31.0.2"},                                    // malformed: proxy address
		{"172.31.0.2:1", "203.0.113.9:80", "172.31.0.2"},                               // ports refused
		{"172.31.0.2:1", "fe80::1%eth0", "172.31.0.2"},                                 // zones refused
		{"172.31.0.2:1", "10.0.0.5", "172.31.0.2"},                                     // only proxies: own address
		{"172.31.0.2:1", "", "172.31.0.2"},                                             // no header
		{"172.31.0.2:1", "2001:db8::1", "2001:db8::1"},                                 // IPv6 client
		{"[::ffff:172.31.0.2]:1", "203.0.113.9", "203.0.113.9"},                        // IPv4-mapped proxy address
		{"172.31.0.2:1", strings.Repeat("203.0.113.9,", 40) + "1.2.3.4", "172.31.0.2"}, // too many entries
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.xff != "" {
			r.Header.Set("X-Forwarded-For", tc.xff)
		}
		if got := g.clientIP(r); got != tc.want {
			t.Errorf("remote %s xff %q: got %q, want %q", tc.remote, tc.xff, got, tc.want)
		}
	}
}

func TestClientIPSingleValueHeader(t *testing.T) {
	g := gwWithProxies(t, "172.31.250.10", "cf-connecting-ip")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.31.250.10:5"
	r.Header.Set("CF-Connecting-IP", "203.0.113.9")
	r.Header.Set("X-Forwarded-For", "1.1.1.1") // not the chosen header: ignored
	if got := g.clientIP(r); got != "203.0.113.9" {
		t.Fatalf("got %q", got)
	}
	r.Header.Add("CF-Connecting-IP", "1.1.1.1") // two values: not believed
	if got := g.clientIP(r); got != "172.31.250.10" {
		t.Fatalf("two values: got %q", got)
	}
	r2 := httptest.NewRequest("GET", "/", nil)
	r2.RemoteAddr = "172.31.250.11:5" // next address: not trusted
	r2.Header.Set("CF-Connecting-IP", "203.0.113.9")
	if got := g.clientIP(r2); got != "172.31.250.11" {
		t.Fatalf("untrusted neighbour: got %q", got)
	}
}

func TestTrustedProxiesSettingsAreStrict(t *testing.T) {
	for _, bad := range []string{"0.0.0.0/0", "::/0", "example.org", "10.0.0.1/33", "fe80::1%eth0", strings.Repeat("10.0.0.1,", 33)} {
		if _, err := parseEnv(func(k string) string { return map[string]string{"GATEWAY_TRUSTED_PROXIES": bad}[k] }); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := parseEnv(func(k string) string { return map[string]string{"GATEWAY_CLIENT_IP_HEADER": "forwarded"}[k] }); err == nil {
		t.Error("unknown header accepted")
	}
}
