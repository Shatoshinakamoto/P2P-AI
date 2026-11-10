package gateway

// test_results.go -- structured test results for the run_tests tool (ADR-019 T4).
//
// What it does: run_tests already returns the framework's stdout and stderr. This file reads
// that text for the frameworks whose output has a stable summary (pytest, unittest, go test,
// cargo test, and the jest and node:test styles under npm test) and adds a `tests` object to the
// structured result: how many passed, failed and were skipped, and the names and short messages
// of failures. A model or a dashboard (the autopilot) then reads numbers, not raw output.
//
// SECURITY controls:
//   - The input is untrusted text from a sandbox job (self-reported, OWASP LLM01): the parser only
//     counts and copies short names and messages; nothing is executed, evaluated or followed.
//   - Bounded: 256 KiB of input (the first and last 128 KiB), 50 failures, names cut to 200 bytes and messages to 300, so a
//     hostile or huge output cannot grow the answer (CWE-400, CWE-770).
//   - Regular expressions are anchored and linear (RE2): no catastrophic backtracking (CWE-1333).
//   - A summary that does not match gives parsed:false with no numbers, never guessed ones; the
//     raw stdout and stderr stay in the result as before.
//
// Dependencies: standard library only.

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	testParseMaxBytes = 256 << 10
	testMaxFailures   = 50
	testNameBytes     = 200
	testMessageBytes  = 300
)

var (
	pytestCount   = regexp.MustCompile(`(\d+) (passed|failed|skipped|error|errors|xfailed|xpassed|deselected)`)
	pytestSummary = regexp.MustCompile(`(?m)^=*\s*(?:\d+ (?:passed|failed|skipped|errors?|xfailed|xpassed|deselected|warnings?)(?:, )?)+(?: in [\d.]+s.*)?=*\s*$`)
	pytestFailed  = regexp.MustCompile(`(?m)^(?:FAILED|ERROR) (\S+)(?: - (.*))?$`)
	goFailedTest  = regexp.MustCompile(`(?m)^\s*--- FAIL: (\S+)`)
	goPkgOK       = regexp.MustCompile(`(?m)^ok\s+\S+`)
	goPkgFail     = regexp.MustCompile(`(?m)^FAIL\s+\S+`)
	unittestRan   = regexp.MustCompile(`(?m)^Ran (\d+) tests? in`)
	unittestBad   = regexp.MustCompile(`(?m)^FAILED \(((?:failures|errors|skipped)=\d+(?:, )?)+\)`)
	unittestSkip  = regexp.MustCompile(`skipped=(\d+)`)
	unittestFails = regexp.MustCompile(`failures=(\d+)`)
	unittestErrs  = regexp.MustCompile(`errors=(\d+)`)
	unittestName  = regexp.MustCompile(`(?m)^(?:FAIL|ERROR): (.+)$`)
	cargoResult   = regexp.MustCompile(`(?m)^test result: (?:ok|FAILED)\. (\d+) passed; (\d+) failed; (\d+) ignored`)
	cargoFailed   = regexp.MustCompile(`(?m)^test (\S+) \.\.\. FAILED$`)
	jestTests     = regexp.MustCompile(`(?m)^Tests:\s+(.*?)(\d+) total`)
	jestPart      = regexp.MustCompile(`(\d+) (passed|failed|skipped)`)
	nodePass      = regexp.MustCompile(`(?m)^# pass (\d+)$`)
	nodeFail      = regexp.MustCompile(`(?m)^# fail (\d+)$`)
	nodeSkip      = regexp.MustCompile(`(?m)^# skipped (\d+)$`)
	nodeNotOK     = regexp.MustCompile(`(?m)^\s*not ok \d+ - (.+)$`)
)

