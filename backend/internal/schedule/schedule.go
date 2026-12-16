// Package schedule computes the due dates of a recurring series. It is
// pure: no database, no clock.
//
// A due date has two days (issue #231). The nominal date is anchor + k ×
// every N units; it identifies the occurrence, and Start and End bound it:
// a series that ends on a Saturday keeps its last due date. The shifted date
// is the day the movement is posted: with WeekendShift a nominal Saturday or
// Sunday moves to the Friday before or the Monday after, so it may fall up
// to two days outside [Start, End], in another month or another year. The
// next nominal date is computed from the anchor again: one shift never
// drags the following ones. Only weekends move, never holidays.
//
// Daily series ignore the shift: Saturday, Sunday and Monday would land on
// the same day. For weeks, months and years nominal dates are at least seven
// days apart and a shift is at most two, the same for every date of a weekly
// series, so shifted dates stay ordered and distinct in either direction.
package schedule

import (
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// Kinds of a series: it posts a transaction or a transfer.
const (
	SeriesTransaction = "transaction"
	SeriesTransfer    = "transfer"
)

// States of a stored occurrence of a series.
const (
	OccurrencePending = "pending"
	OccurrencePosted  = "posted"
	OccurrenceSkipped = "skipped"
)

// Units of a schedule.
const (
	Day   = "day"
	Week  = "week"
	Month = "month"
	Year  = "year"
)

// ValidUnit reports whether u is a unit.
func ValidUnit(u string) bool { return u == Day || u == Week || u == Month || u == Year }

// What happens to a due date that falls on a Saturday or a Sunday.
const (
	ShiftNone           = "none"
	ShiftPreviousFriday = "previous_friday"
	ShiftNextMonday     = "next_monday"
)

// ValidWeekendShift reports whether v is a weekend shift.
func ValidWeekendShift(v string) bool {
	return v == ShiftNone || v == ShiftPreviousFriday || v == ShiftNextMonday
}

// maxShift is how many days a shift moves a date at most.
const maxShift = 2

// Schedule is "every EveryN units from Anchor", limited to [Start, End], each
// date moved off the weekend as WeekendShift says (empty is ShiftNone).
type Schedule struct {
	EveryN       int
	Unit         string
	Anchor       civil.Date
	Start        civil.Date
	End          *civil.Date
	WeekendShift string
}

// Due is a due date: the nominal one, which identifies it, and the shifted
// one, the day it is posted.
type Due struct {
	Nominal civil.Date
	Date    civil.Date
}

// Shifted is the day a nominal due date is posted.
func (s Schedule) Shifted(nominal civil.Date) civil.Date {
	if s.Unit == Day {
		return nominal
	}
	back := map[time.Weekday]int{time.Saturday: -1, time.Sunday: -2}
	forward := map[time.Weekday]int{time.Saturday: 2, time.Sunday: 1}
	switch s.WeekendShift {
	case ShiftPreviousFriday:
		return nominal.AddDays(back[nominal.Weekday()])
	case ShiftNextMonday:
		return nominal.AddDays(forward[nominal.Weekday()])
	}
	return nominal
}

// nth is the k-th date from the anchor (k ≥ 0). Months and years keep the
// anchor's day, clamped to the length of the month.
func (s Schedule) nth(k int) civil.Date {
	switch s.Unit {
	case Day:
		return s.Anchor.AddDays(k * s.EveryN)
	case Week:
		return s.Anchor.AddDays(7 * k * s.EveryN)
	case Year:
		_, _, day := s.Anchor.YMD()
		return s.Anchor.AddMonths(12*k*s.EveryN, day)
	default:
		_, _, day := s.Anchor.YMD()
		return s.Anchor.AddMonths(k*s.EveryN, day)
	}
}

// firstK is a k whose date is not after from (0 when from is before the
// anchor), so the walk need not start at the anchor.
func (s Schedule) firstK(from civil.Date) int {
	if from <= s.Anchor || s.EveryN < 1 {
		return 0
	}
	days := civil.DaysBetween(s.Anchor, from)
	var k int
	switch s.Unit {
	case Day:
		k = days / s.EveryN
	case Week:
		k = days / (7 * s.EveryN)
	case Year:
		k = days/(366*s.EveryN) - 1
	default:
		k = days/(31*s.EveryN) - 1
	}
	return max(k, 0)
}

// Dues returns the due dates whose shifted date is within [from, to] and
// whose nominal date is within the schedule's own bounds, in order.
func Dues(s Schedule, from, to civil.Date) []Due {
	if s.EveryN < 1 {
		return nil
	}
	lo, hi := max(from.AddDays(-maxShift), s.Start), to.AddDays(maxShift)
	if s.End != nil {
		hi = min(hi, *s.End)
	}
	var out []Due
	for k := s.firstK(lo); ; k++ {
		n := s.nth(k)
		if n > hi {
			return out
		}
		if d := s.Shifted(n); n >= lo && d >= from && d <= to {
			out = append(out, Due{Nominal: n, Date: d})
		}
	}
}

// DueDates returns the days within [from, to] the schedule posts on (the
// shifted dates), in order.
func DueDates(s Schedule, from, to civil.Date) []civil.Date {
	var out []civil.Date
	for _, d := range Dues(s, from, to) {
		out = append(out, d.Date)
	}
	return out
}

// NextDue is the first due date posted after the given day, nil when the
// schedule has ended.
func NextDue(s Schedule, after civil.Date) *Due {
	if s.EveryN < 1 {
		return nil
	}
	lo := max(after.AddDays(1-maxShift), s.Start)
	for k := s.firstK(lo); ; k++ {
		n := s.nth(k)
		if s.End != nil && n > *s.End {
			return nil
		}
		if d := s.Shifted(n); n >= lo && d > after {
			return &Due{Nominal: n, Date: d}
		}
	}
}

// Next is the first day after the given one the schedule posts on, nil when
// the schedule has ended.
func Next(s Schedule, after civil.Date) *civil.Date {
	if d := NextDue(s, after); d != nil {
		return &d.Date
	}
	return nil
}

// IsDue reports whether d is one of the schedule's nominal due dates, the
// identity of an occurrence.
func IsDue(s Schedule, d civil.Date) bool {
	if s.EveryN < 1 || d < s.Start || (s.End != nil && d > *s.End) {
		return false
	}
	for k := s.firstK(d); ; k++ {
		switch n := s.nth(k); {
		case n == d:
			return true
		case n > d:
			return false
		}
	}
}
