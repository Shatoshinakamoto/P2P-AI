package sandbox

// confine.go -- the platform-independent part of job confinement (confine_linux.go): the helper
// mode names, the start-up dispatch and how the runner wraps a job command.
//
// Security: a job command is started through the helper only when the runner was given a helper
// binary (Runner.ConfineExe), and the helper fails closed (confine_linux.go). See
// docs/features/sandbox-runner.md, "Job confinement" (CWE-284, NIST AC-6).

import (
	"os"
	"os/exec"
)

// ConfineArgv0 is argv[0] of the helper mode that confines and then execs a job command.
const ConfineArgv0 = "p2psandbox-confine"

// ConfineCheckArgv0 is argv[0] of the start-up self check: the helper execs the runner binary
// again with this name, which exits 0 at once.
const ConfineCheckArgv0 = "p2psandbox-confine-check"

// ConfineMain handles the two helper modes. Call it first thing in main (and in TestMain): it
// returns handled=false for a normal start.
func ConfineMain() (code int, handled bool) {
	switch base(os.Args[0]) {
	case ConfineArgv0:
		return ConfineExec(os.Args[1:]), true
	case ConfineCheckArgv0:
		return 0, true
	}
	return 0, false
}

func base(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// jobCommand returns the command that runs bin with argv in workspace ws: directly, or through the
// confinement helper when the runner confines jobs.
//
// SECURITY: with ConfineExe set, the command only ever starts inside the Landlock ruleset; the
// helper exits 126 without running it if the ruleset cannot be applied.
func (r *Runner) jobCommand(ws, bin string, argv []string) *exec.Cmd {
	if r.ConfineExe == "" {
		cmd := exec.Command(bin)
		cmd.Args = argv
		return cmd
	}
	cmd := exec.Command(r.ConfineExe)
	cmd.Args = append([]string{ConfineArgv0, ws, bin}, argv...)
	return cmd
}

// Confinement names the job confinement for the info record: "landlock" or "none".
func (r *Runner) Confinement() string {
	if r.ConfineExe != "" {
		return "landlock"
	}
	return "none"
}