// cut shortens s to at most n bytes on a character boundary.
func cut(s string, n int) string {
	out, _ := capUTF8(strings.TrimSpace(s), n)
	return out
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// parseTestOutput returns the `tests` object for a run_tests result, or nil for a framework
// without a parser.
func parseTestOutput(framework, stdout, stderr string) Map {
	text := stdout + "\n" + stderr
	if len(text) > testParseMaxBytes {
		// Keep the head (first failures) and the tail (the summary line).
		text = text[:testParseMaxBytes/2] + "\n" + text[len(text)-testParseMaxBytes/2:]
	}
	var passed, failed, skipped, total int
	var failures []Map
	parsed := false
	addFail := func(name, msg string) {
		if len(failures) < testMaxFailures {
			f := Map{"name": cut(name, testNameBytes)}
			if msg != "" {
				f["message"] = cut(msg, testMessageBytes)
			}
			failures = append(failures, f)
		}
	}
	switch framework {
	case "pytest":
		if sum := pytestSummary.FindAllString(text, -1); len(sum) > 0 {
			parsed = true
			for _, m := range pytestCount.FindAllStringSubmatch(sum[len(sum)-1], -1) {
				n := atoi(m[1])
				switch m[2] {
				case "passed", "xpassed":
					passed += n
				case "failed", "error", "errors":
					failed += n
				case "skipped", "xfailed", "deselected":
					skipped += n
				}
			}
			total = passed + failed + skipped
		}
		for _, m := range pytestFailed.FindAllStringSubmatch(text, -1) {
			addFail(m[1], m[2])
		}
	case "unittest":
		if m := unittestRan.FindStringSubmatch(text); m != nil {
			parsed, total = true, atoi(m[1])
			if bad := unittestBad.FindString(text); bad != "" {
				if x := unittestFails.FindStringSubmatch(bad); x != nil {
					failed += atoi(x[1])
				}
				if x := unittestErrs.FindStringSubmatch(bad); x != nil {
					failed += atoi(x[1])
				}
				if x := unittestSkip.FindStringSubmatch(bad); x != nil {
					skipped += atoi(x[1])
				}
			} else if x := unittestSkip.FindStringSubmatch(text); x != nil {
				skipped += atoi(x[1])
			}
			passed = max(0, total-failed-skipped)
		}
		for _, m := range unittestName.FindAllStringSubmatch(text, -1) {
			addFail(m[1], "")
		}
	case "go":
		ok, bad := len(goPkgOK.FindAllString(text, -1)), len(goPkgFail.FindAllString(text, -1))
		if ok+bad > 0 {
			// go test prints per-package results without -v: the counts are packages, the
			// failures are test names.
			parsed = true
			passed, failed, total = ok, bad, ok+bad
			for _, m := range goFailedTest.FindAllStringSubmatch(text, -1) {
				addFail(m[1], "")
			}
			return testResult(framework, parsed, passed, failed, skipped, total, failures, "packages")
		}
	case "cargo":
		for _, m := range cargoResult.FindAllStringSubmatch(text, -1) {
			parsed = true
			passed, failed, skipped = passed+atoi(m[1]), failed+atoi(m[2]), skipped+atoi(m[3])
		}
		total = passed + failed + skipped
		for _, m := range cargoFailed.FindAllStringSubmatch(text, -1) {
			addFail(m[1], "")
		}
	case "npm":
		if m := jestTests.FindStringSubmatch(text); m != nil {
			parsed, total = true, atoi(m[2])
			for _, p := range jestPart.FindAllStringSubmatch(m[1], -1) {
				switch p[2] {
				case "passed":
					passed = atoi(p[1])
				case "failed":
					failed = atoi(p[1])
				case "skipped":
					skipped = atoi(p[1])
				}
			}
		} else if m := nodePass.FindStringSubmatch(text); m != nil {
			parsed, passed = true, atoi(m[1])
			if x := nodeFail.FindStringSubmatch(text); x != nil {
				failed = atoi(x[1])
			}
			if x := nodeSkip.FindStringSubmatch(text); x != nil {
				skipped = atoi(x[1])
			}
			total = passed + failed + skipped
			for _, x := range nodeNotOK.FindAllStringSubmatch(text, -1) {
				addFail(x[1], "")
			}
		}
	default:
		return nil
	}
	return testResult(framework, parsed, passed, failed, skipped, total, failures, "tests")
}

func testResult(framework string, parsed bool, passed, failed, skipped, total int, failures []Map, unit string) Map {
	out := Map{"framework": framework, "parsed": parsed, "unit": unit}
	if !parsed {
		return out
	}
	out["passed"], out["failed"], out["skipped"], out["total"] = passed, failed, skipped, total
	out["failures"] = append([]Map{}, failures...)
	return out
}
