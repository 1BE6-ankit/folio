package accounting

import (
	"errors"
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestAccountingMonth(t *testing.T) {
	if got := AccountingMonth(date(2026, time.August, 31)); got != "2026-08" {
		t.Fatalf("got %s", got)
	}
	if got := AccountingMonth(date(999, time.January, 1)); got != "0999-01" {
		t.Fatalf("zero padding: got %s", got)
	}
}

func TestParseMonth(t *testing.T) {
	if d, err := ParseMonth("2026-02"); err != nil || !d.Equal(date(2026, 2, 1)) {
		t.Fatalf("got %v %v", d, err)
	}
	for _, bad := range []string{"2026-13", "2026-00", "2026-2", "26-02", "2026/02", "", "2026-02-01"} {
		if _, err := ParseMonth(bad); !errors.Is(err, ErrInvalidMonth) {
			t.Errorf("ParseMonth(%q) = %v", bad, err)
		}
	}
}

func TestShiftMonth(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"2026-12", 1, "2027-01"}, {"2026-01", -1, "2025-12"}, {"2026-08", -12, "2025-08"}} {
		if got, _ := ShiftMonth(c.in, c.n); got != c.want {
			t.Errorf("ShiftMonth(%s,%d)=%s want %s", c.in, c.n, got, c.want)
		}
	}
}

func TestAccountingDateOverride(t *testing.T) {
	tx := time.Date(2026, 7, 30, 18, 45, 0, 0, time.FixedZone("CEST", 2*3600))
	if d, _ := AccountingDate(tx, ""); !d.Equal(date(2026, 7, 30)) {
		t.Fatalf("default = %v", d)
	}
	if d, _ := AccountingDate(tx, "2026-08"); !d.Equal(date(2026, 8, 1)) || AccountingMonth(d) != "2026-08" {
		t.Fatalf("deferred = %v", d)
	}
	if _, err := AccountingDate(tx, "08/2026"); err == nil {
		t.Fatal("expected invalid month")
	}
}

func TestDueDateClamps(t *testing.T) {
	cases := []struct {
		month string
		day   int
		want  time.Time
	}{
		{"2026-02", 31, date(2026, 2, 28)},
		{"2028-02", 30, date(2028, 2, 29)},
		{"2026-04", 31, date(2026, 4, 30)},
		{"2026-01", 1, date(2026, 1, 1)},
		{"2026-01", 15, date(2026, 1, 15)},
	}
	for _, c := range cases {
		got, err := DueDate(c.month, c.day)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("DueDate(%s,%d) = %v,%v want %v", c.month, c.day, got, err, c.want)
		}
	}
	if _, err := DueDate("2026-01", 0); err == nil {
		t.Error("day 0 must fail")
	}
	if _, err := DueDate("2026-01", 32); err == nil {
		t.Error("day 32 must fail")
	}
}
