// deps.go -- declared dependencies of a project from its package manifests (ADR-020, slice T10).
//
// What it does: for go.mod, package.json, requirements*.txt and Cargo.toml, findDeps lists every declared
// dependency as a Def of kind "dep" whose Name is "<name> <version-or-range>" plus " (dev)" or
// " (indirect)" where the file says so. The gateway tool context_deps reads these entries. Nothing is
// resolved, downloaded or looked up on the network: it is what the manifest says, not what is installed.
//
// Security: pure text parsing of an uploaded file with RE2 patterns (linear time), at most MaxDepsPerFile
// entries, files over maxManifestBytes skipped (CWE-400, CWE-1333); the JSON parse is of a bounded document
// into maps of strings. The output is untrusted text for a model (OWASP LLM01); the caller cleans it.
package contextpool

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

const (
	// MaxDepsPerFile bounds the dependencies listed for one manifest (kind "dep").
	MaxDepsPerFile = 200
	// maxManifestBytes: a manifest larger than this is not parsed.
	maxManifestBytes = 1 << 20
)

var (
	goModReq   = regexp.MustCompile(`^\s*(?:require\s+)?([A-Za-z0-9][A-Za-z0-9._~/-]{0,200})\s+(v[0-9][A-Za-z0-9.+_-]{0,60})(\s*//\s*indirect)?`)
	reqLine    = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]{0,100})\s*(?:\[[^\]]{0,100}\])?\s*((?:[<>=!~]=?|===)\s*[A-Za-z0-9.*+_-]{1,40}(?:\s*,\s*[<>=!~]=?\s*[A-Za-z0-9.*+_-]{1,40}){0,3})?`)
	cargoSect  = regexp.MustCompile(`^\[\s*((?:[a-z-]+\.)?(?:dev-|build-)?dependencies)\s*\]`)
	cargoPlain = regexp.MustCompile(`^([A-Za-z0-9_-]{1,100})\s*=\s*"([^"]{1,60})"`)
	cargoTable = regexp.MustCompile(`^([A-Za-z0-9_-]{1,100})\s*=\s*\{[^}]*version\s*=\s*"([^"]{1,60})"`)
)

// manifestKind returns "gomod", "npm", "pip" or "cargo" for a manifest's path, or "".
func manifestKind(path string) string {
	base := path[strings.LastIndexByte(path, '/')+1:]
	switch {
	case base == "go.mod":
		return "gomod"
	case base == "package.json":
		return "npm"
	case base == "Cargo.toml":
		return "cargo"
	case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
		return "pip"
	}
	return ""
}

// IsManifest reports whether path names a manifest findDeps understands.
func IsManifest(path string) bool { return manifestKind(path) != "" }

// findDeps lists the dependencies a manifest declares, in file order, at most MaxDepsPerFile.
func findDeps(path string, data []byte) []Def {
	kind := manifestKind(path)
	if kind == "" || len(data) > maxManifestBytes {
		return nil
	}
	var out []Def
	add := func(line int, name, ver, tag string) {
		if len(out) < MaxDepsPerFile && name != "" {
			n := name + " " + strings.TrimSpace(ver)
			if tag != "" {
				n += " (" + tag + ")"
			}
			out = append(out, Def{Line: line, Kind: "dep", Name: strings.TrimSpace(n)})
		}
	}
	if kind == "npm" {
		var doc map[string]json.RawMessage
		if json.Unmarshal(data, &doc) != nil {
			return nil
		}
		for _, sect := range [][2]string{{"dependencies", ""}, {"devDependencies", "dev"}, {"peerDependencies", "peer"}, {"optionalDependencies", "optional"}} {
			var m map[string]string
			if raw, has := doc[sect[0]]; !has || json.Unmarshal(raw, &m) != nil {
				continue
			}
			names := make([]string, 0, len(m))
			for k := range m {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				add(lineOf(data, `"`+k+`"`), k, m[k], sect[1])
			}
			m = nil
		}
		return out
	}
	section, inGoBlock := "", false
	line := 0
	for _, l := range bytes.Split(data, []byte("\n")) {
		line++
		if len(l) > 400 {
			continue
		}
		t := strings.TrimSpace(string(bytes.TrimRight(l, "\r")))
		switch kind {
		case "gomod":
			if strings.HasPrefix(t, "require (") || t == "require(" {
				inGoBlock = true
				continue
			}
			if inGoBlock && strings.HasPrefix(t, ")") {
				inGoBlock = false
				continue
			}
			if inGoBlock || strings.HasPrefix(t, "require ") {
				if m := goModReq.FindStringSubmatch(t); m != nil {
					tag := ""
					if m[3] != "" {
						tag = "indirect"
					}
					add(line, m[1], m[2], tag)
				}
			}
		case "pip":
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "-") {
				continue
			}
			if m := reqLine.FindStringSubmatch(t); m != nil {
				add(line, m[1], strings.ReplaceAll(m[2], " ", ""), "")
			}
		case "cargo":
			if m := cargoSect.FindStringSubmatch(t); m != nil {
				section = m[1]
				continue
			}
			if strings.HasPrefix(t, "[") {
				section = ""
				continue
			}
			if section == "" {
				continue
			}
			tag := ""
			if strings.Contains(section, "dev-") {
				tag = "dev"
			} else if strings.Contains(section, "build-") {
				tag = "build"
			}
			if m := cargoPlain.FindStringSubmatch(t); m != nil {
				add(line, m[1], m[2], tag)
			} else if m := cargoTable.FindStringSubmatch(t); m != nil {
				add(line, m[1], m[2], tag)
			}
		}
		if len(out) >= MaxDepsPerFile {
			break
		}
	}
	return out
}

// lineOf returns the 1-based line of the first occurrence of needle, or 1.
func lineOf(data []byte, needle string) int {
	if i := bytes.Index(data, []byte(needle)); i >= 0 {
		return bytes.Count(data[:i], []byte("\n")) + 1
	}
	return 1
}
