//go:build !windows

package node

// idle_other.go — host readings for the idle detector on Linux and macOS (selftrain.go, ADR-023 slice S2a).
// SECURITY: reads only fixed sysfs paths with small caps, runs no program (CWE-78, CWE-400). Unknown is reported as
// unknown and the detector fails closed on it.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// powerSupplyRoot is the sysfs power directory; tests point it at a fixture.
var powerSupplyRoot = "/sys/class/power_supply"

// hostIdleReadings returns (on battery, seconds since user input, whether that age is known). Linux: a supply of type
// Battery that is Discharging means on battery; a Mains supply that is online, or no battery at all (desktop, server,
// container), means not on battery; a battery that powers a peripheral (scope "Device": a wireless mouse or keyboard)
// is not the machine's battery and is ignored; an unreadable directory is unknown. macOS is unknown (no tool is
// run). User input age is not available here, so the user-input rule does not apply on these hosts.
func hostIdleReadings() (onBattery Tri, inputAge float64, inputKnown bool) {
	if runtime.GOOS != "linux" {
		return TriUnknown, 0, false
	}
	return linuxOnBattery(powerSupplyRoot), 0, false
}

func readSmall(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 64)
	n, _ := f.Read(buf)
	return strings.TrimSpace(string(buf[:n]))
}

func linuxOnBattery(root string) Tri {
	entries, err := os.ReadDir(root)
	if err != nil {
		return TriUnknown
	}
	hasBattery, discharging, mainsOnline := false, false, false
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		switch readSmall(filepath.Join(dir, "type")) {
		case "Battery":
			// The kernel marks a battery that powers an attached device, not the system, with scope "Device". A
			// desktop with a wireless mouse would otherwise count as "on battery" for as long as the mouse discharges.
			if readSmall(filepath.Join(dir, "scope")) == "Device" {
				continue
			}
			hasBattery = true
			if readSmall(filepath.Join(dir, "status")) == "Discharging" {
				discharging = true
			}
		case "Mains", "USB":
			if readSmall(filepath.Join(dir, "online")) == "1" {
				mainsOnline = true
			}
		}
	}
	switch {
	case !hasBattery, mainsOnline && !discharging:
		return TriNo
	case discharging:
		return TriYes
	default:
		// A battery that is Charging, Full or Not charging while no supply reports online: treat as plugged in.
		return TriNo
	}
}
