//go:build windows

package node

import (
	"syscall"
	"unsafe"
)

type memStatusEx struct {
	Length, MemoryLoad                                                             uint32
	TotalPhys, AvailPhys, TotalPageFile, AvailPageFile, TotalVirtual, AvailVirtual uint64
	AvailExtendedVirtual                                                           uint64
}

func totalRAMGB() float64 {
	m := memStatusEx{}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return float64(m.TotalPhys) / (1 << 30)
}

// cpuUtilPct has no cheap stdlib source on Windows; 0 means "unknown" (policy then never blocks on CPU).
func cpuUtilPct() float64 { return 0 }
