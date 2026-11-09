package node

// Identity key file rules (NODE-SPEC 2.1) shared by every platform. The file tests are in keyfile_unix_test.go and
// keyfile_windows_test.go; the cases mirror P2P-AI-Nodes/CPP/tests/unit.cpp.

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestParseSeedIsStrict(t *testing.T) {
	if s, err := parseSeed([]byte(strings.Repeat("A", 64) + "\r\n \t")); err != nil || !bytes.Equal(s, bytes.Repeat([]byte{0xaa}, 32)) {
		t.Fatal(s, err)
	}
	for _, bad := range []string{"", strings.Repeat("a", 62), strings.Repeat("a", 66), " " + strings.Repeat("a", 64),
		strings.Repeat("g", 64), strings.Repeat("aa ", 21) + "a"} {
		if _, err := parseSeed([]byte(bad)); !errors.Is(err, ErrKeyFile) || strings.Contains(err.Error(), bad) && bad != "" {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
