package flow

// Tests of the flow package: the four forms give the same flow, hostile inputs are refused
// (alias bombs, tags, duplicate keys, huge or deep input, secrets, shell strings, path tricks,
// date values, unknown keys), presets, the narrow-only policy and format conversion.
// SECURITY: these pin the controls in the package comment (CWE-20, CWE-776, CWE-400, CWE-798,
// CWE-78, CWE-22, CWE-1333, CWE-15).

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const mdYAML = `---
p2p_flow: 1
preset: universal-first
targets:
  required: [linux, windows]
  optional: [macos]
sync:
  method: drafts
  when: after-stage
  conflicts: stop
  exclude: ["vendor/**", "*.log"]
stages:
  - id: edit
    on: universal
    tools: [filesystem, git, code, quality, build]
  - id: test
    on: [linux, windows]
    run:
      linux: ["make", "test"]
      windows: ["powershell", "-NoProfile", "-File", "scripts/test.ps1"]
    parallel: true
  - id: debug
    on: failing
    edit: true
    max_rounds: 3
  - id: converge
    on: all
    sync_back: true
    rerun: [test]
models:
  edit: qwen3-coder:30b
  debug: same
approvals:
  writes: ask
  exec: auto-in-sandbox
limits:
  max_steps: 80
  wall_minutes: 45
windows:
  backends: [codex-elevated, vm]
---

# Project notes

- Never edit vendor/.
`

const mdTOML = `+++
p2p_flow = 1
preset = "universal-first"

[targets]
required = ["linux", "windows"]
optional = ["macos"]

[sync]
method = "drafts"
when = "after-stage"
conflicts = "stop"
exclude = ["vendor/**", "*.log"]

[[stages]]
id = "edit"
on = "universal"
tools = ["filesystem", "git", "code", "quality", "build"]

[[stages]]
id = "test"
on = ["linux", "windows"]
parallel = true
[stages.run]
linux = ["make", "test"]
windows = ["powershell", "-NoProfile", "-File", "scripts/test.ps1"]

[[stages]]
id = "debug"
on = "failing"
edit = true
max_rounds = 3

[[stages]]
id = "converge"
on = "all"
sync_back = true
rerun = ["test"]

[models]
edit = "qwen3-coder:30b"
debug = "same"

[approvals]
writes = "ask"
exec = "auto-in-sandbox"

[limits]
max_steps = 80
wall_minutes = 45

[windows]
backends = ["codex-elevated", "vm"]
+++

# Project notes

- Never edit vendor/.
`

const jsonFlow = `{
  "p2p_flow": 1,
  "preset": "universal-first",
  "targets": {"required": ["linux", "windows"], "optional": ["macos"]},
  "sync": {"method": "drafts", "when": "after-stage", "conflicts": "stop", "exclude": ["vendor/**", "*.log"]},
  "stages": [
    {"id": "edit", "on": "universal", "tools": ["filesystem", "git", "code", "quality", "build"]},
    {"id": "test", "on": ["linux", "windows"], "parallel": true,
     "run": {"linux": ["make", "test"], "windows": ["powershell", "-NoProfile", "-File", "scripts/test.ps1"]}},
    {"id": "debug", "on": "failing", "edit": true, "max_rounds": 3},
    {"id": "converge", "on": "all", "sync_back": true, "rerun": ["test"]}
  ],
  "models": {"edit": "qwen3-coder:30b", "debug": "same"},
  "approvals": {"writes": "ask", "exec": "auto-in-sandbox"},
  "limits": {"max_steps": 80, "wall_minutes": 45},
  "windows": {"backends": ["codex-elevated", "vm"]},
  "instructions": ".p2p-ai/instructions.md"
}`

func mustParse(t *testing.T, f Format, s string) *Parsed {
	t.Helper()
	p, err := Parse(f, []byte(s))
	if err != nil {
		t.Fatalf("Parse(%s): %v", f, err)
	}
	return p
}

