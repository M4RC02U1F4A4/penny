package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/schedule"
)

// Budget is a spending limit on a category (issue #135). Its figures are
// computed by report.Budgets; this is only the definition.
type Budget struct {
	ID         string                `json:"id"`
	CategoryID string                `json:"category_id"`
	Period     string                `json:"period"`
	Start      civil.Date            `json:"start"`
	End        *civil.Date           `json:"end"`
	Carry      bool                  `json:"carry"`
	Amounts    []report.BudgetAmount `json:"amounts"`
	Archived   bool                  `json:"archived"`
	ArchivedOn *civil.Date           `json:"archived_on"`
	CreatedAt  string                `json:"created_at"`
	UpdatedAt  string                `json:"updated_at"`
}

// BudgetInput is a whole budget. Category, period and dates are fixed once
// created; Archived sets or clears ArchivedOn.
type BudgetInput struct {
	CategoryID string
	Period     string
	Start      civil.Date
	End        *civil.Date
	Carry      bool
	Amounts    []report.BudgetAmount
	Archived   bool
}

// Def is what report.Budgets needs of the budget.
func (b Budget) Def() report.BudgetDef {
	return report.BudgetDef{ID: b.ID, CategoryID: b.CategoryID, Period: b.Period, Start: b.Start, End: b.End,
		Carry: b.Carry, Amounts: b.Amounts, ArchivedOn: b.ArchivedOn}
}

// live says whether the budget holds its category: not archived, and not a
// custom one that has ended.
func (b Budget) live(today civil.Date) bool {
	return b.ArchivedOn == nil && (b.Period != report.BudgetCustom || b.End == nil || *b.End >= today)
}

const budgetColumns = `id, category_id, period, start, end_date, carry, archived_on, created_at, updated_at`

func scanBudget(row interface{ Scan(...any) error }) (Budget, error) {
	var b Budget
	var end, archived sql.NullString
	var carry int
	err := row.Scan(&b.ID, &b.CategoryID, &b.Period, &b.Start, &end, &carry, &archived, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Budget{}, ErrNotFound
	}
	if err != nil {
		return Budget{}, err
	}
	b.Carry = carry == 1
	if b.End, err = datePtr(end); err != nil {
		return Budget{}, err
	}
	if b.ArchivedOn, err = datePtr(archived); err != nil {
		return Budget{}, err
	}
	b.Archived = b.ArchivedOn != nil
	return b, nil
}

func datePtr(n sql.NullString) (*civil.Date, error) {
	if !n.Valid {
		return nil, nil
	}
	d, err := civil.Parse(n.String)
	return &d, err
}

// withAmounts fills the amounts of the budgets, oldest first.
func withAmounts(ctx context.Context, q querier, userID string, bs []Budget) error {
	type row struct {
		budget string
		a      report.BudgetAmount
	}
	rows, err := queryAll(ctx, q, func(r scanner) (row, error) {
		var x row
		var reset int
		err := r.Scan(&x.budget, &x.a.From, &x.a.Amount, &reset)
		x.a.ResetCarry = reset == 1
		return x, err
	}, `SELECT a.budget_id, a.from_date, a.amount, a.reset_carry FROM budget_amounts a JOIN budgets b ON b.id = a.budget_id
		WHERE b.user_id = $1 ORDER BY a.from_date`, userID)
	if err != nil {
		return err
	}
	by := map[string][]report.BudgetAmount{}
	for _, x := range rows {
		by[x.budget] = append(by[x.budget], x.a)
	}
	for i := range bs {
		bs[i].Amounts = by[bs[i].ID]
		if bs[i].Amounts == nil {
			bs[i].Amounts = []report.BudgetAmount{}
		}
	}
	return nil
}

