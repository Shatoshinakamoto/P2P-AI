// File: internal/reach/portmap.go
// Purpose: router port mapping for the punch socket (ADR-026 phase 4, ladder rank 3): the gateway agent asks its own
//
//	home router to forward one UDP port to it, with PCP (RFC 6887) first and NAT-PMP (RFC 6886) as the fallback, and
//	offers the mapped public address as its first punch candidate. A mapped port is endpoint-independent, so a punch
//	works even when the dialer sits behind a symmetric NAT that STUN alone cannot beat. Opt-in (off by default).
//
// Inputs: the router address (from the command line, or the default route in /proc/net/route on Linux) and the
//
//	router's UDP replies on port 5351. Outputs: one mapping on the router, renewed at half its lifetime and deleted
//	(lifetime 0) when the agent stops; the mapped address as a candidate.
//
// Trust boundary: the LAN router. Its replies are untrusted input (CWE-20): only replies from the router's own address
//
//	and port are read (a connected UDP socket), sizes, version, opcode, result, the PCP nonce and the internal port are
//	checked, and the mapped address must pass the same candidate rules as any other (CWE-918).
//
// Security controls (risk R9 of docs/features/nat-traversal-design.md): only the agent's own ports are ever mapped:
//
//	the punch socket's UDP port and, with --punch-tcp (phase 4b), the agent's TLS-over-TCP listener on the same port
//	number (never a gateway or other service port, never a range); a short lease (10 minutes, capped at the requested lifetime) so
//	a crashed agent leaves no lasting hole; the lease is deleted on a clean stop; requests go only to a private-range
//	router (never across the internet); a bounded retry schedule (RFC 6887 section 8.1.1 style, 3 tries) (CWE-400).
//	NIST SP 800-53 SC-7 (boundary protection: the opening is narrow and short-lived), AC-6 (least privilege).
//
// Dependencies: Go standard library only (crypto/rand for the PCP nonce, CSPRNG per NIST SP 800-90A).
package reach

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	portMapPort     = 5351             // PCP and NAT-PMP server port (RFC 6887 section 19.1, RFC 6886 section 3)
	portMapLifetime = 10 * time.Minute // requested lease; renewed at half-life
	portMapMinLife  = 60 * time.Second // a shorter granted lease is refused (it would mean constant renewals)
	portMapTries    = 3                // tries per protocol: 250 ms, 500 ms, 1 s
	portMapDelWait  = 2 * time.Second  // budget for the delete on stop

	pcpVersion  = 2
	pcpOpMap    = 1
	pcpProtoUDP = 17
	pcpProtoTCP = 6  // phase 4b: the agent's own TLS-over-TCP listener (punch.go startTCP)
	pcpReqLen   = 60 // 24-byte header + 36-byte MAP body
	pcpUnsupp   = 1  // UNSUPP_VERSION: a NAT-PMP-only router answers a PCP request with this (RFC 6887 section 9)

	natpmpOpAddr = 0
	natpmpOpUDP  = 1
	natpmpOpTCP  = 2 // RFC 6886 section 3.3: opcode 2 maps a TCP port
)

// ErrPortMapUnsupported means the router answered neither PCP nor NAT-PMP (most often: UPnP only, or turned off).
var ErrPortMapUnsupported = errors.New("reach: the router does not answer PCP or NAT-PMP")

// ParsePortMap reads the --portmap setting: "" or "off" (no mapping), "auto" (the default route's router, Linux), or
// a router IPv4 address. It returns the router's PCP/NAT-PMP address, or the zero value for off.
//
// Security: only a private-range IPv4 router is accepted, so mapping requests never leave the LAN (CWE-918, NIST
// SC-7); IPv6 PCP is not supported yet (an IPv6 host usually needs no mapping for UDP to be reachable).
func ParsePortMap(s string) (netip.AddrPort, error) {
	switch s {
	case "", "off":
		return netip.AddrPort{}, nil
	case "auto":
		a, err := defaultRouter("/proc/net/route")
		if err != nil {
			return netip.AddrPort{}, err
		}
		return netip.AddrPortFrom(a, portMapPort), nil
	}
	a, err := netip.ParseAddr(s)
	// SECURITY: canonical text, IPv4, private range (RFC 1918) or shared CGNAT space; nothing public (CWE-20).
	if err != nil || a.String() != s || !a.Is4() || !(a.IsPrivate() || isCGNAT(a)) {
		return netip.AddrPort{}, errors.New("reach: --portmap is off, auto, or the router's private IPv4 address")
	}
	return netip.AddrPortFrom(a, portMapPort), nil
}

