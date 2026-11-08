package node

// Identity, signing and signed-envelope verification (NODE-SPEC sections 2, 3, 3.1).
// SECURITY: stdlib Ed25519 only (CWE-327); verification fails closed in a fixed order; bounded replay cache.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
)

const (
	MaxTTL  = 300
	MaxSkew = 30
)

type Identity struct {
	Priv   ed25519.PrivateKey
	Pub    ed25519.PublicKey
	PeerID string
}

func NewIdentity(seed []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("identity key must be 32 bytes")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	return &Identity{Priv: priv, Pub: pub, PeerID: hex.EncodeToString(sum[:])[:40]}, nil
}

func (i *Identity) Sign(msg []byte) []byte { return ed25519.Sign(i.Priv, msg) }

// LoadOrCreateIdentity loads the identity from identity_key_file, or creates a new one there. Errors wrap
// ErrKeyFile. SECURITY: every file check (owner-only permissions or DACL, no links, size, content) is in
// keyfile*.go (NODE-SPEC 2.1; CWE-732, CWE-59, CWE-367).
func LoadOrCreateIdentity(file string) (*Identity, error) {
	seed, err := loadOrCreateSeed(file)
	if err != nil {
		return nil, err
	}
	defer wipe(seed)
	return NewIdentity(seed)
}

func AuthBytes(cn, sn []byte, gatewayID string) []byte {
	out := append([]byte("P2PNODE-AUTH-V1"), cn...)
	out = append(out, sn...)
	return append(out, gatewayID...)
}

func EnvelopeBytes(gatewayID string, issued, expires int64, nonce, payload []byte) []byte {
	out := []byte("P2PNODE-CMD-V1")
	out = binary.BigEndian.AppendUint16(out, uint16(len(gatewayID)))
	out = append(out, gatewayID...)
	out = binary.BigEndian.AppendUint64(out, uint64(issued))
	out = binary.BigEndian.AppendUint64(out, uint64(expires))
	out = binary.BigEndian.AppendUint16(out, uint16(len(nonce)))
	out = append(out, nonce...)
	return append(out, payload...)
}

func VerifySignature(pub, msg, sig []byte) bool {
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, msg, sig)
}

// Envelope is a SignedEnvelope (NODE-SPEC 3.1). CommandID only labels the result and is optional.
type Envelope struct {
	PayloadB64    string `json:"payload_b64"`
	SignatureHex  string `json:"signature_hex"`
	GatewayID     string `json:"gateway_id"`
	IssuedAtUnix  int64  `json:"issued_at_unix"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
	NonceHex      string `json:"nonce_hex"`
	CommandID     string `json:"command_id"`

	// incomplete is set by UnmarshalJSON when a required field is missing or null.
	incomplete bool
}

// UnmarshalJSON decodes a SignedEnvelope the way the other four nodes do (NODE-SPEC 3.1).
//
// SECURITY: a required field that is missing or null marks the envelope incomplete, and Verify refuses it as
// invalid_argument before any other check. Before, Go read a missing field as its zero value: a missing
// signature_hex became "" and was refused as bad_signature, a missing gateway_id as untrusted_gateway. The envelope
// was refused either way, but the spec gives each failure its own code (CWE-20, CWE-1287). Keys match exactly, as in
// Python, TypeScript, Rust and C++; encoding/json would also accept "Signature_Hex". A value of the wrong type (for
// example a string or 1.5 for issued_at_unix) is a decode error, also reported as invalid_argument.
func (e *Envelope) UnmarshalJSON(b []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return err
	}
	*e = Envelope{}
	for _, f := range []struct {
		key      string
		dst      any
		required bool
	}{
		{"payload_b64", &e.PayloadB64, true},
		{"signature_hex", &e.SignatureHex, true},
		{"gateway_id", &e.GatewayID, true},
		{"issued_at_unix", &e.IssuedAtUnix, true},
		{"expires_at_unix", &e.ExpiresAtUnix, true},
		{"nonce_hex", &e.NonceHex, true},
		{"command_id", &e.CommandID, false},
	} {
		v, ok := fields[f.key]
		if !ok || string(v) == "null" { // a JSON null (raw values carry no surrounding whitespace)
			e.incomplete = e.incomplete || f.required
			continue
		}
		if err := json.Unmarshal(v, f.dst); err != nil {
			return err
		}
	}
	return nil
}

type EnvelopeError struct{ Code string }

func (e *EnvelopeError) Error() string { return e.Code }

type EnvelopeVerifier struct {
	gatewayID string
	pub       []byte
	mu        sync.Mutex
	seen      map[string]bool
	order     []string
	cacheSize int
}

func NewEnvelopeVerifier(gatewayID string, pub []byte) *EnvelopeVerifier {
	return &EnvelopeVerifier{gatewayID: gatewayID, pub: pub, seen: map[string]bool{}, cacheSize: 4096}
}

// Verify checks, in order: every field present and well formed (invalid_argument), trusted gateway, TTL,
// not-from-future, not-expired, signature, replay.
func (v *EnvelopeVerifier) Verify(e *Envelope, now int64) (map[string]any, error) {
	bad := &EnvelopeError{"invalid_argument"}
	if e.incomplete { // SECURITY: a required field was missing or null (see UnmarshalJSON)
		return nil, bad
	}
	nonce, err1 := hex.DecodeString(e.NonceHex)
	sig, err2 := hex.DecodeString(e.SignatureHex)
	payload, err3 := base64.StdEncoding.Strict().DecodeString(e.PayloadB64)
	// SECURITY: the Go decoder skips CR and LF even in strict mode; the other nodes refuse them (CWE-20).
	if err1 != nil || err2 != nil || err3 != nil || strings.ContainsAny(e.PayloadB64, "\r\n") {
		return nil, bad
	}
	if e.GatewayID != v.gatewayID {
		return nil, &EnvelopeError{"untrusted_gateway"}
	}
	// SECURITY: the envelope is not authenticated yet, so the difference must not wrap (CWE-190). With
	// issued = math.MinInt64 the int64 difference wraps negative and passed this check. When expires > issued the true
	// difference is below 2^64, so the uint64 difference is exact.
	if e.ExpiresAtUnix <= e.IssuedAtUnix || uint64(e.ExpiresAtUnix)-uint64(e.IssuedAtUnix) > MaxTTL {
		return nil, &EnvelopeError{"ttl_too_long"}
	}
	if e.IssuedAtUnix > now+MaxSkew {
		return nil, &EnvelopeError{"from_future"}
	}
	if now >= e.ExpiresAtUnix {
		return nil, &EnvelopeError{"expired"}
	}
	if len(nonce) < 8 || !VerifySignature(v.pub, EnvelopeBytes(e.GatewayID, e.IssuedAtUnix, e.ExpiresAtUnix, nonce, payload), sig) {
		return nil, &EnvelopeError{"bad_signature"}
	}
	// SECURITY: key the replay cache on the decoded nonce, not the received text. Hex is case-insensitive, so the
	// same signed envelope with "A1B2..." in place of "a1b2..." would otherwise be accepted again (CWE-294).
	key := hex.EncodeToString(nonce)
	v.mu.Lock()
	if v.seen[key] {
		v.mu.Unlock()
		return nil, &EnvelopeError{"replay"}
	}
	v.seen[key] = true
	v.order = append(v.order, key)
	for len(v.order) > v.cacheSize {
		delete(v.seen, v.order[0])
		v.order = v.order[1:]
	}
	v.mu.Unlock()
	var cmd map[string]any
	if json.Unmarshal(payload, &cmd) != nil || cmd == nil {
		return nil, bad
	}
	return cmd, nil
}
