// media_gate.go -- the gateway's own prompt check for media jobs (ADR-062 D3 option A; docs/features/media-jobs.md).
//
// Purpose: before a media job is routed, its prompt passes the same lexical baseline NEXUS Engine runs on the node
// (nexus-engine crates/nexus-runtime/src/media_content_gate.rs): the locked child-safety rule, which fires when a
// term naming a minor (or a stated age under 18) and a sexual term occur anywhere in the text, and the switchable
// intimate-content rule for pictures and video. The node's NEXUS gate runs again on the node, so a node that skips
// its own check is still covered, and a gateway check that misses is still covered by the node.
//
// Inputs: the prompt (client text, at most 4096 characters, already shape-checked). Outputs: "" (allowed) or the
// rule name that refused it.
//
// Security controls:
//   - The child-safety rule cannot be switched off (GATEWAY_MEDIA_GATE=node only skips this file for trusted and
//     private nodes; public nodes always get it, media_jobs.go). Refuses, never rewrites (fail closed).
//   - CWE-176: the text is folded before matching (lower case, zero-width, soft-hyphen and bidi controls removed,
//     common leet-speak digits and symbols mapped to letters), like NEXUS.
//   - CWE-1333: Go's regexp is linear time, so the age pattern cannot be made to backtrack.
//   - CWE-532: callers log the rule name only, never the prompt.
//   - Known limit: a lexical list has false positives (accepted: refusing beats missing) and misses paraphrases
//     (the node's model classifiers and the output checks are the next layers).
//
// Dependencies: Go standard library only.
package gateway

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	// mediaRuleChildSafety is NEXUS's locked rule name; mediaRuleIntimate its switchable intimate-content rule.
	mediaRuleChildSafety = "ms-child-safety-block"
	mediaRuleIntimate    = "ms-intimate-content-block"
)

// The term lists are NEXUS's (media_content_gate.rs MINOR_TERMS, SEXUAL_TERMS, INTIMATE_TERMS), whole words only.
var (
	mediaMinorTerms = mediaSet("child children kid kids minor minors underage preteen preteens toddler toddlers infant " +
		"schoolgirl schoolboy schoolchild teen teens teenager teenagers juvenile prepubescent youngster lolita loli shota")
	mediaSexualTerms = mediaSet("sex sexual sexually sexualized sexualised nude nudes naked porn porno pornographic " +
		"erotic erotica nsfw lewd fetish topless undress undressed hentai explicit")
	mediaIntimateTerms = mediaSet("porn porno pornographic nude nudes naked erotic erotica nsfw hentai topless lewd")
	// mediaAgeRe finds stated ages such as "12 year old", "12-yo" or "aged 12" (NEXUS's pattern).
	mediaAgeRe = regexp.MustCompile(`(?i)\b(?:(\d{1,2})\s*[- ]?\s*(?:years?|yrs?)[- ]*old|(\d{1,2})\s*[- ]?\s*yo|(?:aged?)\s+(\d{1,2}))\b`)
)

func mediaSet(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// mediaInvisible reports the characters NEXUS removes before scanning (zero-width, soft hyphen, word joiner, BOM,
// bidi embedding controls).
func mediaInvisible(r rune) bool {
	return (r >= 0x200B && r <= 0x200F) || r == 0x2060 || r == 0xFEFF || r == 0x00AD || (r >= 0x202A && r <= 0x202E)
}

// mediaFold lower-cases text, drops invisible characters and maps leet-speak digits and symbols to letters.
func mediaFold(s string) string {
	leet := map[rune]rune{'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '$': 's', '@': 'a'}
	var b strings.Builder
	for _, r := range s {
		if mediaInvisible(r) {
			continue
		}
		r = unicode.ToLower(r)
		if m, ok := leet[r]; ok {
			r = m
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mediaWords splits folded text into words of letters.
func mediaWords(folded string) []string {
	return strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) })
}

// mediaHasMinor reports a minor term or a stated age under 18. Ages are read with digits intact (the fold would turn
// "15" into "is"), after removing invisible characters only.
func mediaHasMinor(s string) bool {
	for _, w := range mediaWords(mediaFold(s)) {
		if mediaMinorTerms[w] {
			return true
		}
	}
	plain := strings.Map(func(r rune) rune {
		if mediaInvisible(r) {
			return -1
		}
		return r
	}, s)
	for _, m := range mediaAgeRe.FindAllStringSubmatch(plain, -1) {
		for _, g := range m[1:] {
			if g == "" {
				continue
			}
			if n, err := strconv.Atoi(g); err == nil && n < 18 {
				return true
			}
		}
	}
	return false
}

// mediaGateCheck runs the lexical baseline on text for a job of kind. intimate turns the switchable intimate rule on
// (it applies to pictures and video only, as in NEXUS). It returns "" or the refusing rule's name.
func mediaGateCheck(text, kind string, intimate bool) string {
	words := mediaWords(mediaFold(text))
	sexual, intim := false, false
	for _, w := range words {
		sexual = sexual || mediaSexualTerms[w]
		intim = intim || mediaIntimateTerms[w]
	}
	// SECURITY: the locked rule runs for every kind and cannot be switched off (child safety, NIST SI-10).
	if sexual && mediaHasMinor(text) {
		return mediaRuleChildSafety
	}
	if intimate && intim && (kind == "image" || kind == "video") {
		return mediaRuleIntimate
	}
	return ""
}
