//go:build linux || windows

package main

// config.go -- the settings the Linux and the Windows runner read the same way (main.go, main_windows.go).
//
// Inputs: environment variables set by the operator (the container's or the scheduled task's environment) and the
// gateway's public key file. Trust boundary: the operator; every value is still checked against a pattern or a range
// and refused, never clamped, when it is out of bounds (CWE-20). Messages name the variable, never its value
// (CWE-117).
// Dependencies: Go standard library; internal/sandbox for the limits type.

import (
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/sandbox"
)

var gatewayIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type cfgError struct{ msg string }

func (e cfgError) Error() string { return e.msg }

func envInt(name string, def, lo, hi int64) (int64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < lo || n > hi {
		return 0, cfgError{fmt.Sprintf("%s must be a whole number in %d-%d", name, lo, hi)}
	}
	return n, nil
}

func envFlag(name string, def bool) (bool, error) {
	switch os.Getenv(name) {
	case "":
		return def, nil
	case "0":
		return false, nil
	case "1":
		return true, nil
	}
	return false, cfgError{name + " must be 0 or 1"}
}

// readGateway returns the gateway's id and its 32-byte node-command public key.
//
// SECURITY: the runner verifies every command's Ed25519 signature with this key itself, so the node cannot make a
// job up (CWE-345); a key that is not exactly 64 hex characters is refused.
func readGateway() (string, []byte, error) {
	gid := os.Getenv("P2P_SANDBOX_GATEWAY_ID")
	if !gatewayIDRe.MatchString(gid) {
		return "", nil, cfgError{"P2P_SANDBOX_GATEWAY_ID is missing or invalid"}
	}
	raw, err := os.ReadFile(os.Getenv("P2P_SANDBOX_GATEWAY_PUBKEY_FILE"))
	if err != nil {
		return "", nil, cfgError{"P2P_SANDBOX_GATEWAY_PUBKEY_FILE is missing or unreadable"}
	}
	pub, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(pub) != 32 {
		return "", nil, cfgError{"P2P_SANDBOX_GATEWAY_PUBKEY_FILE must hold 64 hex characters"}
	}
	return gid, pub, nil
}

// readLimits returns the job limits and the process limit (P2P_SANDBOX_MAX_PROCS).
//
// SECURITY: every bound caps what one job may take (CWE-400, CWE-770); snapshot bounds cap the request the runner
// reads and the files it writes; 0 turns project-copy snapshots or process sessions off (NIST CM-7).
func readLimits() (sandbox.Limits, int64, error) {
	lim := sandbox.DefaultLimits()
	var v int64
	var err error
	if v, err = envInt("P2P_SANDBOX_MAX_WALL_S", int64(lim.MaxWallS), 1, 3600); err != nil {
		return lim, 0, err
	}
	lim.MaxWallS, lim.MaxStepS = int(v), int(v)
	if v, err = envInt("P2P_SANDBOX_MAX_OUTPUT_BYTES", int64(lim.MaxOutputBytes), 1024, 1<<20); err != nil {
		return lim, 0, err
	}
	lim.MaxOutputBytes = int(v)
	if lim.MaxFilesBytes, err = envInt("P2P_SANDBOX_MAX_FILES_BYTES", lim.MaxFilesBytes, 0, 64<<20); err != nil {
		return lim, 0, err
	}
	if lim.MaxArtifact, err = envInt("P2P_SANDBOX_MAX_ARTIFACT_BYTES", lim.MaxArtifact, 0, 64<<20); err != nil {
		return lim, 0, err
	}
	if v, err = envInt("P2P_SANDBOX_MAX_WORKSPACE_FILES", int64(lim.MaxWorkspaceFiles), 0, 65536); err != nil {
		return lim, 0, err
	}
	lim.MaxWorkspaceFiles = int(v)
	if lim.MaxWorkspaceBytes, err = envInt("P2P_SANDBOX_MAX_WORKSPACE_BYTES", lim.MaxWorkspaceBytes, 0, 256<<20); err != nil {
		return lim, 0, err
	}
	// Process sessions (session.go): a session holds the runner while it is open, so the operator bounds how long.
	if v, err = envInt("P2P_SANDBOX_MAX_SESSION_S", int64(lim.MaxSessionS), 0, 3600); err != nil {
		return lim, 0, err
	}
	lim.MaxSessionS = int(v)
	procs, err := envInt("P2P_SANDBOX_MAX_PROCS", 256, 16, 65536)
	if err != nil {
		return lim, 0, err
	}
	return lim, procs, nil
}
