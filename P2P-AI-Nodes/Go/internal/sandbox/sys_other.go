//go:build !linux && !windows

package sandbox

// sys_other.go -- the sandbox runner runs on Linux (sys_linux.go) and Windows (sys_windows.go). On other
// platforms these stubs keep the package building, and Supported() reports false so cmd/p2psandbox refuses
// to start (fail closed).

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

const oNoFollow = 0

func setProcAttrs(cmd *exec.Cmd) {}
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
func termGroup(cmd *exec.Cmd) { killGroup(cmd) }
func (r *Runner) reap()       {}

// HardenOptions are the limits Harden applies (Linux only).
type HardenOptions struct{ MaxOpenFiles, MaxFileBytes, MaxProcs uint64 }

// Harden is not available outside Linux.
func Harden(HardenOptions) error { return errors.New("sandbox runner needs Linux") }

// CheckNoNetwork is not available outside Linux.
func CheckNoNetwork() error { return errors.New("sandbox runner needs Linux") }

// Supported reports whether this platform can run the sandbox.
func Supported() bool { return false }

// LandlockABI is 0 outside Linux: no job confinement.
func LandlockABI() int { return 0 }

// ConfineExec is not available outside Linux; it fails closed (the command never runs).
func ConfineExec([]string) int { return 126 }

// ConfineCheck is not available outside Linux.
func ConfineCheck(string, string) error { return errors.New("sandbox runner needs Linux") }

// ownedBy is false outside Linux, so clearShm removes nothing there.
func ownedBy(os.FileInfo, int) bool { return false }

// confinementName is reported in the runner's info record.
const confinementName = "none"

// confineArgv is never used here (ConfineExe stays empty), but keeps jobCommand building.
func (r *Runner) confineArgv(ws, bin string, argv []string) []string {
	return append([]string{ConfineArgv0, ws, bin}, argv...)
}

// isExecutable, lookCandidates and hasPathSeparator follow the Unix rules (sys_linux.go).
func isExecutable(fi os.FileInfo, name string) bool {
	return fi.Mode().IsRegular() && fi.Mode()&0o111 != 0
}
func lookCandidates(name string) []string { return []string{name} }
func hasPathSeparator(s string) bool      { return strings.Contains(s, "/") }

// platformEnv and platformReservedEnv follow the Linux rules (sys_linux.go).
func platformEnv(ws string) []string    { return nil }
func platformReservedEnv(k string) bool { return false }

// prepareWorkspace is a no-op on platforms without a sandbox.
func prepareWorkspace(string) error { return nil }
