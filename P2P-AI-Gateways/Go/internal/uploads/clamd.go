// clamd.go is an optional malware scanner client for ClamAV's clamd daemon, used to
// release uploaded files from quarantine (docs/features/upload-sessions.md, "Scanning").
//
// Protocol: clamd INSTREAM ("zINSTREAM\0", then length-prefixed chunks, then a zero
// length), documented in clamd(8): https://docs.clamav.net/manual/Usage/Scanning.html
//
// Inputs: an operator-configured address (GATEWAY_SCAN_CLAMD_ADDR) and file bytes.
// Output: a Verdict. Trust boundary: clamd's reply is parsed strictly and bounded.
//
// SECURITY:
//   - The address comes only from operator configuration, never from a request, so this is
//     not an SSRF vector (CWE-918). Only unix sockets and TCP are accepted.
//   - Every scan has a deadline and the reply is read with a 4 KiB cap (CWE-400).
//   - A scanner error is never treated as clean: the caller keeps the file quarantined
//     (fail closed, CWE-636, NIST SI-3).
//
// Dependencies: Go standard library only (no ClamAV client library is pulled in).
package uploads

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Verdict is a scan result.
type Verdict string

const (
	VerdictClean    Verdict = "clean"
	VerdictInfected Verdict = "infected"
)

// Scanner scans content. Implementations must be safe for concurrent use.
type Scanner interface {
	// Scan reads r to the end and returns a verdict. signature names the detection when
	// infected (for the audit log only, never for clients). Any error means "unknown".
	Scan(ctx context.Context, r io.Reader) (v Verdict, signature string, err error)
}

// Clamd talks to clamd over a unix socket or TCP.
type Clamd struct {
	network, addr string
	timeout       time.Duration
}

// NewClamd parses "unix:/path/to/clamd.sock" or "tcp:host:port".
//
// SECURITY: refuses any other scheme so a misconfiguration cannot make the gateway dial
// arbitrary protocols.
func NewClamd(spec string, timeout time.Duration) (*Clamd, error) {
	scheme, rest, ok := strings.Cut(strings.TrimSpace(spec), ":")
	if !ok || rest == "" {
		return nil, errors.New("clamd address must be unix:/path or tcp:host:port")
	}
	switch scheme {
	case "unix":
		if !strings.HasPrefix(rest, "/") {
			return nil, errors.New("clamd unix socket path must be absolute")
		}
	case "tcp":
		if _, _, err := net.SplitHostPort(rest); err != nil {
			return nil, errors.New("clamd tcp address must be host:port")
		}
	default:
		return nil, errors.New("clamd address must be unix:/path or tcp:host:port")
	}
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	return &Clamd{network: scheme, addr: rest, timeout: timeout}, nil
}

// Scan streams r to clamd with INSTREAM and parses the reply.
func (c *Clamd) Scan(ctx context.Context, r io.Reader) (Verdict, string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, c.network, c.addr)
	if err != nil {
		return "", "", fmt.Errorf("clamd dial: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	w := bufio.NewWriterSize(conn, 64<<10)
	if _, err := w.WriteString("zINSTREAM\x00"); err != nil {
		return "", "", fmt.Errorf("clamd write: %w", err)
	}
	buf := make([]byte, 32<<10)
	var hdr [4]byte
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(hdr[:], uint32(n))
			if _, err := w.Write(hdr[:]); err != nil {
				return "", "", fmt.Errorf("clamd write: %w", err)
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return "", "", fmt.Errorf("clamd write: %w", err)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", "", fmt.Errorf("reading content: %w", rerr)
		}
	}
	binary.BigEndian.PutUint32(hdr[:], 0)
	if _, err := w.Write(hdr[:]); err != nil {
		return "", "", fmt.Errorf("clamd write: %w", err)
	}
	if err := w.Flush(); err != nil {
		return "", "", fmt.Errorf("clamd write: %w", err)
	}
	reply, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil {
		return "", "", fmt.Errorf("clamd read: %w", err)
	}
	return parseClamdReply(reply)
}

// parseClamdReply interprets "stream: OK", "stream: <sig> FOUND" or "... ERROR".
func parseClamdReply(reply []byte) (Verdict, string, error) {
	line := strings.TrimSpace(string(bytes.TrimRight(reply, "\x00\n")))
	line = strings.TrimPrefix(line, "stream:")
	line = strings.TrimSpace(line)
	switch {
	case line == "OK":
		return VerdictClean, "", nil
	case strings.HasSuffix(line, " FOUND"):
		sig := strings.TrimSpace(strings.TrimSuffix(line, " FOUND"))
		// SECURITY: the signature name is only logged; keep it short and printable to
		// prevent log injection (CWE-117).
		sig = strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return '_'
			}
			return r
		}, sig)
		if len(sig) > 128 {
			sig = sig[:128]
		}
		return VerdictInfected, sig, nil
	default:
		return "", "", errors.New("clamd returned an error or an unknown reply")
	}
}
