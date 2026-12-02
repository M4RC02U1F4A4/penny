package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Cashback of an expense (issue #110). The expense keeps the percentage, in
// basis points, and the account the cashback goes to; the server keeps one
// linked transaction for it, like the legs of a transfer: amount = |expense|
// × percentage rounded down to the cent, as banks credit it (issue #116;
// none when it rounds to 0), the expense's date or the day it comes in
// (cashback_date, issue #186), category Cashback, a capital flow when the
// account is an investment. It changes and goes with its expense and is
// read-only alone.

// cashbackDescription is the description of a linked cashback: fixed data
// of the product, like the names of the system categories.
const cashbackDescription = "Cashback"

// MaxCashbackBP is 100 %.
const MaxCashbackBP = 10000

// CashbackAmount is the cashback of an expense (negative amount) at bp
// basis points, rounded down to the cent.
func CashbackAmount(expense int64, bp int) int64 {
	return -expense * int64(bp) / MaxCashbackBP
}

func errCashbackReadOnly() error {
	return conflict("cashback_read_only", "a cashback changes only through its expense")
}

// checkCashback checks that a transaction of accountID with this amount can
// carry a cashback towards dest: an expense of a cash account, not a
// transfer leg.
func checkCashback(ctx context.Context, q querier, userID, accountID string, amount int64, dest *string) error {
	if dest == nil {
		return invalid("cashback_account_id", "cashback_account_required", "a cashback needs the account it goes to")
	}
	a, err := getAccount(ctx, q, userID, accountID)
	if err != nil {
		return err
	}
	if a.Kind != ledger.Cash || amount >= 0 {
		return invalid("cashback_bp", "cashback_not_expense", "a cashback goes only with an expense of a cash account")
	}
	_, err = getAccount(ctx, q, userID, *dest)
	return err
}

// syncCashback makes the linked cashback of the expense id match it:
// created, changed or deleted.
func (s *Store) syncCashback(ctx context.Context, tx *sql.Tx, userID, id string) error {
	t, err := getTransaction(ctx, tx, userID, id)
	if err != nil {
		return err
	}
	var amount int64
	if t.CashbackBP != nil && t.CashbackAccountID != nil {
		amount = CashbackAmount(t.Amount, *t.CashbackBP)
	}
	if amount <= 0 {
		_, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE user_id = $1 AND cashback_of = $2`, userID, id)
		return err
	}
	dest, err := getAccount(ctx, tx, userID, *t.CashbackAccountID)
	if err != nil {
		return err
	}
	cat, err := categoryBySystemKey(ctx, tx, userID, ledger.KeyCashback)
	if err != nil {
		return err
	}
	capital := b2i(dest.Kind == ledger.Investment)
	date := t.Date
	if t.CashbackDate != nil {
		date = *t.CashbackDate
	}
	now := s.stamp()
	if t.CashbackTransactionID == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO transactions (id, user_id, account_id, date, amount, description, category_id, needs_review,
			capital_flow, cashback_of, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, 0, $8, $9, $10, $10)`,
			NewID(), userID, dest.ID, date, amount, cashbackDescription, cat, capital, id, now)
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE transactions SET account_id = $1, date = $2, amount = $3, category_id = $4, capital_flow = $5,
		updated_at = $6 WHERE id = $7 AND user_id = $8`, dest.ID, date, amount, cat, capital, now, *t.CashbackTransactionID, userID)
	return err
}

// checkCashbackDate: a cashback comes in on its expense's day or later.
func checkCashbackDate(expense civil.Date, cashback *civil.Date) error {
	if cashback != nil && *cashback < expense {
		return invalid("cashback_date", "cashback_before_expense", "a cashback cannot come in before its expense")
	}
	return nil
}

// cashbackOf is the expense a transaction is the cashback of, or "".
func cashbackOf(ctx context.Context, q querier, userID, id string) (string, error) {
	var of sql.NullString
	err := q.QueryRowContext(ctx, `SELECT cashback_of FROM transactions WHERE id = $1 AND user_id = $2`, id, userID).Scan(&of)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return of.String, err
}
