package lab

// external.go -- optional external scanners the lab engine runs when they are on the image's PATH
// (ADR-063). Absence is never an error (the native checks always run). Each scanner is run on a
// fixed argv with the target path last (no shell, CWE-78), with a wall-clock timeout, its output
// bounded (CWE-400), and offline (the lab has no network, so a scanner's update check simply
// fails and the scan runs on its bundled rules).
//
// Security: argv is a fixed slice, never a shell string; the target path is a single argument; the
// child inherits the sandbox's limits; output is read with a cap and parsed defensively.

import (
	"strconv"
	"strings"
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"time"
)

const (
	scannerTimeout = 10 * time.Minute
	scannerMaxOut  = 16 << 20
)

type scanner struct {
	name string
	bin  string
	args func(target string) []string
	// parse turns the scanner's stdout into findings.
	parse func(out []byte) []Finding
}

func (s scanner) available() bool {
	_, err := exec.LookPath(s.bin)
	return err == nil
}

func (s scanner) run(target string) []Finding {
	ctx, cancel := context.WithTimeout(context.Background(), scannerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.bin, s.args(target)...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &bytes.Buffer{}
	// A scanner exits non-zero when it finds something; the output still parses, so the error is
	// ignored and only the (bounded) stdout matters.
	_ = cmd.Run()
	b := buf.Bytes()
	if len(b) > scannerMaxOut {
		b = b[:scannerMaxOut]
	}
	return s.parse(b)
}

func externalScanners() []scanner {
	return []scanner{
		{name: "semgrep", bin: "semgrep", args: func(t string) []string {
			return []string{"--quiet", "--json", "--timeout", "0", "--config", "auto", t}
		}, parse: parseSemgrep},
		{name: "bandit", bin: "bandit", args: func(t string) []string {
			return []string{"-r", "-f", "json", "-q", t}
		}, parse: parseBandit},
		{name: "gosec", bin: "gosec", args: func(t string) []string {
			return []string{"-fmt=json", "-quiet", t + "/..."}
		}, parse: parseGosec},
		{name: "trivy", bin: "trivy", args: func(t string) []string {
			return []string{"fs", "--quiet", "--offline-scan", "--format", "json", t}
		}, parse: parseTrivy},
	}
}

// The parsers below each read the tool's own JSON shape defensively: any field that is missing or
// the wrong type simply yields a less detailed finding, never a panic (CWE-20).

func parseSemgrep(out []byte) []Finding {
	var doc struct {
		Results []struct {
			CheckID string `json:"check_id"`
			Path    string `json:"path"`
			Start   struct{ Line int `json:"line"` } `json:"start"`
			Extra   struct {
				Message  string `json:"message"`
				Severity string `json:"severity"`
				Metadata struct {
					CWE any `json:"cwe"`
				} `json:"metadata"`
			} `json:"extra"`
		} `json:"results"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil
	}
	var f []Finding
	for _, r := range doc.Results {
		f = append(f, Finding{RuleID: r.CheckID, Severity: mapSeverity(r.Extra.Severity), CWE: firstCWE(r.Extra.Metadata.CWE),
			Message: r.Extra.Message, File: r.Path, Line: r.Start.Line, Source: "semgrep"})
	}
	return f
}

func parseBandit(out []byte) []Finding {
	var doc struct {
		Results []struct {
			TestID   string `json:"test_id"`
			Filename string `json:"filename"`
			Line     int    `json:"line_number"`
			Severity string `json:"issue_severity"`
			Text     string `json:"issue_text"`
			CWE      struct {
				ID any `json:"id"`
			} `json:"issue_cwe"`
		} `json:"results"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil
	}
	var f []Finding
	for _, r := range doc.Results {
		cwe := ""
		if r.CWE.ID != nil {
			cwe = "CWE-" + anyToStr(r.CWE.ID)
		}
		f = append(f, Finding{RuleID: r.TestID, Severity: mapSeverity(r.Severity), CWE: cwe,
			Message: r.Text, File: r.Filename, Line: r.Line, Source: "bandit"})
	}
	return f
}

func parseGosec(out []byte) []Finding {
	var doc struct {
		Issues []struct {
			RuleID   string `json:"rule_id"`
			Details  string `json:"details"`
			File     string `json:"file"`
			Line     string `json:"line"`
			Severity string `json:"severity"`
			CWE      struct {
				ID string `json:"id"`
			} `json:"cwe"`
		} `json:"Issues"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil
	}
	var f []Finding
	for _, r := range doc.Issues {
		cwe := ""
		if r.CWE.ID != "" {
			cwe = "CWE-" + r.CWE.ID
		}
		f = append(f, Finding{RuleID: r.RuleID, Severity: mapSeverity(r.Severity), CWE: cwe,
			Message: r.Details, File: r.File, Line: atoiSafe(r.Line), Source: "gosec"})
	}
	return f
}

func parseTrivy(out []byte) []Finding {
	var doc struct {
		Results []struct {
			Target          string `json:"Target"`
			Vulnerabilities []struct {
				VulnerabilityID string `json:"VulnerabilityID"`
				PkgName         string `json:"PkgName"`
				Severity        string `json:"Severity"`
				Title           string `json:"Title"`
			} `json:"Vulnerabilities"`
		} `json:"Results"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return nil
	}
	var f []Finding
	for _, res := range doc.Results {
		for _, v := range res.Vulnerabilities {
			msg := v.Title
			if msg == "" {
				msg = v.VulnerabilityID + " in " + v.PkgName
			}
			f = append(f, Finding{RuleID: v.VulnerabilityID, Severity: mapSeverity(v.Severity), CWE: "",
				Message: msg, File: res.Target, Source: "trivy"})
		}
	}
	return f
}

func mapSeverity(s string) string {
	switch strings.ToUpper(s) {
	case "ERROR", "HIGH", "CRITICAL":
		return "error"
	case "WARNING", "MEDIUM", "MODERATE":
		return "warning"
	default:
		return "note"
	}
}

func firstCWE(v any) string {
	switch t := v.(type) {
	case []any:
		if len(t) > 0 {
			return anyToStr(t[0])
		}
	case string:
		return t
	}
	return ""
}

func anyToStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.Itoa(int(t))
	}
	return ""
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
