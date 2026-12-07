package sandbox

// native_test.go -- portable tests of the native backend's argument building (native.go).

import (
	"strings"
	"testing"
)

func TestParseReadRoots(t *testing.T) {
	if got, err := ParseReadRoots(""); err != nil || len(got) != len(DefaultNativeReadRoots) {
		t.Fatalf("default: %v %v", got, err)
	}
	if got, err := ParseReadRoots("/usr:/opt/pack"); err != nil || len(got) != 2 {
		t.Fatalf("two: %v %v", got, err)
	}
	for _, bad := range []string{"/", "usr", "/a/../b", "/a//b", "/a/./b", "/usr:", strings.Repeat("/x:", 31) + "/y"} {
		if _, err := ParseReadRoots(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The job's argv only ever follows "--", so it can never become a helper option (CWE-88).
func TestNativeArgvKeepsJobAfterDoubleDash(t *testing.T) {
	r := &Runner{NativeReads: []string{"/usr"}, JobMemoryMB: 512, JobProcs: 64}
	got := r.nativeArgv("/w/j", "/usr/bin/env", []string{"env", "--workspace", "/"})
	want := "p2p-nativebox exec --workspace /w/j --read /usr --mem-mb 512 --nproc 64 -- /usr/bin/env env --workspace /"
	if strings.Join(got, " ") != want {
		t.Fatalf("argv:\n got %q\nwant %q", strings.Join(got, " "), want)
	}
}
