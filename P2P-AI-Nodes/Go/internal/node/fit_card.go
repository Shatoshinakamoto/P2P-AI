package node

// fit_card.go — NR-15 follow-up (P2P-AI docs/restructure/NEXUS-NODES-RESTRUCTURE.md, nexus-engine RTM-19): the Go
// node's `fit_card` capability, built from a `nexus-fit --json` report.
//
// Purpose: a gateway with GATEWAY_FIT_ROUTING=on (gateway fit_routing.go) orders nodes by the expected finish time
// of each job. Before it has measured a node it uses the node's fit card: the decode speed the node expects for
// each model. NEXUS Engine's `nexus-fit` predicts that speed from the machine's measured memory bandwidth and the
// model file. This file reads such a report and turns it into the card.
// Inputs (operator-provided, read once at start, changes need a restart):
//   - config fit_report: path of a `nexus-fit --eta X --json MODEL.gguf...` report (at most 1 MiB, 256 rows);
//   - config fit_models: report model name (the GGUF file's base name) -> the model tag this node serves
//     (Ollama tag), at most 64 entries. The report names files; the gateway routes by tag, so the operator maps
//     them. Rows that are not mapped are ignored.
// Outputs: capabilities `fit_card` = {models: [{model, decode_tps}]} for the mapped models this node may serve
// right now (servable and installed), in the format NODE-SPEC section 10 and the gateway's parseFitCard accept.
// Security controls:
//   - bounded read and strict value checks: size and row caps, allow-listed names, decode speed in (0, 100000];
//     a bad file, a bad mapping, a mapped row without a prediction or a duplicate stops the node at start
//     (fail closed, CWE-20, CWE-400, NIST CM-6);
//   - only models the node may serve are listed, so the owner's private models on a shared backend are not
//     disclosed (CWE-200), and no paths, user names or host names are sent (nexus-engine RTM-SR-3): only the
//     tag the node already reports in `models` and a number;
//   - the card is a claim, not a grant: the gateway measures every (node, model) pair and discounts a card its
//     measurements undercut (gateway fit_routing.go, NIST AC-6, SI-10). Signing cards is RTM-4, not done here.
// Dependencies: standard library only.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
)

// Fit report and card limits; fitCardMaxModels and fitCardMaxDecode match the gateway's fitMaxModels and
// fitMaxDecode so the gateway never drops the whole card for being too big.
const (
	fitReportMaxBytes = 1 << 20
	fitReportMaxRows  = 256
	fitCardMaxModels  = 64
	fitCardMaxDecode  = 100000.0
)

