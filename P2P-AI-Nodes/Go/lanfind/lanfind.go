// Package lanfind is LAN discovery of P2P-AI gateways over multicast DNS (ADR-026 option B, 2026-12-07,
// docs/features/lan-discovery.md). A gateway answers one DNS-SD question, PTR _p2p-ai._tcp.local., with its gateway
// id and node port; a node asks once, collects the answers for a short time, and then fetches each gateway's signed
// advert over HTTPS. The answer is only a hint: the node trusts nothing until the signed advert checks out.
//
// It is a small subset of mDNS (RFC 6762) and DNS-SD (RFC 6763), not a general responder:
//   - The gateway answers only the one service question, only to askers with a loopback, private (RFC 1918, ULA) or
//     link-local source address, and only by unicast to the asker (RFC 6762 section 5.4 "QU" and section 6.7 legacy
//     unicast). It never sends announcements or multicast answers.
//   - The node takes the gateway's address from the source of the answer packet, not from A/AAAA records, so a
//     record cannot point the node at a third host (CWE-918).
//
// Inputs / trust boundaries: every packet on the LAN is untrusted (any device can send or spoof one). Outputs:
// small DNS answers (gateway) and a bounded list of (address, port, gateway id) hints (node).
//
// Security controls: DNS messages parsed with golang.org/x/net/dns/dnsmessage, a vetted parser, packets capped at
// 1500 bytes (CWE-20, CWE-400); answers only to local source addresses and at most answersPerSecond in all, each
// smaller than the question allows to grow (no reflection amplification off the LAN, CWE-406, NIST SC-5); the node
// keeps at most max hints with exact formats (40 lowercase hex id, port 1-65535) and drops metadata addresses
// (169.254.169.254) and the unspecified address (CWE-918); no names, models or other data leave the gateway in the
// answer, only the public gateway id (a hash of a public key) and a port (CWE-200).
//
// Dependencies: golang.org/x/net v0.62.0 (dns/dnsmessage, already in go.sum through quic-go; OSV checked 2026-12-07,
// no advisories).
package lanfind

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Service is the DNS-SD service name gateways answer for.
const Service = "_p2p-ai._tcp.local."

// GroupV4 is the IPv4 mDNS group and port (RFC 6762).
var GroupV4 = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

const (
	maxPacket        = 1500
	answersPerSecond = 20
	// classQU is the "unicast response" bit of a question's class (RFC 6762 section 5.4).
	classQU = 0x8000
)

var gatewayIDRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Info is what a gateway answers with: its discovery gateway id (40 lowercase hex) and its node port.
type Info struct {
	GatewayID string
	Port      int
}

// Found is one answer a node received: the address the answer came from, the announced port and gateway id.
type Found struct {
	IP        net.IP
	Port      int
	GatewayID string
}

// LocalSource reports whether ip is an address a LAN asker or answerer may have: loopback, private (10/8,
// 172.16/12, 192.168/16, fc00::/7) or link-local, but never the cloud metadata address or an unspecified,
// multicast or public address.
//
// Security: keeps both the responder and the node to the local network (CWE-918, CWE-406).
func LocalSource(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4(169, 254, 169, 254)) {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// instanceName is the gateway's DNS-SD instance name: the first 12 characters of its id under the service.
func instanceName(id string) string { return id[:12] + "." + Service }

// Serve answers LAN discovery questions on pc until ctx ends or pc is closed. info must hold a 40 lowercase hex
// gateway id and a port 1-65535. logf (may be nil) gets one line per refused or failed packet kind, never contents.
//
// Errors: a bad info, or the read error that ended the loop (nil when ctx ended).
//
// Security: see the package comment; the global token bucket caps answers at answersPerSecond (CWE-400).
func Serve(ctx context.Context, pc net.PacketConn, info Info, logf func(string, ...any)) error {
	if !gatewayIDRe.MatchString(info.GatewayID) || info.Port < 1 || info.Port > 65535 {
		return errors.New("lanfind: gateway id must be 40 lowercase hex and the port 1-65535")
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	stop := context.AfterFunc(ctx, func() { _ = pc.SetReadDeadline(time.Now()) })
	defer stop()
	var (
		mu     sync.Mutex
		tokens = float64(answersPerSecond)
		last   = time.Now()
	)
	allow := func() bool {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		tokens += now.Sub(last).Seconds() * answersPerSecond
		if tokens > answersPerSecond {
			tokens = answersPerSecond
		}
		last = now
		if tokens < 1 {
			return false
		}
		tokens--
		return true
	}
	buf := make([]byte, maxPacket)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		ua, ok := from.(*net.UDPAddr)
		// SECURITY: only local askers get an answer, so the gateway cannot be used to reflect traffic at the
		// internet even if UDP 5353 is reachable from outside (CWE-406).
		if !ok || !LocalSource(ua.IP) {
			continue
		}
		id, ok := question(buf[:n])
		if !ok {
			continue
		}
		if !allow() {
			logf("lan discovery kind=answer outcome=refused:rate")
			continue
		}
		out, err := answer(id, info)
		if err != nil {
			continue
		}
		if _, err := pc.WriteTo(out, ua); err != nil {
			logf("lan discovery kind=answer outcome=failed:write")
		}
	}
}

// question reports whether msg is a DNS query that asks for the service's PTR (or ANY) record, and returns the
// query id to echo.
func question(msg []byte) (uint16, bool) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || h.Response || h.OpCode != 0 {
		return 0, false
	}
	for i := 0; i < 4; i++ {
		q, err := p.Question()
		if err != nil {
			return 0, false
		}
		if strings.EqualFold(q.Name.String(), Service) && (q.Type == dnsmessage.TypePTR || q.Type == dnsmessage.TypeALL) {
			return h.ID, true
		}
	}
	return 0, false
}

