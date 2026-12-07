// schedule_rules_test.go -- tests of schedule repeat rules and the cron parser (ADR-059 SF1, choice S3): closed
// field sets, the one-hour minimum gap, daylight-saving days, never-matching rules and hostile cron strings.
//
// Security: CWE-20, CWE-22 (zone names), CWE-400/770 (gap and bounded search), CWE-1333 (no regex on cron).
package gateway

import (
	"strings"
	"testing"
	"time"
)

func mustRepeat(t *testing.T, v Map, now time.Time) *scheduleRepeat {
	t.Helper()
	r, err := parseScheduleRepeat(v, now)
	if err != nil {
		t.Fatalf("%v refused: %v", v, err)
	}
	return r
}

func TestScheduleRepeatSimpleKinds(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	now := time.Date(2026, 12, 7, 6, 0, 0, 0, ny) // a Monday
	r := mustRepeat(t, Map{"kind": "weekdays", "at": "08:00", "tz": "America/New_York"}, now)
	got, _ := r.next(now)
	if want := time.Date(2026, 12, 7, 8, 0, 0, 0, ny); !got.Equal(want) {
		t.Fatalf("weekdays next = %v, want %v", got, want)
	}
	// Friday 09:00 -> next is Monday.
	fri := time.Date(2026, 12, 11, 9, 0, 0, 0, ny)
	if got, _ := r.next(fri); got.Weekday() != time.Monday || got.Day() != 14 {
		t.Fatalf("weekdays after Friday = %v", got)
	}
	w := mustRepeat(t, Map{"kind": "weekly", "at": "07:30", "days": []any{"wed", "sun"}, "tz": "UTC"}, now)
	got, _ = w.next(now)
	if got.Weekday() != time.Wednesday || got.Hour() != 7 || got.Minute() != 30 {
		t.Fatalf("weekly next = %v", got)
	}
	h := mustRepeat(t, Map{"kind": "hourly", "minute": float64(15)}, now)
	got, _ = h.next(now)
	if got.Sub(now) > time.Hour || got.Minute() != 15 || h.TZ != "UTC" {
		t.Fatalf("hourly next = %v (tz %s)", got, h.TZ)
	}
	once := mustRepeat(t, Map{"kind": "once", "once_at": now.Add(3 * time.Hour).Format(time.RFC3339)}, now)
	if got, ok := once.next(now); !ok || !got.Equal(now.Add(3*time.Hour)) {
		t.Fatalf("once next = %v %v", got, ok)
	}
	if _, ok := once.next(now.Add(4 * time.Hour)); ok {
		t.Fatal("a single run must not repeat")
	}
}

func TestScheduleRepeatDaylightSaving(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	// 2026-03-08: clocks jump from 02:00 to 03:00 in New York; 02:30 does not exist that day.
	r := mustRepeat(t, Map{"kind": "daily", "at": "02:30", "tz": "America/New_York"}, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	got, _ := r.next(time.Date(2026, 3, 7, 12, 0, 0, 0, ny))
	if got.Day() != 9 || got.Hour() != 2 || got.Minute() != 30 {
		t.Fatalf("a missing local time must be skipped, got %v", got)
	}
	// 2026-11-01: 01:30 happens twice; an hourly rule at :30 runs once per local hour label and keeps >= 1 h gaps.
	h := mustRepeat(t, Map{"kind": "hourly", "minute": float64(30), "tz": "America/New_York"}, time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC))
	prev := time.Date(2026, 11, 1, 0, 0, 0, 0, ny)
	for i := 0; i < 6; i++ {
		next, _ := h.next(prev)
		if i > 0 && next.Sub(prev) < time.Hour {
			t.Fatalf("gap below an hour at %v -> %v", prev, next)
		}
		prev = next
	}
}

