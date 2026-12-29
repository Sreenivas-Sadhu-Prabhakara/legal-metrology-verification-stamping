package metrology

import (
	"testing"
	"time"
)

// Honesty-risk 2: the due-date arithmetic must be exact at month ends and across
// leap years, or an instrument reads due a day late or early and is used one day
// illegally.
func TestAddMonths(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-15", 24, "2028-01-15"},
		{"2026-01-31", 1, "2026-02-28"},  // clamp to Feb, non-leap
		{"2028-01-31", 1, "2028-02-29"},  // clamp to Feb, leap
		{"2026-01-31", 24, "2028-01-31"}, // full two years, same day
		{"2026-11-30", 12, "2027-11-30"},
		{"2026-02-28", 12, "2027-02-28"},
		{"2024-02-29", 12, "2025-02-28"}, // leap day forward to non-leap
		{"2026-01-31", 60, "2031-01-31"}, // storage-tank cycle
		{"2026-12-31", 1, "2027-01-31"},
	}
	for _, c := range cases {
		got := AddMonths(MustParseDate(c.from), c.months)
		if got.String() != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
		}
	}
	if !AddMonths(Date{}, 24).Zero() {
		t.Error("AddMonths on a zero date should stay zero")
	}
}

func TestDaysBetween(t *testing.T) {
	a := MustParseDate("2026-01-01")
	b := MustParseDate("2026-01-31")
	if DaysBetween(a, b) != 30 {
		t.Errorf("DaysBetween = %d, want 30", DaysBetween(a, b))
	}
	if DaysBetween(b, a) != -30 {
		t.Errorf("DaysBetween reversed = %d, want -30", DaysBetween(b, a))
	}
	// across a leap-year February
	leap := DaysBetween(MustParseDate("2028-02-01"), MustParseDate("2028-03-01"))
	if leap != 29 {
		t.Errorf("DaysBetween across leap February = %d, want 29", leap)
	}
}

func TestParseDateRejectsImpossible(t *testing.T) {
	for _, in := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "15-01-2026", "2026/01/15"} {
		if _, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) should be refused", in)
		}
	}
	d, err := ParseDate("")
	if err != nil || !d.Zero() {
		t.Errorf("empty date should be the zero date, got %v err %v", d, err)
	}
}

func TestDaysInMonth(t *testing.T) {
	if DaysInMonth(2028, time.February) != 29 {
		t.Error("Feb 2028 should have 29 days")
	}
	if DaysInMonth(2027, time.February) != 28 {
		t.Error("Feb 2027 should have 28 days")
	}
}
