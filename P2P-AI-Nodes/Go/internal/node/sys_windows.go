//go:build windows

package node

import (
	"syscall"
	"time"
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

// ramStatus returns live (ram_util_pct, available bytes) from GlobalMemoryStatusEx (NODE-SPEC 8.2); (0, -1) on failure.
func ramStatus(_ int64) (float64, int64) {
	m := memStatusEx{}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 || m.TotalPhys >= uint64(memLimit) || m.AvailPhys >= uint64(memLimit) {
		return 0, -1
	}
	return RAMReading(int64(m.TotalPhys), int64(m.AvailPhys))
}

var procGetSystemTimes = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimes")

// readSystemTimes wraps kernel32 GetSystemTimes (FILETIME = 100 ns ticks; kernel includes idle).
func readSystemTimes() (cpuTimes, bool) {
	var idle, kernel, user syscall.Filetime
	r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return cpuTimes{}, false
	}
	ft := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return cpuTimes{Idle: ft(idle), Kernel: ft(kernel), User: ft(user)}, true
}

var winCPU = &cpuSampler{read: readSystemTimes}

func init() { winCPU.prime(time.Now()) }

// cpuUtilPct is the busy percent from GetSystemTimes deltas (NODE-SPEC 8.1); 0 until the second sample.
// SECURITY: a real value lets the local overload policy refuse work on a saturated machine (overcommit defence).
func cpuUtilPct() float64 { return winCPU.pct(time.Now()) }
