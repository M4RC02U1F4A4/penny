package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Transfer is money moved between two of the user's accounts, stored as one
// row plus its legs.
type Transfer struct {
	ID               string     `json:"id"`
	FromAccountID    string     `json:"from_account_id"`
	ToAccountID      string     `json:"to_account_id"`
	Date             civil.Date `json:"date"`
	Amount           int64      `json:"amount"`
	Fee              int64      `json:"fee"`
	FeeAccountID     *string    `json:"fee_account_id"`
	FeeCostAccountID *string    `json:"fee_cost_account_id"`
	FeeCategoryID    *string    `json:"fee_category_id"`
	Note             string     `json:"note"`
	ExternalID       *string    `json:"external_id"`
	LegIDs           []string   `json:"leg_ids"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
}

// TransferInput is a whole transfer. FeeAccountID (who pays) defaults to
// the from account; FeeCostAccountID (whose management cost it is) can only
// be chosen between two investments; FeeCategoryID only between two cash
// accounts.
type TransferInput struct {
	FromAccountID    string
	ToAccountID      string
	Date             civil.Date
	Amount           int64
	Fee              int64
	FeeAccountID     *string
	FeeCostAccountID *string
	FeeCategoryID    *string
	Note             string
	ExternalID       *string
	// FeeCategoryCarried marks a FeeCategoryID kept from the stored transfer
	// on an edit: it is dropped instead of refused when the new accounts
	// decide the category, and a system one is recomputed.
	FeeCategoryCarried bool
}

const transferColumns = `id, from_account_id, to_account_id, date, amount, fee, fee_account_id, fee_cost_account_id, fee_category_id, note, external_id, created_at, updated_at`

func scanTransfer(row interface{ Scan(...any) error }) (Transfer, error) {
	var t Transfer
	var feeAcc, feeCost, feeCat, ext sql.NullString
	err := row.Scan(&t.ID, &t.FromAccountID, &t.ToAccountID, &t.Date, &t.Amount, &t.Fee, &feeAcc, &feeCost, &feeCat, &t.Note, &ext, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Transfer{}, ErrNotFound
	}
	ptr := func(n sql.NullString) *string {
		if !n.Valid {
			return nil
		}
		s := n.String
		return &s
	}
	t.FeeAccountID, t.FeeCostAccountID, t.FeeCategoryID, t.ExternalID = ptr(feeAcc), ptr(feeCost), ptr(feeCat), ptr(ext)
	t.LegIDs = []string{}
	return t, err
}

func getTransfer(ctx context.Context, q querier, userID, id string) (Transfer, error) {
	t, err := scanTransfer(q.QueryRowContext(ctx, `SELECT `+transferColumns+` FROM transfers WHERE id = $1 AND user_id = $2`, id, userID))
	if err != nil {
		return Transfer{}, err
	}
	ts := []Transfer{t}
	if err := attachLegIDs(ctx, q, userID, ts); err != nil {
		return Transfer{}, err
	}
	return ts[0], nil
}

func attachLegIDs(ctx context.Context, q querier, userID string, ts []Transfer) error {
	if len(ts) == 0 {
		return nil
	}
	idx := map[string]int{}
	args := []any{userID}
	ph := make([]string, len(ts))
	for i, t := range ts {
		idx[t.ID] = i
		args = append(args, t.ID)
		ph[i] = fmt.Sprintf("$%d", i+2)
	}
	rows, err := q.QueryContext(ctx, `SELECT transfer_id, id FROM transactions WHERE user_id = $1 AND transfer_id IN (`+strings.Join(ph, ", ")+`)
		ORDER BY CASE leg WHEN 'out' THEN 0 WHEN 'in' THEN 1 ELSE 2 END`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tr, id string
		if err := rows.Scan(&tr, &id); err != nil {
			return err
		}
		ts[idx[tr]].LegIDs = append(ts[idx[tr]].LegIDs, id)
	}
	return rows.Err()
}

// attachTransfers sets Transfer on every leg of the list.
func attachTransfers(ctx context.Context, q querier, userID string, items []Transaction) error {
	byID := map[string]*Transfer{}
	for _, t := range items {
		if t.TransferID != nil {
			byID[*t.TransferID] = nil
		}
	}
	if len(byID) == 0 {
		return nil
	}
	args := []any{userID}
	var ph []string
	for id := range byID {
		args = append(args, id)
		ph = append(ph, fmt.Sprintf("$%d", len(args)))
	}
	rows, err := q.QueryContext(ctx, `SELECT `+transferColumns+` FROM transfers WHERE user_id = $1 AND id IN (`+strings.Join(ph, ", ")+`)`, args...)
	if err != nil {
		return err
	}
	var list []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			rows.Close()
			return err
		}
		list = append(list, t)
	}
	rows.Close()
	if err := attachLegIDs(ctx, q, userID, list); err != nil {
		return err
	}
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	for i := range items {
		if items[i].TransferID != nil {
			items[i].Transfer = byID[*items[i].TransferID]
		}
	}
	return nil
}

// writeTransfer checks a transfer against the user and the fee rules and
// stores it under id with fresh legs (replacing any it had).
func (s *Store) writeTransfer(ctx context.Context, tx *sql.Tx, userID, id string, in TransferInput, create bool) error {
	if in.FromAccountID == in.ToAccountID {
		return invalid("to_account_id", "transfer_same_account", "a transfer needs two different accounts")
	}
	// Every caller (the API, recurring series, import) goes through here:
	// a transfer moves a positive amount, with a fee of zero or more
	// (issue #25).
	if in.Amount <= 0 {
		return invalid("amount", "not_positive", "a transfer moves a positive amount")
	}
	if in.Fee < 0 {
		return invalid("fee", "not_positive", "a fee is zero or more")
	}
	from, err := getAccount(ctx, tx, userID, in.FromAccountID)
	if err != nil {
		return err
	}
	to, err := getAccount(ctx, tx, userID, in.ToAccountID)
	if err != nil {
		return err
	}
	sideOf := func(accountID, fieldName, code string) (ledger.Side, error) {
		switch accountID {
		case from.ID:
			return ledger.From, nil
		case to.ID:
			return ledger.To, nil
		}
		// Neither side: an id of the user's, or not: either way not usable.
		if _, err := getAccount(ctx, tx, userID, accountID); err != nil {
			return 0, err
		}
		return 0, invalid(fieldName, code, "the account must be one of the two of the transfer")
	}

	payer := ledger.From
	if in.Fee > 0 && in.FeeAccountID != nil {
		if payer, err = sideOf(*in.FeeAccountID, "fee_account_id", "fee_payer_invalid"); err != nil {
			return err
		}
	}
	var override *ledger.Side
	if in.Fee > 0 && in.FeeCostAccountID != nil {
		side, err := sideOf(*in.FeeCostAccountID, "fee_cost_account_id", "fee_cost_not_changeable")
		if err != nil {
			return err
		}
		override = &side
	}
	costSide, systemKey, err := ledger.FeeCost(from.Kind, to.Kind, override)
	if err != nil {
		return invalid("fee_cost_account_id", "fee_cost_not_changeable", "whose cost the fee is follows from the accounts, except between two investments")
	}

	var feeAccount, feeCost, feeCategory *string
	accountOf := func(side ledger.Side) *string {
		if side == ledger.From {
			return &from.ID
		}
		return &to.ID
	}
	if in.Fee > 0 {
		feeAccount = accountOf(payer)
		if costSide != nil {
			feeCost = accountOf(*costSide)
		}
		if in.FeeCategoryID != nil && in.FeeCategoryCarried {
			c, err := getCategory(ctx, tx, userID, *in.FeeCategoryID)
			if err != nil || c.SystemKey != nil || systemKey != "" {
				in.FeeCategoryID = nil
			}
		}
		switch {
		case systemKey != "":
			if in.FeeCategoryID != nil {
				return invalid("fee_category_id", "category_not_assignable", "the fee of a transfer with an investment is always Spese di gestione")
			}
			cat, err := categoryBySystemKey(ctx, tx, userID, systemKey)
			if err != nil {
				return err
			}
			feeCategory = &cat
		case in.FeeCategoryID != nil:
			if err := checkAssignable(ctx, tx, userID, *in.FeeCategoryID, "fee_category_id"); err != nil {
				return err
			}
			feeCategory = in.FeeCategoryID
		}
	}

	now := s.stamp()
	if create {
		_, err = tx.ExecContext(ctx, `INSERT INTO transfers (id, user_id, from_account_id, to_account_id, date, amount, fee, fee_account_id,
			fee_cost_account_id, fee_category_id, note, external_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)`,
			id, userID, from.ID, to.ID, in.Date, in.Amount, in.Fee, feeAccount, feeCost, feeCategory, in.Note, in.ExternalID, now)
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE user_id = $1 AND transfer_id = $2`, userID, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE transfers SET from_account_id = $1, to_account_id = $2, date = $3, amount = $4, fee = $5,
			fee_account_id = $6, fee_cost_account_id = $7, fee_category_id = $8, note = $9, external_id = $10, updated_at = $11
			WHERE id = $12 AND user_id = $13`,
			from.ID, to.ID, in.Date, in.Amount, in.Fee, feeAccount, feeCost, feeCategory, in.Note, in.ExternalID, now, id, userID)
	}
	if err != nil {
		return duplicateExternal(err, "transfers")
	}
	for _, leg := range ledger.Legs(in.Amount, in.Fee, payer) {
		var category *string
		if leg.Kind == "fee" {
			category = feeCategory
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO transactions (id, user_id, account_id, date, amount, category_id, transfer_id, leg, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
			NewID(), userID, *accountOf(leg.Side), in.Date, leg.Amount, category, id, leg.Kind, now); err != nil {
			return err
		}
	}
	return nil
}

// CreateTransfer stores a transfer and its legs in one database
// transaction.
func (s *Store) CreateTransfer(ctx context.Context, userID string, in TransferInput) (Transfer, error) {
	var t Transfer
	err := s.write(ctx, func(tx *sql.Tx) error {
		id := NewID()
		if err := s.writeTransfer(ctx, tx, userID, id, in, true); err != nil {
			return err
		}
		var err error
		t, err = getTransfer(ctx, tx, userID, id)
		return err
	})
	return t, err
}

// GetTransfer returns one transfer.
func (s *Store) GetTransfer(ctx context.Context, userID, id string) (Transfer, error) {
	return getTransfer(ctx, s.db, userID, id)
}

// UpdateTransfer replaces a transfer as a whole with what merge makes of
// the current one, read in the same write transaction: its legs are
// rebuilt.
func (s *Store) UpdateTransfer(ctx context.Context, userID, id string, merge func(cur Transfer) (TransferInput, error)) (Transfer, error) {
	var t Transfer
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getTransfer(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if err := s.writeTransfer(ctx, tx, userID, id, in, false); err != nil {
			return err
		}
		t, err = getTransfer(ctx, tx, userID, id)
		return err
	})
	return t, err
}

// DeleteTransfer deletes a transfer and all its legs.
func (s *Store) DeleteTransfer(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getTransfer(ctx, tx, userID, id); err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE occurrences SET transfer_id = NULL WHERE user_id = $1 AND transfer_id = $2`,
			`DELETE FROM transactions WHERE user_id = $1 AND transfer_id = $2`,
			`DELETE FROM transfers WHERE user_id = $1 AND id = $2`,
		} {
			if _, err := tx.ExecContext(ctx, q, userID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// TransferPage is one page of transfers.
type TransferPage struct {
	Items      []Transfer `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

// ListTransfers returns transfers newest first, optionally touching one
// account and within dates.
func (s *Store) ListTransfers(ctx context.Context, userID, accountID string, from, to *civil.Date, limit int, cursor string) (TransferPage, error) {
	page := TransferPage{Items: []Transfer{}}
	err := s.read(ctx, func(tx *sql.Tx) error {
		conds := []string{"user_id = $1"}
		args := []any{userID}
		arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
		if accountID != "" {
			p := arg(accountID)
			conds = append(conds, "(from_account_id = "+p+" OR to_account_id = "+p+")")
		}
		if from != nil {
			conds = append(conds, "date >= "+arg(*from))
		}
		if to != nil {
			conds = append(conds, "date <= "+arg(*to))
		}
		if cursor != "" {
			d, id, err := DecodeCursor(cursor)
			if err != nil {
				return invalid("cursor", "invalid", "the cursor is not one this API gave")
			}
			pd := arg(d)
			conds = append(conds, "(date < "+pd+" OR (date = "+pd+" AND id < "+arg(id)+"))")
		}
		rows, err := tx.QueryContext(ctx, `SELECT `+transferColumns+` FROM transfers WHERE `+strings.Join(conds, " AND ")+
			` ORDER BY date DESC, id DESC LIMIT `+arg(limit+1), args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			t, err := scanTransfer(rows)
			if err != nil {
				rows.Close()
				return err
			}
			page.Items = append(page.Items, t)
		}
		rows.Close()
		if len(page.Items) > limit {
			page.Items = page.Items[:limit]
			last := page.Items[limit-1]
			c := EncodeCursor(last.Date, last.ID)
			page.NextCursor = &c
		}
		return attachLegIDs(ctx, tx, userID, page.Items)
	})
	return page, err
}