// fitFileNameRe allow-lists report model names (GGUF base names; no path separators, CWE-22 is not reachable
// because the name is only compared, never opened).
var fitFileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,199}$`)

// FitCard is the parsed, mapped card: tag -> expected decode speed in tokens per second.
type FitCard struct {
	order  []string // tags in config order of first appearance in the report, so the wire form is stable
	decode map[string]float64
}

// fitReportRow is the part of one nexus-fit report row the node uses; other keys are ignored on purpose because
// nexus-fit is experimental and adds fields over time.
type fitReportRow struct {
	Model     string   `json:"model"`
	Predicted *float64 `json:"predicted_tok_s"`
	Verdict   string   `json:"verdict"`
}

// LoadFitCard reads a nexus-fit JSON report and maps its rows to served model tags.
//
// Parameters: path is the report file ("" = no card, returns nil, nil); models maps report model names to tags.
// Returns: the card, nil when path is empty, or an error naming only the problem (never the file's contents).
// Errors: a file over 1 MiB, invalid JSON, more than 256 rows, a bad name or tag, a mapping without a matching
// row, a mapped row without predicted_tok_s (run nexus-fit with --eta), or a speed out of range.
// Security: fail closed at start (CWE-20, NIST CM-6); bounded read (CWE-400).
func LoadFitCard(path string, models map[string]string) (*FitCard, error) {
	if path == "" {
		if len(models) > 0 {
			return nil, cfgErr("fit_models needs fit_report")
		}
		return nil, nil
	}
	if len(models) == 0 || len(models) > fitCardMaxModels {
		return nil, cfgErr("fit_models must map 1-%d report names to model tags", fitCardMaxModels)
	}
	tags := map[string]bool{}
	for name, tag := range models {
		// SECURITY: allow-listed names and tags; a tag reaches the gateway's logs and admin view (CWE-117, CWE-79).
		if !fitFileNameRe.MatchString(name) || !parityModelRe.MatchString(tag) {
			return nil, cfgErr("fit_models: bad report name or model tag")
		}
		if tags[tag] {
			return nil, cfgErr("fit_models: a model tag is mapped twice")
		}
		tags[tag] = true
	}
	f, err := os.Open(path) // SECURITY: operator-chosen path from the config file, read only
	if err != nil {
		return nil, cfgErr("cannot read fit_report")
	}
	defer f.Close()
	// SECURITY: read at most one byte past the cap so an oversized file is refused, not truncated (CWE-400).
	data, err := io.ReadAll(io.LimitReader(f, fitReportMaxBytes+1))
	if err != nil || len(data) > fitReportMaxBytes {
		return nil, cfgErr("fit_report is unreadable or over 1 MiB")
	}
	return parseFitReport(data, models)
}

// parseFitReport is LoadFitCard after the read; split out for tests.
func parseFitReport(data []byte, models map[string]string) (*FitCard, error) {
	var report struct {
		Models []fitReportRow `json:"models"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&report); err != nil {
		return nil, cfgErr("fit_report is not a nexus-fit --json report")
	}
	if dec.More() {
		return nil, cfgErr("fit_report has data after the report")
	}
	if len(report.Models) > fitReportMaxRows {
		return nil, cfgErr("fit_report has too many rows")
	}
	card := &FitCard{decode: map[string]float64{}}
	seen := map[string]bool{}
	for _, row := range report.Models {
		tag, mapped := models[row.Model]
		if !mapped {
			continue // not served under a known tag: ignored, never sent
		}
		if seen[row.Model] {
			return nil, cfgErr("fit_report lists a mapped model twice")
		}
		seen[row.Model] = true
		if row.Verdict == "does-not-fit" {
			continue // the model does not fit in this machine's memory: claim nothing for it
		}
		if row.Predicted == nil {
			// The roofline alone is an upper bound several times above real decode speed; sending it would rank
			// this node above honest ones until the gateway measured it. Ask for a calibrated prediction instead.
			return nil, cfgErr("fit_report has no predicted_tok_s for a mapped model: run nexus-fit with --eta")
		}
		p := *row.Predicted
		if !(p > 0 && p <= fitCardMaxDecode) { // also refuses NaN
			return nil, cfgErr("fit_report has a decode speed out of range")
		}
		card.order = append(card.order, tag)
		card.decode[tag] = p
	}
	for name := range models {
		if !seen[name] {
			return nil, cfgErr("fit_models names a model that is not in fit_report")
		}
	}
	return card, nil
}

// wire returns the capabilities `fit_card` for the models in served (the tags this node reports in `models`), or
// nil when none of them has a card entry (the field is then left out).
//
// Security: only tags already reported in `models` are listed (CWE-200).
func (c *FitCard) wire(served []string) map[string]any {
	if c == nil {
		return nil
	}
	list := []map[string]any{}
	for _, tag := range c.order {
		if len(list) < fitCardMaxModels && contains(served, tag) {
			list = append(list, map[string]any{"model": tag, "decode_tps": c.decode[tag]})
		}
	}
	if len(list) == 0 {
		return nil
	}
	return map[string]any{"models": list}
}

// FitHostID turns the fit_host setting into the id sent with the fit card (NR-15 host bandwidth budget).
//
// Parameters: setting is "" (off), "auto", or 16-64 lower-case hex. Returns "" when off.
// Security: "auto" sends only SHA-256("p2p-ai-fit-host-v1" NUL hostname NUL machine-id)[:32 hex]: the gateway can tell
// that two nodes share a machine, but never learns the host name or machine id (CWE-200, NIST AC-4). The id only
// makes the gateway count more work against this machine, so a wrong value can only slow this node.
func FitHostID(setting string) (string, error) {
	switch {
	case setting == "":
		return "", nil
	case setting == "auto":
		name, _ := os.Hostname()
		mid := ""
		for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
			if b, err := os.ReadFile(p); err == nil && len(b) <= 128 {
				mid = strings.TrimSpace(string(b))
				break
			}
		}
		sum := sha256.Sum256([]byte("p2p-ai-fit-host-v1\x00" + name + "\x00" + mid))
		return hex.EncodeToString(sum[:16]), nil
	case len(setting) >= 16 && len(setting) <= 64 && strings.Trim(setting, "0123456789abcdef") == "":
		return setting, nil
	}
	return "", errors.New("fit_host must be empty, auto, or 16-64 lower-case hex characters")
}
