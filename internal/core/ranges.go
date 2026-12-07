package core

import (
	"fmt"
	"strings"
	"time"
)

// RelativeRanges lists the named date ranges a Filter accepts in Range.
// Day-based ranges are whole calendar days in the collection timezone;
// last_Nd covers the N days ending today and next_Nd the N days starting
// today (so a task due today appears in "next_7d"). Weeks start on Monday.
var RelativeRanges = []string{"today", "yesterday", "this_week", "last_week", "this_month", "last_month",
	"this_year", "last_7d", "last_30d", "next_7d", "next_30d", "upcoming", "past"}

// timeRange is a half-open interval [from, to) over the primary date; a nil
// bound is unbounded.
type timeRange struct {
	from, to *time.Time
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func addDays(t time.Time, n int, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d+n, 0, 0, 0, 0, loc)
}

// relativeRange computes a named range at the instant now in loc.
func relativeRange(name string, now time.Time, loc *time.Location) (timeRange, error) {
	today := startOfDay(now, loc)
	p := func(t time.Time) *time.Time { return &t }
	monday := addDays(today, -((int(today.Weekday()) + 6) % 7), loc)
	y, m, _ := today.Date()
	switch name {
	case "today":
		return timeRange{p(today), p(addDays(today, 1, loc))}, nil
	case "yesterday":
		return timeRange{p(addDays(today, -1, loc)), p(today)}, nil
	case "this_week":
		return timeRange{p(monday), p(addDays(monday, 7, loc))}, nil
	case "last_week":
		return timeRange{p(addDays(monday, -7, loc)), p(monday)}, nil
	case "this_month":
		return timeRange{p(time.Date(y, m, 1, 0, 0, 0, 0, loc)), p(time.Date(y, m+1, 1, 0, 0, 0, 0, loc))}, nil
	case "last_month":
		return timeRange{p(time.Date(y, m-1, 1, 0, 0, 0, 0, loc)), p(time.Date(y, m, 1, 0, 0, 0, 0, loc))}, nil
	case "this_year":
		return timeRange{p(time.Date(y, 1, 1, 0, 0, 0, 0, loc)), p(time.Date(y+1, 1, 1, 0, 0, 0, 0, loc))}, nil
	case "last_7d":
		return timeRange{p(addDays(today, -6, loc)), p(addDays(today, 1, loc))}, nil
	case "last_30d":
		return timeRange{p(addDays(today, -29, loc)), p(addDays(today, 1, loc))}, nil
	case "next_7d":
		return timeRange{p(today), p(addDays(today, 7, loc))}, nil
	case "next_30d":
		return timeRange{p(today), p(addDays(today, 30, loc))}, nil
	case "upcoming":
		return timeRange{from: p(now)}, nil
	case "past":
		return timeRange{to: p(now)}, nil
	}
	return timeRange{}, fmt.Errorf("unknown range %q; use one of: %s", name, strings.Join(RelativeRanges, ", "))
}

func isDateOnly(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// absoluteRange parses from/to bounds, both inclusive: a date-only "to"
// covers the whole day, a datetime "to" includes that instant.
func absoluteRange(from, to string, loc *time.Location) (timeRange, map[string]string) {
	var r timeRange
	fe := map[string]string{}
	if from = strings.TrimSpace(from); from != "" {
		if t, ok := parseDateTime(from, loc); ok {
			r.from = &t
		} else {
			fe["from"] = fmt.Sprintf("%q is not a date; use YYYY-MM-DD or an RFC 3339 datetime", from)
		}
	}
	if to = strings.TrimSpace(to); to != "" {
		if t, ok := parseDateTime(to, loc); ok {
			if isDateOnly(to) {
				t = addDays(t, 1, loc)
			} else {
				t = t.Add(time.Microsecond)
			}
			r.to = &t
		} else {
			fe["to"] = fmt.Sprintf("%q is not a date; use YYYY-MM-DD or an RFC 3339 datetime", to)
		}
	}
	return r, fe
}
