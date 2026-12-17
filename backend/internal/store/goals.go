package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// Goal is a savings goal (issue #237): it follows the balance of some
// accounts (kind accounts, AccountIDs and Since) or is a pot inside one
// cash account (kind pot, AccountID). Its figures are computed by the API
// from report.Goals.
type Goal struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Target     int64       `json:"target"`
	Due        *civil.Date `json:"due"`
	Icon       string      `json:"icon"`
	Color      string      `json:"color"`
	Kind       string      `json:"kind"`
	AccountIDs []string    `json:"account_ids"`
	Since      *civil.Date `json:"since"`
	AccountID  *string     `json:"account_id"`
	Archived   bool        `json:"archived"`
	ArchivedOn *civil.Date `json:"archived_on"`
	CreatedAt  string      `json:"created_at"`
	UpdatedAt  string      `json:"updated_at"`
}

// GoalInput is a whole goal. Kind is fixed at creation.
type GoalInput struct {
	Name       string
	Target     int64
	Due        *civil.Date
	Icon       string
	Color      string
	Kind       string
	AccountIDs []string
	Since      *civil.Date
	AccountID  *string
	Archived   bool
}

// GoalMove is money put in (positive) or taken out of a pot.
type GoalMove struct {
	ID        string     `json:"id"`
	GoalID    string     `json:"goal_id"`
	Date      civil.Date `json:"date"`
	Amount    int64      `json:"amount"`
	CreatedAt string     `json:"created_at"`
}

const goalColumns = `id, name, target, due, icon, color, kind, account_id, since, archived_on, created_at, updated_at`

func scanGoal(row interface{ Scan(...any) error }) (Goal, error) {
	var g Goal
	var due, account, since, archived sql.NullString
	err := row.Scan(&g.ID, &g.Name, &g.Target, &due, &g.Icon, &g.Color, &g.Kind, &account, &since, &archived, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Goal{}, ErrNotFound
	}
	if err != nil {
		return Goal{}, err
	}
	if g.Due, err = datePtr(due); err != nil {
		return Goal{}, err
	}
	if g.Since, err = datePtr(since); err != nil {
		return Goal{}, err
	}
	if g.ArchivedOn, err = datePtr(archived); err != nil {
		return Goal{}, err
	}
	g.AccountID = strPtr(account)
	g.Archived = g.ArchivedOn != nil
	g.AccountIDs = []string{}
	return g, nil
}

// withGoalAccounts fills AccountIDs of goals of kind accounts.
func withGoalAccounts(ctx context.Context, q querier, userID string, gs []Goal) error {
	type link struct{ goal, account string }
	links, err := queryAll(ctx, q, func(r scanner) (link, error) {
		var l link
		err := r.Scan(&l.goal, &l.account)
		return l, err
	}, `SELECT goal_id, account_id FROM goal_accounts WHERE user_id = $1 ORDER BY account_id`, userID)
	if err != nil {
		return err
	}
	by := map[string][]string{}
	for _, l := range links {
		by[l.goal] = append(by[l.goal], l.account)
	}
	for i := range gs {
		if a := by[gs[i].ID]; a != nil {
			gs[i].AccountIDs = a
		}
	}
	return nil
}

func listGoals(ctx context.Context, q querier, userID string) ([]Goal, error) {
	gs, err := queryAll(ctx, q, scanGoal, `SELECT `+goalColumns+` FROM goals WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	return gs, withGoalAccounts(ctx, q, userID, gs)
}

// ListGoals returns every goal of the user, archived ones included, oldest
// first: the figures of each need all of them.
func (s *Store) ListGoals(ctx context.Context, userID string) ([]Goal, error) {
	return listGoals(ctx, s.db, userID)
}

func getGoalRow(ctx context.Context, q querier, userID, id string) (Goal, error) {
	g, err := scanGoal(q.QueryRowContext(ctx, `SELECT `+goalColumns+` FROM goals WHERE id = $1 AND user_id = $2`, id, userID))
	if err != nil {
		return Goal{}, err
	}
	gs := []Goal{g}
	return gs[0], withGoalAccounts(ctx, q, userID, gs)
}

// GetGoal returns one goal.
func (s *Store) GetGoal(ctx context.Context, userID, id string) (Goal, error) {
	return getGoalRow(ctx, s.db, userID, id)
}

// checkGoal: the accounts are the user's; a pot lives in a cash account;
// an account followed by another goal of kind accounts, not archived, is
// refused.
func checkGoal(ctx context.Context, q querier, userID, self string, in GoalInput) error {
	if in.Kind == report.GoalPot {
		a, err := getAccount(ctx, q, userID, *in.AccountID)
		if err != nil {
			return err
		}
		if a.Kind != ledger.Cash {
			return invalid("account_id", "pot_not_cash", "a pot lives in a cash account")
		}
		return nil
	}
	for _, id := range in.AccountIDs {
		if _, err := getAccount(ctx, q, userID, id); err != nil {
			return err
		}
		if in.Archived {
			continue
		}
		var n int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM goal_accounts ga JOIN goals g ON g.id = ga.goal_id
			WHERE ga.user_id = $1 AND ga.account_id = $2 AND ga.goal_id <> $3 AND g.archived_on IS NULL`, userID, id, self).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return conflict("account_taken", "another goal already follows this account")
		}
	}
	return nil
}

