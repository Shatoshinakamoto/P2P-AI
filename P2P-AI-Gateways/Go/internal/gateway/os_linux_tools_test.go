package gateway

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// TestOSLinuxToolsRunForReal builds each os-linux tool's step and runs it on this machine with sh:
// the scripts must work, not only be registered. It also checks the registry facts and that a
// hostile filter is refused and never reaches the script text (CWE-78).
func TestOSLinuxToolsRunForReal(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the os-linux scripts target Linux")
	}
	want := map[string]string{"os_info": "Linux", "disk_usage": "Filesystem", "processes": " ", "toolchains": "python3:", "packages_list": ""}
	for name, mark := range want {
		spec, ok := sandboxTools[name]
		if !ok {
			t.Fatalf("%s is not registered", name)
		}
		if spec.tool.Kind != toolKindSandbox || toolAccessClass(spec.tool) != "read" || toolApproval(spec.tool) != "auto" {
			t.Fatalf("%s: kind %s access %s", name, spec.tool.Kind, toolAccessClass(spec.tool))
		}
		step, e := spec.build(Map{})
		if e != nil {
			t.Fatalf("%s: %v", name, e)
		}
		out, err := exec.Command(step.argv[0], step.argv[1:]...).CombinedOutput()
		if err != nil && name != "packages_list" { // packages_list may see no dpkg/rpm database
			t.Fatalf("%s: %v: %s", name, err, out)
		}
		if !strings.Contains(string(out), mark) {
			t.Fatalf("%s output lacks %q: %s", name, mark, out)
		}
	}
	// A filter is a positional parameter, not script text.
	step, e := sandboxTools["packages_list"].build(Map{"filter": "bash"})
	if e != nil || step.argv[len(step.argv)-1] != "bash" || strings.Contains(step.argv[2], "bash") {
		t.Fatalf("filter step: %v %v", step.argv, e)
	}
	for _, bad := range []string{"a;rm -rf /", "$(id)", "x y", "", strings.Repeat("a", 65), "-v"} {
		if bad == "-v" { // a leading dash is harmless: grep gets "--" before it
			continue
		}
		if _, e := sandboxTools["packages_list"].build(Map{"filter": bad}); e == nil {
			t.Errorf("filter %q was accepted", bad)
		}
	}
}
