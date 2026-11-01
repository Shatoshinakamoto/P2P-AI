package node

// gzip+base64 compression with a hard decompression cap (SECURITY: decompression-bomb defence, CWE-409).

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
)

var ErrCompression = errors.New("compression error")

func SHA256Hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func CompressB64(b []byte) string {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, _ = w.Write(b)
	_ = w.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func DecompressB64(s string, limit int) ([]byte, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, ErrCompression
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, ErrCompression
	}
	out, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil || len(out) > limit {
		return nil, ErrCompression
	}
	return out, nil
}
