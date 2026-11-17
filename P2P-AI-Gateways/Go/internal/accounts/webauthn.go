// File: webauthn.go — verifies passkeys (WebAuthn Level 3, "public-key" credentials) for the
// account service: registration (navigator.credentials.create) and sign-in
// (navigator.credentials.get). passkeys.go holds the routes and the stored credentials.
//
// Inputs: clientDataJSON, authenticatorData, attestationObject and signatures sent by the browser
// (untrusted, from the public internet), plus the challenge this service issued.
// Outputs: a verified credential (id, public key, sign count) or an error. Nothing is trusted that
// the checks below did not confirm.
// Trust boundary: browser and authenticator (untrusted input) -> this service.
// Security controls:
//   - Phishing resistance: the browser-reported origin must be this service's issuer origin and the
//     authenticator's RP ID hash must be SHA-256 of the issuer host, so a look-alike site cannot use
//     a passkey made here (WebAuthn §7.1 steps 9-15, §7.2 steps 13-17; NIST SP 800-63B AAL2/AAL3
//     verifier-impersonation resistance). Cross-origin (iframe) use is refused (CWE-1021).
//   - Replay: every ceremony has its own 32-byte challenge from crypto/rand, single use and short-lived,
//     compared in constant time (CWE-294, CWE-208).
//   - User presence and user verification (PIN or biometric) are both required, so a passkey alone is
//     a multi-factor authenticator (SP 800-63B 5.1.9); TOTP is not asked for on top of it.
//   - Algorithms: ES256 (P-256), EdDSA (Ed25519) and RS256 with RSA of at least 3072 bits only (project
//     crypto rules; NIST SP 800-131A); everything else is refused (CWE-327). Signatures are checked
//     with the Go standard library (crypto/ecdsa, crypto/ed25519, crypto/rsa) — no crypto of our own.
//   - Cloned authenticators: a sign count that does not grow is refused (WebAuthn §6.1.1, CWE-294).
//   - Parsing: a small CBOR reader for exactly what WebAuthn sends (definite lengths only, depth 8,
//     at most 64 entries per container, every length checked against the bytes left), so hostile
//     input cannot exhaust memory or crash the service (CWE-400, CWE-125, CWE-20).
//   - Attestation is not used (the service asks for "none" and ignores any statement), so no
//     authenticator vendor is trusted or tracked; this is stated in docs/features/account-service.md.
//
// Dependencies: Go standard library only (crypto/*, encoding/json). A full WebAuthn library was not
// added: it pulls in TPM, JWT and metadata-service code this service does not need (NIST SP 800-161,
// fewer dependencies).
package accounts

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
)

// COSE algorithm identifiers this service accepts (IANA COSE Algorithms registry).
const (
	coseES256 = -7
	coseEdDSA = -8
	coseRS256 = -257
)

// minRSABits is the smallest RSA key accepted (project rule: RSA ≥ 3072).
const minRSABits = 3072

// Authenticator data flags (WebAuthn §6.1).
const (
	flagUP = 0x01 // user present
	flagUV = 0x04 // user verified (PIN, biometric)
	flagBE = 0x08 // backup eligible (a synced passkey)
	flagBS = 0x10 // backed up
	flagAT = 0x40 // attested credential data included
	flagED = 0x80 // extension data included
)

var errPasskey = errors.New("passkey check failed")

// ---- a minimal CBOR reader (RFC 8949), definite lengths only ----

const (
	cborMaxDepth = 8
	cborMaxItems = 64
)

// cborDecode reads one CBOR item from b and returns it with the bytes after it.
// Values: int64, []byte, string, []any, map[any]any (keys int64 or string), bool, nil.
func cborDecode(b []byte) (any, []byte, error) { return cborItem(b, 0) }