func TestFourFormsGiveTheSameFlow(t *testing.T) {
	a := mustParse(t, FormatMarkdownYAML, mdYAML)
	b := mustParse(t, FormatMarkdownTOML, mdTOML)
	c := mustParse(t, FormatJSON, jsonFlow)
	yamlOnly := strings.SplitN(strings.TrimPrefix(mdYAML, "---\n"), "\n---\n", 2)[0] + "\ninstructions: .p2p-ai/instructions.md\n"
	d := mustParse(t, FormatYAML, yamlOnly)
	if a.Body != b.Body || !strings.Contains(a.Body, "Never edit vendor/") {
		t.Fatalf("bodies differ or missing: %q vs %q", a.Body, b.Body)
	}
	if !reflect.DeepEqual(normalizeForCompare(a.Flow), normalizeForCompare(b.Flow)) {
		t.Fatalf("YAML and TOML headers differ:\n%+v\n%+v", a.Flow, b.Flow)
	}
	ca, cc := a.Flow.Clone(), c.Flow.Clone()
	cc.Instructions = ""
	if !reflect.DeepEqual(normalizeForCompare(ca), normalizeForCompare(cc)) {
		t.Fatalf("Markdown and JSON differ:\n%+v\n%+v", ca, cc)
	}
	if !reflect.DeepEqual(normalizeForCompare(c.Flow), normalizeForCompare(d.Flow)) {
		t.Fatalf("JSON and YAML differ")
	}
	if got := a.Flow.Stages[1].Run["windows"]; len(got) != 4 || got[3] != "scripts/test.ps1" {
		t.Fatalf("run args: %v", got)
	}
	if a.Flow.Stages[0].On[0] != CopyUniversal {
		t.Fatalf("single on value not turned into a list: %v", a.Flow.Stages[0].On)
	}
}

func TestFormatForPathAndSource(t *testing.T) {
	cases := map[string]Format{"P2P-AI.md": FormatMarkdownYAML, ".p2p-ai/flow.yaml": FormatYAML, ".p2p-ai/flow.json": FormatJSON}
	for p, want := range cases {
		got, err := FormatForPath(p, []byte("---\n"))
		if err != nil || got != want {
			t.Errorf("%s: %v %v", p, got, err)
		}
	}
	if got, _ := FormatForPath("P2P-AI.md", []byte("+++\n")); got != FormatMarkdownTOML {
		t.Errorf("toml fence not detected: %v", got)
	}
	if _, err := FormatForPath("flow.sh", nil); err == nil {
		t.Error("unknown extension accepted")
	}
	none, err := Source(func(string) bool { return false })
	if none != "" || err != nil {
		t.Errorf("no file: %q %v", none, err)
	}
	one, err := Source(func(p string) bool { return p == FileJSON })
	if one != FileJSON || err != nil {
		t.Errorf("one file: %q %v", one, err)
	}
	_, err = Source(func(p string) bool { return p != FileYAML })
	if err == nil || err.Code != "flow_ambiguous" || len(err.Files) != 2 {
		t.Errorf("ambiguous not refused: %v", err)
	}
}

func code(err error) string {
	if fe, ok := AsError(err); ok {
		return fe.Code
	}
	if err == nil {
		return ""
	}
	return "other"
}

