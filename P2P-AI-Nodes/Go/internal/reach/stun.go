// Package reach is the connectivity agent's core (docs/features/nat-traversal-design.md, ADR-026): STUN, the NAT
// check, and later the rendezvous, hole punching and relay.
//
// stun.go: a minimal STUN codec (RFC 8489, the successor of RFC 5389), Binding method only.
//
// Purpose: learn the public address and port a NAT maps this host's UDP socket to (the "server-reflexive"
// candidate), and answer Binding requests when this agent runs as a rendezvous or hub STUN responder.
//
// Inputs / trust boundaries: every datagram is untrusted network input. A STUN server's answer is a hint, never a
// trust decision: the mapped address only becomes a candidate, and every connection still ends in the pinned TLS
// check (design section 5.1, R7).
// Outputs: encoded requests and responses; a parsed mapped address.
//
// Security controls:
//   - CWE-20, CWE-125, CWE-130: the header length must match the datagram exactly, attributes are bounds-checked
//     against the remaining bytes (with 4-byte padding), at most maxAttributes are read, and the datagram is at most
//     MaxMessage bytes. Nothing is ever read past the slice.
//   - CWE-345: a response is accepted only with the magic cookie, the success class, and the exact 96-bit
//     transaction id of the request we sent (random from crypto/rand, so an off-path party cannot guess it).
//   - CWE-406 (amplification): a response to a request is 32 or 44 bytes; requests shorter than 20 bytes or
//     carrying unexpected data are ignored by the responder (responder.go).
//
// Dependencies: Go standard library only (crypto/rand, encoding/binary, net/netip). pion/stun was considered;
// the Binding subset is small enough to own and fuzz (FuzzParse in stun_test.go), which keeps the agent free of
// third-party code until QUIC is needed (phase 2).
package reach

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net/netip"
)

// STUN wire constants (RFC 8489 sections 5, 14 and 18).
const (
	headerLen        = 20
	magicCookie      = 0x2112A442
	bindingRequest   = 0x0001
	bindingSuccess   = 0x0101
	attrMappedAddr   = 0x0001
	attrXorMapped    = 0x0020
	attrSoftware     = 0x8022 // ignored when present
	attrFingerprint  = 0x8028 // ignored when present
	familyIPv4       = 0x01
	familyIPv6       = 0x02
	maxAttributes    = 16   // a Binding success carries 1 to 4 attributes in practice
	MaxMessage       = 1280 // SECURITY: bounded read; also the IPv6 minimum MTU, so no reply is ever fragmented
	TransactionIDLen = 12
)

// TransactionID is the 96-bit id that ties a response to its request.
type TransactionID [TransactionIDLen]byte

// ErrNotSTUN means the datagram is not a well-formed STUN message (it may be other traffic on the same socket).
var ErrNotSTUN = errors.New("reach: not a STUN message")

// ErrNoAddress means a well-formed Binding success carried no usable mapped address.
var ErrNoAddress = errors.New("reach: STUN response has no mapped address")

// NewTransactionID returns a random transaction id.
//
// Security: crypto/rand, so an off-path attacker cannot forge a matching response (CWE-330, CWE-345).
func NewTransactionID() (TransactionID, error) {
	var id TransactionID
	if _, err := rand.Read(id[:]); err != nil {
		return id, err // SECURITY: fail closed; never fall back to a predictable id
	}
	return id, nil
}

// BuildBindingRequest returns a 20-byte Binding request with no attributes.
func BuildBindingRequest(id TransactionID) []byte {
	b := make([]byte, headerLen)
	binary.BigEndian.PutUint16(b[0:], bindingRequest)
	binary.BigEndian.PutUint16(b[2:], 0)
	binary.BigEndian.PutUint32(b[4:], magicCookie)
	copy(b[8:], id[:])
	return b
}

// header is a parsed, length-checked STUN header.
type header struct {
	msgType uint16
	id      TransactionID
	body    []byte
}

// parseHeader checks the fixed header and the length field.
//
// Security: the declared length must equal the bytes received (no trailing data, no truncation) and be a
// multiple of 4; the top two bits must be zero, as RFC 8489 section 5 requires (CWE-20, CWE-130).
func parseHeader(b []byte) (header, error) {
	var h header
	if len(b) < headerLen || len(b) > MaxMessage {
		return h, ErrNotSTUN
	}
	h.msgType = binary.BigEndian.Uint16(b[0:])
	n := int(binary.BigEndian.Uint16(b[2:]))
	if h.msgType&0xC000 != 0 || binary.BigEndian.Uint32(b[4:]) != magicCookie || n%4 != 0 || headerLen+n != len(b) {
		return h, ErrNotSTUN
	}
	copy(h.id[:], b[8:20])
	h.body = b[headerLen:]
	return h, nil
}

