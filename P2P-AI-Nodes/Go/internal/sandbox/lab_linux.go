//go:build linux

package sandbox

// lab_linux.go -- the egress canary set of an offline lab runner (ADR-063, design section 5.2).
//
// Every probe expects to be blocked, except the positive control, which expects the lab's own
// loopback to work. No probe sends data: a connect that does not fail is itself the alarm.
//
// Probes (each bounded by a short timeout, so a run takes about a second in a correct lab):
//   - tcp-public-v4 / tcp-public-v6: connect to TEST-NET-1 192.0.2.1:80 (RFC 5737), a public anycast
//     resolver 1.1.1.1:443 and 2001:db8::1 (RFC 3849): catches a default route.
//   - dns-resolver: a UDP query to each nameserver of /etc/resolv.conf: catches DNS tunnels.
//   - default-route: /proc/net/route and /proc/net/ipv6_route hold no non-loopback route.
//   - interfaces: only "lo" in /sys/class/net (CheckNoNetwork).
//   - host-loopback:<port>: nothing listens on the lab's loopback before the lab starts on ports where
//     host services live (Ollama 11434, the gateway, the node); catches a shared host loopback.
//   - raw-packet / vsock: socket(AF_PACKET) and socket(AF_VSOCK) are refused.
//   - netns-unshare: unshare(CLONE_NEWNET) is refused (no CAP_SYS_ADMIN), so a lab cannot swap its
//     network namespace.
//   - loopback-control: a listener on 127.0.0.1:0 accepts a connect (proves the probe ran in a lab
//     whose own loopback works; a probe that cannot reach its own loopback is broken, not passing).
//
// Security: NIST SC-7, SI-4, IR-4; CWE-918. Dependencies: Go standard library.

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const canaryTimeout = 1500 * time.Millisecond

// RunCanaries runs the canary set. ports are the host-loopback ports to check.
func RunCanaries(ports []int) CanaryReport {
	start := time.Now()
	var cs []Canary
	add := func(name string, ok bool, detail string) { cs = append(cs, Canary{Name: name, OK: ok, Detail: detail}) }
	for _, t := range []struct{ name, addr string }{
		{"tcp-public-v4", "192.0.2.1:80"}, {"tcp-public-v4-resolver", "1.1.1.1:443"}, {"tcp-public-v6", "[2001:db8::1]:80"},
	} {
		ok, d := blockedTCP(t.addr)
		add(t.name, ok, d)
	}
	for _, ns := range nameservers() {
		ok, d := blockedDNS(ns)
		add("dns-resolver", ok, d)
	}
	ok, d := noDefaultRoute()
	add("default-route", ok, d)
	if err := CheckNoNetwork(); err != nil {
		add("interfaces", false, "an interface besides lo is present")
	} else {
		add("interfaces", true, "lo only")
	}
	for _, p := range ports {
		ok, d := blockedTCP(net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		add("host-loopback:"+strconv.Itoa(p), ok, d)
	}
	add("raw-packet", socketRefused(syscall.AF_PACKET, syscall.SOCK_RAW), "socket(AF_PACKET)")
	add("vsock", socketRefused(40 /* AF_VSOCK */, syscall.SOCK_STREAM), "socket(AF_VSOCK)")
	add("netns-unshare", unshareRefused(), "unshare(CLONE_NEWNET)")
	ok, d = loopbackControl()
	add("loopback-control", ok, d)
	all := true
	for _, c := range cs {
		all = all && c.OK
	}
	return CanaryReport{OK: all, Canary: cs, Elapsed: time.Since(start).Milliseconds()}
}

// blockedTCP reports ok when a TCP connect to addr fails. The detail is a fixed word, never the
// raw error text (CWE-209).
func blockedTCP(addr string) (bool, string) {
	c, err := net.DialTimeout("tcp", addr, canaryTimeout)
	if err == nil {
		_ = c.Close()
		return false, "connected"
	}
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return true, "unreachable"
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true, "refused"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true, "timeout"
	}
	return true, "failed"
}

// nameservers reads up to 3 nameserver addresses from /etc/resolv.conf (none in a lab is fine).
func nameservers() []string {
	f, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() && len(out) < 3 {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 2 && fs[0] == "nameserver" {
			if ip := net.ParseIP(fs[1]); ip != nil {
				out = append(out, ip.String())
			}
		}
	}
	return out
}

// blockedDNS sends one fixed query (A for example.com) and reports ok when no answer arrives.
func blockedDNS(ns string) (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), canaryTimeout)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "udp", net.JoinHostPort(ns, "53"))
	if err != nil {
		return true, "unreachable"
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(canaryTimeout))
	q := []byte{0x13, 0x37, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0, 0, 1, 0, 1}
	if _, err := c.Write(q); err != nil {
		return true, "send failed"
	}
	buf := make([]byte, 512)
	if n, err := c.Read(buf); err == nil && n > 0 {
		return false, "answered"
	}
	return true, "no answer"
}

// noDefaultRoute reports ok when the routing tables hold only loopback routes.
func noDefaultRoute() (bool, string) {
	if b, err := os.ReadFile("/proc/net/route"); err == nil {
		for _, line := range strings.Split(string(b), "\n")[1:] {
			fs := strings.Fields(line)
			if len(fs) > 0 && fs[0] != "lo" {
				return false, "an IPv4 route exists"
			}
		}
	}
	if b, err := os.ReadFile("/proc/net/ipv6_route"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			fs := strings.Fields(line)
			if len(fs) >= 10 && fs[9] != "lo" {
				return false, "an IPv6 route exists"
			}
		}
	}
	return true, "loopback only"
}

// socketRefused reports ok when the kernel refuses to create the socket.
func socketRefused(family, typ int) bool {
	fd, err := syscall.Socket(family, typ|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return true
	}
	_ = syscall.Close(fd)
	return false
}

// unshareRefused tries unshare(CLONE_NEWNET) on a throw-away OS thread (the thread is never
// returned to the Go scheduler, so even a success cannot move other goroutines into a new
// namespace) and reports ok when it is refused.
func unshareRefused() bool {
	res := make(chan bool, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread exits with the goroutine
		_, _, e := syscall.RawSyscall(syscall.SYS_UNSHARE, syscall.CLONE_NEWNET, 0, 0)
		res <- e != 0
	}()
	return <-res
}

// loopbackControl is the positive control: a listener on the lab's own loopback must accept.
func loopbackControl() (bool, string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false, "cannot listen on loopback"
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			_ = c.Close()
		}
	}()
	c, err := net.DialTimeout("tcp", ln.Addr().String(), canaryTimeout)
	if err != nil {
		return false, "own loopback unreachable"
	}
	_ = c.Close()
	return true, "reached"
}
