//go:build !linux

package shard

// prepare_other.go -- process settings for the resident head outside Linux. On Windows the split helper runs
// p2pshard inside a kill-on-close job object, which the head inherits; elsewhere p2pshard stops the head on exit.

import "os/exec"

func prepareChild(cmd *exec.Cmd) {}