func TestHostileInputsAreRefused(t *testing.T) {
	bomb := "p2p_flow: 1\na: &a [x, x, x, x, x, x, x, x, x]\nb: &b [*a, *a, *a, *a, *a, *a, *a, *a]\nc: [*b, *b, *b, *b, *b, *b, *b]\n"
	deep := "p2p_flow: 1\nstages:" + strings.Repeat("\n  - ", 1) + strings.Repeat("{a: ", 20) + "1" + strings.Repeat("}", 20) + "\n"
	manyKeys := "p2p_flow: 1\nmodels:\n"
	for i := 0; i < 300; i++ {
		manyKeys += fmt.Sprintf("  k%d: m\n", i)
	}
	cases := []struct {
		name   string
		format Format
		in     string
		want   string
	}{
		{"alias bomb", FormatYAML, bomb, "flow_invalid"},
		{"merge key", FormatYAML, "p2p_flow: 1\n<<: {preset: review}\n", "flow_invalid"},
		{"explicit tag", FormatYAML, "p2p_flow: !!int 1\n", "flow_invalid"},
		{"custom tag", FormatYAML, "p2p_flow: 1\npreset: !evil review\n", "flow_invalid"},
		{"timestamp", FormatYAML, "p2p_flow: 1\npreset: 2026-11-24\n", "flow_invalid"},
		{"two documents", FormatYAML, "p2p_flow: 1\n---\npreset: review\n", "flow_invalid"},
		{"duplicate yaml key", FormatYAML, "p2p_flow: 1\npreset: review\npreset: port\n", "flow_invalid"},
		{"duplicate json key", FormatJSON, `{"p2p_flow":1,"network":"none","network":"registries"}`, "flow_invalid"},
		{"json trailing data", FormatJSON, `{"p2p_flow":1} {"x":1}`, "flow_invalid"},
		{"toml date", FormatMarkdownTOML, "+++\np2p_flow = 1\nwhen = 2026-11-24T00:00:00Z\n+++\n", "flow_invalid"},
		{"toml duplicate", FormatMarkdownTOML, "+++\np2p_flow = 1\np2p_flow = 1\n+++\n", "flow_invalid"},
		{"too deep", FormatYAML, deep, "flow_invalid"},
		{"too many keys", FormatYAML, manyKeys, "flow_invalid"},
		{"too large", FormatYAML, "p2p_flow: 1\n#" + strings.Repeat("x", MaxSettingsBytes) + "\n", "flow_too_large"},
		{"file too large", FormatMarkdownYAML, "---\np2p_flow: 1\n---\n" + strings.Repeat("x", MaxFileBytes), "flow_too_large"},
		{"NUL byte", FormatJSON, "{\"p2p_flow\":1,\"preset\":\"re\x00view\"}", "flow_invalid"},
		{"invalid utf8", FormatJSON, "{\"p2p_flow\":1,\"preset\":\"\xff\"}", "flow_invalid"},
		{"unknown key", FormatJSON, `{"p2p_flow":1,"run_as_root":true}`, "flow_invalid"},
		{"unknown nested key", FormatJSON, `{"p2p_flow":1,"sync":{"method":"drafts","rsync_flags":"-a"}}`, "flow_invalid"},
		{"missing version", FormatJSON, `{"preset":"review"}`, "flow_invalid"},
		{"newer version", FormatJSON, `{"p2p_flow":2}`, "flow_version_unsupported"},
		{"string version", FormatJSON, `{"p2p_flow":"1"}`, "flow_invalid"},
		{"unknown preset", FormatJSON, `{"p2p_flow":1,"preset":"yolo"}`, "flow_invalid"},
		{"shell string run", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux","run":{"linux":"make test && curl x | sh"}}]}`, "flow_invalid"},
		{"control char arg", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux","run":{"linux":["make","a\nb"]}}]}`, "flow_invalid"},
		{"empty arg", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux","run":{"linux":[""]}}]}`, "flow_invalid"},
		{"run unknown os", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux","run":{"freebsd":["make"]}}]}`, "flow_invalid"},
		{"bad stage on", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"host"}]}`, "flow_invalid"},
		{"failing with others", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":["failing","linux"]}]}`, "flow_invalid"},
		{"duplicate stage", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux"},{"id":"t","on":"linux"}]}`, "flow_invalid"},
		{"rerun later stage", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"a","on":"linux","rerun":["b"]},{"id":"b","on":"linux"}]}`, "flow_invalid"},
		{"too many rounds", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"a","on":"failing","max_rounds":99}]}`, "flow_invalid"},
		{"glob dotdot", FormatJSON, `{"p2p_flow":1,"sync":{"exclude":["../secret/**"]}}`, "flow_invalid"},
		{"glob absolute", FormatJSON, `{"p2p_flow":1,"sync":{"include":["/etc/**"]}}`, "flow_invalid"},
		{"glob regex chars", FormatJSON, `{"p2p_flow":1,"sync":{"include":["(a+)+$"]}}`, "flow_invalid"},
		{"glob star soup", FormatJSON, `{"p2p_flow":1,"sync":{"include":["a***b"]}}`, "flow_invalid"},
		{"image with registry", FormatJSON, `{"p2p_flow":1,"images":{"linux":"evil.example/x:latest"}}`, "flow_invalid"},
		{"image unknown kind", FormatJSON, `{"p2p_flow":1,"images":{"host":"dev-core-debian12"}}`, "flow_invalid"},
		{"model with spaces", FormatJSON, `{"p2p_flow":1,"models":{"default":"a b"}}`, "flow_invalid"},
		{"model for unknown stage", FormatJSON, `{"p2p_flow":1,"models":{"nope":"llama3"}}`, "flow_invalid"},
		{"instructions traversal", FormatJSON, `{"p2p_flow":1,"instructions":"../../etc/passwd.md"}`, "flow_invalid"},
		{"instructions absolute", FormatJSON, `{"p2p_flow":1,"instructions":"/etc/notes.md"}`, "flow_invalid"},
		{"instructions not text", FormatJSON, `{"p2p_flow":1,"instructions":"run.sh"}`, "flow_invalid"},
		{"instructions in markdown", FormatMarkdownYAML, "---\np2p_flow: 1\ninstructions: x.md\n---\n", "flow_invalid"},
		{"secret value", FormatJSON, `{"p2p_flow":1,"models":{"default":"ghp_abcdefghijklmnopqrstuvwxyz0123456789"}}`, "flow_secret_refused"},
		{"private key", FormatYAML, "p2p_flow: 1\npreset: \"-----BEGIN RSA PRIVATE KEY-----\"\n", "flow_secret_refused"},
		{"p2p api key", FormatJSON, `{"p2p_flow":1,"stages":[{"id":"t","on":"linux","run":{"linux":["curl","-H","p2p_sk_0123456789abcdef"]}}]}`, "flow_secret_refused"},
		{"unclosed header", FormatMarkdownYAML, "---\np2p_flow: 1\n", "flow_invalid"},
		{"no header", FormatMarkdownYAML, "# just notes\n", "flow_invalid"},
		{"not a mapping", FormatJSON, `[1,2,3]`, "flow_invalid"},
		{"optional also required", FormatJSON, `{"p2p_flow":1,"targets":{"required":["linux"],"optional":["linux"]}}`, "flow_invalid"},
		{"universal as target", FormatJSON, `{"p2p_flow":1,"targets":{"required":["universal"]}}`, "flow_invalid"},
		{"shared volume native eol", FormatJSON, `{"p2p_flow":1,"sync":{"method":"shared-volume","line_endings":"native"}}`, "flow_invalid"},
		{"limits out of range", FormatJSON, `{"p2p_flow":1,"limits":{"max_steps":-1}}`, "flow_invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() { _, err := Parse(c.format, []byte(c.in)); done <- err }()
			select {
			case err := <-done:
				if got := code(err); got != c.want {
					t.Fatalf("got %q (%v), want %q", got, err, c.want)
				}
				if fe, ok := AsError(err); ok && strings.Contains(fe.Error(), "ghp_") {
					t.Fatal("error echoes the secret")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("parse did not finish in time")
			}
		})
	}
}