func cborItem(b []byte, depth int) (any, []byte, error) {
	if depth > cborMaxDepth || len(b) == 0 {
		return nil, nil, errPasskey
	}
	major, info := b[0]>>5, b[0]&0x1f
	b = b[1:]
	var n uint64
	switch {
	case info < 24:
		n = uint64(info)
	case info == 24 && len(b) >= 1:
		n, b = uint64(b[0]), b[1:]
	case info == 25 && len(b) >= 2:
		n, b = uint64(binary.BigEndian.Uint16(b)), b[2:]
	case info == 26 && len(b) >= 4:
		n, b = uint64(binary.BigEndian.Uint32(b)), b[4:]
	case info == 27 && len(b) >= 8:
		n, b = binary.BigEndian.Uint64(b), b[8:]
	default:
		// SECURITY: indefinite lengths (31) and reserved values are refused (CWE-20).
		return nil, nil, errPasskey
	}
	switch major {
	case 0:
		if n > 1<<62 {
			return nil, nil, errPasskey
		}
		return int64(n), b, nil
	case 1:
		if n > 1<<62 {
			return nil, nil, errPasskey
		}
		return -1 - int64(n), b, nil
	case 2, 3:
		// SECURITY: the length must fit in what is left (no huge allocation, CWE-400/CWE-125).
		if n > uint64(len(b)) {
			return nil, nil, errPasskey
		}
		v := b[:n]
		if major == 3 {
			return string(v), b[n:], nil
		}
		return append([]byte(nil), v...), b[n:], nil
	case 4:
		if n > cborMaxItems {
			return nil, nil, errPasskey
		}
		out := make([]any, 0, n)
		for i := uint64(0); i < n; i++ {
			v, rest, err := cborItem(b, depth+1)
			if err != nil {
				return nil, nil, err
			}
			out, b = append(out, v), rest
		}
		return out, b, nil
	case 5:
		if n > cborMaxItems {
			return nil, nil, errPasskey
		}
		out := make(map[any]any, n)
		for i := uint64(0); i < n; i++ {
			k, rest, err := cborItem(b, depth+1)
			if err != nil {
				return nil, nil, err
			}
			switch k.(type) {
			case int64, string:
			default:
				return nil, nil, errPasskey // only int and text keys occur in WebAuthn
			}
			if _, dup := out[k]; dup {
				return nil, nil, errPasskey // duplicate keys are invalid (RFC 8949 5.6)
			}
			v, rest2, err := cborItem(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			out[k], b = v, rest2
		}
		return out, b, nil
	case 7:
		switch info {
		case 20:
			return false, b, nil
		case 21:
			return true, b, nil
		case 22:
			return nil, b, nil
		}
		return nil, nil, errPasskey // floats and other simple values do not occur here
	}
	return nil, nil, errPasskey // tags (6) are not used by WebAuthn
}

// ---- COSE keys ----

// coseKey turns a COSE_Key map into a standard library public key and its algorithm.
// Only the algorithms in pubKeyParams are accepted.
func coseKey(m map[any]any) (crypto.PublicKey, int64, error) {
	i := func(k int64) (int64, bool) { v, ok := m[k].(int64); return v, ok }
	by := func(k int64) []byte { v, _ := m[k].([]byte); return v }
	kty, _ := i(1)
	alg, _ := i(3)
	switch {
	case kty == 2 && alg == coseES256:
		crv, _ := i(-1)
		x, y := by(-2), by(-3)
		if crv != 1 || len(x) != 32 || len(y) != 32 {
			return nil, 0, errPasskey
		}
		// SECURITY: ParseUncompressedPublicKey rejects points that are not on P-256 (invalid-curve attacks).
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, 0, errPasskey
		}
		return pub, alg, nil
	case kty == 1 && alg == coseEdDSA:
		crv, _ := i(-1)
		x := by(-2)
		if crv != 6 || len(x) != ed25519.PublicKeySize {
			return nil, 0, errPasskey
		}
		return ed25519.PublicKey(append([]byte(nil), x...)), alg, nil
	case kty == 3 && alg == coseRS256:
		n, e := by(-1), by(-2)
		if len(n) == 0 || len(e) == 0 || len(e) > 4 || n[0] == 0 {
			return nil, 0, errPasskey
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		// SECURITY: RSA under 3072 bits and unusual exponents are refused (CWE-326).
		if pub.N.BitLen() < minRSABits || pub.E < 3 || pub.E%2 == 0 {
			return nil, 0, errPasskey
		}
		return pub, alg, nil
	}
	return nil, 0, errPasskey
}

// verifySig checks sig over msg with pub for the COSE algorithm alg.
func verifySig(pub crypto.PublicKey, alg int64, msg, sig []byte) bool {
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if alg != coseES256 {
			return false
		}
		h := sha256.Sum256(msg)
		return ecdsa.VerifyASN1(k, h[:], sig)
	case ed25519.PublicKey:
		return alg == coseEdDSA && ed25519.Verify(k, msg, sig)
	case *rsa.PublicKey:
		if alg != coseRS256 || k.N.BitLen() < minRSABits {
			return false
		}
		h := sha256.Sum256(msg)
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, h[:], sig) == nil
	}
	return false
}