func setGoalAccounts(ctx context.Context, tx *sql.Tx, userID, id string, accounts []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM goal_accounts WHERE goal_id = $1 AND user_id = $2`, id, userID); err != nil {
		return err
	}
	for _, a := range accounts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_accounts (goal_id, account_id, user_id) VALUES ($1, $2, $3)`, id, a, userID); err != nil {
			return err
		}
	}
	return nil
}

// CreateGoal adds a goal.
func (s *Store) CreateGoal(ctx context.Context, userID string, in GoalInput, today civil.Date) (Goal, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "goals", limits.Goals); err != nil {
			return err
		}
		if err := checkGoal(ctx, tx, userID, id, in); err != nil {
			return err
		}
		var archived *civil.Date
		if in.Archived {
			archived = &today
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO goals (id, user_id, name, target, due, icon, color, kind, account_id, since, archived_on, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`,
			id, userID, in.Name, in.Target, in.Due, in.Icon, in.Color, in.Kind, in.AccountID, in.Since, archived, s.stamp()); err != nil {
			return err
		}
		return setGoalAccounts(ctx, tx, userID, id, in.AccountIDs)
	})
	if err != nil {
		return Goal{}, err
	}
	return s.GetGoal(ctx, userID, id)
}

// UpdateGoal replaces a goal with what merge makes of it; its kind and a
// pot's account stay.
func (s *Store) UpdateGoal(ctx context.Context, userID, id string, merge func(cur Goal) (GoalInput, error), today civil.Date) (Goal, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getGoalRow(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if err := checkGoal(ctx, tx, userID, id, in); err != nil {
			return err
		}
		archived := archivedOn(cur.ArchivedOn, in.Archived, today)
		if _, err := tx.ExecContext(ctx, `UPDATE goals SET name = $1, target = $2, due = $3, icon = $4, color = $5, since = $6, archived_on = $7,
			updated_at = $8 WHERE id = $9 AND user_id = $10`,
			in.Name, in.Target, in.Due, in.Icon, in.Color, in.Since, archived, s.stamp(), id, userID); err != nil {
			return err
		}
		return setGoalAccounts(ctx, tx, userID, id, in.AccountIDs)
	})
	if err != nil {
		return Goal{}, err
	}
	return s.GetGoal(ctx, userID, id)
}

// DeleteGoal deletes a goal and its moves.
func (s *Store) DeleteGoal(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getGoalRow(ctx, tx, userID, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM goals WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

func scanGoalMove(row interface{ Scan(...any) error }) (GoalMove, error) {
	var m GoalMove
	err := row.Scan(&m.ID, &m.GoalID, &m.Date, &m.Amount, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return GoalMove{}, ErrNotFound
	}
	return m, err
}

const goalMoveColumns = `id, goal_id, date, amount, created_at`

func listGoalMoves(ctx context.Context, q querier, userID, goalID string) ([]GoalMove, error) {
	return queryAll(ctx, q, scanGoalMove, `SELECT `+goalMoveColumns+` FROM goal_moves WHERE user_id = $1 AND goal_id = $2
		ORDER BY date DESC, created_at DESC, id DESC`, userID, goalID)
}

// potOf returns the goal when it is a pot.
func potOf(ctx context.Context, q querier, userID, id string) (Goal, error) {
	g, err := getGoalRow(ctx, q, userID, id)
	if err != nil {
		return Goal{}, err
	}
	if g.Kind != report.GoalPot {
		return Goal{}, conflict("not_a_pot", "only a pot has money put in and taken out")
	}
	return g, nil
}

// ListGoalMoves returns the moves of a pot, newest first.
func (s *Store) ListGoalMoves(ctx context.Context, userID, goalID string) ([]GoalMove, error) {
	var out []GoalMove
	err := s.read(ctx, func(tx *sql.Tx) error {
		if _, err := potOf(ctx, tx, userID, goalID); err != nil {
			return err
		}
		var err error
		out, err = listGoalMoves(ctx, tx, userID, goalID)
		return err
	})
	return out, err
}

// neverBelowZero: what the pot holds, day after day, never goes below 0.
func neverBelowZero(moves []GoalMove) bool {
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].Date < moves[j].Date })
	var sum int64
	for i, m := range moves {
		sum += m.Amount
		// Moves of one day count together.
		if (i == len(moves)-1 || moves[i+1].Date != m.Date) && sum < 0 {
			return false
		}
	}
	return true
}

func errMoreThanSaved() error {
	return invalid("amount", "more_than_saved", "the pot would hold less than nothing")
}

// AddGoalMove puts money in a pot or takes it out.
func (s *Store) AddGoalMove(ctx context.Context, userID, goalID string, date civil.Date, amount int64) (GoalMove, error) {
	id := NewID()
	var m GoalMove
	err := s.write(ctx, func(tx *sql.Tx) error {
		if _, err := potOf(ctx, tx, userID, goalID); err != nil {
			return err
		}
		if err := belowLimit(ctx, tx, userID, "goal_moves", limits.GoalMoves); err != nil {
			return err
		}
		moves, err := listGoalMoves(ctx, tx, userID, goalID)
		if err != nil {
			return err
		}
		if !neverBelowZero(append(moves, GoalMove{Date: date, Amount: amount})) {
			return errMoreThanSaved()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_moves (id, user_id, goal_id, date, amount, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, userID, goalID, date, amount, s.stamp()); err != nil {
			return err
		}
		m, err = scanGoalMove(tx.QueryRowContext(ctx, `SELECT `+goalMoveColumns+` FROM goal_moves WHERE id = $1`, id))
		return err
	})
	return m, err
}

// DeleteGoalMove removes a move, unless the pot would then go below 0.
func (s *Store) DeleteGoalMove(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		m, err := scanGoalMove(tx.QueryRowContext(ctx, `SELECT `+goalMoveColumns+` FROM goal_moves WHERE id = $1 AND user_id = $2`, id, userID))
		if err != nil {
			return err
		}
		moves, err := listGoalMoves(ctx, tx, userID, m.GoalID)
		if err != nil {
			return err
		}
		kept := moves[:0]
		for _, x := range moves {
			if x.ID != id {
				kept = append(kept, x)
			}
		}
		if !neverBelowZero(kept) {
			return errMoreThanSaved()
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM goal_moves WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

// LoadGoals reads every goal of the user with what report.Goals needs,
// in the same order as the goals returned.
func (s *Store) LoadGoals(ctx context.Context, userID string) ([]Goal, []report.GoalDef, error) {
	var gs []Goal
	var defs []report.GoalDef
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		if gs, err = listGoals(ctx, tx, userID); err != nil {
			return err
		}
		type mv struct {
			goal string
			m    report.GoalMove
		}
		moves, err := queryAll(ctx, tx, func(r scanner) (mv, error) {
			var x mv
			err := r.Scan(&x.goal, &x.m.Date, &x.m.Amount)
			return x, err
		}, `SELECT goal_id, date, amount FROM goal_moves WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		by := map[string][]report.GoalMove{}
		for _, x := range moves {
			by[x.goal] = append(by[x.goal], x.m)
		}
		defs = make([]report.GoalDef, len(gs))
		for i, g := range gs {
			created, _ := civil.Parse(g.CreatedAt[:min(10, len(g.CreatedAt))])
			def := report.GoalDef{ID: g.ID, Kind: g.Kind, Target: g.Target, Due: g.Due, Accounts: g.AccountIDs, Since: g.Since,
				Moves: by[g.ID], ArchivedOn: g.ArchivedOn, CreatedOn: created}
			if g.AccountID != nil {
				def.Account = *g.AccountID
			}
			defs[i] = def
		}
		return nil
	})
	return gs, defs, err
}
