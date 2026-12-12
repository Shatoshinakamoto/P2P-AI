package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, name, s string) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCLI(t *testing.T) {
	var tr strings.Builder
	for i := 0; i < 50; i++ {
		tr.WriteString(fmt.Sprintf(`{"at_ms":%d,"prompt_tokens":300,"out_tokens":60,"tenant":"a","model":"m"}`, (i%10)*100) + "\n")
	}
	tp, wp := write(t, "t.jsonl", tr.String()), write(t, "w.json", `{"queue":40}`)
	var o1, o2, e bytes.Buffer
	if c := run([]string{"--trace", tp, "--weights", wp, "--baseline", "--json"}, &o1, &e); c != 0 {
		t.Fatalf("exit %d: %s", c, e.String())
	}
	run([]string{"--trace", tp, "--weights", wp, "--baseline", "--json"}, &o2, &e)
	if o1.String() != o2.String() || !strings.Contains(o1.String(), "baseline") {
		t.Fatal("CLI output not deterministic or missing baseline")
	}
	if c := run([]string{"--trace", tp}, &o1, &e); c != 2 {
		t.Fatalf("missing flag exit %d", c)
	}
	if c := run([]string{"--trace", tp, "--weights", write(t, "b.json", `{"queue":-3}`)}, &o1, &e); c != 1 {
		t.Fatalf("bad weights exit %d", c)
	}
	if c := run([]string{"--trace", "/nonexistent", "--weights", wp}, &o1, &e); c != 1 {
		t.Fatalf("missing file exit %d", c)
	}
}
