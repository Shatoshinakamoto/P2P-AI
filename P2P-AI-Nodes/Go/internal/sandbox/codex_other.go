//go:build !windows

package sandbox

// codex_other.go -- the Codex backend is Windows only (ADR-036). On other systems the helper mode
// exists so ConfineMain compiles everywhere, and it always refuses: exit 126, the command did not run.

import (
	"fmt"
	"os"
)

// CodexExec refuses: the Codex Windows sandbox does not exist here (fail closed).
func CodexExec(args []string) int {
	fmt.Fprintln(os.Stderr, "p2psandbox: the codex backend only runs on Windows")
	return 126
}
