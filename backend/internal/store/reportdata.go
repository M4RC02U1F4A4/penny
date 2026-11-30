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
		rows, err := tx.QueryContext(ctx, `SELECT id, kind, opening_date, opening_balance FROM accounts WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var a report.Account
			if err := rows.Scan(&a.ID, &a.Kind, &a.OpeningDate, &a.OpeningBalance); err != nil {
				rows.Close()
				return err
			}
			d.Accounts = append(d.Accounts, a)
		}
		rows.Close()

		rows, err = tx.QueryContext(ctx, `SELECT id, parent_id FROM categories WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var c report.Category
			var parent sql.NullString
			if err := rows.Scan(&c.ID, &parent); err != nil {
				rows.Close()
				return err
			}
			if parent.Valid {
				c.ParentID = &parent.String
			}
			d.Categories = append(d.Categories, c)
		}
		rows.Close()

		rows, err = tx.QueryContext(ctx, `SELECT account_id, date, amount, category_id, transfer_id, COALESCE(leg, '')
			FROM transactions WHERE user_id = $1 AND date <= $2`, userID, to)
		if err != nil {
			return err
		}
		for rows.Next() {
			var t report.Txn
			var cat, tr sql.NullString
			if err := rows.Scan(&t.AccountID, &t.Date, &t.Amount, &cat, &tr, &t.Leg); err != nil {
				rows.Close()
				return err
			}
			if cat.Valid {
				c := cat.String
				t.CategoryID = &c
			}
			if tr.Valid {
				x := tr.String
				t.TransferID = &x
			}
			d.Transactions = append(d.Transactions, t)
		}
		rows.Close()

		rows, err = tx.QueryContext(ctx, `SELECT id, from_account_id, to_account_id, date, amount, fee, fee_cost_account_id
			FROM transfers WHERE user_id = $1 AND date <= $2`, userID, to)
		if err != nil {
			return err
		}
		for rows.Next() {
			var t report.Transfer
			var cost sql.NullString
			if err := rows.Scan(&t.ID, &t.From, &t.To, &t.Date, &t.Amount, &t.Fee, &cost); err != nil {
				rows.Close()
				return err
			}
			if cost.Valid {
				c := cost.String
				t.FeeCostAccount = &c
			}
			d.Transfers = append(d.Transfers, t)
		}
		rows.Close()

		rows, err = tx.QueryContext(ctx, `SELECT account_id, date, value FROM valuations WHERE user_id = $1 AND date <= $2`, userID, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v report.Valuation
			if err := rows.Scan(&v.AccountID, &v.Date, &v.Value); err != nil {
				return err
			}
			d.Valuations = append(d.Valuations, v)
		}
		return rows.Err()
	})
	return d, err
}
