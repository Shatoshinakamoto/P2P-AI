// portable_names.go holds the checks that keep file and path names safe to create on every
// operating system a node or a user may extract them on (Linux, macOS, Windows). It is used
// by workspace paths (projects.go), ZIP entry names (artifacts_api.go) and stored upload
// filenames (attachments.go).
//
// Inputs: names that have already passed a character allow-list (letters, digits and a few
// punctuation characters). Outputs: yes/no answers and a comparison key; nothing here
// touches the file system.
//
// SECURITY controls:
//   - Windows device names (CON, NUL, COM1, LPT¹ ...) are recognized the way Windows
//     recognizes them: the part before the first dot, with trailing spaces ignored, so
//     "NUL.tar.gz" and "CON .txt" are caught (CWE-67).
//   - portableFoldKey compares names the way case-insensitive file systems do (simple
//     Unicode case folding plus lower-casing, which is stricter than either alone), so two
//     names that one system treats as the same file are always detected (CWE-178).
//   - normalizationAmbiguous refuses the letters that have a second, canonically
//     equivalent spelling made only of letters (Kelvin and Angstrom signs, CJK
//     compatibility ideographs, conjoining Hangul jamo, Greek Extended). macOS file systems
//     treat canonically equivalent names as one file; without these letters, and with
//     combining marks already refused by the callers' allow-lists, every accepted name has
//     exactly one spelling, so the fold key cannot miss a collision (CWE-176, CWE-41).
//
// Dependencies: Go standard library only (golang.org/x/text normalization is deliberately
// not added; refusing the ambiguous letters needs no tables).
package gateway

import (
	"strings"
	"unicode"
)

// windowsReserved are the device names Windows will not create as files, with any
// extension (Microsoft "Naming Files, Paths, and Namespaces"). Keys are lower case.
var windowsReserved = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true,
	"com0": true, "com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
	"com¹": true, "com²": true, "com³": true,
	"lpt0": true, "lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	"lpt¹": true, "lpt²": true, "lpt³": true}

// isWindowsDeviceName reports whether Windows would open a device instead of a file for
// this single path segment.
//
// SECURITY: Windows matches the text before the first dot after dropping trailing spaces,
// so the check does the same; checking only the last extension would miss "NUL.tar.gz"
// (CWE-67).
func isWindowsDeviceName(segment string) bool {
	base := segment
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.TrimRight(base, " ")
	return windowsReserved[strings.ToLower(base)]
}

// foldRune maps r to one fixed member of its case-folding class: the smallest rune in its
// simple-fold orbit after lower-casing (so "S", "s" and "ſ" all map to "S").
func foldRune(r rune) rune {
	r = unicode.ToLower(r)
	m := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < m {
			m = f
		}
	}
	return m
}

// portableFoldKey returns the key under which two names collide on a case-insensitive file
// system. Callers compare keys, never the raw names.
//
// SECURITY: lower-casing alone misses pairs such as "ſ"/"s" and "K" (Kelvin sign)/"k";
// combining it with the simple-fold orbit catches both (CWE-178). The key is only used for
// comparison and is never shown or stored.
func portableFoldKey(s string) string {
	return strings.Map(foldRune, s)
}

// normalizationAmbiguous reports whether r is a letter that has a different, canonically
// equivalent spelling made only of letters, so that two different names could be the same
// file on macOS.
//
// SECURITY: refusing these keeps every accepted name in a single canonical spelling
// without a normalization table (CWE-176). Greek Extended is refused as a whole block
// because several of its letters are such singletons; ordinary Greek (U+0370-U+03FF,
// except U+0374) stays allowed.
func normalizationAmbiguous(r rune) bool {
	switch {
	case r == 0x0374: // GREEK NUMERAL SIGN, equivalent to U+02B9
		return true
	case r >= 0x1100 && r <= 0x11FF: // Hangul conjoining jamo (precomposed syllables stay allowed)
		return true
	case r >= 0x1F00 && r <= 0x1FFF: // Greek Extended
		return true
	case r == 0x2126 || r == 0x212A || r == 0x212B: // OHM, KELVIN and ANGSTROM signs
		return true
	case r >= 0xA960 && r <= 0xA97F: // Hangul jamo extended-A
		return true
	case r >= 0xD7B0 && r <= 0xD7FF: // Hangul jamo extended-B
		return true
	case r >= 0xF900 && r <= 0xFAFF: // CJK compatibility ideographs
		return true
	case r >= 0x2F800 && r <= 0x2FA1F: // CJK compatibility ideographs supplement
		return true
	}
	return false
}