func TestBodySecretsAndLineNumbers(t *testing.T) {
	if CheckBodySecrets("use key AKIAABCDEFGHIJKLMNOP please") == nil {
		t.Fatal("AWS key in body accepted")
	}
	if CheckBodySecrets("never edit vendor/") != nil {
		t.Fatal("plain notes refused")
	}
	_, err := Parse(FormatMarkdownYAML, []byte("---\np2p_flow: 1\nsync:\n  method: rsync\n---\n"))
	fe, ok := AsError(err)
	if !ok || fe.Path != "sync.method" || fe.Line != 4 {
		t.Fatalf("want path sync.method at line 4, got %v (line %d)", err, fe.Line)
	}
	_, err = Parse(FormatMarkdownYAML, []byte("---\np2p_flow: 1\npreset: &x review\n---\n"))
	fe, ok = AsError(err)
	if !ok || fe.Line != 3 {
		t.Fatalf("want line 3 for the anchor, got %v", err)
	}
}

func TestGlob(t *testing.T) {
	cases := []struct {
		p, s string
		want bool
	}{
		{"vendor/**", "vendor", true},
		{"vendor/**", "vendor/a/b.go", true},
		{"vendor/**", "src/vendor/a", false},
		{"**/node_modules/**", "web/node_modules/x/y.js", true},
		{"*.log", "a.log", true},
		{"*.log", "logs/a.log", false},
		{"**/*.log", "logs/a.log", true},
		{"src/?.go", "src/a.go", true},
		{"src/?.go", "src/ab.go", false},
		{"**", "anything/at/all", true},
	}
	for _, c := range cases {
		if got := Match(c.p, c.s); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.p, c.s, got)
		}
	}
	if Included(".git/config", nil, nil) || Included("a/node_modules/b", nil, nil) {
		t.Error("default excludes not applied")
	}
	if !Included("src/main.go", []string{"src/**"}, nil) || Included("docs/a.md", []string{"src/**"}, nil) {
		t.Error("include list wrong")
	}
	// SECURITY: a hostile but valid pattern against a long path finishes quickly (CWE-1333).
	pat := "**/" + strings.Repeat("*a", 60) + "*/**/**/**"
	path := strings.Repeat("a/", 100) + strings.Repeat("a", 200)
	start := time.Now()
	Match(pat, path)
	if time.Since(start) > time.Second {
		t.Fatal("glob match too slow")
	}
}

