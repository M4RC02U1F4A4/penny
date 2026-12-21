package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Account is an account with its value at the date it was read for.
type Account struct {
	ID                string      `json:"id"`
	Name              string      `json:"name"`
	Kind              ledger.Kind `json:"kind"`
	Subtype           string      `json:"subtype"`
	Color             string      `json:"color"`
	Icon              string      `json:"icon"`
	OpeningDate       civil.Date  `json:"opening_date"`
	OpeningBalance    int64       `json:"opening_balance"`
	Archived          bool        `json:"archived"`
	SortOrder         int         `json:"sort_order"`
	CreatedAt         string      `json:"created_at"`
	Balance           int64       `json:"balance"`
	LastValuationDate *civil.Date `json:"last_valuation_date"`
}

// AccountInput is a new account, or the whole of an edited one.
type AccountInput struct {
	Name           string
	Kind           ledger.Kind
	Subtype        string
	Color          string
	Icon           string
	OpeningDate    civil.Date
	OpeningBalance int64
	Archived       bool
	SortOrder      int
}

const accountColumns = `id, name, kind, subtype, color, icon, opening_date, opening_balance, archived, sort_order, created_at`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var a Account
	var archived int
	err := row.Scan(&a.ID, &a.Name, &a.Kind, &a.Subtype, &a.Color, &a.Icon, &a.OpeningDate, &a.OpeningBalance, &archived, &a.SortOrder, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	a.Archived = archived == 1
	return a, err
}

// accountFlows returns, per account, the flows up to a date summed per day.
// Drafts are no flow (issue #166).
func accountFlows(ctx context.Context, q querier, userID string, accountID string, on civil.Date) (map[string][]ledger.Flow, error) {
	query := `SELECT account_id, date, SUM(amount) FROM transactions WHERE user_id = $1 AND date <= $2 AND draft = 0`
	args := []any{userID, on}
	if accountID != "" {
		query += ` AND account_id = $3`
		args = append(args, accountID)
	}
	rows, err := q.QueryContext(ctx, query+` GROUP BY account_id, date`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]ledger.Flow{}
	for rows.Next() {
		var id string
		var f ledger.Flow
		if err := rows.Scan(&id, &f.Date, &f.Amount); err != nil {
			return nil, err
		}
		out[id] = append(out[id], f)
	}
	return out, rows.Err()
}

func accountValuations(ctx context.Context, q querier, userID, accountID string) (map[string][]ledger.Valuation, error) {
	query := `SELECT account_id, date, value FROM valuations WHERE user_id = $1`
	args := []any{userID}
	if accountID != "" {
		query += ` AND account_id = $2`
		args = append(args, accountID)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]ledger.Valuation{}
	for rows.Next() {
		var id string
		var v ledger.Valuation
		if err := rows.Scan(&id, &v.Date, &v.Value); err != nil {
			return nil, err
		}
		out[id] = append(out[id], v)
	}
	return out, rows.Err()
}

func withValues(ctx context.Context, q querier, userID, accountID string, accs []Account, on civil.Date) error {
	flows, err := accountFlows(ctx, q, userID, accountID, on)
	if err != nil {
		return err
	}
	vals, err := accountValuations(ctx, q, userID, accountID)
	if err != nil {
		return err
	}
	for i := range accs {
		a := &accs[i]
		a.Balance, a.LastValuationDate = ledger.Value(
			ledger.Account{Kind: a.Kind, OpeningDate: a.OpeningDate, OpeningBalance: a.OpeningBalance},
			vals[a.ID], flows[a.ID], on)
	}
	return nil
}

// ListAccounts returns the user's accounts in their order, with their value
// at the end of on.
func (s *Store) ListAccounts(ctx context.Context, userID string, includeArchived bool, on civil.Date) ([]Account, error) {
	out := []Account{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		query := `SELECT ` + accountColumns + ` FROM accounts WHERE user_id = $1`
		if !includeArchived {
			query += ` AND archived = 0`
		}
		rows, err := tx.QueryContext(ctx, query+` ORDER BY sort_order, name, id`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAccount(rows)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return withValues(ctx, tx, userID, "", out, on)
	})
	return out, err
}

