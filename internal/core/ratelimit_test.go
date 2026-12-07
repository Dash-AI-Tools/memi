package core

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := NewLimiter(10, 15*time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 9; i++ {
		l.Fail("a")
	}
	if l.Blocked("a") {
		t.Fatal("blocked after 9 failures")
	}
	l.Fail("a")
	if !l.Blocked("a") {
		t.Fatal("not blocked after 10 failures")
	}
	if l.Blocked("b") {
		t.Fatal("other key must be independent")
	}
	now = now.Add(14 * time.Minute)
	if !l.Blocked("a") {
		t.Fatal("must still be blocked inside the window")
	}
	now = now.Add(2 * time.Minute)
	if l.Blocked("a") {
		t.Fatal("must unblock once the window passes")
	}
	for i := 0; i < 10; i++ {
		l.Fail("c")
	}
	l.Reset("c")
	if l.Blocked("c") {
		t.Fatal("reset must clear")
	}
}

func TestSlidingWindowDropsOldFailures(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := NewLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	l.Fail("k")
	l.Fail("k")
	now = now.Add(61 * time.Second)
	l.Fail("k")
	if l.Blocked("k") {
		t.Fatal("old failures must not count")
	}
}