// defaultRouter reads the IPv4 default route's gateway from a /proc/net/route style file.
//
// Security: the file is the kernel's own table; the result still has to be a private IPv4 address.
func defaultRouter(path string) (netip.Addr, error) {
	f, err := os.Open(path)
	if err != nil {
		return netip.Addr{}, errors.New("reach: --portmap auto needs Linux (/proc/net/route); give the router address")
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// Iface Destination Gateway Flags ...; addresses are 8 hex digits in host (little-endian) order.
		fl := strings.Fields(sc.Text())
		if len(fl) < 4 || fl[1] != "00000000" {
			continue
		}
		var flags uint64
		if _, err := fmt.Sscanf(fl[3], "%x", &flags); err != nil || flags&0x3 != 0x3 { // RTF_UP | RTF_GATEWAY
			continue
		}
		b, err := hex.DecodeString(fl[2])
		if err != nil || len(b) != 4 {
			continue
		}
		a := netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]})
		if a.IsPrivate() || isCGNAT(a) {
			return a, nil
		}
		return netip.Addr{}, errors.New("reach: the default router is not a private address; --portmap off")
	}
	return netip.Addr{}, errors.New("reach: no IPv4 default route for --portmap auto")
}

// portMapper keeps one mapping (UDP, or TCP for phase 4b) alive on the router.
type portMapper struct {
	router   netip.AddrPort
	internal uint16 // the agent's own port (punch socket, or its TCP listener on the same number): nothing else (R9)
	tcp      bool   // false = UDP (the punch socket), true = TCP (the agent's TLS-over-TCP listener, phase 4b)
	logf     func(format string, args ...any)
	allowLB  bool // loopback router and mapped address (tests only)
	lifetime time.Duration

	mu    sync.Mutex
	ext   netip.AddrPort
	proto string // "pcp" or "natpmp"
	nonce [12]byte
	done  chan struct{}
}

// startPortMap maps internal on the router and keeps the lease alive until ctx ends, then deletes it. It returns at
// once; the first mapping is made in the background and shows up in external() when it succeeds. tcp picks the
// protocol: false maps the UDP punch socket, true the agent's own TLS-over-TCP listener (phase 4b).
//
// Security: callers pass only the agent's own socket port; there is no way to name another host or a range (R9).
func startPortMap(ctx context.Context, router netip.AddrPort, internal uint16, tcp, allowLoopback bool,
	logf func(string, ...any)) *portMapper {
	m := &portMapper{router: router, internal: internal, tcp: tcp, logf: logf, allowLB: allowLoopback,
		lifetime: portMapLifetime, done: make(chan struct{})}
	// SECURITY: one random nonce for the agent's life ties renewals and the delete to this mapping (RFC 6887 11.1).
	if _, err := rand.Read(m.nonce[:]); err != nil {
		close(m.done)
		return m
	}
	go m.run(ctx)
	return m
}

