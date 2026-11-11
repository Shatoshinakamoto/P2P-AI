//go:build windows

package node

// idle_windows.go — host readings for the idle detector on Windows (selftrain.go, ADR-023 slice S2a):
// GetSystemPowerStatus for the power source and GetLastInputInfo for the time since the last keyboard or mouse input.
// SECURITY: fixed kernel32/user32 calls, no program is run (CWE-78); a failed call is reported as unknown and the
// detector fails closed on it.

import (
	"syscall"
	"unsafe"
)

type systemPowerStatus struct {
	ACLineStatus, BatteryFlag, BatteryLifePercent, SystemStatusFlag byte
	BatteryLifeTime, BatteryFullLifeTime                            uint32
}

type lastInputInfo struct {
	Size uint32
	Time uint32
}

var (
	procGetSystemPowerStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")
	procGetTickCount64       = syscall.NewLazyDLL("kernel32.dll").NewProc("GetTickCount64")
	procGetLastInputInfo     = syscall.NewLazyDLL("user32.dll").NewProc("GetLastInputInfo")
)

func hostIdleReadings() (onBattery Tri, inputAge float64, inputKnown bool) {
	var ps systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 {
		switch ps.ACLineStatus {
		case 0:
			onBattery = TriYes
		case 1:
			onBattery = TriNo
		default:
			onBattery = TriUnknown
		}
	}
	var li lastInputInfo
	li.Size = uint32(unsafe.Sizeof(li))
	if r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li))); r != 0 {
		// GetLastInputInfo is a 32-bit tick; compare against the low 32 bits of GetTickCount64 so the difference
		// survives the 49-day wrap (unsigned subtraction).
		ticks, _, _ := procGetTickCount64.Call()
		age := uint32(ticks) - li.Time
		return onBattery, float64(age) / 1000, true
	}
	return onBattery, 0, false
}
