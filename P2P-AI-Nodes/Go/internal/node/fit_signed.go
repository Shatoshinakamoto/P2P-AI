package node

// fit_signed.go — NR-15 / RTM-19 node half: send signed measured fit cards (nexus-engine `nexus-fit --card measured
// --sign`, format nexus-fit-card-v1, docs/files/fit-cards.md there) to the gateway as capabilities
//
//	fit_signed = [{"model": "<served tag>", "card": "<card file text>"}]
//
// The gateway verifies each card against its own pinned keys (GATEWAY_FIT_CARD_KEYS, gateway fit_signed.go); the
// node never decides whether a card is trusted. Config: fit_signed_cards maps a served model tag to a card file.
//
// Security: off by default; files are read once at start, at most 8 and 64 KiB each, and must look like a measured
// v1 card or the start fails (fail closed, NIST CM-6, CWE-20, CWE-400). A card holds only identifiers, hashes and
// timings (no paths or names, nexus-engine RTM-SR-3), and it is sent only for tags this node already reports in
// `models` (CWE-200). Card contents are never logged (CWE-532). Dependencies: Go standard library only.

import (
	"encoding/json"
	"io"
	"os"
	"sort"
)

const (
	fitSignedMaxCards = 8
	fitSignedMaxBytes = 64 * 1024
)

// FitSignedCards holds the card texts by served model tag (nil = none configured).
type FitSignedCards struct {
	byTag map[string]string
	order []string
}

// LoadFitSignedCards reads the configured card files.
//
// Parameters: cards maps served model tags to card file paths ("" or empty map = none, returns nil, nil).
// Returns: the cards, or an error naming only the problem (never the file contents).
// Security: bounded reads; a quick shape check (format, kind) so a wrong file is caught at start, not at the gateway.
func LoadFitSignedCards(cards map[string]string) (*FitSignedCards, error) {
	if len(cards) == 0 {
		return nil, nil
	}
	if len(cards) > fitSignedMaxCards {
		return nil, cfgErr("fit_signed_cards lists more than %d cards", fitSignedMaxCards)
	}
	out := &FitSignedCards{byTag: map[string]string{}}
	for tag, path := range cards {
		// SECURITY: allow-listed tag (it reaches the gateway's admin view, CWE-117, CWE-79).
		if !parityModelRe.MatchString(tag) || path == "" {
			return nil, cfgErr("fit_signed_cards: bad model tag or empty path")
		}
		f, err := os.Open(path) // SECURITY: operator-chosen path from the config file, read only
		if err != nil {
			return nil, cfgErr("cannot read a fit_signed_cards file")
		}
		data, err := io.ReadAll(io.LimitReader(f, fitSignedMaxBytes+1))
		f.Close()
		if err != nil || len(data) > fitSignedMaxBytes {
			return nil, cfgErr("a fit_signed_cards file is unreadable or over 64 KiB")
		}
		var shape struct {
			Format string `json:"format"`
			Card   struct {
				Kind string `json:"kind"`
			} `json:"card"`
			Sig *json.RawMessage `json:"sig"`
		}
		if json.Unmarshal(data, &shape) != nil || shape.Format != "nexus-fit-card-v1" || shape.Card.Kind != "measured" || shape.Sig == nil {
			return nil, cfgErr("a fit_signed_cards file is not a signed nexus-fit-card-v1 measured card")
		}
		out.byTag[tag] = string(data)
		out.order = append(out.order, tag)
	}
	sort.Strings(out.order)
	return out, nil
}

// wire returns the `fit_signed` list for tags in served, or nil when none applies.
func (c *FitSignedCards) wire(served []string) []map[string]any {
	if c == nil {
		return nil
	}
	var list []map[string]any
	for _, tag := range c.order {
		if contains(served, tag) {
			list = append(list, map[string]any{"model": tag, "card": c.byTag[tag]})
		}
	}
	return list
}