// ---- the checks shared by both ceremonies ----

// rpParams says what a ceremony must match: the RP ID (issuer host) and the issuer origin.
type rpParams struct {
	RPID, Origin string
}

// checkClientData verifies clientDataJSON for one ceremony type and the expected challenge.
func checkClientData(raw []byte, typ string, challenge []byte, rp rpParams) error {
	if len(raw) == 0 || len(raw) > 4096 {
		return errPasskey
	}
	var cd struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
		TopOrigin   string `json:"topOrigin"`
	}
	// Unknown members are allowed here: browsers add fields (WebAuthn §5.8.1.2 "other").
	if err := json.Unmarshal(raw, &cd); err != nil {
		return errPasskey
	}
	got, err := b64u.DecodeString(cd.Challenge)
	if err != nil || cd.Type != typ || len(challenge) == 0 || subtle.ConstantTimeCompare(got, challenge) != 1 {
		return errPasskey
	}
	// SECURITY: the origin the browser saw must be this service (phishing resistance), and the page
	// must not be framed by another site (CWE-1021).
	if cd.Origin != rp.Origin || cd.CrossOrigin || (cd.TopOrigin != "" && cd.TopOrigin != rp.Origin) {
		return errPasskey
	}
	return nil
}

// authData is the parsed fixed part of authenticator data.
type authData struct {
	flags     byte
	signCount uint32
	rest      []byte // attested credential data and extensions, when present
}

func parseAuthData(b []byte, rp rpParams) (*authData, error) {
	if len(b) < 37 || len(b) > 16<<10 {
		return nil, errPasskey
	}
	want := sha256.Sum256([]byte(rp.RPID))
	if subtle.ConstantTimeCompare(b[:32], want[:]) != 1 {
		return nil, errPasskey
	}
	a := &authData{flags: b[32], signCount: binary.BigEndian.Uint32(b[33:37]), rest: b[37:]}
	// SECURITY: user present and user verified are both required (SP 800-63B multi-factor).
	if a.flags&flagUP == 0 || a.flags&flagUV == 0 {
		return nil, errPasskey
	}
	// BS without BE is invalid (WebAuthn §6.1.3).
	if a.flags&flagBS != 0 && a.flags&flagBE == 0 {
		return nil, errPasskey
	}
	return a, nil
}

// ---- registration ----

// newCredential is a verified registration.
type newCredential struct {
	ID        []byte
	Public    crypto.PublicKey
	Alg       int64
	SignCount uint32
	Synced    bool // backup eligible: a passkey that a password manager or platform syncs
}