func TestScheduleRepeatRefusals(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	bad := []Map{
		{"kind": "yearly"},
		{"kind": "daily", "at": "8:00"},
		{"kind": "daily", "at": "24:00"},
		{"kind": "daily", "at": "+8:00"},
		{"kind": "daily", "at": "08:00", "minute": float64(3)}, // a field the kind does not use
		{"kind": "hourly", "minute": float64(60)},
		{"kind": "hourly", "minute": 1.5},
		{"kind": "weekly", "at": "08:00", "days": []any{}},
		{"kind": "weekly", "at": "08:00", "days": []any{"mon", "mon"}},
		{"kind": "weekly", "at": "08:00", "days": []any{"funday"}},
		{"kind": "daily", "at": "08:00", "tz": "Local"},
		{"kind": "daily", "at": "08:00", "tz": "../../etc/passwd"},
		{"kind": "daily", "at": "08:00", "tz": "/etc/localtime"},
		{"kind": "daily", "at": "08:00", "tz": "Mars/Olympus"},
		{"kind": "once", "once_at": now.Add(-time.Minute).Format(time.RFC3339)},
		{"kind": "once", "once_at": now.Add(400 * 24 * time.Hour).Format(time.RFC3339)},
		{"kind": "once", "once_at": "tomorrow"},
		{"kind": "cron", "cron": "*/30 * * * *"}, // twice an hour
		{"kind": "cron", "cron": "0 * * * * *"},  // six fields
		{"kind": "cron", "cron": "@hourly"},      // macros are not supported
		{"kind": "cron", "cron": "0 0 30 2 *"},   // 30 February never comes
		{"kind": "cron", "cron": "0 0 * * 8"},    // weekday out of range
		{"kind": "cron", "cron": "0 25 * * *"},   // hour out of range
		{"kind": "cron", "cron": "0 5-2 * * *"},  // backwards range
		{"kind": "cron", "cron": "0 0/0 * * *"},  // zero step
		{"kind": "cron", "cron": "0 0 * * *;rm"}, // character outside the set
		{"kind": "cron", "cron": strings.Repeat("0,", 70) + "0 0 * * *"},
	}
	for _, v := range bad {
		if _, err := parseScheduleRepeat(v, now); err == nil {
			t.Errorf("accepted %v", v)
		}
	}
	if _, err := parseScheduleRepeat("daily", now); err == nil {
		t.Error("a string repeat was accepted")
	}
}

func TestScheduleCron(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) // Monday
	for expr, want := range map[string]time.Time{
		"0 9 * * mon-fri": time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC),
		"15 */6 * * *":    time.Date(2026, 12, 7, 12, 15, 0, 0, time.UTC),
		"0 0 1 jan,jul *": time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		"30 8 * * 7":      time.Date(2026, 12, 13, 8, 30, 0, 0, time.UTC), // 7 = Sunday
		"0 6 15 * fri":    time.Date(2026, 12, 11, 6, 0, 0, 0, time.UTC),  // day 15 OR Friday (cron rule)
		"0 12 * * *":      time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC),  // strictly after now
		"5/30 3 * * *":    time.Date(2026, 12, 8, 3, 5, 0, 0, time.UTC),   // 03:05 and 03:35 would be 30 min apart
	} {
		r, err := parseScheduleRepeat(Map{"kind": "cron", "cron": expr}, now)
		if expr == "5/30 3 * * *" {
			if err == nil {
				t.Errorf("%q runs twice within an hour and was accepted", expr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q refused: %v", expr, err)
			continue
		}
		if got, _ := r.next(now); !got.Equal(want) {
			t.Errorf("%q next = %v, want %v", expr, got, want)
		}
	}
}

// FuzzParseCron: no input may panic or take unbounded time; accepted rules must keep the hour gap.
func FuzzParseCron(f *testing.F) {
	for _, s := range []string{"0 * * * *", "*/5 1-3 1,15 jan-mar mon", "0 0 31 2 *", "", "a b c d e"} {
		f.Add(s)
	}
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, s string) {
		r, err := parseScheduleRepeat(Map{"kind": "cron", "cron": s}, now)
		if err != nil {
			return
		}
		a, _ := r.next(now)
		b, ok := r.next(a)
		if ok && b.Sub(a) < time.Hour {
			t.Fatalf("%q accepted with a gap of %v", s, b.Sub(a))
		}
	})
}
