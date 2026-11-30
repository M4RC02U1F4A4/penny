package civil

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, ok := range []string{"2026-11-30", "2028-02-29", "1970-01-01", "1969-12-31"} {
		d, err := Parse(ok)
		if err != nil || d.String() != ok {
			t.Errorf("Parse(%q) = %v, %v", ok, d, err)
		}
	}
	for _, bad := range []string{"2026-02-30", "2026-2-1", "26-01-01", "2026-11-30T00:00:00Z", "", "2027-02-29"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestAddMonthsClamped(t *testing.T) {
	jan31 := MustParse("2026-01-31")
	cases := []struct {
		from   Date
		n, day int
		want   string
	}{
		{jan31, 1, 31, "2026-02-28"},
		{jan31, 2, 31, "2026-03-31"},
		{MustParse("2026-02-28"), 1, 31, "2026-03-31"},
		{MustParse("2028-01-31"), 1, 31, "2028-02-29"},
		{MustParse("2026-11-15"), 2, 15, "2027-01-15"},
		{MustParse("2026-03-31"), -1, 31, "2026-02-28"},
	}
	for _, c := range cases {
		if got := c.from.AddMonths(c.n, c.day).String(); got != c.want {
			t.Errorf("%s +%d (day %d) = %s, want %s", c.from, c.n, c.day, got, c.want)
		}
	}
}

func TestTodayInLocation(t *testing.T) {
	rome, _ := time.LoadLocation("Europe/Rome")
	now := time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)
	if got := Today(rome, now).String(); got != "2026-12-01" {
		t.Errorf("today in Rome = %s", got)
	}
	if got := Today(time.UTC, now).String(); got != "2026-11-30" {
		t.Errorf("today in UTC = %s", got)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	type wrap struct {
		D Date  `json:"d"`
		P *Date `json:"p"`
	}
	in := wrap{D: MustParse("2026-11-27")}
	b, err := json.Marshal(in)
	if err != nil || string(b) != `{"d":"2026-11-27","p":null}` {
		t.Fatalf("marshal: %s %v", b, err)
	}
	var out wrap
	if err := json.Unmarshal([]byte(`{"d":"2026-12-01","p":"2026-01-02"}`), &out); err != nil {
		t.Fatal(err)
	}
	if out.D.String() != "2026-12-01" || out.P.String() != "2026-01-02" {
		t.Errorf("unmarshal: %+v", out)
	}
	if err := json.Unmarshal([]byte(`{"d":"2026-13-01"}`), &out); err == nil {
		t.Error("bad date accepted")
	}
}

func TestBoundsAndArithmetic(t *testing.T) {
	d := MustParse("2028-02-10")
	if StartOfMonth(d).String() != "2028-02-01" || EndOfMonth(d).String() != "2028-02-29" {
		t.Error("month bounds")
	}
	if StartOfYear(d).String() != "2028-01-01" || EndOfYear(d).String() != "2028-12-31" {
		t.Error("year bounds")
	}
	if DaysBetween(MustParse("2025-07-01"), MustParse("2025-12-31")) != 183 {
		t.Error("days between")
	}
	if d.AddDays(20).String() != "2028-03-01" {
		t.Error("add days")
	}
	if d.Weekday() != time.Thursday {
		t.Errorf("weekday %s", d.Weekday())
	}
}

func TestSQL(t *testing.T) {
	d := MustParse("2026-11-30")
	v, _ := d.Value()
	if v != "2026-11-30" {
		t.Errorf("value %v", v)
	}
	var back Date
	if err := back.Scan("2026-11-30"); err != nil || back != d {
		t.Errorf("scan string: %v %v", back, err)
	}
	if err := back.Scan([]byte("2026-11-29")); err != nil || back.String() != "2026-11-29" {
		t.Errorf("scan bytes: %v %v", back, err)
	}
}
