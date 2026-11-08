//go:build !windows

package node

import (
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
)

func totalRAMGB() float64 {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "MemTotal:") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				kb, _ := strconv.ParseFloat(f[1], 64)
				return kb / (1 << 20)
			}
		}
	}
	return 0
}

// ramStatus returns live (ram_util_pct, available bytes) for this host (NODE-SPEC 8.2); (0, -1) when unknown.
// totalHint is the detected RAM, used as the total on macOS. SECURITY: vm_stat runs through runTool (fixed argv, no
// shell, timeout; CWE-78); /proc/meminfo is read with a 64 KiB cap (CWE-400).
func ramStatus(totalHint int64) (float64, int64) {
	if runtime.GOOS == "darwin" {
		return RAMReading(totalHint, ParseVMStat(runTool("vm_stat")))
	}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, -1
	}
	defer f.Close()
	buf := make([]byte, 1<<16)
	n, _ := io.ReadFull(f, buf)
	return RAMReading(ParseMeminfo(string(buf[:n])))
}

func cpuUtilPct() float64 {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	l, _ := strconv.ParseFloat(f[0], 64)
	return min(100, l/float64(runtime.NumCPU())*100)
}
