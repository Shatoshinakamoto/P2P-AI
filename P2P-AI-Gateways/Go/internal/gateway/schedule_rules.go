// schedule_rules.go -- when a scheduled prompt runs (ADR-059 phase SF1, choice S3).
//
// A schedule's repeat rule is one of the simple kinds (hourly, daily, weekdays, weekly, once) or, for advanced
// use, a standard 5-field cron expression. Every kind is turned into the same minute/hour/day/month/weekday sets
// and the next run time is found by walking forward day by day in the schedule's IANA time zone.
//
// Inputs: the repeat object of POST/PATCH /v1/schedules (untrusted JSON). Outputs: a checked rule and run times.
//
// Security controls:
//   - Closed field and value sets: unknown keys, kinds, days or zone names are refused (CWE-20).
//   - Cron: own small parser (no third-party code, no regular expressions on the expression itself, so no
//     ReDoS, CWE-1333); a closed character set, at most 120 characters, at most 60 list items per field, no
//     seconds field and no @ macros.
//   - Flooding: the next 24 run times are computed when a rule is saved and any two closer than one hour refuse
//     it; the scheduler also never runs a schedule twice within an hour (CWE-770, CWE-400).
//   - Bounded search: the next time is looked for at most 5 years ahead (a rule like "30 Feb" never matches
//     and is refused instead of looping, CWE-835).
//   - Time zones come from the IANA database embedded in the binary (time/tzdata), so every gateway resolves a
//     name the same way and nothing is read from a path the client names (CWE-22).
//
// Dependencies: Go standard library only (time, time/tzdata).
package gateway

import (
	"errors"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // SECURITY: embedded IANA zones; no zone file is read from disk at a client-chosen name
)

const (
	scheduleRepeatHourly   = "hourly"
	scheduleRepeatDaily    = "daily"
	scheduleRepeatWeekdays = "weekdays"
	scheduleRepeatWeekly   = "weekly"
	scheduleRepeatOnce     = "once"
	scheduleRepeatCron     = "cron"

	scheduleMinGap       = time.Hour            // smallest allowed gap between two runs (S3)
	scheduleCheckRuns    = 24                   // run times checked for the gap when a rule is saved
	scheduleSearchDays   = 5*366 + 1            // how far ahead the next run is looked for
	scheduleCronMaxLen   = 120                  // characters in a cron expression
	scheduleCronMaxItems = 60                   // list items in one cron field
	scheduleOnceMaxAhead = 366 * 24 * time.Hour // a single run at most a year ahead
)

// scheduleRepeat is the stored repeat rule. Only the fields of its kind are set.
type scheduleRepeat struct {
	Kind   string   `json:"kind"`
	Minute *int     `json:"minute,omitempty"`  // hourly: 0-59
	At     string   `json:"at,omitempty"`      // daily, weekdays, weekly: "HH:MM", 24-hour clock
	Days   []string `json:"days,omitempty"`    // weekly: mon..sun, no repeats
	OnceAt string   `json:"once_at,omitempty"` // once: RFC 3339 time
	Cron   string   `json:"cron,omitempty"`    // cron: 5 fields
	TZ     string   `json:"tz"`                // IANA zone name; "UTC" when not given
}

// scheduleSets is a rule in matcher form: allowed minutes, hours, days of month, months and weekdays. domAny and
// dowAny are true when that cron field was "*": standard cron then matches on the other field only; when both
// are restricted a day matches if either matches.
type scheduleSets struct {
	min    [60]bool
	hour   [24]bool
	dom    [32]bool // 1-31
	month  [13]bool // 1-12
	dow    [7]bool  // 0 = Sunday
	domAny bool
	dowAny bool
}

var scheduleDayNames = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
var scheduleMonthNames = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7,
	"aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

