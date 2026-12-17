package store

import (
	"context"
	"database/sql"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// LoadReportData reads everything of a user that reports need, up to a
// date (values need the whole history before it). Archived accounts are
// included; drafts are not (issue #166).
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
			var parent, system sql.NullString
			err := row.Scan(&c.ID, &parent, &system)
			c.ParentID, c.SystemKey = strPtr(parent), system.String
			return c, err
		}, `SELECT id, parent_id, system_key FROM categories WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}

		// Recurring is the list's origin filter, fromSeries, so the two
		// agree on every leg of a transfer posted by a series (issue #224);
		// seriesOf names the series with the same lookups.
		d.Transactions, err = queryAll(ctx, tx, func(row scanner) (report.Txn, error) {
			var t report.Txn
			var cat, tr, cost, merchant, event, series sql.NullString
			var capital, recurring int
			err := row.Scan(&t.ID, &t.AccountID, &t.Date, &t.Amount, &cat, &tr, &t.Leg, &capital, &cost, &recurring, &merchant, &t.Description, &event, &series)
			t.CategoryID, t.TransferID, t.CapitalFlow, t.FeeCostAccount = strPtr(cat), strPtr(tr), capital == 1, strPtr(cost)
			t.Recurring, t.MerchantID, t.EventID, t.SeriesID = recurring == 1, strPtr(merchant), strPtr(event), strPtr(series)
			return t, err
		}, `SELECT t.id, t.account_id, t.date, t.amount, t.category_id, t.transfer_id, COALESCE(t.leg, ''), t.capital_flow, t.fee_cost_account_id,
			`+fromSeries+`, t.merchant_id, t.description, t.event_id, `+seriesOf+`
			FROM transactions t WHERE t.user_id = $1 AND t.date <= $2 AND t.draft = 0`, userID, to)
		if err != nil {
			return err
		}

		d.Transfers, err = queryAll(ctx, tx, func(row scanner) (report.Transfer, error) {
			var t report.Transfer
			var cost sql.NullString
			err := row.Scan(&t.ID, &t.From, &t.To, &t.Date, &t.Amount, &t.Fee, &cost)
			t.FeeCostAccount = strPtr(cost)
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
