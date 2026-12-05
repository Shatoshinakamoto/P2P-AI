package main

// project_licence_test.go — tests for --licence-from-project (LIC-8): fingerprints, manifests,
// fail-closed conflicts and unknowns, link refusal, the suggestion table, and the chat wiring
// against the fake gateway (the accepted set the gateway receives).

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testMIT = "MIT License\n\nPermission is hereby granted, free of charge, to any person obtaining a copy"
const testApache = "Apache License\n                           Version 2.0, January 2004"

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestIdentifyLicenceText(t *testing.T) {
	cases := map[string]string{
		testMIT:    "mit",
		testApache: "apache-2.0",
		"GNU AFFERO GENERAL PUBLIC LICENSE Version 3 ... GNU General Public License": "agpl-3.0",
		"Attribution-NonCommercial-ShareAlike 4.0 International":                     "cc-by-nc-sa-4.0",
		"GNU General Public License version 2":                                       "",
		testMIT + "\n" + testApache:                                                  "",
		"all rights reserved":                                                         "",
	}
	for in, want := range cases {
		if got := identifyLicenceText(in); got != want {
			t.Errorf("identifyLicenceText(%.40q) = %q, want %q", in, got, want)
		}
	}
}

func TestFingerprintsCoverTheRegistry(t *testing.T) {
	have := map[string]bool{}
	for _, fp := range licenceFingerprints {
		have[fp.id] = true
		if _, ok := licenceInfoMirror[fp.id]; !ok {
			t.Errorf("fingerprint %s is not a registry id", fp.id)
		}
	}
	for id := range licenceInfoMirror {
		if id != "unknown" && !have[id] {
			t.Errorf("registry id %s has no fingerprint", id)
		}
	}
}

func TestDetectProjectLicence(t *testing.T) {
	d := t.TempDir()
	writeFile(t, d, "package.json", `{"name":"x","license":"MIT"}`)
	writeFile(t, d, "LICENSE", testMIT)
	pl := detectProjectLicence(d)
	if pl.ID != "mit" || pl.Conflict || len(pl.Suggested) != 5 {
		t.Fatalf("got %+v", pl)
	}
	for _, e := range pl.Evidence {
		if strings.Contains(e, d) {
			t.Fatalf("evidence leaks a full path: %s", e)
		}
	}

	d = t.TempDir()
	writeFile(t, d, "pyproject.toml", "[project]\nlicense = { text = \"GPL-3.0-or-later\" }\n")
	pl = detectProjectLicence(d)
	if pl.ID != "gpl-3.0" || len(pl.Suggested) != 6 || pl.Suggested[5] != "gpl-3.0" {
		t.Fatalf("got %+v", pl)
	}

	// Disagreeing sources: conflict, nothing suggested (CWE-20).
	d = t.TempDir()
	writeFile(t, d, "Cargo.toml", "[package]\nlicense = \"MIT\"\n")
	writeFile(t, d, "LICENSE", testApache)
	pl = detectProjectLicence(d)
	if pl.ID != "unknown" || !pl.Conflict || pl.Suggested != nil {
		t.Fatalf("got %+v", pl)
	}

	// Dual-licence expression is not one id: unknown.
	d = t.TempDir()
	writeFile(t, d, "Cargo.toml", "[package]\nlicense = \"MIT OR Apache-2.0\"\n")
	if pl = detectProjectLicence(d); pl.ID != "unknown" || pl.Suggested != nil {
		t.Fatalf("got %+v", pl)
	}

	// Empty folder: unknown.
	if pl = detectProjectLicence(t.TempDir()); pl.ID != "unknown" {
		t.Fatalf("got %+v", pl)
	}
}

func TestDetectProjectLicenceRefusesLinksAndBigFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need developer mode on Windows")
	}
	d := t.TempDir()
	outside := t.TempDir()
	writeFile(t, outside, "secret", testMIT)
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(d, "LICENSE")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, d, "COPYING", testMIT+strings.Repeat(" ", projectLicenceMaxBytes))
	if pl := detectProjectLicence(d); pl.ID != "unknown" {
		t.Fatalf("a link or an oversized file must not be read: %+v", pl)
	}
}

func TestSuggestAcceptedFor(t *testing.T) {
	if s := suggestAcceptedFor("unknown"); s != nil {
		t.Fatalf("unknown must suggest nothing, got %v", s)
	}
	nc := suggestAcceptedFor("cc-by-nc-4.0")
	if len(nc) != 6 || nc[5] != "cc-by-nc-4.0" {
		t.Fatalf("nc = %v", nc)
	}
	for _, id := range suggestAcceptedFor("mit") {
		if id == "llama3.2" || id == "gemma" || id == "openrail++" || id == "cc-by-nc-4.0" {
			t.Fatalf("a permissive project must not pre-tick %s", id)
		}
	}
}

func TestChatLicenceFromProject(t *testing.T) {
	lc := &licT{T: t}
	srv := fakeGateway(t, lc)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key, "P2P_AI_MODEL": "a:1b"}
	d := t.TempDir()
	writeFile(t, d, "LICENSE", testApache)
	r := runCLI(t, env, "", "chat", "--licence-from-project", d, "hi")
	if r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	got, _ := lc.licence["accepted"].([]any)
	if len(got) != 5 || got[0] != "apache-2.0" {
		t.Fatalf("accepted = %v", lc.licence["accepted"])
	}
	// Explicit --licence wins over the suggestion.
	r = runCLI(t, env, "", "chat", "--licence-from-project", d, "--licence", "mit", "hi")
	if r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	if got, _ := lc.licence["accepted"].([]any); len(got) != 1 || got[0] != "mit" {
		t.Fatalf("accepted = %v, want [mit]", lc.licence["accepted"])
	}
	// Unknown project licence stops with a usage error (exit 2) and sends nothing.
	lc.licence = nil
	r = runCLI(t, env, "", "chat", "--licence-from-project", t.TempDir(), "hi")
	if r.code != 2 || lc.licence != nil {
		t.Fatalf("unknown project licence must stop: %+v %v", r, lc.licence)
	}
}