// parseScheduleRepeat checks an untrusted repeat object and returns the stored rule.
//
// Security: every key and value is from a closed set; the zone must be in the embedded database; the rule must
// keep at least an hour between runs (CWE-20, CWE-770).
func parseScheduleRepeat(v any, now time.Time) (*scheduleRepeat, error) {
	m, isMap := v.(Map)
	if !isMap {
		return nil, errors.New("repeat must be an object")
	}
	allowed := map[string]bool{"kind": true, "tz": true}
	kind, _ := m["kind"].(string)
	switch kind {
	case scheduleRepeatHourly:
		allowed["minute"] = true
	case scheduleRepeatDaily, scheduleRepeatWeekdays:
		allowed["at"] = true
	case scheduleRepeatWeekly:
		allowed["at"], allowed["days"] = true, true
	case scheduleRepeatOnce:
		allowed["once_at"] = true
	case scheduleRepeatCron:
		allowed["cron"] = true
	default:
		return nil, errors.New("repeat.kind must be hourly, daily, weekdays, weekly, once or cron")
	}
	for k := range m {
		if !allowed[k] {
			return nil, errors.New("repeat has a field its kind does not use: " + safeField(k))
		}
	}
	r := &scheduleRepeat{Kind: kind, TZ: "UTC"}
	if tz, present := m["tz"]; present {
		s, isStr := tz.(string)
		if !isStr || s == "" || len(s) > 64 {
			return nil, errors.New("repeat.tz must be an IANA time zone name")
		}
		r.TZ = s
	}
	if _, err := scheduleZone(r.TZ); err != nil {
		return nil, err
	}
	switch kind {
	case scheduleRepeatHourly:
		f, isNum := m["minute"].(float64)
		if !isNum || f != float64(int(f)) || f < 0 || f > 59 {
			return nil, errors.New("repeat.minute must be a whole number from 0 to 59")
		}
		n := int(f)
		r.Minute = &n
	case scheduleRepeatDaily, scheduleRepeatWeekdays, scheduleRepeatWeekly:
		at, _ := m["at"].(string)
		if _, _, ok := parseHHMM(at); !ok {
			return nil, errors.New(`repeat.at must be a time "HH:MM" (24-hour clock)`)
		}
		r.At = at
		if kind == scheduleRepeatWeekly {
			list, isList := m["days"].([]any)
			if !isList || len(list) == 0 || len(list) > 7 {
				return nil, errors.New("repeat.days must list 1 to 7 days (mon..sun)")
			}
			seen := map[string]bool{}
			for _, d := range list {
				s, _ := d.(string)
				if _, known := scheduleDayNames[s]; !known || seen[s] {
					return nil, errors.New("repeat.days must list days mon, tue, wed, thu, fri, sat, sun, each once")
				}
				seen[s] = true
				r.Days = append(r.Days, s)
			}
		}
	case scheduleRepeatOnce:
		s, _ := m["once_at"].(string)
		t, err := time.Parse(time.RFC3339, s)
		if err != nil || len(s) > 40 {
			return nil, errors.New("repeat.once_at must be an RFC 3339 time")
		}
		if !t.After(now) || t.Sub(now) > scheduleOnceMaxAhead {
			return nil, errors.New("repeat.once_at must be in the future and at most a year ahead")
		}
		r.OnceAt = t.UTC().Format(time.RFC3339)
	case scheduleRepeatCron:
		s, _ := m["cron"].(string)
		if _, err := parseCron(s); err != nil {
			return nil, err
		}
		r.Cron = s
	}
	// SECURITY: no rule may run more often than once an hour (S3; CWE-770).
	if err := r.checkGap(now); err != nil {
		return nil, err
	}
	return r, nil
}

// scheduleZone resolves a zone name from the embedded database. "Local" is refused: it would depend on the
// gateway host's settings rather than on the person (CWE-20).
func scheduleZone(name string) (*time.Location, error) {
	// SECURITY: no path shapes (time.LoadLocation refuses them too; checked here so the rule is visible).
	if name == "" || name == "Local" || strings.Contains(name, "..") || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return nil, errors.New("repeat.tz must be an IANA time zone name")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("repeat.tz must be an IANA time zone name")
	}
	return loc, nil
}

