// File: totp.go — time-based one-time codes (RFC 6238) for the optional second sign-in step.
//
// Inputs: 6-digit codes typed by people (untrusted); base32 secrets from the state file.
// Outputs: yes/no plus the time step used, so each step is accepted once.
// Security controls:
//   - 160-bit random secrets from the CSPRNG (RFC 4226 section 4, CWE-338).
//   - HMAC-SHA-1, the algorithm every authenticator app supports. SHA-1 inside HMAC stays approved
//     (NIST SP 800-131A Rev. 2 section 9); SHA-1 is not used as a plain hash anywhere.
//   - One step either side for clock drift; a step at or before the last accepted one is refused,
//     so a seen code cannot be replayed (CWE-294, NIST IA-2(8)); constant-time compare (CWE-208).
//
// Dependencies: Go standard library.
package accounts

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- HMAC-SHA-1 per RFC 6238; approved inside HMAC (SP 800-131A)
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const totpStep = 30

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a fresh base32 secret.
func NewTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

// totpCode computes the 6-digit code for a step (RFC 4226 section 5.3).
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// CheckTOTP returns the matching step (> lastStep) or 0 when the code is wrong or replayed.
func CheckTOTP(secretB32, code string, lastStep int64, now time.Time) int64 {
	secret, err := b32.DecodeString(strings.ToUpper(secretB32))
	if err != nil || len(code) != 6 {
		return 0
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0
		}
	}
	cur := now.Unix() / totpStep
	var found int64
	for s := cur - 1; s <= cur+1; s++ {
		// SECURITY: evaluate every candidate step so timing does not reveal which one matched.
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 && s > lastStep {
			found = s
		}
	}
	return found
}

// TOTPURI is the otpauth:// URI an authenticator app reads (as text or a QR code).
func TOTPURI(issuer, email, secret string) string {
	esc := func(s string) string {
		return strings.NewReplacer("%", "%25", ":", "%3A", "&", "%26", "?", "%3F", "#", "%23", " ", "%20", "/", "%2F").Replace(s)
	}
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30", esc(issuer), esc(email), secret, esc(issuer))
}
