package portal

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	if _, err := ParseDate("2027-02-29"); err == nil {
		t.Fatal("29 February in a common year should be refused")
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Fatal("an empty string is the zero date, not an error")
	}
	if d, err := ParseDate(" 2026-03-01 "); err != nil || d.String() != "2026-03-01" {
		t.Fatalf("a trimmed ISO date should parse: %v %q", err, d)
	}
}

func TestAddDaysAcrossLeapFebruary(t *testing.T) {
	// 2028 is a leap year: 2028-02-28 + 2 days = 2028-03-01.
	got := AddDays(NewDate(2028, time.February, 28), 2)
	if got.String() != "2028-03-01" {
		t.Fatalf("AddDays across leap February = %s, want 2028-03-01", got)
	}
	// erase + 365 days from a leap year lands a day earlier on the calendar.
	got = AddDays(NewDate(2028, time.January, 1), 365)
	if got.String() != "2028-12-31" {
		t.Fatalf("365 days from 2028-01-01 = %s, want 2028-12-31 (leap year)", got)
	}
}

func TestDateOfUsesZone(t *testing.T) {
	// 2026-03-01 23:30 in a +05:30 zone is still 1 March locally but 1 March
	// 18:00 UTC — the local day is the one a window counts in.
	ist := time.FixedZone("IST", 5*3600+1800)
	instant := time.Date(2026, 3, 1, 23, 30, 0, 0, ist)
	if d := DateOf(instant, ist); d.String() != "2026-03-01" {
		t.Fatalf("DateOf local = %s, want 2026-03-01", d)
	}
}
