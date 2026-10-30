package node

// Identity, signing and signed-envelope verification (NODE-SPEC sections 2, 3, 3.1).
// SECURITY: stdlib Ed25519 only (CWE-327); verification fails closed in a fixed order; bounded replay cache.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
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

// LoadOrCreateIdentity reads a hex seed file or creates one with 0600 permissions (SECURITY: owner-only key).
func LoadOrCreateIdentity(file string) (*Identity, error) {
	if b, err := os.ReadFile(file); err == nil {
		seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil {
			return nil, errors.New("identity key file is not hex")
		}
		return NewIdentity(seed)
	}
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, []byte(hex.EncodeToString(seed)), 0o600); err != nil {
		return nil, err
	}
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

type Envelope struct {
	PayloadB64    string `json:"payload_b64"`
	SignatureHex  string `json:"signature_hex"`
	GatewayID     string `json:"gateway_id"`
	IssuedAtUnix  int64  `json:"issued_at_unix"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
	NonceHex      string `json:"nonce_hex"`
	CommandID     string `json:"command_id"`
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

// Verify checks, in order: trusted gateway, TTL, not-from-future, not-expired, signature, replay.
func (v *EnvelopeVerifier) Verify(e *Envelope, now int64) (map[string]any, error) {
	bad := &EnvelopeError{"invalid_argument"}
	nonce, err1 := hex.DecodeString(e.NonceHex)
	sig, err2 := hex.DecodeString(e.SignatureHex)
	payload, err3 := base64.StdEncoding.Strict().DecodeString(e.PayloadB64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, bad
	}
	if e.GatewayID != v.gatewayID {
		return nil, &EnvelopeError{"untrusted_gateway"}
	}
	if e.ExpiresAtUnix-e.IssuedAtUnix > MaxTTL || e.ExpiresAtUnix <= e.IssuedAtUnix {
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
	v.mu.Lock()
	if v.seen[e.NonceHex] {
		v.mu.Unlock()
		return nil, &EnvelopeError{"replay"}
	}
	v.seen[e.NonceHex] = true
	v.order = append(v.order, e.NonceHex)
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
