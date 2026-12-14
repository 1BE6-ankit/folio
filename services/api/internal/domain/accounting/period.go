package accounting

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// ErrInvalidMonth is returned for strings that are not a valid YYYY-MM month.
var ErrInvalidMonth = errors.New("accounting: month must be YYYY-MM")

var monthRe = regexp.MustCompile(`^(\d{4})-(0[1-9]|1[0-2])$`)

// AccountingMonth returns the YYYY-MM month a date belongs to. It matches the
// generated bills.accounting_month column exactly.
func AccountingMonth(d time.Time) string {
	return fmt.Sprintf("%04d-%02d", d.Year(), int(d.Month()))
}

// ParseMonth validates "YYYY-MM" and returns the first day of that month (UTC).
func ParseMonth(s string) (time.Time, error) {
	m := monthRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidMonth, s)
	}
	t, err := time.Parse("2006-01", s)
	if err != nil || t.Year() < 1900 || t.Year() > 9999 {
		return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidMonth, s)
	}
	return t, nil
}

// ShiftMonth returns the month n months after (or before, n < 0) month.
func ShiftMonth(month string, n int) (string, error) {
	t, err := ParseMonth(month)
	if err != nil {
		return "", err
	}
	return AccountingMonth(t.AddDate(0, n, 0)), nil
}

// AccountingDate resolves the accounting date of a bill: the transaction date,
// or — when the user defers it to another month — the first day of that month.
func AccountingDate(transactionDate time.Time, overrideMonth string) (time.Time, error) {
	if overrideMonth == "" {
		return DateOnly(transactionDate), nil
	}
	return ParseMonth(overrideMonth)
}

// DueDate is the date a recurring template falls on within month. Days past the
// month's end clamp to its last day (day 31 in February -> Feb 28/29).
func DueDate(month string, dayOfMonth int) (time.Time, error) {
	if dayOfMonth < 1 || dayOfMonth > 31 {
		return time.Time{}, fmt.Errorf("accounting: day_of_month %d out of range 1..31", dayOfMonth)
	}
	first, err := ParseMonth(month)
	if err != nil {
		return time.Time{}, err
	}
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(dayOfMonth, last)-1), nil
}

// DateOnly truncates t to a UTC calendar date, keeping its wall-clock day.
func DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
