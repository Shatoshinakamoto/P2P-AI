package contextpool

import (
	"strings"
	"testing"
)

func names(defs []Def) string {
	var s []string
	for _, d := range defs {
		s = append(s, d.Name)
	}
	return strings.Join(s, "|")
}

func TestFindDepsManifests(t *testing.T) {
	gomod := "module x\n\ngo 1.22\n\nrequire (\n\tgithub.com/a/b v1.2.3\n\tgolang.org/x/y v0.1.0 // indirect\n)\nrequire single.example/z v2.0.0\n"
	if got := names(FindDefs("svc/go.mod", []byte(gomod))); got != "github.com/a/b v1.2.3|golang.org/x/y v0.1.0 (indirect)|single.example/z v2.0.0" {
		t.Fatalf("go.mod: %q", got)
	}
	pkg := `{"name":"w","dependencies":{"left-pad":"^1.3.0","react":"18.2.0"},"devDependencies":{"vitest":"~1.0.0"}}`
	if got := names(FindDefs("web/package.json", []byte(pkg))); got != "left-pad ^1.3.0|react 18.2.0|vitest ~1.0.0 (dev)" {
		t.Fatalf("package.json: %q", got)
	}
	req := "# comment\n-r base.txt\nrequests==2.31.0\nflask[async]>=2.0,<3\nnumpy\n--index-url https://evil.example\n"
	if got := names(FindDefs("requirements-dev.txt", []byte(req))); got != "requests ==2.31.0|flask >=2.0,<3|numpy" {
		t.Fatalf("requirements: %q", got)
	}
	cargo := "[package]\nname=\"x\"\n\n[dependencies]\nserde = \"1.0\"\ntokio = { version = \"1.38\", features = [\"full\"] }\n\n[dev-dependencies]\ncriterion = \"0.5\"\n\n[features]\ndefault = []\n"
	if got := names(FindDefs("Cargo.toml", []byte(cargo))); got != "serde 1.0|tokio 1.38|criterion 0.5 (dev)" {
		t.Fatalf("Cargo.toml: %q", got)
	}
}

func TestFindDepsBounds(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 500; i++ {
		b.WriteString("pkg" + strings.Repeat("a", i%7) + "==1.0\n")
	}
	if n := len(FindDefs("requirements.txt", []byte(b.String()))); n != MaxDepsPerFile {
		t.Fatalf("got %d, want cap %d", n, MaxDepsPerFile)
	}
	if FindDefs("package.json", []byte("{not json")) != nil {
		t.Fatal("broken JSON must give nothing")
	}
	if FindDefs("package.json", []byte(strings.Repeat(" ", maxManifestBytes+1))) != nil {
		t.Fatal("oversized manifest must be skipped")
	}
	if IsManifest("src/go.mod.txt") || IsManifest("notrequirements.txt") {
		t.Fatal("only exact manifest names")
	}
}