// parseHHMM reads "HH:MM" (exactly five characters, 00:00-23:59).
func parseHHMM(s string) (h, m int, ok bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, false
	}
	h, e1 := strconv.Atoi(s[:2])
	m, e2 := strconv.Atoi(s[3:])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || s[0] == '+' || s[3] == '+' {
		return 0, 0, false
	}
	return h, m, true
}

// sets turns a (checked) rule into matcher form. It is not used for "once".
func (r *scheduleRepeat) sets() (*scheduleSets, error) {
	if r.Kind == scheduleRepeatCron {
		return parseCron(r.Cron)
	}
	s := &scheduleSets{domAny: true, dowAny: true}
	for i := 1; i <= 31; i++ {
		s.dom[i] = true
	}
	for i := 1; i <= 12; i++ {
		s.month[i] = true
	}
	for i := 0; i < 7; i++ {
		s.dow[i] = true
	}
	switch r.Kind {
	case scheduleRepeatHourly:
		if r.Minute == nil || *r.Minute < 0 || *r.Minute > 59 {
			return nil, errors.New("hourly rule without a minute")
		}
		s.min[*r.Minute] = true
		for i := 0; i < 24; i++ {
			s.hour[i] = true
		}
		return s, nil
	case scheduleRepeatDaily, scheduleRepeatWeekdays, scheduleRepeatWeekly:
		h, m, ok := parseHHMM(r.At)
		if !ok {
			return nil, errors.New("rule without a valid time")
		}
		s.min[m], s.hour[h] = true, true
		if r.Kind == scheduleRepeatDaily {
			return s, nil
		}
		s.dow = [7]bool{}
		s.dowAny = false
		if r.Kind == scheduleRepeatWeekdays {
			for i := 1; i <= 5; i++ {
				s.dow[i] = true
			}
			return s, nil
		}
		for _, d := range r.Days {
			n, known := scheduleDayNames[d]
			if !known {
				return nil, errors.New("rule with an unknown day")
			}
			s.dow[n] = true
		}
		return s, nil
	}
	return nil, errors.New("unknown rule kind")
}

// next returns the first run time strictly after `after`, or false when there is none (a past single run, or a
// rule that never matches within the search window).
func (r *scheduleRepeat) next(after time.Time) (time.Time, bool) {
	if r.Kind == scheduleRepeatOnce {
		t, err := time.Parse(time.RFC3339, r.OnceAt)
		if err != nil || !t.After(after) {
			return time.Time{}, false
		}
		return t, true
	}
	loc, err := scheduleZone(r.TZ)
	if err != nil {
		return time.Time{}, false
	}
	s, err := r.sets()
	if err != nil {
		return time.Time{}, false
	}
	return s.next(after, loc)
}

// next walks forward day by day (at most scheduleSearchDays) and returns the first matching minute after
// `after`. A local time that does not exist on that day (a daylight-saving gap) is skipped; a repeated local
// time (the hour after a fall-back) runs once.
func (s *scheduleSets) next(after time.Time, loc *time.Location) (time.Time, bool) {
	start := after.In(loc)
	y, mo, d := start.Date()
	for i := 0; i < scheduleSearchDays; i++ {
		day := time.Date(y, mo, d+i, 12, 0, 0, 0, loc) // noon: always exists, gives the calendar day
		dy, dm, dd := day.Date()
		if !s.month[int(dm)] || !s.dayMatches(dd, int(day.Weekday())) {
			continue
		}
		for h := 0; h < 24; h++ {
			if !s.hour[h] {
				continue
			}
			for m := 0; m < 60; m++ {
				if !s.min[m] {
					continue
				}
				t := time.Date(dy, dm, dd, h, m, 0, 0, loc)
				// SECURITY/correctness: time.Date moves a time inside a DST gap; such a minute does not exist
				// locally and is skipped rather than run at a moved time.
				if t.Hour() != h || t.Minute() != m || t.Day() != dd {
					continue
				}
				if t.After(after) {
					return t, true
				}
			}
		}
	}
	return time.Time{}, false
}

// dayMatches applies cron's day rule: with both fields restricted, either may match.
func (s *scheduleSets) dayMatches(dom, dow int) bool {
	switch {
	case s.domAny && s.dowAny:
		return true
	case s.domAny:
		return s.dow[dow]
	case s.dowAny:
		return s.dom[dom]
	}
	return s.dom[dom] || s.dow[dow]
}

