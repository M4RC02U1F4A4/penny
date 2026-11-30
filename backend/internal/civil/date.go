// Package civil is a calendar date with no time and no time zone: the only
// kind of date Penny has. It is stored and sent as YYYY-MM-DD.
package civil

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Date counts days since 1970-01-01 (negative before it).
type Date int32

func fromTime(t time.Time) Date {
	y, m, d := t.Date()
	return Date(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// New returns the date of the given day; out of range values normalise like
// time.Date.
func New(y int, m time.Month, d int) Date {
	return fromTime(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

// Parse reads YYYY-MM-DD and refuses anything else, including impossible
// days.
func Parse(s string) (Date, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return 0, fmt.Errorf("%q is not a date like 2026-11-30", s)
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return 0, fmt.Errorf("%q is not a date like 2026-11-30", s)
	}
	return fromTime(t), nil
}

// MustParse is Parse for constants and tests.
func MustParse(s string) Date {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

// Today is the date it is now in loc.
func Today(loc *time.Location, now time.Time) Date { return fromTime(now.In(loc)) }

func (d Date) time() time.Time { return time.Unix(int64(d)*86400, 0).UTC() }

func (d Date) String() string { return d.time().Format(time.DateOnly) }

// YMD returns year, month and day.
func (d Date) YMD() (int, time.Month, int) { return d.time().Date() }

func (d Date) Year() int { return d.time().Year() }

func (d Date) Weekday() time.Weekday { return d.time().Weekday() }

func (d Date) AddDays(n int) Date { return d + Date(n) }

// AddMonths moves n months and lands on anchorDay, clamped to the last day
// of the month it lands in: 31 January plus one month is 28 (or 29)
// February, plus two is 31 March.
func (d Date) AddMonths(n, anchorDay int) Date {
	y, m, _ := d.YMD()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := daysIn(first.Year(), first.Month())
	day := min(anchorDay, last)
	return New(first.Year(), first.Month(), day)
}

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// DaysIn is the number of days of the month d is in.
func DaysIn(d Date) int { y, m, _ := d.YMD(); return daysIn(y, m) }

// DaysBetween is b − a in days.
func DaysBetween(a, b Date) int { return int(b - a) }

func StartOfMonth(d Date) Date { y, m, _ := d.YMD(); return New(y, m, 1) }
func EndOfMonth(d Date) Date   { y, m, _ := d.YMD(); return New(y, m, daysIn(y, m)) }
func StartOfYear(d Date) Date  { return New(d.Year(), time.January, 1) }
func EndOfYear(d Date) Date    { return New(d.Year(), time.December, 31) }

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("a date must be a string like 2026-11-30")
	}
	p, err := Parse(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}

func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func (d *Date) UnmarshalText(b []byte) error {
	p, err := Parse(string(b))
	if err != nil {
		return err
	}
	*d = p
	return nil
}

// Value stores the date as TEXT YYYY-MM-DD, which sorts like the date.
func (d Date) Value() (driver.Value, error) { return d.String(), nil }

func (d *Date) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("civil.Date: cannot scan %T", src)
	}
	p, err := Parse(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}