// external returns the mapped public address while a lease is held.
func (m *portMapper) external() (netip.AddrPort, bool) {
	if m == nil {
		return netip.AddrPort{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ext, m.ext.IsValid()
}

// wait blocks until the lease is deleted after ctx ended (bounded by portMapDelWait).
func (m *portMapper) wait() {
	if m != nil {
		<-m.done
	}
}

func (m *portMapper) run(ctx context.Context) {
	defer close(m.done)
	retry := 30 * time.Second
	for {
		next := retry
		ext, life, proto, err := m.request(ctx, m.lifetime)
		if err == nil {
			m.mu.Lock()
			first := !m.ext.IsValid() || m.ext != ext
			m.ext, m.proto = ext, proto
			m.mu.Unlock()
			if first {
				// The mapped address is the agent's own public address, which the relay and rendezvous see anyway;
				// it is not logged, so logs carry no addresses (CWE-532).
				m.logf("reach portmap kind=map transport=%s outcome=ok proto=%s lifetime=%ds", m.transport(), proto,
					int(life.Seconds()))
			}
			next, retry = life/2, 30*time.Second
		} else if ctx.Err() == nil {
			m.mu.Lock()
			had := m.ext.IsValid()
			m.ext, m.proto = netip.AddrPort{}, "" // try both protocols again next time
			m.mu.Unlock()
			m.logf("reach portmap kind=map transport=%s outcome=failed had_lease=%t err=%q", m.transport(), had,
				err.Error())
			if errors.Is(err, ErrPortMapUnsupported) && !had {
				next = 10 * time.Minute // the router does not speak it: ask again rarely
			} else if retry < 5*time.Minute {
				retry *= 2
			}
		}
		select {
		case <-ctx.Done():
			m.release()
			return
		case <-time.After(next):
		}
	}
}

// release deletes the lease (lifetime 0) so no hole stays open after the agent stops (R9).
func (m *portMapper) release() {
	m.mu.Lock()
	held := m.ext.IsValid()
	m.ext = netip.AddrPort{}
	m.mu.Unlock()
	if !held {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), portMapDelWait)
	defer cancel()
	_, _, _, err := m.request(ctx, 0)
	m.logf("reach portmap kind=delete transport=%s outcome=%s", m.transport(),
		map[bool]string{true: "ok", false: "failed"}[err == nil])
}

// transport names the mapped protocol in log lines: "udp" or "tcp".
func (m *portMapper) transport() string {
	if m.tcp {
		return "tcp"
	}
	return "udp"
}

// pcpProto is the PCP protocol number of this mapping (IANA: 17 UDP, 6 TCP).
func (m *portMapper) pcpProto() byte {
	if m.tcp {
		return pcpProtoTCP
	}
	return pcpProtoUDP
}

// natpmpOp is the NAT-PMP mapping opcode of this mapping (RFC 6886: 1 UDP, 2 TCP).
func (m *portMapper) natpmpOp() byte {
	if m.tcp {
		return natpmpOpTCP
	}
	return natpmpOpUDP
}

// request maps (lifetime > 0) or deletes (lifetime 0) with the protocol that worked last, else PCP then NAT-PMP.
func (m *portMapper) request(ctx context.Context, lifetime time.Duration) (netip.AddrPort, time.Duration, string, error) {
	if !m.router.IsValid() || !(m.router.Addr().IsPrivate() || isCGNAT(m.router.Addr()) ||
		(m.allowLB && m.router.Addr().IsLoopback())) {
		return netip.AddrPort{}, 0, "", errors.New("reach: portmap router must be a private address") // CWE-918
	}
	// SECURITY: a connected socket: the kernel drops datagrams from anything but the router's address and port, so an
	// off-path sender cannot inject an answer (CWE-345).
	c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(m.router))
	if err != nil {
		return netip.AddrPort{}, 0, "", err
	}
	defer c.Close()
	m.mu.Lock()
	proto := m.proto
	m.mu.Unlock()
	if proto != "natpmp" {
		ext, life, err := m.pcp(ctx, c, lifetime)
		if err == nil || !errors.Is(err, ErrPortMapUnsupported) || proto == "pcp" {
			return ext, life, "pcp", err
		}
	}
	ext, life, err := m.natpmp(ctx, c, lifetime)
	return ext, life, "natpmp", err
}

// exchange sends req up to portMapTries times with doubling waits and returns the first reply check accepts.
func exchange(ctx context.Context, c *net.UDPConn, req []byte, check func([]byte) (bool, error)) error {
	buf := make([]byte, 1100) // RFC 6887: PCP messages are at most 1100 bytes
	wait := 250 * time.Millisecond
	for i := 0; i < portMapTries && ctx.Err() == nil; i++ {
		if _, err := c.Write(req); err != nil {
			return err
		}
		deadline := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		_ = c.SetReadDeadline(deadline)
		for {
			n, err := c.Read(buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					break
				}
				// ICMP port unreachable on a connected socket: nothing listens on 5351.
				return ErrPortMapUnsupported
			}
			if ok, err := check(buf[:n]); ok || err != nil {
				return err
			}
			// Not an answer to this request (wrong size, opcode or nonce): keep reading until the deadline.
		}
		wait *= 2
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrPortMapUnsupported
}

// grantedLife checks a granted lifetime against the request: never longer than asked (R9), and long enough to use.
func grantedLife(got uint32, asked time.Duration) (time.Duration, error) {
	life := time.Duration(got) * time.Second
	if asked == 0 {
		return 0, nil
	}
	if life > asked {
		life = asked // SECURITY: a router granting more than asked is clamped; we renew on our own schedule (R9)
	}
	if life < portMapMinLife {
		return 0, fmt.Errorf("reach: router granted only %ds", got)
	}
	return life, nil
}

