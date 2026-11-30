package recurring

import (
	"testing"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
)

func TestNextRun(t *testing.T) {
	rome, _ := time.LoadLocation("Europe/Rome")
	at := config.Clock{Hour: 6}
	cases := map[string]string{
		"2026-11-30T04:00:00Z": "2026-11-30T06:00:00+01:00", // 05:00 in Rome: today
		"2026-11-30T05:00:00Z": "2026-12-01T06:00:00+01:00", // exactly 06:00: tomorrow
		"2026-11-30T23:30:00Z": "2026-12-01T06:00:00+01:00", // already the 1st in Rome
		"2026-03-28T06:00:00Z": "2026-03-29T06:00:00+02:00", // across the change to summer time
	}
	for now, want := range cases {
		n, _ := time.Parse(time.RFC3339, now)
		if got := NextRun(n, rome, at).Format(time.RFC3339); got != want {
			t.Errorf("%s: %s, want %s", now, got, want)
		}
	}
}
