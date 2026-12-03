package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// MaxSplitParts bounds the parts of one split.
const MaxSplitParts = limits.SplitParts

// SplitPart is one expense of a split, negative.
type SplitPart struct {
	CategoryID *string `json:"category_id"`
	Amount     int64   `json:"amount"`
}

// Split is one payment split into several expenses (issue #140), like a
// transfer with its fee: one operation whose parts are transactions with
// SplitID, edited and deleted only through it. Amount is the sum of the
// parts, what left the account.
type Split struct {
	ID           string      `json:"id"`
	AccountID    string      `json:"account_id"`
	Date         civil.Date  `json:"date"`
	Description  string      `json:"description"`
	MerchantID   *string     `json:"merchant_id"`
	MerchantName *string     `json:"merchant_name"`
	Note         string      `json:"note"`
	EventID      *string     `json:"event_id"`
	ExternalID   *string     `json:"external_id"`
	Amount       int64       `json:"amount"`
	Parts        []SplitPart `json:"parts"`
	PartIDs      []string    `json:"part_ids"`
	CreatedAt    string      `json:"created_at"`
	UpdatedAt    string      `json:"updated_at"`
}

// SplitInput is a whole split. MerchantName finds or creates a merchant.
type SplitInput struct {
	AccountID    string
	Date         civil.Date
	Description  string
	MerchantID   *string
	MerchantName *string
	Note         string
	EventID      *string
	ExternalID   *string
	Parts        []SplitPart
	// Replaces is a movement the split takes the place of, in the same
	// step: its external id and recurring occurrence move to the split.
	Replaces string
}

func errSplitPartReadOnly() error {
	return conflict("split_part_read_only", "a part of a split changes only through its split")
}

const splitSelect = `SELECT s.id, s.account_id, s.date, s.description, s.merchant_id, m.name, s.note, s.event_id, s.external_id, s.created_at, s.updated_at
	FROM splits s LEFT JOIN merchants m ON m.id = s.merchant_id`

func scanSplit(row interface{ Scan(...any) error }) (Split, error) {
	var sp Split
	var mer, merName, ev, ext sql.NullString
	err := row.Scan(&sp.ID, &sp.AccountID, &sp.Date, &sp.Description, &mer, &merName, &sp.Note, &ev, &ext, &sp.CreatedAt, &sp.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Split{}, ErrNotFound
	}
	sp.MerchantID, sp.MerchantName, sp.EventID, sp.ExternalID = strPtr(mer), strPtr(merName), strPtr(ev), strPtr(ext)
	return sp, err
}