func listBudgets(ctx context.Context, q querier, userID string, archived bool) ([]Budget, error) {
	query := `SELECT ` + budgetColumns + ` FROM budgets WHERE user_id = $1`
	if !archived {
		query += ` AND archived_on IS NULL`
	}
	bs, err := queryAll(ctx, q, scanBudget, query+` ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	return bs, withAmounts(ctx, q, userID, bs)
}

// ListBudgets returns the user's budgets, the archived ones too when asked.
func (s *Store) ListBudgets(ctx context.Context, userID string, archived bool) ([]Budget, error) {
	return listBudgets(ctx, s.db, userID, archived)
}

func getBudget(ctx context.Context, q querier, userID, id string) (Budget, error) {
	b, err := scanBudget(q.QueryRowContext(ctx, `SELECT `+budgetColumns+` FROM budgets WHERE id = $1 AND user_id = $2`, id, userID))
	if err != nil {
		return Budget{}, err
	}
	bs := []Budget{b}
	if err := withAmounts(ctx, q, userID, bs); err != nil {
		return Budget{}, err
	}
	return bs[0], nil
}

// GetBudget returns one budget.
func (s *Store) GetBudget(ctx context.Context, userID, id string) (Budget, error) {
	return getBudget(ctx, s.db, userID, id)
}

// checkBudget enforces the rules of a budget that the API cannot check
// alone: an ordinary category of the user, a start that begins a period,
// an amount history that begins with it, and one live budget per category.
func checkBudget(ctx context.Context, q querier, userID, id string, in BudgetInput, today civil.Date) error {
	c, err := getCategory(ctx, q, userID, in.CategoryID)
	if err != nil {
		return err
	}
	if c.SystemKey != nil {
		return invalid("category_id", "budget_system_category", "a system category cannot have a budget")
	}
	if !report.IsPeriodStart(in.Period, in.Start) {
		return invalid("start", "budget_start_invalid", "a budget starts on the first day of a period")
	}
	if len(in.Amounts) > limits.BudgetAmounts {
		return invalid("amounts", "budget_amounts_invalid", "too many amounts")
	}
	sort.Slice(in.Amounts, func(i, j int) bool { return in.Amounts[i].From < in.Amounts[j].From })
	for i, a := range in.Amounts {
		if (i == 0 && a.From != in.Start) || (i > 0 && a.From == in.Amounts[i-1].From) ||
			!report.IsPeriodStart(in.Period, a.From) || (in.Period == report.BudgetCustom && i > 0) {
			return invalid("amounts", "budget_amounts_invalid", "the amounts start with the budget, one per period start")
		}
	}
	if in.Archived {
		return nil
	}
	others, err := listBudgets(ctx, q, userID, false)
	if err != nil {
		return err
	}
	draft := Budget{Period: in.Period, End: in.End}
	for _, o := range others {
		if o.ID != id && o.CategoryID == in.CategoryID && o.live(today) && draft.live(today) {
			return conflict("budget_exists", "this category has a budget already")
		}
	}
	return nil
}

func writeAmounts(ctx context.Context, tx *sql.Tx, id string, amounts []report.BudgetAmount) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM budget_amounts WHERE budget_id = $1`, id); err != nil {
		return err
	}
	for _, a := range amounts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO budget_amounts (budget_id, from_date, amount, reset_carry) VALUES ($1, $2, $3, $4)`,
			id, a.From, a.Amount, b2i(a.ResetCarry)); err != nil {
			return err
		}
	}
	return nil
}

// CreateBudget adds a budget.
func (s *Store) CreateBudget(ctx context.Context, userID string, in BudgetInput, today civil.Date) (Budget, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "budgets", limits.Budgets); err != nil {
			return err
		}
		if err := checkBudget(ctx, tx, userID, "", in, today); err != nil {
			return err
		}
		var archived *civil.Date
		if in.Archived {
			archived = &today
		}
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, `INSERT INTO budgets (id, user_id, category_id, period, start, end_date, carry, archived_on, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`, id, userID, in.CategoryID, in.Period, in.Start, in.End, b2i(in.Carry), archived, now); err != nil {
			return err
		}
		return writeAmounts(ctx, tx, id, in.Amounts)
	})
	if err != nil {
		return Budget{}, err
	}
	return s.GetBudget(ctx, userID, id)
}

// UpdateBudget replaces a budget with what merge makes of it, read in the
// same write transaction. Category, period and dates cannot change.
func (s *Store) UpdateBudget(ctx context.Context, userID, id string, merge func(cur Budget) (BudgetInput, error), today civil.Date) (Budget, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getBudget(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if in.CategoryID != cur.CategoryID || in.Period != cur.Period || in.Start != cur.Start || !sameDate(in.End, cur.End) {
			return invalid("category_id", "budget_fixed", "category, period and dates of a budget are fixed")
		}
		if err := checkBudget(ctx, tx, userID, id, in, today); err != nil {
			return err
		}
		archived := archivedOn(cur.ArchivedOn, in.Archived, today)
		if _, err := tx.ExecContext(ctx, `UPDATE budgets SET carry = $1, archived_on = $2, updated_at = $3 WHERE id = $4 AND user_id = $5`,
			b2i(in.Carry), archived, s.stamp(), id, userID); err != nil {
			return err
		}
		return writeAmounts(ctx, tx, id, in.Amounts)
	})
	if err != nil {
		return Budget{}, err
	}
	return s.GetBudget(ctx, userID, id)
}

// DeleteBudget deletes a budget and its history.
func (s *Store) DeleteBudget(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM budgets WHERE id = $1 AND user_id = $2`, id, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func sameDate(a, b *civil.Date) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// LoadBudgets reads what report.Budgets needs besides report.Data: every
// budget, archived ones included, and the occurrences of expense series
// on cash accounts that are not transactions yet and will be (upcoming
// ones, and due ones still waiting), within the periods that contain
// today: only those have a pace.
func (s *Store) LoadBudgets(ctx context.Context, userID string, today civil.Date) ([]report.BudgetDef, []report.Due, error) {
	var defs []report.BudgetDef
	due := []report.Due{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		bs, err := listBudgets(ctx, tx, userID, true)
		if err != nil {
			return err
		}
		from, to := today, today
		for _, b := range bs {
			defs = append(defs, b.Def())
			if p, ok := report.BudgetPeriod(b.Def(), civil.StartOfMonth(today)); ok && p.To >= today {
				from, to = min(from, p.From), max(to, p.To)
			}
		}
		srs, err := queryAll(ctx, tx, scanSeries, `SELECT `+seriesColumns+` FROM series WHERE user_id = $1 AND kind = 'transaction'
			AND active = 1 AND category_id IS NOT NULL AND fee_cost_account_id IS NULL
			AND (SELECT kind FROM accounts a WHERE a.id = series.account_id) = 'cash'`, userID)
		if err != nil {
			return err
		}
		for _, sr := range srs {
			// Stored by nominal date, counted on the day it posts (issue
			// #231): the nominal date may lie two days outside the range.
			stored, err := queryAll(ctx, tx, scanOccurrence, `SELECT `+occurrenceColumns+` FROM occurrences
				WHERE user_id = $1 AND series_id = $2 AND due_date >= $3 AND due_date <= $4`, userID, sr.ID, from.AddDays(-2), to.AddDays(2))
			if err != nil {
				return err
			}
			state := map[civil.Date]string{}
			for _, o := range stored {
				state[o.DueDate] = o.State
			}
			for _, d := range schedule.Dues(sr.Schedule(), from, to) {
				st, ok := state[d.Nominal]
				waiting := ok && st == OccurrencePending
				upcoming := !ok && sr.Running() && d.Date >= today && d.Date >= sr.CreatedOn
				if waiting || upcoming {
					due = append(due, report.Due{SeriesID: sr.ID, CategoryID: *sr.CategoryID, Description: sr.Description, Date: d.Date, Amount: sr.Amount})
				}
			}
		}
		return nil
	})
	return defs, due, err
}

// archivedOn is the archive date of an event or budget after an edit that
// wants it archived or not: the date it already has, today when it is
// archived now, nil when it is not.
func archivedOn(cur *civil.Date, archived bool, today civil.Date) *civil.Date {
	switch {
	case archived && cur == nil:
		return &today
	case !archived:
		return nil
	}
	return cur
}
