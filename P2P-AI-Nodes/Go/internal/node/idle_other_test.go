//go:build !windows

package node

// idle_other_test.go — test of the Linux power-supply reading used by the idle detector (ADR-023 slice S2a).
//
// It lives in its own file with the same build constraint as idle_other.go because linuxOnBattery exists only in
// non-Windows builds. It was first written into selftrain_test.go, which made the whole test package fail to compile
// with GOOS=windows; the Windows readings (GetSystemPowerStatus, GetLastInputInfo) are checked on the PC instead.
//
// Inputs: fixture files written under t.TempDir(). No network, no real /sys access.
// SECURITY: the reading must fail closed (TriUnknown blocks idle work when never_on_battery is set) for an unreadable
// directory; the last assertion pins that (CWE-636: not failing securely).

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLinuxOnBatteryFixtures feeds linuxOnBattery small /sys/class/power_supply look-alikes: a desktop without a
// battery, a laptop on mains, a laptop discharging, a full battery, and a directory that cannot be read.
func TestLinuxOnBatteryFixtures(t *testing.T) {
	write := func(root string, files map[string]string) {
		for p, v := range files {
			full := filepath.Join(root, p)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(v+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		files map[string]string
		want  Tri
	}{
		"desktop no battery": {map[string]string{"AC/type": "Mains", "AC/online": "1"}, TriNo},
		"empty dir":          {map[string]string{}, TriNo},
		"laptop plugged":     {map[string]string{"AC/type": "Mains", "AC/online": "1", "BAT0/type": "Battery", "BAT0/status": "Charging"}, TriNo},
		"laptop unplugged":   {map[string]string{"AC/type": "Mains", "AC/online": "0", "BAT0/type": "Battery", "BAT0/status": "Discharging"}, TriYes},
		"battery full":       {map[string]string{"BAT0/type": "Battery", "BAT0/status": "Full"}, TriNo},
	} {
		root := t.TempDir()
		write(root, tc.files)
		if got := linuxOnBattery(root); got != tc.want {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
	if linuxOnBattery(filepath.Join(t.TempDir(), "missing")) != TriUnknown {
		t.Error("unreadable directory must be unknown")
	}
}

// TestLinuxOnBatteryVectors runs the shared power-supply cases (spec/vectors.json self_training.power_supply; the
// other node languages run the same ones): directories with their small sysfs files, a plain file where a supply
// directory is expected, a peripheral battery (scope "Device") that is not the machine's battery, and a directory
// that cannot be read at all.
func TestLinuxOnBatteryVectors(t *testing.T) {
	for _, c := range loadSTVectors(t).PowerSupply {
		root := filepath.Join(t.TempDir(), "power_supply")
		if c.Supplies != nil {
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, files := range *c.Supplies {
				if files == nil {
					// null in the vectors: a plain file, not a supply directory.
					if err := os.WriteFile(filepath.Join(root, name), []byte("not a supply\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
					t.Fatal(err)
				}
				for f, content := range files {
					if err := os.WriteFile(filepath.Join(root, name, f), []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if got := linuxOnBattery(root); got != triOf(c.Expect) {
			t.Errorf("%s: got %v want %s", c.Name, got, c.Expect)
		}
	}
}