// pcp runs one PCP MAP exchange (RFC 6887 section 11) for the port m.internal (UDP, or TCP for phase 4b).
func (m *portMapper) pcp(ctx context.Context, c *net.UDPConn, lifetime time.Duration) (netip.AddrPort, time.Duration, error) {
	local, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.AddrPort{}, 0, errors.New("reach: no local address")
	}
	client := local.AddrPort().Addr().Unmap()
	req := make([]byte, pcpReqLen)
	req[0], req[1] = pcpVersion, pcpOpMap
	binary.BigEndian.PutUint32(req[4:8], uint32(lifetime/time.Second))
	cl16 := netip.AddrFrom16(client.As16()).As16() // IPv4-mapped IPv6 (RFC 6887 section 5)
	copy(req[8:24], cl16[:])
	copy(req[24:36], m.nonce[:])
	req[36] = m.pcpProto()
	binary.BigEndian.PutUint16(req[40:42], m.internal)
	// Suggest the same external port as the internal one (a hint only); external IP ::ffff:0.0.0.0 = any IPv4.
	if lifetime > 0 {
		binary.BigEndian.PutUint16(req[42:44], m.internal)
	}
	req[54], req[55] = 0xff, 0xff
	var ext netip.AddrPort
	var life time.Duration
	err := exchange(ctx, c, req, func(r []byte) (bool, error) {
		if len(r) >= 4 && r[0] == 0 && r[1] == 128 {
			return true, ErrPortMapUnsupported // a NAT-PMP answer to our PCP request (version 0)
		}
		// SECURITY: exact size, version, response bit + MAP, our nonce, protocol and port (CWE-20, CWE-345).
		if len(r) != pcpReqLen || r[1] != 0x80|pcpOpMap || string(r[24:36]) != string(m.nonce[:]) ||
			r[36] != m.pcpProto() || binary.BigEndian.Uint16(r[40:42]) != m.internal {
			if len(r) >= 4 && r[1] == 0x80|pcpOpMap && r[3] == pcpUnsupp {
				return true, ErrPortMapUnsupported
			}
			return false, nil
		}
		if r[0] != pcpVersion || r[3] == pcpUnsupp {
			return true, ErrPortMapUnsupported
		}
		if r[3] != 0 {
			return true, fmt.Errorf("reach: PCP result code %d", r[3])
		}
		var err error
		if life, err = grantedLife(binary.BigEndian.Uint32(r[4:8]), lifetime); err != nil || lifetime == 0 {
			return true, err
		}
		var ip [16]byte
		copy(ip[:], r[44:60])
		ext = netip.AddrPortFrom(netip.AddrFrom16(ip).Unmap(), binary.BigEndian.Uint16(r[42:44]))
		return true, m.checkExt(ext)
	})
	return ext, life, err
}

// natpmp runs the NAT-PMP external-address query and one mapping request, UDP or TCP (RFC 6886 sections 3.2, 3.3).
func (m *portMapper) natpmp(ctx context.Context, c *net.UDPConn, lifetime time.Duration) (netip.AddrPort, time.Duration, error) {
	var ip netip.Addr
	if lifetime > 0 {
		err := exchange(ctx, c, []byte{0, natpmpOpAddr}, func(r []byte) (bool, error) {
			if len(r) != 12 || r[0] != 0 || r[1] != 128+natpmpOpAddr {
				return false, nil
			}
			if rc := binary.BigEndian.Uint16(r[2:4]); rc != 0 {
				return true, fmt.Errorf("reach: NAT-PMP result code %d", rc)
			}
			ip = netip.AddrFrom4([4]byte(r[8:12]))
			return true, nil
		})
		if err != nil {
			return netip.AddrPort{}, 0, err
		}
	}
	req := make([]byte, 12)
	req[1] = m.natpmpOp()
	binary.BigEndian.PutUint16(req[4:6], m.internal)
	if lifetime > 0 {
		binary.BigEndian.PutUint16(req[6:8], m.internal)
	}
	binary.BigEndian.PutUint32(req[8:12], uint32(lifetime/time.Second))
	var ext netip.AddrPort
	var life time.Duration
	err := exchange(ctx, c, req, func(r []byte) (bool, error) {
		// SECURITY: exact size, opcode (so a UDP answer never stands for a TCP request) and our internal port (CWE-20).
		if len(r) != 16 || r[0] != 0 || r[1] != 128+m.natpmpOp() || binary.BigEndian.Uint16(r[8:10]) != m.internal {
			return false, nil
		}
		if rc := binary.BigEndian.Uint16(r[2:4]); rc != 0 {
			return true, fmt.Errorf("reach: NAT-PMP result code %d", rc)
		}
		var err error
		if life, err = grantedLife(binary.BigEndian.Uint32(r[12:16]), lifetime); err != nil || lifetime == 0 {
			return true, err
		}
		ext = netip.AddrPortFrom(ip, binary.BigEndian.Uint16(r[10:12]))
		return true, m.checkExt(ext)
	})
	return ext, life, err
}

// checkExt refuses a mapped address that could not work as a public candidate.
//
// Security: the same rules as every candidate (no unspecified, multicast, link-local; loopback only in tests,
// CWE-918); a private or CGNAT answer means a second NAT outside the router, where the mapping does not help.
func (m *portMapper) checkExt(ext netip.AddrPort) error {
	a := ext.Addr()
	if ext.Port() == 0 || !a.Is4() || !candAllowed(a, m.allowLB) {
		return errors.New("reach: router gave an unusable mapped address")
	}
	if !m.allowLB && isHostCand(a) {
		return errors.New("reach: the router is behind another NAT (its public address is private); mapping skipped")
	}
	return nil
}
