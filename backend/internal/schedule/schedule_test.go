package schedule

import (
	"reflect"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

var d = civil.MustParse

func dates(ds []civil.Date) []string {
	out := make([]string, len(ds))
	for i, x := range ds {
		out[i] = x.String()
	}
	return out
}

func TestMonthlyKeepsAnchorDay(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Month, Anchor: d("2026-01-31"), Start: d("2026-01-31")}
	got := dates(DueDates(s, d("2026-02-01"), d("2026-05-31")))
	want := []string{"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestEveryTwoWeeks(t *testing.T) {
	s := Schedule{EveryN: 2, Unit: Week, Anchor: d("2026-11-02"), Start: d("2026-11-02")}
	got := dates(DueDates(s, d("2026-11-10"), d("2026-12-31")))
	want := []string{"2026-11-16", "2026-11-30", "2026-12-14", "2026-12-28"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestEveryThreeDays(t *testing.T) {
	s := Schedule{EveryN: 3, Unit: Day, Anchor: d("2026-11-01"), Start: d("2026-11-01")}
	if got := dates(DueDates(s, d("2026-11-01"), d("2026-11-10"))); !reflect.DeepEqual(got, []string{"2026-11-01", "2026-11-04", "2026-11-07", "2026-11-10"}) {
		t.Fatalf("%v", got)
	}
}

func TestYearlyLeapDay(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Year, Anchor: d("2028-02-29"), Start: d("2028-02-29")}
	got := dates(DueDates(s, d("2028-01-01"), d("2032-12-31")))
	want := []string{"2028-02-29", "2029-02-28", "2030-02-28", "2031-02-28", "2032-02-29"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestStartAndEnd(t *testing.T) {
	end := d("2026-06-15")
	s := Schedule{EveryN: 1, Unit: Month, Anchor: d("2026-01-15"), Start: d("2026-03-01"), End: &end}
	got := dates(DueDates(s, d("2026-01-01"), d("2026-12-31")))
	want := []string{"2026-03-15", "2026-04-15", "2026-05-15", "2026-06-15"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestNext(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Month, Anchor: d("2026-01-27"), Start: d("2026-01-27")}
	if n := Next(s, d("2026-11-27")); n == nil || n.String() != "2026-12-27" {
		t.Fatalf("%v", n)
	}
	if n := Next(s, d("2026-11-26")); n == nil || n.String() != "2026-11-27" {
		t.Fatalf("%v", n)
	}
	end := d("2026-11-30")
	s.End = &end
	if n := Next(s, d("2026-11-27")); n != nil {
		t.Fatalf("after the end: %v", n)
	}
}

func TestIsDue(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Month, Anchor: d("2026-01-31"), Start: d("2026-01-31")}
	if !IsDue(s, d("2026-02-28")) || IsDue(s, d("2026-02-27")) {
		t.Fatal("IsDue")
	}
}

func monthly(anchor string, shift string) Schedule {
	return Schedule{EveryN: 1, Unit: Month, Anchor: d(anchor), Start: d(anchor), WeekendShift: shift}
}

// The example of issue #231: the 2nd of January 2027 is a Saturday, the 2nd
// of February a Tuesday.
func TestWeekendShiftThreeValues(t *testing.T) {
	for _, c := range []struct {
		shift string
		want  []string
	}{
		{ShiftNone, []string{"2027-01-02", "2027-02-02"}},
		{ShiftNextMonday, []string{"2027-01-04", "2027-02-02"}},
		{ShiftPreviousFriday, []string{"2027-01-01", "2027-02-02"}},
	} {
		s := monthly("2027-01-02", c.shift)
		if got := dates(DueDates(s, d("2026-12-01"), d("2027-02-28"))); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v", c.shift, got)
		}
	}
}

// The nominal day of the month stays: one shifted month does not drag the
// next ones, and a Sunday moves as a Saturday does.
func TestWeekendShiftKeepsNominalDay(t *testing.T) {
	s := monthly("2027-01-02", ShiftNextMonday)
	got := dates(DueDates(s, d("2027-01-01"), d("2027-06-30")))
	// 2 May 2027 is a Sunday.
	want := []string{"2027-01-04", "2027-02-02", "2027-03-02", "2027-04-02", "2027-05-03", "2027-06-02"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

// A shift may cross a month: the 31st of July 2027 (Saturday) goes to
// August, the 1st of August (Sunday) to July. The window is on the shifted
// dates, where the movements exist.
func TestWeekendShiftCrossesMonth(t *testing.T) {
	july := func(s Schedule) []string { return dates(DueDates(s, d("2027-07-01"), d("2027-07-31"))) }
	august := func(s Schedule) []string { return dates(DueDates(s, d("2027-08-01"), d("2027-08-31"))) }
	end31 := monthly("2027-05-31", ShiftNextMonday)
	if got := july(end31); len(got) != 0 {
		t.Fatalf("31 July moved to August, still in July: %v", got)
	}
	if got := august(end31); !reflect.DeepEqual(got, []string{"2027-08-02", "2027-08-31"}) {
		t.Fatalf("August: %v", got)
	}
	first := monthly("2027-06-01", ShiftPreviousFriday)
	if got := july(first); !reflect.DeepEqual(got, []string{"2027-07-01", "2027-07-30"}) {
		t.Fatalf("July: %v", got)
	}
	if got := august(first); len(got) != 0 {
		t.Fatalf("1 August moved to July, still in August: %v", got)
	}
}

// 1 January 2028 is a Saturday: with previous_friday it is posted in 2027.
func TestWeekendShiftCrossesYear(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Year, Anchor: d("2026-01-01"), Start: d("2026-01-01"), WeekendShift: ShiftPreviousFriday}
	if got := dates(DueDates(s, d("2027-01-01"), d("2027-12-31"))); !reflect.DeepEqual(got, []string{"2027-01-01", "2027-12-31"}) {
		t.Fatalf("2027: %v", got)
	}
	if got := dates(DueDates(s, d("2028-01-01"), d("2028-12-31"))); len(got) != 0 {
		t.Fatalf("2028: %v", got)
	}
	if n := Next(s, d("2027-01-01")); n == nil || n.String() != "2027-12-31" {
		t.Fatalf("Next: %v", n)
	}
}

// February: 28 February 2027 is a Sunday; a series on the 31st clamps to it
// first, then shifts. 31 January 2027 is a Sunday too: with next_monday
// January's due date is posted on 1 February, February's on 1 March.
func TestWeekendShiftFebruary(t *testing.T) {
	got := dates(DueDates(monthly("2027-01-31", ShiftPreviousFriday), d("2027-02-01"), d("2027-03-31")))
	if !reflect.DeepEqual(got, []string{"2027-02-26", "2027-03-31"}) {
		t.Fatalf("friday: %v", got)
	}
	got = dates(DueDates(monthly("2027-01-31", ShiftNextMonday), d("2027-02-01"), d("2027-03-31")))
	if !reflect.DeepEqual(got, []string{"2027-02-01", "2027-03-01", "2027-03-31"}) {
		t.Fatalf("monday: %v", got)
	}
}

// Start and End bound the nominal dates: a series ending on a Saturday keeps
// its last due date, posted after the end; one starting on a Sunday has its
// first before the start.
func TestWeekendShiftBoundsAreNominal(t *testing.T) {
	end := d("2027-07-31")
	s := Schedule{EveryN: 1, Unit: Month, Anchor: d("2027-05-31"), Start: d("2027-05-31"), End: &end, WeekendShift: ShiftNextMonday}
	if got := dates(DueDates(s, d("2027-01-01"), d("2027-12-31"))); !reflect.DeepEqual(got, []string{"2027-05-31", "2027-06-30", "2027-08-02"}) {
		t.Fatalf("end: %v", got)
	}
	if n := Next(s, d("2027-07-31")); n == nil || n.String() != "2027-08-02" {
		t.Fatalf("Next after the end's Saturday: %v", n)
	}
	if n := Next(s, d("2027-08-02")); n != nil {
		t.Fatalf("after the last: %v", n)
	}
	s = Schedule{EveryN: 1, Unit: Month, Anchor: d("2027-08-01"), Start: d("2027-08-01"), WeekendShift: ShiftPreviousFriday}
	if got := dates(DueDates(s, d("2027-07-01"), d("2027-08-31"))); !reflect.DeepEqual(got, []string{"2027-07-30"}) {
		t.Fatalf("start: %v", got)
	}
}

// Dues pairs each shifted date with its nominal one, the identity of an
// occurrence; IsDue checks the nominal dates.
func TestDuesAndIsDue(t *testing.T) {
	s := monthly("2027-01-02", ShiftNextMonday)
	got := Dues(s, d("2027-01-01"), d("2027-02-28"))
	want := []Due{{Nominal: d("2027-01-02"), Date: d("2027-01-04")}, {Nominal: d("2027-02-02"), Date: d("2027-02-02")}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if !IsDue(s, d("2027-01-02")) || IsDue(s, d("2027-01-04")) {
		t.Fatal("IsDue is on nominal dates")
	}
	if s.Shifted(d("2027-01-02")) != d("2027-01-04") {
		t.Fatal("Shifted")
	}
}

// Weekly series move by the same offset every time, backwards too: the
// dates stay ordered and distinct; Next walks them one by one.
func TestWeekendShiftWeeklyOrdered(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Week, Anchor: d("2027-01-03"), Start: d("2027-01-03"), WeekendShift: ShiftPreviousFriday}
	got := dates(DueDates(s, d("2027-01-01"), d("2027-01-31")))
	want := []string{"2027-01-01", "2027-01-08", "2027-01-15", "2027-01-22", "2027-01-29"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	var walked []string
	for after := d("2026-12-31"); ; {
		n := Next(s, after)
		if n == nil || *n > d("2027-01-31") {
			break
		}
		walked = append(walked, n.String())
		after = *n
	}
	if !reflect.DeepEqual(walked, want) {
		t.Fatalf("Next: %v", walked)
	}
}

// A daily series ignores the shift: Saturday, Sunday and Monday would
// collide (the API refuses the combination).
func TestWeekendShiftIgnoredForDays(t *testing.T) {
	s := Schedule{EveryN: 1, Unit: Day, Anchor: d("2027-01-01"), Start: d("2027-01-01"), WeekendShift: ShiftNextMonday}
	if got := dates(DueDates(s, d("2027-01-01"), d("2027-01-04"))); !reflect.DeepEqual(got, []string{"2027-01-01", "2027-01-02", "2027-01-03", "2027-01-04"}) {
		t.Fatalf("%v", got)
	}
}

func TestValidWeekendShift(t *testing.T) {
	for _, v := range []string{ShiftNone, ShiftPreviousFriday, ShiftNextMonday} {
		if !ValidWeekendShift(v) {
			t.Errorf("%q", v)
		}
	}
	if ValidWeekendShift("") || ValidWeekendShift("friday") {
		t.Error("accepts an unknown value")
	}
}