// verifyRegistration checks a navigator.credentials.create() answer.
//
//   - rawID: the credential id the browser reported (rawId).
//   - clientData, attObj: response.clientDataJSON and response.attestationObject.
//   - challenge: the one this service issued for this ceremony.
func verifyRegistration(rawID, clientData, attObj, challenge []byte, rp rpParams) (*newCredential, error) {
	if err := checkClientData(clientData, "webauthn.create", challenge, rp); err != nil {
		return nil, err
	}
	if len(attObj) == 0 || len(attObj) > 16<<10 {
		return nil, errPasskey
	}
	v, rest, err := cborDecode(attObj)
	if err != nil || len(rest) != 0 {
		return nil, errPasskey
	}
	m, ok := v.(map[any]any)
	if !ok {
		return nil, errPasskey
	}
	ad, ok := m["authData"].([]byte)
	if _, isFmt := m["fmt"].(string); !ok || !isFmt {
		return nil, errPasskey
	}
	// The attestation statement (m["attStmt"]) is deliberately not evaluated: this service asks for
	// attestation "none" and trusts no authenticator vendor ("None" trust path, WebAuthn §7.1 step 21).
	a, err := parseAuthData(ad, rp)
	if err != nil || a.flags&flagAT == 0 {
		return nil, errPasskey
	}
	r := a.rest
	if len(r) < 18 {
		return nil, errPasskey
	}
	idLen := int(binary.BigEndian.Uint16(r[16:18])) // after the 16-byte AAGUID
	r = r[18:]
	// SECURITY: credential ids are at most 1023 bytes (WebAuthn §6.5.1); the length is checked first.
	if idLen < 16 || idLen > 1023 || len(r) < idLen {
		return nil, errPasskey
	}
	credID := r[:idLen]
	if !bytes.Equal(credID, rawID) {
		return nil, errPasskey
	}
	kv, after, err := cborDecode(r[idLen:])
	if err != nil {
		return nil, errPasskey
	}
	if a.flags&flagED == 0 && len(after) != 0 {
		return nil, errPasskey // trailing bytes without the extension flag
	}
	km, ok := kv.(map[any]any)
	if !ok {
		return nil, errPasskey
	}
	pub, alg, err := coseKey(km)
	if err != nil {
		return nil, err
	}
	return &newCredential{ID: append([]byte(nil), credID...), Public: pub, Alg: alg, SignCount: a.signCount, Synced: a.flags&flagBE != 0}, nil
}

// ---- sign-in ----

// verifyAssertion checks a navigator.credentials.get() answer against a stored credential.
// It returns the authenticator's new sign count.
func verifyAssertion(clientData, authenticatorData, sig, challenge []byte, pub crypto.PublicKey, alg int64, storedCount uint32, rp rpParams) (uint32, error) {
	if err := checkClientData(clientData, "webauthn.get", challenge, rp); err != nil {
		return 0, err
	}
	a, err := parseAuthData(authenticatorData, rp)
	if err != nil {
		return 0, err
	}
	if len(sig) == 0 || len(sig) > 1024 {
		return 0, errPasskey
	}
	cdHash := sha256.Sum256(clientData)
	msg := append(append([]byte(nil), authenticatorData...), cdHash[:]...)
	if !verifySig(pub, alg, msg, sig) {
		return 0, errPasskey
	}
	// SECURITY: a counter that does not grow means a cloned authenticator (WebAuthn §6.1.1). Synced
	// passkeys report 0 every time; that is allowed only while the stored count is 0 too.
	if (a.signCount != 0 || storedCount != 0) && a.signCount <= storedCount {
		return 0, errCloned
	}
	return a.signCount, nil
}

var errCloned = errors.New("passkey sign count did not increase")

// marshalPub stores a public key as SubjectPublicKeyInfo DER (x509).
func marshalPub(pub crypto.PublicKey) ([]byte, error) { return x509.MarshalPKIXPublicKey(pub) }

// parsePub reads a stored public key and checks it is a kind that alg allows.
func parsePub(der []byte, alg int64) (crypto.PublicKey, error) {
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if alg == coseES256 && k.Curve == elliptic.P256() {
			return k, nil
		}
	case ed25519.PublicKey:
		if alg == coseEdDSA {
			return k, nil
		}
	case *rsa.PublicKey:
		if alg == coseRS256 && k.N.BitLen() >= minRSABits {
			return k, nil
		}
	}
	return nil, errPasskey
}