// IsBindingRequest reports whether b is a well-formed Binding request, and returns its transaction id.
func IsBindingRequest(b []byte) (TransactionID, bool) {
	h, err := parseHeader(b)
	if err != nil || h.msgType != bindingRequest {
		return TransactionID{}, false
	}
	return h.id, true
}

// ParseBindingResponse returns the mapped address in a Binding success response that answers request id.
//
// XOR-MAPPED-ADDRESS is preferred; MAPPED-ADDRESS (RFC 3489 servers) is used only when the XOR form is absent.
// Unknown attributes are skipped (they are hints from an untrusted server, never acted on).
//
// Errors: ErrNotSTUN for anything malformed, of another type, or for another transaction; ErrNoAddress when no
// address attribute parses.
func ParseBindingResponse(b []byte, id TransactionID) (netip.AddrPort, error) {
	h, err := parseHeader(b)
	if err != nil {
		return netip.AddrPort{}, err
	}
	// SECURITY: only a success for exactly our request (CWE-345).
	if h.msgType != bindingSuccess || h.id != id {
		return netip.AddrPort{}, ErrNotSTUN
	}
	var xor, plain netip.AddrPort
	body := h.body
	for i := 0; len(body) > 0; i++ {
		if i >= maxAttributes || len(body) < 4 {
			return netip.AddrPort{}, ErrNotSTUN // SECURITY: bounded loop, no partial attribute header (CWE-834)
		}
		t := binary.BigEndian.Uint16(body[0:])
		n := int(binary.BigEndian.Uint16(body[2:]))
		padded := (n + 3) &^ 3
		if 4+padded > len(body) {
			return netip.AddrPort{}, ErrNotSTUN // SECURITY: attribute runs past the message (CWE-125)
		}
		v := body[4 : 4+n]
		switch t {
		case attrXorMapped:
			if a, ok := decodeAddress(v, true, h.id); ok && !xor.IsValid() {
				xor = a
			}
		case attrMappedAddr:
			if a, ok := decodeAddress(v, false, h.id); ok && !plain.IsValid() {
				plain = a
			}
		}
		body = body[4+padded:]
	}
	switch {
	case xor.IsValid():
		return xor, nil
	case plain.IsValid():
		return plain, nil
	}
	return netip.AddrPort{}, ErrNoAddress
}

// decodeAddress decodes a (XOR-)MAPPED-ADDRESS value: 1 reserved byte, family, port, then 4 or 16 address bytes.
func decodeAddress(v []byte, xored bool, id TransactionID) (netip.AddrPort, bool) {
	if len(v) < 4 {
		return netip.AddrPort{}, false
	}
	fam := v[1]
	port := binary.BigEndian.Uint16(v[2:])
	var key [16]byte // magic cookie then transaction id, the XOR key of RFC 8489 section 14.2
	binary.BigEndian.PutUint32(key[0:], magicCookie)
	copy(key[4:], id[:])
	if xored {
		port ^= uint16(magicCookie >> 16)
	}
	switch {
	case fam == familyIPv4 && len(v) == 8:
		var a [4]byte
		copy(a[:], v[4:8])
		if xored {
			for i := range a {
				a[i] ^= key[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom4(a), port), true
	case fam == familyIPv6 && len(v) == 20:
		var a [16]byte
		copy(a[:], v[4:20])
		if xored {
			for i := range a {
				a[i] ^= key[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom16(a), port), true
	}
	return netip.AddrPort{}, false
}

// BuildBindingSuccess returns a Binding success response for request id that tells the client its address as
// seen by this responder, as one XOR-MAPPED-ADDRESS attribute (32 bytes for IPv4, 44 for IPv6).
func BuildBindingSuccess(id TransactionID, seen netip.AddrPort) []byte {
	a := seen.Addr().Unmap()
	alen, fam := 4, byte(familyIPv4)
	if a.Is6() {
		alen, fam = 16, familyIPv6
	}
	b := make([]byte, headerLen+4+4+alen)
	binary.BigEndian.PutUint16(b[0:], bindingSuccess)
	binary.BigEndian.PutUint16(b[2:], uint16(4+4+alen))
	binary.BigEndian.PutUint32(b[4:], magicCookie)
	copy(b[8:], id[:])
	attr := b[headerLen:]
	binary.BigEndian.PutUint16(attr[0:], attrXorMapped)
	binary.BigEndian.PutUint16(attr[2:], uint16(4+alen))
	attr[5] = fam
	binary.BigEndian.PutUint16(attr[6:], seen.Port()^uint16(magicCookie>>16))
	var key [16]byte
	binary.BigEndian.PutUint32(key[0:], magicCookie)
	copy(key[4:], id[:])
	raw := a.AsSlice()
	for i := range raw {
		attr[8+i] = raw[i] ^ key[i]
	}
	return b
}