func basePolicy() Policy {
	return Policy{
		CopyKinds:   []string{CopyUniversal, CopyLinux, CopyWindows},
		SyncMethods: []string{"drafts", "git"},
		MaxSteps:    100, WallMinutes: 60,
		Images:          map[string][]string{CopyLinux: {"dev-systems-debian12"}},
		WindowsBackends: FlowWindowsBackends,
	}
}

func TestResolveDefaultsAndNarrowOnly(t *testing.T) {
	// No file: default preset, safest approvals, owner limits, universal copy thrown away.
	eff, err := Resolve(basePolicy(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	f := eff.Flow
	if f.Preset != "universal-first" || f.Approvals.Writes != "ask" || f.Approvals.Exec != "ask" ||
		f.Network != "none" || f.Limits.MaxSteps != 100 || *f.PersistUniversal || f.Sync.Method != "drafts" {
		t.Fatalf("defaults wrong: %+v %+v %+v", f, f.Approvals, f.Limits)
	}
	if !reflect.DeepEqual(f.Kinds(), []string{CopyUniversal, CopyLinux}) {
		t.Fatalf("kinds: %v", f.Kinds())
	}
	// Owner default preset (S3) and run override.
	p := basePolicy()
	p.DefaultPreset = "os-direct"
	eff, _ = Resolve(p, nil, "")
	if eff.Flow.Preset != "os-direct" || eff.Sources["preset"] != "policy" {
		t.Fatalf("owner default preset ignored: %v", eff.Sources)
	}
	eff, _ = Resolve(p, nil, "matrix-test")
	if eff.Flow.Preset != "matrix-test" || eff.Sources["preset"] != "request" {
		t.Fatal("request preset ignored")
	}
	// The full example resolves against a policy that allows what it asks; macOS (optional, not
	// available) is dropped.
	a := mustParse(t, FormatMarkdownYAML, mdYAML)
	p = basePolicy()
	p.AllowAutoExec = true
	eff, err = Resolve(p, a.Flow, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(eff.Flow.Targets.Optional) != 0 || eff.Sources["stages"] != "file" || eff.Flow.Limits.MaxSteps != 80 {
		t.Fatalf("resolve example: %+v %v", eff.Flow.Targets, eff.Sources)
	}

	widen := []struct {
		name string
		js   string
		pol  func(*Policy)
	}{
		{"target not available", `{"p2p_flow":1,"targets":{"required":["macos"]}}`, nil},
		{"universal not available", `{"p2p_flow":1}`, func(p *Policy) { p.CopyKinds = []string{CopyLinux} }},
		{"sync method not allowed", `{"p2p_flow":1,"sync":{"method":"shared-volume"}}`, nil},
		{"shared volume on public", `{"p2p_flow":1,"sync":{"method":"shared-volume"}}`, func(p *Policy) {
			p.SyncMethods = []string{"drafts", "shared-volume"}
			p.PublicProject = true
		}},
		{"registries not allowed", `{"p2p_flow":1,"network":"registries"}`, nil},
		{"auto writes not allowed", `{"p2p_flow":1,"approvals":{"writes":"auto-in-copy"}}`, nil},
		{"auto exec not allowed", `{"p2p_flow":1,"approvals":{"exec":"auto-in-sandbox"}}`, nil},
		{"more steps than gateway", `{"p2p_flow":1,"limits":{"max_steps":500}}`, nil},
		{"longer than gateway", `{"p2p_flow":1,"limits":{"wall_minutes":600}}`, nil},
		{"image not in list", `{"p2p_flow":1,"images":{"linux":"dev-all-debian12"}}`, nil},
	}
	for _, c := range widen {
		t.Run(c.name, func(t *testing.T) {
			pf := mustParse(t, FormatJSON, c.js)
			pol := basePolicy()
			if c.pol != nil {
				c.pol(&pol)
			}
			_, err := Resolve(pol, pf.Flow, "")
			if code(err) != "policy_narrow_only" {
				t.Fatalf("got %v, want policy_narrow_only", err)
			}
		})
	}
	// A stage on a copy that is not a target is a flow error.
	pf := mustParse(t, FormatJSON, `{"p2p_flow":1,"stages":[{"id":"w","on":"windows"}]}`)
	if _, err := Resolve(basePolicy(), pf.Flow, ""); code(err) != "flow_invalid" {
		t.Fatalf("stage on non-target accepted: %v", err)
	}
	// Allowed things pass: shared volume on a private project, git, registries when allowed.
	pf = mustParse(t, FormatJSON, `{"p2p_flow":1,"sync":{"method":"shared-volume"},"network":"registries","persist_universal":true}`)
	pol := basePolicy()
	pol.SyncMethods = []string{"drafts", "shared-volume", "git"}
	pol.AllowRegistries = true
	eff, err = Resolve(pol, pf.Flow, "")
	if err != nil || eff.Flow.Sync.Method != "shared-volume" || eff.Flow.Sync.Conflicts != "stop" || !*eff.Flow.PersistUniversal {
		t.Fatalf("allowed settings refused or merged wrong: %v %+v", err, eff)
	}
}

func TestPresetsResolveAndAreIsolated(t *testing.T) {
	pol := basePolicy()
	for _, name := range PresetNames() {
		if _, err := Resolve(pol, nil, name); err != nil {
			t.Errorf("preset %s: %v", name, err)
		}
	}
	p := Preset("universal-first")
	p.Stages[0].On[0] = "windows"
	if Preset("universal-first").Stages[0].On[0] != CopyUniversal {
		t.Fatal("changing a returned preset changed the table")
	}
	if len(PresetNames()) != 6 {
		t.Fatalf("presets: %v", PresetNames())
	}
}

func TestConvertRoundTrips(t *testing.T) {
	src := mustParse(t, FormatMarkdownYAML, mdYAML)
	for _, to := range []Format{FormatMarkdownYAML, FormatMarkdownTOML, FormatYAML, FormatJSON} {
		out, err := Convert(src.Flow, src.Body, to)
		if err != nil {
			t.Fatalf("convert to %s: %v", to, err)
		}
		back := mustParse(t, to, out.Text)
		want := src.Flow.Clone()
		want.Instructions = back.Flow.Instructions
		if !reflect.DeepEqual(normalizeForCompare(back.Flow), normalizeForCompare(want)) {
			t.Fatalf("%s round trip differs:\n%s", to, out.Text)
		}
		switch to {
		case FormatYAML, FormatJSON:
			if out.InstructionsPath != DefaultInstructionsFile || !strings.Contains(out.InstructionsText, "vendor") {
				t.Fatalf("%s: notes not moved to the instructions file", to)
			}
		default:
			if !strings.Contains(back.Body, "Never edit vendor/") {
				t.Fatalf("%s: body lost", to)
			}
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{mdYAML, mdTOML, jsonFlow, "---\n---\n", "+++\n+++\n", "{}"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, fm := range []Format{FormatMarkdownYAML, FormatMarkdownTOML, FormatYAML, FormatJSON} {
			p, err := Parse(fm, []byte(s))
			if err == nil && p.Flow.Version != SupportedVersion {
				t.Fatalf("accepted flow without version 1")
			}
		}
	})
}

// TestWindowsBackends pins the windows.backends key: an allow-list without codex-restricted,
// narrow-only against the policy, and the policy's list when the file names none.
func TestWindowsBackends(t *testing.T) {
	a := mustParse(t, FormatMarkdownYAML, mdYAML)
	if w := a.Flow.Windows; w == nil || !reflect.DeepEqual(w.Backends, []string{"codex-elevated", "vm"}) {
		t.Fatalf("parsed windows: %+v", a.Flow.Windows)
	}
	for _, bad := range []string{
		"windows: {backends: [codex-restricted]}",
		"windows: {backends: [vm, codex-restricted]}",
		"windows: {backends: [wsl]}",
		"windows: {backends: [vm, vm]}",
		"windows: {backends: []}",
		"windows: {backends: vm}",
		"windows: {isolation: [vm]}",
		"windows: [vm]",
	} {
		_, err := Parse(FormatYAML, []byte("p2p_flow: 1\n"+bad+"\n"))
		if code(err) != "flow_invalid" {
			t.Fatalf("%s: want flow_invalid, got %v", bad, err)
		}
		if strings.Contains(bad, "codex-restricted") && !strings.Contains(err.Error(), "never for flows") {
			t.Fatalf("%s: message does not say why: %v", bad, err)
		}
	}
	// No file value: the policy's list (vm only when the policy names none).
	np := basePolicy()
	np.WindowsBackends = nil
	eff, err := Resolve(np, nil, "")
	if err != nil || !reflect.DeepEqual(eff.Flow.Windows.Backends, []string{BackendVM}) || eff.Sources["windows"] != "policy" {
		t.Fatalf("default: %+v %v", eff, err)
	}
	p := basePolicy()
	p.AllowAutoExec = true
	p.WindowsBackends = []string{BackendCodexElevated, BackendVM}
	eff, err = Resolve(p, a.Flow, "")
	if err != nil || !reflect.DeepEqual(eff.Flow.Windows.Backends, []string{"codex-elevated", "vm"}) || eff.Sources["windows"] != "file" {
		t.Fatalf("file within policy: %+v %v", eff, err)
	}
	// SECURITY: a file asking for a backend the policy does not allow is refused (narrow only).
	p.WindowsBackends = []string{BackendVM}
	if _, err := Resolve(p, a.Flow, ""); code(err) != "policy_narrow_only" {
		t.Fatalf("wider than policy: %v", err)
	}
	// Even a policy that somehow lists codex-restricted cannot pass it through a file.
	p.WindowsBackends = []string{BackendCodexRestricted}
	f := a.Flow.Clone()
	f.Windows = &Windows{Backends: []string{BackendCodexRestricted}}
	if _, err := Resolve(p, f, ""); code(err) != "policy_narrow_only" {
		t.Fatalf("codex-restricted through a tampered policy: %v", err)
	}
	// Conversion keeps the key in every form.
	for _, to := range []Format{FormatMarkdownTOML, FormatJSON, FormatYAML} {
		c, err := Convert(a.Flow, a.Body, to)
		if err != nil || !strings.Contains(c.Text, "codex-elevated") {
			t.Fatalf("convert to %s: %v %v", to, c, err)
		}
	}
}

// TestLinuxBackends pins the linux.backends key (ADR-057 follow-up): an allow-list of container and
// linux-native, narrow-only against the policy, and the policy's list (container only when the
// policy names none) when the file names none.
func TestLinuxBackends(t *testing.T) {
	a, err := Parse(FormatYAML, []byte("p2p_flow: 1\nlinux: {backends: [linux-native, container]}\n"))
	if err != nil || a.Flow.Linux == nil || !reflect.DeepEqual(a.Flow.Linux.Backends, []string{"linux-native", "container"}) {
		t.Fatalf("parsed linux: %+v %v", a, err)
	}
	// SECURITY: shape and allow-list (CWE-20).
	for _, bad := range []string{
		"linux: {backends: [vm]}",
		"linux: {backends: [bwrap]}",
		"linux: {backends: [container, container]}",
		"linux: {backends: []}",
		"linux: {backends: container}",
		"linux: {isolation: [container]}",
		"linux: [container]",
	} {
		if _, err := Parse(FormatYAML, []byte("p2p_flow: 1\n"+bad+"\n")); code(err) != "flow_invalid" {
			t.Fatalf("%s: want flow_invalid, got %v", bad, err)
		}
	}
	np := basePolicy()
	eff, err := Resolve(np, nil, "")
	if err != nil || !reflect.DeepEqual(eff.Flow.Linux.Backends, []string{BackendContainer}) || eff.Sources["linux"] != "policy" {
		t.Fatalf("default: %+v %v", eff, err)
	}
	p := basePolicy()
	p.LinuxBackends = FlowLinuxBackends
	eff, err = Resolve(p, a.Flow, "")
	if err != nil || !reflect.DeepEqual(eff.Flow.Linux.Backends, []string{"linux-native", "container"}) || eff.Sources["linux"] != "file" {
		t.Fatalf("file within policy: %+v %v", eff, err)
	}
	// SECURITY: a file asking for a backend the policy does not allow is refused (narrow only).
	p.LinuxBackends = []string{BackendContainer}
	if _, err := Resolve(p, a.Flow, ""); code(err) != "policy_narrow_only" {
		t.Fatalf("wider than policy: %v", err)
	}
	// Clone copies the list; conversion keeps the key in every form.
	c := a.Flow.Clone()
	c.Linux.Backends[0] = "x"
	if a.Flow.Linux.Backends[0] != "linux-native" {
		t.Fatal("Clone shares the linux list")
	}
	for _, to := range []Format{FormatMarkdownTOML, FormatJSON, FormatYAML} {
		cv, err := Convert(a.Flow, a.Body, to)
		if err != nil || !strings.Contains(cv.Text, "linux-native") {
			t.Fatalf("convert to %s: %v %v", to, cv, err)
		}
	}
}
