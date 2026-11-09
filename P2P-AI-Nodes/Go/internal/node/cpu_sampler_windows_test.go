//go:build windows

package node

// Live check of the Windows GetSystemTimes path (NODE-SPEC 8.1): with every core busy for over a second the
// node must report a non-zero CPU utilisation (it reported 0 before, so the overload policy never fired).

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestWindowsCPUUtilLive(t *testing.T) {
	_ = cpuUtilPct()
	var stop atomic.Bool
	for i := 0; i < runtime.NumCPU(); i++ {
		go func() {
			x := 0
			for !stop.Load() {
				x++
			}
			_ = x
		}()
	}
	time.Sleep(1500 * time.Millisecond)
	got := cpuUtilPct()
	stop.Store(true)
	t.Logf("cpu_util_pct with all cores busy: %.1f", got)
	if got <= 10 || got > 100 {
		t.Fatalf("cpu_util_pct = %v, want a busy reading in (10, 100]", got)
	}
}
