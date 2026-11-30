package store

import (
	"context"
	"database/sql"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// LoadReportData reads everything of a user that reports need, up to a
// date (values need the whole history before it). Archived accounts are
// included.
func (s *Store) LoadReportData(ctx context.Context, userID string, to civil.Date) (report.Data, error) {
	var d report.Data
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		d.Accounts, err = queryAll(ctx, tx, func(row scanner) (report.Account, error) {
			var a report.Account
			err := row.Scan(&a.ID, &a.Kind, &a.OpeningDate, &a.OpeningBalance)
			return a, err
		}, `SELECT id, kind, opening_date, opening_balance FROM accounts WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}

		d.Categories, err = queryAll(ctx, tx, func(row scanner) (report.Category, error) {
			var c report.Category
			var parent sql.NullString
			err := row.Scan(&c.ID, &parent)
			if parent.Valid {
				c.ParentID = &parent.String
			}
			return c, err
		}, `SELECT id, parent_id FROM categories WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}

		d.Transactions, err = queryAll(ctx, tx, func(row scanner) (report.Txn, error) {
			var t report.Txn
			var cat, tr sql.NullString
			err := row.Scan(&t.AccountID, &t.Date, &t.Amount, &cat, &tr, &t.Leg)
			if cat.Valid {
				c := cat.String
				t.CategoryID = &c
			}
			if tr.Valid {
				x := tr.String
				t.TransferID = &x
			}
			return t, err
		}, `SELECT account_id, date, amount, category_id, transfer_id, COALESCE(leg, '')
			FROM transactions WHERE user_id = $1 AND date <= $2`, userID, to)
		if err != nil {
			return err
		}

		d.Transfers, err = queryAll(ctx, tx, func(row scanner) (report.Transfer, error) {
			var t report.Transfer
			var cost sql.NullString
			err := row.Scan(&t.ID, &t.From, &t.To, &t.Date, &t.Amount, &t.Fee, &cost)
			if cost.Valid {
				c := cost.String
				t.FeeCostAccount = &c
			}
			return t, err
		}, `SELECT id, from_account_id, to_account_id, date, amount, fee, fee_cost_account_id
			FROM transfers WHERE user_id = $1 AND date <= $2`, userID, to)
		if err != nil {
			return err
		}

		d.Valuations, err = queryAll(ctx, tx, func(row scanner) (report.Valuation, error) {
			var v report.Valuation
			err := row.Scan(&v.AccountID, &v.Date, &v.Value)
			return v, err
		}, `SELECT account_id, date, value FROM valuations WHERE user_id = $1 AND date <= $2`, userID, to)
		return err
	})
	return d, err
}