// GetAccount returns one account with its value at the end of on.
func (s *Store) GetAccount(ctx context.Context, userID, id string, on civil.Date) (Account, error) {
	var a Account
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		a, err = getAccount(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		accs := []Account{a}
		if err := withValues(ctx, tx, userID, id, accs, on); err != nil {
			return err
		}
		a = accs[0]
		return nil
	})
	return a, err
}

func getAccount(ctx context.Context, q querier, userID, id string) (Account, error) {
	return scanAccount(q.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id = $1 AND user_id = $2`, id, userID))
}

// accountNameTaken refuses a name another account of the user already has,
// whatever the case or the spaces around it, as for categories and
// merchants. It is checked here rather than by an index so that an
// installation that already holds two such names still starts.
func accountNameTaken(ctx context.Context, q querier, userID, name, exceptID string) error {
	names, err := queryAll(ctx, q, func(rows scanner) (string, error) {
		var n string
		return n, rows.Scan(&n)
	}, `SELECT name FROM accounts WHERE user_id = $1 AND id <> $2`, userID, exceptID)
	if err != nil {
		return err
	}
	for _, n := range names {
		if key(n) == key(name) {
			return conflict("name_taken", "an account with this name exists")
		}
	}
	return nil
}

// CreateAccount adds an account.
func (s *Store) CreateAccount(ctx context.Context, userID string, in AccountInput, on civil.Date) (Account, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "accounts", limits.Accounts); err != nil {
			return err
		}
		if err := accountNameTaken(ctx, tx, userID, in.Name, ""); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, opening_balance, archived, sort_order, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			id, userID, in.Name, in.Kind, in.Subtype, in.Color, in.Icon, in.OpeningDate, in.OpeningBalance, b2i(in.Archived), in.SortOrder, s.stamp())
		if isUnique(err, "accounts.name") {
			return conflict("name_taken", "an account with this name exists")
		}
		return err
	})
	if err != nil {
		return Account{}, err
	}
	return s.GetAccount(ctx, userID, id, on)
}

// UpdateAccount replaces the editable fields of an account with what merge
// makes of the current ones, read in the same write transaction so that a
// concurrent edit is not lost. The kind never changes once the account
// holds anything. on is the installation's day.
func (s *Store) UpdateAccount(ctx context.Context, userID, id string, merge func(cur Account) (AccountInput, error), on civil.Date) (Account, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getAccount(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if cur.Kind != in.Kind {
			used, err := accountUsed(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			if used != "" {
				return invalid("kind", "account_kind_locked", "the kind of an account in use cannot change")
			}
		}
		if key(in.Name) != key(cur.Name) {
			if err := accountNameTaken(ctx, tx, userID, in.Name, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE accounts SET name = $1, kind = $2, subtype = $3, color = $4, icon = $5, opening_date = $6,
			opening_balance = $7, archived = $8, sort_order = $9 WHERE id = $10 AND user_id = $11`,
			in.Name, in.Kind, in.Subtype, in.Color, in.Icon, in.OpeningDate, in.OpeningBalance, b2i(in.Archived), in.SortOrder, id, userID)
		if isUnique(err, "accounts.name") {
			return conflict("name_taken", "an account with this name exists")
		}
		if err != nil || !cur.Archived || in.Archived {
			return err
		}
		// Opened again: its series carry on from today, without the due
		// dates that went by (issue #244).
		_, err = tx.ExecContext(ctx, `UPDATE series SET posts_from = $1 WHERE user_id = $2
			AND (account_id = $3 OR to_account_id = $3 OR fee_account_id = $3 OR fee_cost_account_id = $3)`, on, userID, id)
		return err
	})
	if err != nil {
		return Account{}, err
	}
	return s.GetAccount(ctx, userID, id, on)
}

