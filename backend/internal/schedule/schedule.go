// Package schedule computes the due dates of a recurring series. It is
// pure: no database, no clock.
package schedule

import "github.com/M4RC02U1F4A4/penny/backend/internal/civil"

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

// Schedule is "every EveryN units from Anchor", limited to [Start, End].
type Schedule struct {
	EveryN int
	Unit   string
	Anchor civil.Date
	Start  civil.Date
	End    *civil.Date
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

// DueDates returns the due dates within [from, to] and within the
// schedule's own bounds, in order.
func DueDates(s Schedule, from, to civil.Date) []civil.Date {
	if s.EveryN < 1 {
		return nil
	}
	from = max(from, s.Start)
	if s.End != nil {
		to = min(to, *s.End)
	}
	var out []civil.Date
	for k := s.firstK(from); ; k++ {
		d := s.nth(k)
		if d > to {
			return out
		}
		if d >= from {
			out = append(out, d)
		}
	}
}

// Next is the first due date after the given day, nil when the schedule has
// ended.
func Next(s Schedule, after civil.Date) *civil.Date {
	if s.EveryN < 1 {
		return nil
	}
	from := max(after.AddDays(1), s.Start)
	for k := s.firstK(from); ; k++ {
		d := s.nth(k)
		if s.End != nil && d > *s.End {
			return nil
		}
		if d >= from {
			return &d
		}
	}
}

// IsDue reports whether d is one of the schedule's due dates.
func IsDue(s Schedule, d civil.Date) bool {
	ds := DueDates(s, d, d)
	return len(ds) == 1
}
