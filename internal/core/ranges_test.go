package core

import (
	"testing"
	"time"
)

func TestRelativeRangeBoundaries(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Madrid")
	d := func(s string) string { return s }
	fmtT := func(p *time.Time) string {
		if p == nil {
			return "-"
		}
		return p.In(loc).Format("2006-01-02 15:04")
	}
	cases := []struct {
		now, name, from, to string
	}{
		// Wednesday
		{"2026-12-09 15:30", "today", "2026-12-09 00:00", "2026-12-10 00:00"},
		{"2026-12-09 15:30", "yesterday", "2026-12-08 00:00", "2026-12-09 00:00"},
		{"2026-12-09 15:30", "this_week", "2026-12-07 00:00", "2026-12-14 00:00"},
		{"2026-12-09 15:30", "last_week", "2026-11-30 00:00", "2026-12-07 00:00"},
		{"2026-12-09 15:30", "this_month", "2026-12-01 00:00", "2027-01-01 00:00"},
		{"2026-12-09 15:30", "last_month", "2026-11-01 00:00", "2026-12-01 00:00"},
		{"2026-12-09 15:30", "this_year", "2026-01-01 00:00", "2027-01-01 00:00"},
		{"2026-12-09 15:30", "last_7d", "2026-12-03 00:00", "2026-12-10 00:00"},
		{"2026-12-09 15:30", "last_30d", "2026-11-10 00:00", "2026-12-10 00:00"},
		{"2026-12-09 15:30", "next_7d", "2026-12-09 00:00", "2026-12-16 00:00"},
		{"2026-12-09 15:30", "next_30d", "2026-12-09 00:00", "2027-01-08 00:00"},
		{"2026-12-09 15:30", "upcoming", "2026-12-09 15:30", "-"},
		{"2026-12-09 15:30", "past", "-", "2026-12-09 15:30"},
		// Sunday belongs to the week that started on the previous Monday
		{"2026-12-13 23:59", "this_week", "2026-12-07 00:00", "2026-12-14 00:00"},
		// Monday is the first day of its week
		{"2026-12-14 00:00", "this_week", "2026-12-14 00:00", "2026-12-21 00:00"},
		{"2026-12-14 00:00", "last_week", "2026-12-07 00:00", "2026-12-14 00:00"},
		// year boundaries
		{"2027-01-05 10:00", "last_month", "2026-12-01 00:00", "2027-01-01 00:00"},
		{"2027-01-05 10:00", "last_week", "2026-12-28 00:00", "2027-01-04 00:00"},
		// DST change (Europe/Madrid, 2026-03-29): the day is 23h but still one calendar day
		{"2026-03-29 12:00", "today", "2026-03-29 00:00", "2026-03-30 00:00"},
	}
	for _, c := range cases {
		now, err := time.ParseInLocation("2006-01-02 15:04", c.now, loc)
		if err != nil {
			t.Fatal(err)
		}
		r, err := relativeRange(c.name, now, loc)
		if err != nil {
			t.Fatal(err)
		}
		if fmtT(r.from) != d(c.from) || fmtT(r.to) != d(c.to) {
			t.Errorf("%s at %s: got [%s, %s) want [%s, %s)", c.name, c.now, fmtT(r.from), fmtT(r.to), c.from, c.to)
		}
	}
	if _, err := relativeRange("someday", time.Now(), loc); err == nil {
		t.Fatal("unknown range must fail")
	}
	// ranges are evaluated in the collection timezone, not UTC: 23:30 UTC Dec 9 is already Dec 10 in Madrid
	now := time.Date(2026, 12, 9, 23, 30, 0, 0, time.UTC)
	r, _ := relativeRange("today", now, loc)
	if fmtT(r.from) != "2026-12-10 00:00" {
		t.Errorf("today in Madrid: %s", fmtT(r.from))
	}
}

func TestAbsoluteRange(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Madrid")
	r, fe := absoluteRange("2026-12-01", "2026-12-31", loc)
	if len(fe) != 0 || r.from.In(loc).Format("2006-01-02 15:04") != "2026-12-01 00:00" || r.to.In(loc).Format("2006-01-02 15:04") != "2027-01-01 00:00" {
		t.Fatalf("%v %v %v", r.from, r.to, fe)
	}
	r, _ = absoluteRange("2026-12-01T10:00:00Z", "2026-12-01T12:00:00Z", loc)
	if !r.to.After(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("datetime to must be inclusive")
	}
	if _, fe = absoluteRange("yesterday-ish", "", loc); fe["from"] == "" {
		t.Fatal("bad from")
	}
}