// withParts fills the parts of the splits, in the order they were given.
func withParts(ctx context.Context, q querier, userID string, ss []Split) error {
	if len(ss) == 0 {
		return nil
	}
	idx := map[string]int{}
	args := []any{userID}
	var ph []string
	for i, sp := range ss {
		idx[sp.ID] = i
		ss[i].Parts, ss[i].PartIDs, ss[i].Amount = []SplitPart{}, []string{}, 0
		args = append(args, sp.ID)
		ph = append(ph, fmt.Sprintf("$%d", len(args)))
	}
	rows, err := q.QueryContext(ctx, `SELECT split_id, id, category_id, amount FROM transactions WHERE user_id = $1 AND split_id IN (`+
		strings.Join(ph, ", ")+`) ORDER BY split_position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var split, id string
		var cat sql.NullString
		var amount int64
		if err := rows.Scan(&split, &id, &cat, &amount); err != nil {
			return err
		}
		sp := &ss[idx[split]]
		sp.Parts = append(sp.Parts, SplitPart{CategoryID: strPtr(cat), Amount: amount})
		sp.PartIDs = append(sp.PartIDs, id)
		sp.Amount += amount
	}
	return rows.Err()
}

func getSplit(ctx context.Context, q querier, userID, id string) (Split, error) {
	sp, err := scanSplit(q.QueryRowContext(ctx, splitSelect+` WHERE s.id = $1 AND s.user_id = $2`, id, userID))
	if err != nil {
		return Split{}, err
	}
	ss := []Split{sp}
	if err := withParts(ctx, q, userID, ss); err != nil {
		return Split{}, err
	}
	return ss[0], nil
}

// GetSplit returns one split with its parts.
func (s *Store) GetSplit(ctx context.Context, userID, id string) (Split, error) {
	return getSplit(ctx, s.db, userID, id)
}

// attachSplits sets Split on every part of the list.
func attachSplits(ctx context.Context, q querier, userID string, items []Transaction) error {
	byID := map[string]*Split{}
	for _, t := range items {
		if t.SplitID != nil {
			byID[*t.SplitID] = nil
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
	list, err := queryAll(ctx, q, scanSplit, splitSelect+` WHERE s.user_id = $1 AND s.id IN (`+strings.Join(ph, ", ")+`)`, args...)
	if err != nil {
		return err
	}
	if err := withParts(ctx, q, userID, list); err != nil {
		return err
	}
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	for i := range items {
		if items[i].SplitID != nil {
			items[i].Split = byID[*items[i].SplitID]
		}
	}
	return nil
}

// writeSplit checks a split and writes it with its parts; on an existing
// one the parts are matched by position, and only added or removed ones are
// inserted or deleted.
func (s *Store) writeSplit(ctx context.Context, tx *sql.Tx, userID, id string, in SplitInput, create bool) error {
	var occurrence *string
	if in.Replaces != "" {
		old, err := getTransaction(ctx, tx, userID, in.Replaces)
		if err != nil {
			return err
		}
		if old.TransferID != nil || old.CashbackOf != nil || old.SplitID != nil || old.CashbackBP != nil || old.FeeCostAccountID != nil || old.Amount >= 0 {
			return invalid("replaces", "split_replaces_invalid", "only a plain expense, without cashback and not a management cost, can become a split")
		}
		if owed, err := hasOwed(ctx, tx, userID, old.ID); err != nil {
			return err
		} else if owed {
			return invalid("replaces", "split_replaces_invalid", "an expense others owe a share of cannot become a split")
		}
		if in.ExternalID == nil {
			in.ExternalID = old.ExternalID
		}
		var occ string
		err = tx.QueryRowContext(ctx, `SELECT id FROM occurrences WHERE user_id = $1 AND transaction_id = $2`, userID, old.ID).Scan(&occ)
		switch {
		case err == nil:
			occurrence = &occ
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		for _, q := range []string{
			`UPDATE occurrences SET transaction_id = NULL WHERE user_id = $1 AND transaction_id = $2`,
			`DELETE FROM transactions WHERE user_id = $1 AND id = $2`,
		} {
			if _, err := tx.ExecContext(ctx, q, userID, old.ID); err != nil {
				return err
			}
		}
	}
	if in.ExternalID != nil {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND external_id = $2`, userID, *in.ExternalID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errDuplicateExternal()
		}
	}
	a, err := getAccount(ctx, tx, userID, in.AccountID)
	if err != nil {
		return err
	}
	if a.Kind != ledger.Cash {
		return invalid("account_id", "split_not_cash", "only a payment from a cash account can be split")
	}
	for i, p := range in.Parts {
		if p.CategoryID == nil {
			continue
		}
		c, err := getCategory(ctx, tx, userID, *p.CategoryID)
		if err != nil {
			return err
		}
		if c.SystemKey != nil {
			return invalid(fmt.Sprintf("parts[%d].category_id", i), "category_not_assignable", "a part of a split takes an ordinary category")
		}
	}
	if in.EventID != nil {
		if err := checkEvent(ctx, tx, userID, *in.EventID, in.AccountID, nil, nil); err != nil {
			return err
		}
	}
	merchant := in.MerchantID
	if merchant != nil {
		if err := checkMerchant(ctx, tx, userID, *merchant); err != nil {
			return err
		}
	} else if in.MerchantName != nil {
		mid, err := s.resolveMerchant(ctx, tx, userID, *in.MerchantName)
		if err != nil {
			return err
		}
		merchant = &mid
	}
	now := s.stamp()
	// The parts already stored, by position: an edit updates them in place,
	// so the ids of the parts that stay do not change (issue #148).
	var kept []string
	if create {
		_, err = tx.ExecContext(ctx, `INSERT INTO splits (id, user_id, account_id, date, description, merchant_id, note, event_id, external_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`, id, userID, in.AccountID, in.Date, in.Description, merchant, in.Note, in.EventID, in.ExternalID, now)
	} else {
		kept, err = queryAll(ctx, tx, scanString, `SELECT id FROM transactions WHERE user_id = $1 AND split_id = $2 ORDER BY split_position`, userID, id)
		if err != nil {
			return err
		}
		if len(kept) > len(in.Parts) {
			for _, pid := range kept[len(in.Parts):] {
				if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE user_id = $1 AND id = $2`, userID, pid); err != nil {
					return err
				}
			}
			kept = kept[:len(in.Parts)]
		}
		_, err = tx.ExecContext(ctx, `UPDATE splits SET account_id = $1, date = $2, description = $3, merchant_id = $4, note = $5, event_id = $6,
			external_id = $7, updated_at = $8 WHERE id = $9 AND user_id = $10`, in.AccountID, in.Date, in.Description, merchant, in.Note, in.EventID,
			in.ExternalID, now, id, userID)
	}
	if err != nil {
		return duplicateExternal(err, "splits")
	}
	for i, p := range in.Parts {
		if i < len(kept) {
			if _, err := tx.ExecContext(ctx, `UPDATE transactions SET account_id = $1, date = $2, amount = $3, description = $4, category_id = $5,
				merchant_id = $6, note = $7, event_id = $8, updated_at = $9 WHERE user_id = $10 AND id = $11`,
				in.AccountID, in.Date, p.Amount, in.Description, p.CategoryID, merchant, in.Note, in.EventID, now, userID, kept[i]); err != nil {
				return err
			}
			continue
		}
		pid := NewID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO transactions (id, user_id, account_id, date, amount, description, category_id, merchant_id,
			note, event_id, split_id, split_position, needs_review, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 0, $13, $13)`,
			pid, userID, in.AccountID, in.Date, p.Amount, in.Description, p.CategoryID, merchant, in.Note, in.EventID, id, i, now); err != nil {
			return err
		}
		if i == 0 && occurrence != nil {
			// The recurring payment the split replaced stays posted, on its first part.
			if _, err := tx.ExecContext(ctx, `UPDATE occurrences SET transaction_id = $1 WHERE user_id = $2 AND id = $3`, pid, userID, *occurrence); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateSplit stores a split and its parts.
func (s *Store) CreateSplit(ctx context.Context, userID string, in SplitInput) (Split, error) {
	var sp Split
	err := s.write(ctx, func(tx *sql.Tx) error {
		id := NewID()
		if err := s.writeSplit(ctx, tx, userID, id, in, true); err != nil {
			return err
		}
		var err error
		sp, err = getSplit(ctx, tx, userID, id)
		return err
	})
	return sp, err
}

// UpdateSplit replaces a split as a whole with what merge makes of it: its
// parts are rebuilt.
func (s *Store) UpdateSplit(ctx context.Context, userID, id string, merge func(cur Split) (SplitInput, error)) (Split, error) {
	var sp Split
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getSplit(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if err := s.writeSplit(ctx, tx, userID, id, in, false); err != nil {
			return err
		}
		sp, err = getSplit(ctx, tx, userID, id)
		return err
	})
	return sp, err
}

// DeleteSplit deletes a split and its parts.
func (s *Store) DeleteSplit(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getSplit(ctx, tx, userID, id); err != nil {
			return err
		}
		for _, q := range []string{
			// A recurring payment the split replaced stays posted, with no
			// movement, as when a movement is deleted (issue #153).
			`UPDATE occurrences SET transaction_id = NULL WHERE user_id = $1
				AND transaction_id IN (SELECT id FROM transactions WHERE user_id = $1 AND split_id = $2)`,
			`DELETE FROM transactions WHERE user_id = $1 AND split_id = $2`,
			`DELETE FROM splits WHERE user_id = $1 AND id = $2`,
		} {
			if _, err := tx.ExecContext(ctx, q, userID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
