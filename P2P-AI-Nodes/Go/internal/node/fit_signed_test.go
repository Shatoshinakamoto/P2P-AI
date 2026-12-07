// fit_signed_test.go - NR-15 / RTM-19 node half (fit_signed.go): signed measured cards load from the config, bad
// files stop the start (fail closed), and cards are sent only for tags the node reports.
package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFitSignedCards(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("m.json", `{"format":"nexus-fit-card-v1","created_at":1,"card":{"kind":"measured","body":{}},"sig":{"alg":"ed25519"}}`)
	if c, err := LoadFitSignedCards(nil); c != nil || err != nil {
		t.Fatal("empty config must be off")
	}
	c, err := LoadFitSignedCards(map[string]string{"qwen2.5:0.5b": good})
	if err != nil {
		t.Fatal(err)
	}
	if w := c.wire([]string{"other"}); w != nil {
		t.Fatal("card sent for a tag the node does not report")
	}
	w := c.wire([]string{"qwen2.5:0.5b"})
	if len(w) != 1 || w[0]["model"] != "qwen2.5:0.5b" || !strings.Contains(w[0]["card"].(string), "nexus-fit-card-v1") {
		t.Fatalf("wire %v", w)
	}
	bad := map[string]map[string]string{
		"unsigned": {"m": write("u.json", `{"format":"nexus-fit-card-v1","card":{"kind":"measured"}}`)},
		"machine":  {"m": write("k.json", `{"format":"nexus-fit-card-v1","card":{"kind":"machine"},"sig":{}}`)},
		"not json": {"m": write("j.json", `nope`)},
		"too big":  {"m": write("b.json", strings.Repeat(" ", fitSignedMaxBytes+1))},
		"missing":  {"m": filepath.Join(dir, "absent.json")},
		"bad tag":  {"bad tag!": good},
		"empty":    {"m": ""},
		"too many": {"a": good, "b": good, "c": good, "d": good, "e": good, "f": good, "g": good, "h": good, "i": good},
	}
	for name, cfg := range bad {
		if _, err := LoadFitSignedCards(cfg); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
