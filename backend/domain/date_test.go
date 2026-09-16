package domain

import "testing"

// The date rules live here rather than in a column constraint. SQLite has no
// DATE type, so the column can only check the SHAPE with a GLOB pattern, and a
// shape check is never a semantic rule: 2026-13-01 passes it. A value only the
// column rejects arrives as a 500 where a 400 naming the field belongs.

func TestNewDate_RejectsAMonthAndADayThatDoNotExist(t *testing.T) {
	cases := []struct {
		name             string
		year, month, day int
	}{
		{"month 13", 2026, 13, 1},
		{"month 0", 2026, 0, 1},
		{"day 0", 2026, 7, 0},
		{"31 June", 2026, 6, 31},
		{"29 February in a common year", 2026, 2, 29},
		{"year below the range", 1899, 1, 1},
		{"year above the range", 3000, 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewDate(c.year, c.month, c.day); err == nil {
				t.Errorf("NewDate(%d, %d, %d) was accepted", c.year, c.month, c.day)
			}
		})
	}
}

func TestNewDate_AcceptsALeapDayInALeapYear(t *testing.T) {
	for _, year := range []int{2024, 2000} {
		if _, err := NewDate(year, 2, 29); err != nil {
			t.Errorf("29 February %d was refused: %v", year, err)
		}
	}
	if _, err := NewDate(1900, 2, 29); err == nil {
		t.Error("29 February 1900 was accepted; a century is a leap year only every four hundred years")
	}
}

func TestParseDate_AcceptsOnlyTheStrictForm(t *testing.T) {
	good, err := ParseDate("2026-07-14")
	if err != nil {
		t.Fatalf("2026-07-14 was refused: %v", err)
	}
	if good.Year != 2026 || good.Month != 7 || good.Day != 14 {
		t.Errorf("parsed to %+v", good)
	}
	for _, bad := range []string{"", "2026-7-14", "14-07-2026", "2026/07/14", "2026-07-14T00:00:00Z", "2026-13-01", "abcd-ef-gh"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) was accepted", bad)
		}
	}
}

func TestDate_StringAndZero(t *testing.T) {
	if got := (Date{}).String(); got != "" {
		t.Errorf("a zero Date renders as %q, want empty", got)
	}
	if !(Date{}).IsZero() {
		t.Error("IsZero = false for a zero Date")
	}
	if got := (Date{Year: 2026, Month: 7, Day: 4}).String(); got != "2026-07-04" {
		t.Errorf("String = %q", got)
	}
}

func TestDate_AddDaysLeavesAZeroDateAlone(t *testing.T) {
	if got := (Date{}).AddDays(30); !got.IsZero() {
		t.Errorf("adding to a date nobody set invented %v", got)
	}
	got := (Date{Year: 2026, Month: 12, Day: 30}).AddDays(3)
	if got.String() != "2027-01-02" {
		t.Errorf("AddDays crossed the year end to %v", got)
	}
}

func TestDate_Before(t *testing.T) {
	a := Date{Year: 2026, Month: 7, Day: 14}
	b := Date{Year: 2026, Month: 8, Day: 1}
	if !a.Before(b) || b.Before(a) || a.Before(a) {
		t.Error("Before does not order two dates")
	}
}
