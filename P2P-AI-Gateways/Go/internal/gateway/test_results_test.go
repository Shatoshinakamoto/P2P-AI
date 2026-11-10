package gateway

import (
	"strings"
	"testing"
)

func TestParseTestOutput(t *testing.T) {
	type want struct {
		parsed                         bool
		passed, failed, skipped, total int
		fails                          []string
	}
	cases := []struct {
		name, fw, out, errOut string
		w                     want
	}{
		{"pytest ok", "pytest", "....\n4 passed in 0.02s\n", "", want{true, 4, 0, 0, 4, nil}},
		{"pytest mixed", "pytest", "FAILED tests/test_a.py::test_x - assert 1 == 2\nFAILED tests/test_a.py::test_y\n2 failed, 3 passed, 1 skipped, 1 warning in 0.5s\n", "",
			want{true, 3, 2, 1, 6, []string{"tests/test_a.py::test_x", "tests/test_a.py::test_y"}}},
		{"pytest verbose banner", "pytest", "=========== 1 failed, 2 passed in 0.10s ===========\n", "", want{true, 2, 1, 0, 3, nil}},
		{"pytest nothing", "pytest", "no tests ran in 0.01s\n", "", want{}},
		{"unittest ok", "unittest", "", "Ran 5 tests in 0.003s\n\nOK\n", want{true, 5, 0, 0, 5, nil}},
		{"unittest bad", "unittest", "", "FAIL: test_a (m.T)\nERROR: test_b (m.T)\nRan 5 tests in 0.1s\n\nFAILED (failures=1, errors=1, skipped=1)\n", want{true, 2, 2, 1, 5, []string{"test_a (m.T)", "test_b (m.T)"}}},
		{"go", "go", "ok  \texample.com/a\t0.1s\n--- FAIL: TestB (0.00s)\nFAIL\texample.com/b\t0.2s\n", "", want{true, 1, 1, 0, 2, []string{"TestB"}}},
		{"cargo", "cargo", "test result: ok. 3 passed; 0 failed; 1 ignored; 0 measured\ntest result: FAILED. 1 passed; 1 failed; 0 ignored\ntest m::bad ... FAILED\n", "", want{true, 4, 1, 1, 6, []string{"m::bad"}}},
		{"jest", "npm", "Tests:       1 failed, 2 passed, 3 total\n", "", want{true, 2, 1, 0, 3, nil}},
		{"node test", "npm", "not ok 2 - broken thing\n# pass 3\n# fail 1\n# skipped 1\n", "", want{true, 3, 1, 1, 5, []string{"broken thing"}}},
		{"npm unknown", "npm", "all fine\n", "", want{}},
	}
	for _, c := range cases {
		got := parseTestOutput(c.fw, c.out, c.errOut)
		if got == nil {
			t.Fatalf("%s: nil", c.name)
		}
		if got["parsed"] != c.w.parsed {
			t.Errorf("%s: parsed = %v", c.name, got["parsed"])
			continue
		}
		if !c.w.parsed {
			if _, has := got["passed"]; has {
				t.Errorf("%s: numbers without a summary", c.name)
			}
			continue
		}
		if got["passed"] != c.w.passed || got["failed"] != c.w.failed || got["skipped"] != c.w.skipped || got["total"] != c.w.total {
			t.Errorf("%s: %v", c.name, got)
		}
		var names []string
		for _, f := range got["failures"].([]Map) {
			names = append(names, f["name"].(string))
		}
		if strings.Join(names, ",") != strings.Join(c.w.fails, ",") {
			t.Errorf("%s: failures %v", c.name, names)
		}
	}
	// No parser for make; bounded failures and lengths for hostile output.
	if parseTestOutput("make", "x", "") != nil {
		t.Error("make has a parser")
	}
	var b strings.Builder
	for i := 0; i < 500; i++ {
		b.WriteString("FAILED " + strings.Repeat("n", 400) + " - " + strings.Repeat("m", 900) + "\n")
	}
	b.WriteString("500 failed in 1s\n")
	got := parseTestOutput("pytest", b.String(), "")
	fails := got["failures"].([]Map)
	if len(fails) != testMaxFailures || len(fails[0]["name"].(string)) > testNameBytes || len(fails[0]["message"].(string)) > testMessageBytes {
		t.Fatalf("bounds: %d %d", len(fails), len(fails[0]["name"].(string)))
	}
}
