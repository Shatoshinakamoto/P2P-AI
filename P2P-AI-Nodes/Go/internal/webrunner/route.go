package webrunner

// route.go -- the web runner's start-up check that it has no way out of its own.
//
// Purpose: the layout is the control. The web runner must sit on a Docker network marked
// `internal: true`, where the kernel has no default route, so that the egress proxy is the only
// path to anywhere. An operator who attaches it to an ordinary network by mistake would give a
// future browser tool (which may ignore proxy settings) a direct line to the volunteer's LAN.
// The runner therefore looks at its own routing table and refuses to start when it finds a
// default route (NIST SC-7, CM-6; CWE-1188: fail closed on an unsafe default).
//
// What it reads: /proc/net/route (IPv4) and /proc/net/ipv6_route (IPv6), both kernel text. It
// sends no packet. Limits: it sees a default route, not a route to a single outside prefix, and
// it exists on Linux only (the runner is a Linux container on every host system).

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// hasDefaultRouteV4 reports whether the text of /proc/net/route holds a default route that is up.
func hasDefaultRouteV4(table string) bool {
	for i, line := range strings.Split(table, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 8 {
			continue // the header line, or a line that is not a route
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil {
			continue
		}
		// Destination 0.0.0.0 with mask 0.0.0.0, and RTF_UP (0x1).
		if f[1] == "00000000" && f[7] == "00000000" && flags&0x1 != 0 {
			return true
		}
	}
	return false
}

// hasDefaultRouteV6 reports whether the text of /proc/net/ipv6_route holds a usable default
// route. The kernel's own "unreachable" default (on device lo, flag RTF_REJECT) does not count.
func hasDefaultRouteV6(table string) bool {
	for _, line := range strings.Split(table, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		flags, err := strconv.ParseUint(f[8], 16, 32)
		if err != nil {
			continue
		}
		if strings.Trim(f[0], "0") == "" && f[1] == "00" && f[9] != "lo" && flags&0x200 == 0 && flags&0x1 != 0 {
			return true
		}
	}
	return false
}

// CheckNoDefaultRoute returns nil when this network namespace has no default route, and an
// error that says what to change otherwise. A routing table that cannot be read is an error too
// (fail closed).
func CheckNoDefaultRoute() error {
	v4, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return errors.New("cannot read the routing table (/proc/net/route); the web runner needs Linux")
	}
	if hasDefaultRouteV4(string(v4)) {
		return errors.New("this container has a default route; the web runner must be attached only to a network marked `internal: true`")
	}
	// IPv6 may be switched off: then the file does not exist and there is no IPv6 route.
	if v6, err := os.ReadFile("/proc/net/ipv6_route"); err == nil && hasDefaultRouteV6(string(v6)) {
		return errors.New("this container has an IPv6 default route; the web runner must be attached only to a network marked `internal: true`")
	}
	return nil
}
