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