// answer builds the response: PTR service -> instance, SRV instance -> port, TXT instance -> v=1, id=<gateway id>.
func answer(id uint16, info Info) ([]byte, error) {
	inst, err := dnsmessage.NewName(instanceName(info.GatewayID))
	if err != nil {
		return nil, err
	}
	svc := dnsmessage.MustNewName(Service)
	target := dnsmessage.MustNewName(info.GatewayID[:12] + ".local.")
	b := dnsmessage.NewBuilder(make([]byte, 0, 512), dnsmessage.Header{ID: id, Response: true, Authoritative: true})
	b.EnableCompression()
	if err := b.StartAnswers(); err != nil {
		return nil, err
	}
	rh := func(n dnsmessage.Name) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: n, Class: dnsmessage.ClassINET, TTL: 120}
	}
	if err := b.PTRResource(rh(svc), dnsmessage.PTRResource{PTR: inst}); err != nil {
		return nil, err
	}
	if err := b.SRVResource(rh(inst), dnsmessage.SRVResource{Port: uint16(info.Port), Target: target}); err != nil {
		return nil, err
	}
	if err := b.TXTResource(rh(inst), dnsmessage.TXTResource{TXT: []string{"v=1", "id=" + info.GatewayID}}); err != nil {
		return nil, err
	}
	return b.Finish()
}

// Query asks once for gateways on pc (sending to dst, normally GroupV4), collects answers for wait, and returns at
// most max hints, one per (gateway id, address). Answers from a non-local source address or with a malformed id
// or port are dropped.
//
// Errors: a send error, or a bad argument. A wait with no answers returns an empty list and no error.
//
// Security: the hint's address is the packet's source, never a record's content (CWE-918); every field has an exact
// format; the list is bounded (CWE-400). The caller must verify the gateway's signed advert before trusting it.
func Query(ctx context.Context, pc net.PacketConn, dst net.Addr, wait time.Duration, max int) ([]Found, error) {
	if max < 1 || max > 64 || wait <= 0 || wait > 10*time.Second {
		return nil, errors.New("lanfind: max must be 1-64 and wait 0-10 s")
	}
	// The query id is not a secret (answers are trusted only after the signed advert checks out); crypto/rand anyway.
	var qid [2]byte
	if _, err := rand.Read(qid[:]); err != nil {
		return nil, err
	}
	id := uint16(qid[0])<<8 | uint16(qid[1])
	b := dnsmessage.NewBuilder(make([]byte, 0, 64), dnsmessage.Header{ID: id})
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(Service), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | classQU}); err != nil {
		return nil, err
	}
	msg, err := b.Finish()
	if err != nil {
		return nil, err
	}
	if _, err := pc.WriteTo(msg, dst); err != nil {
		return nil, errors.New("lanfind: cannot send the question")
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = pc.SetReadDeadline(deadline)
	var out []Found
	seen := map[string]bool{}
	buf := make([]byte, maxPacket)
	for len(out) < max {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			break // deadline or closed: return what came
		}
		ua, ok := from.(*net.UDPAddr)
		if !ok || !LocalSource(ua.IP) {
			continue
		}
		gid, port, ok := parseAnswer(buf[:n])
		if !ok {
			continue
		}
		key := gid + "@" + ua.IP.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Found{IP: append(net.IP(nil), ua.IP...), Port: port, GatewayID: gid})
	}
	return out, nil
}

// parseAnswer reads a response's SRV port and TXT id for one instance of the service. Both must name the same
// instance, and the instance must be the id's own name.
func parseAnswer(msg []byte) (string, int, bool) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || !h.Response {
		return "", 0, false
	}
	if err := p.SkipAllQuestions(); err != nil {
		return "", 0, false
	}
	var gid, srvInst, txtInst string
	port := 0
	for i := 0; i < 16; i++ {
		rh, err := p.AnswerHeader()
		if err != nil {
			break
		}
		switch rh.Type {
		case dnsmessage.TypeSRV:
			r, err := p.SRVResource()
			if err != nil {
				return "", 0, false
			}
			srvInst, port = strings.ToLower(rh.Name.String()), int(r.Port)
		case dnsmessage.TypeTXT:
			r, err := p.TXTResource()
			if err != nil {
				return "", 0, false
			}
			for _, t := range r.TXT {
				if v, ok := strings.CutPrefix(t, "id="); ok {
					gid, txtInst = v, strings.ToLower(rh.Name.String())
				}
			}
		default:
			if err := p.SkipAnswer(); err != nil {
				return "", 0, false
			}
		}
	}
	if !gatewayIDRe.MatchString(gid) || port < 1 || port > 65535 || srvInst != txtInst || srvInst != instanceName(gid) {
		return "", 0, false
	}
	return gid, port, true
}

// BaseURL is the https URL of a hint: https://<address>:<port> (IPv6 in brackets).
func (f Found) BaseURL() string {
	return "https://" + net.JoinHostPort(f.IP.String(), strconv.Itoa(f.Port))
}
