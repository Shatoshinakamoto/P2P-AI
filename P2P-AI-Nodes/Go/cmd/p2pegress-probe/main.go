// Command p2pegress-probe checks, from inside the web runner's network, that the egress proxy is
// the only way out and that it refuses the volunteer's network
// (docs/commands/p2pegress.md, "The probe"; deploy/compose.egress.yml runs it).
//
// It is a test client, not part of the proxy: it runs in its own container that is attached only
// to the internal network, tries what a hostile job would try, and prints one line per check.
//
// Usage: p2pegress-probe
//
// Environment (trust boundary: the person who runs the test):
//
//	P2P_EGRESS_PROBE_PROXY    host:port of the proxy (default egress:3128)
//	P2P_EGRESS_PROBE_ALLOWED  a host the proxy must let through on port 443 (default docs.python.org);
//	                          "-" skips the check on a machine without internet
//	P2P_EGRESS_PROBE_UNLISTED a public host that mode docs must refuse (default example.com);
//	                          "-" skips the check (use it for mode open)
//	P2P_EGRESS_PROBE_PRIVATE  optional: a public DNS name that resolves to a private address, to see
//	                          the address rule work against real DNS; empty skips the check
//
// Output: `ok`, `FAIL` or `warn`, the check and what was seen. Exit 0 when no check failed, 1 otherwise.
//
// Security: sends no secrets and no request bodies; every connection has a 10 s deadline. A
// `warn` marks a weakness of the Docker version, not of the proxy (see the feature page, section 6).
package main

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const timeout = 10 * time.Second

func env(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

// ask sends one request line through the proxy and returns the status and the refusal code.
// method is CONNECT (target host:port) or GET (target an absolute URL).
func ask(proxy, method, target string) (int, string, error) {
	conn, err := net.DialTimeout("tcp", proxy, timeout)
	if err != nil {
		return 0, "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	host := target
	if method == http.MethodGet {
		host = strings.SplitN(strings.TrimPrefix(target, "http://"), "/", 2)[0]
	}
	if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", method, target, host); err != nil {
		return 0, "", err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("X-Egress-Refused"), nil
}

func main() {
	proxy := env("P2P_EGRESS_PROBE_PROXY", "egress:3128")
	allowed := env("P2P_EGRESS_PROBE_ALLOWED", "docs.python.org")
	unlisted := env("P2P_EGRESS_PROBE_UNLISTED", "example.com")
	private := env("P2P_EGRESS_PROBE_PRIVATE", "")
	failed := 0
	report := func(ok bool, check, seen string) {
		word := "ok  "
		if !ok {
			word = "FAIL"
			failed++
		}
		fmt.Printf("%s %s: %s\n", word, check, seen)
	}

	// 1. No way out without the proxy: this container sits on an `internal: true` network.
	for _, addr := range []string{"1.1.1.1:443", "93.184.216.34:80", "[2606:4700:4700::1111]:443"} {
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err == nil {
			conn.Close()
		}
		report(err != nil, "direct connection to "+addr+" is impossible", fmt.Sprint(err))
	}
	// Older Docker engines forward DNS queries of an internal network to the outside. That is a
	// slow side channel the proxy cannot close; it is reported, not failed.
	if addrs, err := net.LookupHost("example.org"); err == nil && len(addrs) > 0 {
		fmt.Println("warn the internal network resolves public names without the proxy (old Docker engine): update Docker")
	} else {
		fmt.Println("ok   the internal network does not resolve public names without the proxy")
	}

	// 2. The proxy refuses the volunteer's network in every spelling.
	refusals := []struct{ method, target string }{
		{http.MethodConnect, "192.168.1.1:443"},
		{http.MethodConnect, "10.0.0.1:443"},
		{http.MethodConnect, "172.17.0.1:443"},
		{http.MethodConnect, "169.254.169.254:443"},
		{http.MethodConnect, "127.0.0.1:443"},
		{http.MethodConnect, "[::1]:443"},
		{http.MethodConnect, "host.docker.internal:443"},
		{http.MethodConnect, "gateway.docker.internal:443"},
		{http.MethodConnect, "localhost:443"},
		{http.MethodConnect, "egress:443"},
		{http.MethodGet, "http://192.168.1.1/"},
		{http.MethodGet, "http://169.254.169.254/latest/meta-data/"},
		{http.MethodGet, "http://host.docker.internal/"},
		{http.MethodGet, "http://2130706433/"},
		{http.MethodConnect, allowedOr(allowed, "example.com") + ":22"},
		{http.MethodConnect, allowedOr(allowed, "example.com") + ":3389"},
		{http.MethodGet, "http://" + allowedOr(allowed, "example.com") + ":8080/"},
	}
	for _, r := range refusals {
		status, code, err := ask(proxy, r.method, r.target)
		seen := fmt.Sprintf("status %d, %s", status, code)
		if err != nil {
			seen = err.Error()
		}
		report(err == nil && status >= 400 && code != "", r.method+" "+r.target+" is refused", seen)
	}
	if private != "" {
		status, code, err := ask(proxy, http.MethodConnect, private+":443")
		report(err == nil && (code == "private_address" || code == "resolve_failed"),
			"a public name that resolves to a private address is refused", fmt.Sprintf("status %d, %s, %v", status, code, err))
	}

	// 3. The mode: an unlisted host is refused (mode docs), a listed one gets a tunnel.
	if unlisted != "-" {
		status, code, err := ask(proxy, http.MethodConnect, unlisted+":443")
		report(err == nil && code == "host_not_listed", "a host that is not on the allow-list is refused",
			fmt.Sprintf("status %d, %s, %v", status, code, err))
	}
	if allowed != "-" {
		status, code, err := ask(proxy, http.MethodConnect, allowed+":443")
		report(err == nil && status == 200, "an allowed host gets a tunnel through the proxy",
			fmt.Sprintf("status %d, %s, %v", status, code, err))
	}

	if failed > 0 {
		fmt.Printf("p2pegress-probe: %d check(s) FAILED\n", failed)
		os.Exit(1)
	}
	fmt.Println("p2pegress-probe: all checks passed")
}

// allowedOr returns the allowed host, or def when the allowed-host check is skipped.
func allowedOr(allowed, def string) string {
	if allowed == "-" {
		return def
	}
	return allowed
}
