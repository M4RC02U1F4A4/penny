package report

import (
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// goalBookData: a savings account with 8.400 € and a deposit account.
func goalBookData() *book {
	b := newBook()
	b.Accounts = append(b.Accounts,
		Account{ID: "risparmio", Kind: ledger.Cash, OpeningDate: d("2026-01-01")},
		Account{ID: "deposito", Kind: ledger.Cash, OpeningDate: d("2026-01-01")})
	b.tx("risparmio", "2026-01-10", 600000, "stipendio")
	b.tx("risparmio", "2026-09-10", 140000, "stipendio")
	b.tx("risparmio", "2026-10-10", 50000, "stipendio")
	b.tx("risparmio", "2026-11-10", 50000, "stipendio")
	b.tx("deposito", "2026-03-01", 300000, "stipendio")
	return b
}

func TestGoalsPotsAndAccounts(t *testing.T) {
	b := goalBookData()
	today := d("2026-12-17")
	due := d("2027-08-31")
	archived := d("2026-12-01")
	goals := []GoalDef{
		{ID: "vacanza", Kind: GoalPot, Account: "risparmio", Target: 400000, Due: &due, CreatedOn: d("2026-10-01"),
			Moves: []GoalMove{{d("2026-10-01"), 40000}, {d("2026-11-01"), 40000}, {d("2026-12-01"), 40000}}},
		{ID: "emergenze", Kind: GoalPot, Account: "risparmio", Target: 600000, CreatedOn: d("2026-01-10"),
			Moves: []GoalMove{{d("2026-01-10"), 500000}, {d("2026-06-01"), -75000}}},
		// Archived on 1 December: it held 100 € until then, nothing after.
		{ID: "regalo", Kind: GoalPot, Account: "risparmio", Target: 10000, CreatedOn: d("2026-09-01"), ArchivedOn: &archived,
			Moves: []GoalMove{{d("2026-09-01"), 10000}}},
		// Follows the whole savings account: only its free part counts.
		{ID: "tutto", Kind: GoalAccounts, Accounts: []string{"risparmio"}, Target: 100000, CreatedOn: d("2026-01-01")},
		// Follows the deposit from 1 October: what it gained since, nothing.
		{ID: "auto", Kind: GoalAccounts, Accounts: []string{"deposito"}, Since: ptrD("2026-10-01"), Target: 1200000, Due: &due, CreatedOn: d("2026-10-01")},
	}
	f := Goals(b.Data, goals, today)
	vac, emer, tutto, auto := f[0], f[1], f[3], f[4]
	// 1.200 € put in three months: 400 a month; 2.800 missing over 8
	// months (December to August) needs 350.
	if vac.Saved != 120000 || vac.Missing != 280000 || vac.Pace != 40000 || *vac.Needed != 35000 || vac.Status != GoalOnTrack {
		t.Fatalf("vacanza %+v", vac)
	}
	if vac.ExpectedBP == nil || *vac.ExpectedBP <= 0 || *vac.ExpectedBP >= 10000 {
		t.Fatalf("expected %v", vac.ExpectedBP)
	}
	if emer.Saved != 425000 || emer.Status != GoalOpen || emer.Needed != nil {
		t.Fatalf("emergenze %+v", emer)
	}
	// 8.400 € in the account, 1.200 + 4.250 in its pots: 2.950 free.
	if tutto.Saved != 295000 || tutto.Status != GoalReached || tutto.Missing != 0 {
		t.Fatalf("tutto %+v", tutto)
	}
	if auto.Saved != 0 || auto.Status != GoalBehind || *auto.Needed != 150000 {
		t.Fatalf("auto %+v", auto)
	}
	free := Free(b.Data, goals, today)
	if free["risparmio"] != 295000 || free["deposito"] != 300000 {
		t.Fatalf("free %v", free)
	}
	// On 30 November the archived pot still held its 100 €.
	if SetAside(goals, d("2026-11-30"))["risparmio"] != 80000+425000+10000 {
		t.Fatalf("set aside %v", SetAside(goals, d("2026-11-30")))
	}
}

func ptrD(s string) *civil.Date {
	v := d(s)
	return &v
}

// Issue #251: a goal that counts from a day has nothing before it, in its
// pace too.
func TestGoalPaceStartsAtSince(t *testing.T) {
	b := goalBookData() // 500 € on 10 October and on 10 November
	due := d("2027-08-31")
	g := func(since string) GoalFigures {
		return Goals(b.Data, []GoalDef{{ID: "g", Kind: GoalAccounts, Accounts: []string{"risparmio"}, Since: ptrD(since), Target: 400000, Due: &due, CreatedOn: d(since)}}, d("2026-12-17"))[0]
	}
	if f := g("2026-12-01"); f.Saved != 0 || f.Pace != 0 || f.Status != GoalBehind {
		t.Errorf("from December: %+v", f)
	}
	if f := g("2026-11-01"); f.Saved != 50000 || f.Pace != 16667 {
		t.Errorf("from November: %+v", f)
	}
	// Older than three months: the last three count, as before.
	if f := g("2026-01-01"); f.Pace != 33333 {
		t.Errorf("from January: %+v", f)
	}
}
