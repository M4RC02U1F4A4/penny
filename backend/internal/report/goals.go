package report

import (
	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// Goal kinds (issue #237).
const (
	GoalAccounts = "accounts"
	GoalPot      = "pot"
)

// Goal states.
const (
	GoalReached = "reached"
	GoalOnTrack = "on_track"
	GoalBehind  = "behind"
	GoalOpen    = "open"
)

// GoalMove is money put in (positive) or taken out of a pot on a day.
type GoalMove struct {
	Date   civil.Date
	Amount int64
}

// GoalDef is what the figures need of a goal. Accounts and Since are for
// kind accounts, Account and Moves for a pot. Archived goals are given too:
// an archived pot holds nothing aside from the day it was archived.
type GoalDef struct {
	ID         string
	Kind       string
	Target     int64
	Due        *civil.Date
	Accounts   []string
	Since      *civil.Date
	Account    string
	Moves      []GoalMove
	ArchivedOn *civil.Date
	CreatedOn  civil.Date
}

// GoalFigures is how a goal is doing today. Needed and ExpectedBP are set
// only with a due date and saved below the target.
type GoalFigures struct {
	Saved      int64  `json:"saved"`
	Missing    int64  `json:"missing"`
	Pace       int64  `json:"pace"`
	Needed     *int64 `json:"needed"`
	ExpectedBP *int   `json:"expected_bp"`
	Status     string `json:"status"`
}

// holds reports whether a pot keeps money aside on a day: it is not
// archived by then.
func (g GoalDef) holds(day civil.Date) bool {
	return g.ArchivedOn == nil || *g.ArchivedOn > day
}

// potSaved is the moves of a pot up to a day.
func (g GoalDef) potSaved(day civil.Date) int64 {
	var sum int64
	for _, m := range g.Moves {
		if m.Date <= day {
			sum += m.Amount
		}
	}
	return sum
}

// SetAside is, for every account, what its pots hold on a day.
func SetAside(goals []GoalDef, day civil.Date) map[string]int64 {
	out := map[string]int64{}
	for _, g := range goals {
		if g.Kind == GoalPot && g.holds(day) {
			out[g.Account] += g.potSaved(day)
		}
	}
	return out
}

// goalBook answers an account's free part on any day. What the pots hold
// is worked out once per day asked (today, three months ago, each since),
// not once per account and goal.
type goalBook struct {
	hs      map[string]accountHistory
	goals   []GoalDef
	asideOn map[civil.Date]map[string]int64
}

func newGoalBook(d Data, goals []GoalDef) goalBook {
	b := goalBook{hs: map[string]accountHistory{}, goals: goals, asideOn: map[civil.Date]map[string]int64{}}
	for _, h := range histories(d) {
		b.hs[h.acc.ID] = h
	}
	return b
}

// free is an account's value on a day minus what its pots hold then.
func (b goalBook) free(account string, day civil.Date) int64 {
	h, ok := b.hs[account]
	if !ok {
		return 0
	}
	aside, ok := b.asideOn[day]
	if !ok {
		aside = SetAside(b.goals, day)
		b.asideOn[day] = aside
	}
	v, _ := h.value(day)
	return v - aside[account]
}

// saved is what a goal has on a day.
func (b goalBook) saved(g GoalDef, day civil.Date) int64 {
	if g.Kind == GoalPot {
		return g.potSaved(day)
	}
	var sum int64
	for _, a := range g.Accounts {
		sum += b.free(a, day)
		if g.Since != nil {
			sum -= b.free(a, g.Since.AddDays(-1))
		}
	}
	return sum
}

// start is where a goal's time runs from: since, the first move of a pot,
// or the day it was created.
func (g GoalDef) start() civil.Date {
	if g.Since != nil {
		return *g.Since
	}
	if g.Kind == GoalPot {
		first := g.CreatedOn
		for _, m := range g.Moves {
			first = min(first, m.Date)
		}
		return first
	}
	return g.CreatedOn
}

// monthsLeft counts the months from today's to due's, at least 1.
func monthsLeft(today, due civil.Date) int64 {
	ty, tm, _ := today.YMD()
	dy, dm, _ := due.YMD()
	return max(1, int64((dy-ty)*12+int(dm)-int(tm)))
}

// Goals computes the figures of each goal on today; goals is every goal of
// the user, archived ones included, so that pots hold their money aside
// for the goals that follow the same accounts.
func Goals(d Data, goals []GoalDef, today civil.Date) []GoalFigures {
	b := newGoalBook(d, goals)
	out := make([]GoalFigures, len(goals))
	_, _, day := today.YMD()
	before := today.AddMonths(-3, day)
	for i, g := range goals {
		f := GoalFigures{Saved: b.saved(g, today)}
		f.Missing = max(0, g.Target-f.Saved)
		// What came before since is not the goal's (issue #251): its accounts
		// start from nothing that day.
		from := before
		if g.Since != nil {
			from = max(from, g.Since.AddDays(-1))
		}
		f.Pace = divRound(f.Saved-b.saved(g, from), 3)
		switch {
		case f.Saved >= g.Target:
			f.Status = GoalReached
		case g.Due == nil:
			f.Status = GoalOpen
		default:
			months := monthsLeft(today, *g.Due)
			need := (f.Missing + months - 1) / months // rounded up: enough to arrive
			f.Needed = &need
			f.ExpectedBP = expectedBP(g.start(), *g.Due, today)
			f.Status = GoalBehind
			if f.Pace >= need {
				f.Status = GoalOnTrack
			}
		}
		out[i] = f
	}
	return out
}

// expectedBP is the share of the time from start to due gone by today.
func expectedBP(start, due, today civil.Date) *int {
	total := int64(civil.DaysBetween(start, due))
	if total <= 0 {
		v := 10000
		return &v
	}
	gone := min(max(int64(civil.DaysBetween(start, today)), 0), total)
	v := int(gone * 10000 / total)
	return &v
}

// Free is, for each account, its value today minus what its pots hold.
func Free(d Data, goals []GoalDef, today civil.Date) map[string]int64 {
	b := newGoalBook(d, goals)
	out := map[string]int64{}
	for id := range b.hs {
		out[id] = b.free(id, today)
	}
	return out
}
