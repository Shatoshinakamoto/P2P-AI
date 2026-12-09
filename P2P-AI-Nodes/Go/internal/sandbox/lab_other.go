//go:build !linux

package sandbox

// lab_other.go -- offline labs run on Linux container runners only (ADR-063 L6): on any other OS
// the canary set reports a failure, so a lab never starts there (fail closed, NIST SC-24).

// RunCanaries always fails outside Linux.
func RunCanaries(ports []int) CanaryReport {
	return CanaryReport{OK: false, Canary: []Canary{{Name: "platform", OK: false, Detail: "offline labs need a Linux container runner"}}}
}