// accountUsed names what keeps an account from being deleted:
// account_not_empty (transactions or valuations), account_in_use (a
// recurring series, or a transaction of another account that is its
// management cost or sends it a cashback), or "" when nothing does.
func accountUsed(ctx context.Context, q querier, userID, id string) (string, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND account_id = $2) +
			(SELECT COUNT(*) FROM valuations WHERE user_id = $1 AND account_id = $2)`, userID, id).Scan(&n); err != nil {
		return "", err
	}
	if n > 0 {
		return "account_not_empty", nil
	}
	if err := q.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(*) FROM series WHERE user_id = $1
				AND (account_id = $2 OR to_account_id = $2 OR fee_account_id = $2 OR fee_cost_account_id = $2)) +
			(SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND (fee_cost_account_id = $2 OR cashback_account_id = $2)) +
			(SELECT COUNT(*) FROM goals WHERE user_id = $1 AND account_id = $2) +
			(SELECT COUNT(*) FROM goal_accounts WHERE user_id = $1 AND account_id = $2)`, userID, id).Scan(&n); err != nil {
		return "", err
	}
	if n > 0 {
		return "account_in_use", nil
	}
	return "", nil
}

// DeleteAccount deletes an empty account; one with history can only be
// archived.
func (s *Store) DeleteAccount(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getAccount(ctx, tx, userID, id); err != nil {
			return err
		}
		used, err := accountUsed(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		switch used {
		case "account_not_empty":
			return conflict(used, "the account has transactions or valuations: archive it instead")
		case "account_in_use":
			return conflict(used, "a recurring series, a management cost or a savings goal uses this account")
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

// Valuation is the value of an investment account at the end of a day.
type Valuation struct {
	ID        string     `json:"id"`
	AccountID string     `json:"account_id"`
	Date      civil.Date `json:"date"`
	Value     int64      `json:"value"`
}

func scanValuation(row interface{ Scan(...any) error }) (Valuation, error) {
	var v Valuation
	err := row.Scan(&v.ID, &v.AccountID, &v.Date, &v.Value)
	if errors.Is(err, sql.ErrNoRows) {
		return Valuation{}, ErrNotFound
	}
	return v, err
}

// ListValuations returns the valuations of an account, newest first.
func (s *Store) ListValuations(ctx context.Context, userID, accountID string) ([]Valuation, error) {
	out := []Valuation{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		if _, err := getAccount(ctx, tx, userID, accountID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, account_id, date, value FROM valuations WHERE user_id = $1 AND account_id = $2 ORDER BY date DESC`, userID, accountID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanValuation(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

func valuationConflict(err error) error {
	if isUnique(err, "valuations.account_id") {
		return conflict("valuation_date_taken", "the account already has a valuation on this date")
	}
	return err
}

// CreateValuation records the value of an investment account on a date.
func (s *Store) CreateValuation(ctx context.Context, userID, accountID string, date civil.Date, value int64) (Valuation, error) {
	v := Valuation{ID: NewID(), AccountID: accountID, Date: date, Value: value}
	err := s.write(ctx, func(tx *sql.Tx) error {
		acc, err := getAccount(ctx, tx, userID, accountID)
		if err != nil {
			return err
		}
		if acc.Kind != ledger.Investment {
			return invalid("account_id", "valuation_on_cash_account", "only investment accounts have valuations")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO valuations (id, user_id, account_id, date, value) VALUES ($1, $2, $3, $4, $5)`,
			v.ID, userID, accountID, date, value)
		return valuationConflict(err)
	})
	return v, err
}

// UpdateValuation changes the date or the value of a valuation.
func (s *Store) UpdateValuation(ctx context.Context, userID, id string, date *civil.Date, value *int64) (Valuation, error) {
	var v Valuation
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		v, err = scanValuation(tx.QueryRowContext(ctx, `SELECT id, account_id, date, value FROM valuations WHERE id = $1 AND user_id = $2`, id, userID))
		if err != nil {
			return err
		}
		if date != nil {
			v.Date = *date
		}
		if value != nil {
			v.Value = *value
		}
		_, err = tx.ExecContext(ctx, `UPDATE valuations SET date = $1, value = $2 WHERE id = $3 AND user_id = $4`, v.Date, v.Value, id, userID)
		return valuationConflict(err)
	})
	return v, err
}

// DeleteValuation deletes a valuation.
func (s *Store) DeleteValuation(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM valuations WHERE id = $1 AND user_id = $2`, id, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}
