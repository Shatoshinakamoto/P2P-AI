package node

// cpu_sampler.go — CPU busy percent from cumulative idle/kernel/user counters (NODE-SPEC section 8.1;
// vectors `cpu_util_windows`). Used by the Windows build (GetSystemTimes, sys_windows.go); the math is
// OS-independent so it is unit-tested on every platform.
//
// Security: the value feeds the local `overloaded` policy (max_cpu_util_pct), so a wrong 0 would let the gateway
// overcommit the machine. Invalid samples (no time passed, counters going backwards, idle > total) never
// produce a reading (CWE-20); the previous value is kept. All state is behind a mutex (CWE-362).

import (
	"sync"
	"time"
)

// cpuTimes are cumulative 100 ns ticks; Kernel includes Idle (Windows GetSystemTimes semantics).
type cpuTimes struct{ Idle, Kernel, User uint64 }

// cpuUtilFromTimes returns the busy percent between two samples, or -1 when the pair gives no valid reading.
func cpuUtilFromTimes(prev, cur cpuTimes) float64 {
	if cur.Idle < prev.Idle || cur.Kernel < prev.Kernel || cur.User < prev.User {
		return -1 // counter went backwards (reset or bad data)
	}
	idle := cur.Idle - prev.Idle
	total := (cur.Kernel - prev.Kernel) + (cur.User - prev.User)
	if total == 0 || idle > total {
		return -1
	}
	return 100 * (1 - float64(idle)/float64(total))
}

// cpuSampler keeps the previous sample and the last good reading.
type cpuSampler struct {
	mu   sync.Mutex
	read func() (cpuTimes, bool)
	have bool
	prev cpuTimes
	at   time.Time
	last float64
}

const cpuSampleMinInterval = time.Second

// prime takes the first sample (call at start so the first heartbeat already has a reading).
func (s *cpuSampler) prime(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.read(); ok {
		s.prev, s.at, s.have = t, now, true
	}
}

// pct returns the busy percent; 0 until two samples at least cpuSampleMinInterval apart exist.
func (s *cpuSampler) pct(now time.Time) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.have && now.Sub(s.at) < cpuSampleMinInterval {
		return s.last // too soon for a meaningful delta
	}
	t, ok := s.read()
	if !ok {
		return s.last
	}
	if s.have {
		if v := cpuUtilFromTimes(s.prev, t); v >= 0 {
			s.last = v
		}
	}
	s.prev, s.at, s.have = t, now, true
	return s.last
}
