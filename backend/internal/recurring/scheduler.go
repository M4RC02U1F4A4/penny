// Package recurring runs the recurring series: once at startup and then
// every day at the configured time, in the installation's time zone.
package recurring

import (
	"context"
	"log/slog"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

// Runner posts what is due.
type Runner struct {
	Store *store.Store
	Loc   *time.Location
	At    config.Clock
	Now   func() time.Time
	Log   *slog.Logger
	// After, when set, runs after each pass: the push notifications of
	// what is due (issue #156).
	After func(context.Context)
}

// RunOnce posts every due date up to today in the runner's zone.
func (r *Runner) RunOnce(ctx context.Context) (posted, pending int) {
	today := civil.Today(r.Loc, r.Now())
	posted, pending, errs := r.Store.RunDue(ctx, today)
	for _, err := range errs {
		r.Log.Error("recurring series not posted", "error", err.Error())
	}
	r.Log.Info("recurring run", "today", today.String(), "posted", posted, "pending", pending)
	if r.After != nil {
		r.After(ctx)
	}
	return posted, pending
}

// NextRun is the first moment at the daily time strictly after now.
func NextRun(now time.Time, loc *time.Location, at config.Clock) time.Time {
	local := now.In(loc)
	next := time.Date(local.Year(), local.Month(), local.Day(), at.Hour, at.Minute, 0, 0, loc)
	if !next.After(local) {
		next = time.Date(local.Year(), local.Month(), local.Day()+1, at.Hour, at.Minute, 0, 0, loc)
	}
	return next
}

// Start runs once now, then daily, until ctx ends.
func (r *Runner) Start(ctx context.Context) {
	r.RunOnce(ctx)
	for {
		wait := time.Until(NextRun(r.Now(), r.Loc, r.At))
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			r.RunOnce(ctx)
		}
	}
}
