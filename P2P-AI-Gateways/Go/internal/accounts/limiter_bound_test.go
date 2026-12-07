package accounts

// limiter_bound_test.go -- ADR-053: the sign-in / sign-up limiter is bounded without a global reset, and an IPv6
// /64 is one source (CWE-770, CWE-307, NIST SC-5, AC-7).

import (
	"fmt"
	"testing"
	"time"
)

func TestLimiterFloodKeepsActiveCountsADR053(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := newLimiter(2, time.Hour)
	l.now = func() time.Time { return now }
	l.take("198.51.100.4")
	l.take("198.51.100.4")
	if !l.blocked("198.51.100.4") {
		t.Fatal("should be at its limit")
	}
	for i := 0; i < limiterMaxKeys+300; i++ {
		now = now.Add(time.Millisecond)
		l.take(fmt.Sprintf("10.%d.%d.%d", i>>16&255, i>>8&255, i&255))
	}
	if len(l.m) > limiterMaxKeys {
		t.Fatalf("unbounded: %d", len(l.m))
	}
	// The victim's window is the oldest one here, so eviction may drop it; what must never happen is a reset of
	// everyone: the most recent sprayed keys keep their counts.
	if l.m[rateKey(fmt.Sprintf("10.%d.%d.%d", (limiterMaxKeys+299)>>16&255, (limiterMaxKeys+299)>>8&255, (limiterMaxKeys+299)&255))] == nil {
		t.Fatal("recent entry lost: the table was cleared")
	}
	if len(l.m) < limiterMaxKeys*7/8-1 {
		t.Fatalf("too much evicted at once: %d left", len(l.m))
	}
}

func TestLimiterIPv6Slash64OneSource(t *testing.T) {
	l := newLimiter(2, time.Hour)
	l.take("2001:db8:7:7::1")
	l.take("2001:db8:7:7::2")
	if !l.blocked("2001:db8:7:7:abcd::9") {
		t.Fatal("one /64 must share one budget")
	}
	if l.blocked("2001:db8:7:8::1") {
		t.Fatal("another /64 is separate")
	}
}