// checkGap computes the next scheduleCheckRuns run times after now and refuses a rule that never runs or runs
// two times closer than scheduleMinGap (CWE-770).
func (r *scheduleRepeat) checkGap(now time.Time) error {
	first, ok := r.next(now)
	if !ok {
		return errors.New("this repeat rule never runs")
	}
	if r.Kind == scheduleRepeatOnce {
		return nil
	}
	prev := first
	for i := 1; i < scheduleCheckRuns; i++ {
		t, more := r.next(prev)
		if !more {
			return nil
		}
		if t.Sub(prev) < scheduleMinGap {
			return errors.New("a schedule may run at most once an hour")
		}
		prev = t
	}
	return nil
}

// parseCron parses a 5-field cron expression: minute hour day-of-month month day-of-week. Each field is a list of
// items separated by commas; an item is "*", a number, a range a-b, or one of those followed by /step. Months and
// weekdays may also be three-letter names (jan..dec, sun..sat); weekday 7 is Sunday.
//
// Security: closed character set and length checked before any parsing; every number range-checked; at most
// scheduleCronMaxItems items per field; linear work in the length of the input (CWE-20, CWE-1333, CWE-400).
func parseCron(expr string) (*scheduleSets, error) {
	bad := errors.New("repeat.cron must be 5 fields (minute hour day month weekday) of numbers, names, *, ',', '-' and '/'")
	if expr == "" || len(expr) > scheduleCronMaxLen {
		return nil, errors.New("repeat.cron must be 1 to 120 characters")
	}
	for _, c := range expr {
		ok := c == ' ' || c == '*' || c == ',' || c == '-' || c == '/' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !ok {
			return nil, bad
		}
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, bad
	}
	s := &scheduleSets{}
	type spec struct {
		lo, hi int
		names  map[string]int
		set    func(int)
		any    *bool
	}
	specs := []spec{
		{0, 59, nil, func(i int) { s.min[i] = true }, nil},
		{0, 23, nil, func(i int) { s.hour[i] = true }, nil},
		{1, 31, nil, func(i int) { s.dom[i] = true }, &s.domAny},
		{1, 12, scheduleMonthNames, func(i int) { s.month[i] = true }, nil},
		{0, 7, scheduleDayNames, func(i int) { s.dow[i%7] = true }, &s.dowAny}, // 7 = Sunday
	}
	for i, f := range fields {
		sp := specs[i]
		items := strings.Split(f, ",")
		if len(items) > scheduleCronMaxItems {
			return nil, bad
		}
		if sp.any != nil {
			*sp.any = f == "*"
		}
		for _, it := range items {
			rng, stepS, hasStep := strings.Cut(it, "/")
			step := 1
			if hasStep {
				n, err := strconv.Atoi(stepS)
				if err != nil || n < 1 || n > sp.hi || stepS[0] == '+' {
					return nil, bad
				}
				step = n
			}
			lo, hi := sp.lo, sp.hi
			switch {
			case rng == "*":
				if i == 4 {
					hi = 6 // "*" in weekdays is 0-6; 7 only as an explicit value
				}
			default:
				a, b, isRange := strings.Cut(rng, "-")
				x, ok := cronValue(a, sp.lo, sp.hi, sp.names)
				if !ok {
					return nil, bad
				}
				lo, hi = x, x
				if isRange {
					y, ok := cronValue(b, sp.lo, sp.hi, sp.names)
					if !ok || y < x {
						return nil, bad
					}
					hi = y
				} else if hasStep {
					hi = sp.hi // "5/15" means from 5 to the end, every 15
				}
			}
			for v := lo; v <= hi; v += step {
				sp.set(v)
			}
		}
	}
	return s, nil
}

// cronValue reads one number or name of a cron field and checks its range.
func cronValue(s string, lo, hi int, names map[string]int) (int, bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	if names != nil {
		if n, known := names[strings.ToLower(s)]; known {
			return n, true
		}
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}
