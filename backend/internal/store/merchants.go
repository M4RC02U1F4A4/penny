package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Merchant is a merchant with its use.
type Merchant struct {
	ID               string      `json:"id"`
	Name             string      `json:"name"`
	TransactionCount int         `json:"transaction_count"`
	LastUsed         *civil.Date `json:"last_used"`
	// LastCategoryID is the category of the merchant's latest movement that
	// has one, split parts, transfer legs and cashback left out (issue #155).
	LastCategoryID *string `json:"last_category_id"`
}

const merchantSelect = `SELECT m.id, m.name, COALESCE(u.n, 0), u.last,
	(SELECT t.category_id FROM transactions t WHERE t.user_id = $1 AND t.merchant_id = m.id AND t.category_id IS NOT NULL
		AND t.split_id IS NULL AND t.transfer_id IS NULL AND t.cashback_of IS NULL
		ORDER BY t.date DESC, t.created_at DESC, t.id DESC LIMIT 1)
	FROM merchants m
	LEFT JOIN (SELECT merchant_id, COUNT(*) AS n, MAX(date) AS last FROM transactions WHERE user_id = $1 GROUP BY merchant_id) u
		ON u.merchant_id = m.id
	WHERE m.user_id = $1`

func scanMerchant(row interface{ Scan(...any) error }) (Merchant, error) {
	var m Merchant
	var last, cat sql.NullString
	err := row.Scan(&m.ID, &m.Name, &m.TransactionCount, &last, &cat)
	if errors.Is(err, sql.ErrNoRows) {
		return Merchant{}, ErrNotFound
	}
	if err != nil {
		return Merchant{}, err
	}
	if last.Valid {
		d, err := civil.Parse(last.String)
		if err != nil {
			return Merchant{}, err
		}
		m.LastUsed = &d
	}
	m.LastCategoryID = strPtr(cat)
	return m, nil
}

// ListMerchants returns the user's merchants by name.
func (s *Store) ListMerchants(ctx context.Context, userID string) ([]Merchant, error) {
	rows, err := s.db.QueryContext(ctx, merchantSelect+` ORDER BY m.name_key, m.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Merchant{}
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMerchant returns one merchant.
func (s *Store) GetMerchant(ctx context.Context, userID, id string) (Merchant, error) {
	return scanMerchant(s.db.QueryRowContext(ctx, merchantSelect+` AND m.id = $2`, userID, id))
}

func merchantNameConflict(err error) error {
	if isUnique(err, "merchants.name_key") {
		return conflict("name_taken", "a merchant with this name exists")
	}
	return err
}

// CreateMerchant adds a merchant.
func (s *Store) CreateMerchant(ctx context.Context, userID, name string) (Merchant, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "merchants", limits.Merchants); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO merchants (id, user_id, name, name_key, created_at) VALUES ($1, $2, $3, $4, $5)`,
			id, userID, name, key(name), s.stamp())
		return merchantNameConflict(err)
	})
	if err != nil {
		return Merchant{}, err
	}
	return s.GetMerchant(ctx, userID, id)
}

// RenameMerchant changes a merchant's name.
func (s *Store) RenameMerchant(ctx context.Context, userID, id, name string) (Merchant, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE merchants SET name = $1, name_key = $2 WHERE id = $3 AND user_id = $4`, name, key(name), id, userID)
		if err != nil {
			return merchantNameConflict(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return Merchant{}, err
	}
	return s.GetMerchant(ctx, userID, id)
}

// MergeMerchant moves everything of merchant id (transactions, recurring
// series) to into, and deletes id.
func (s *Store) MergeMerchant(ctx context.Context, userID, id, into string) (Merchant, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		for _, m := range []string{id, into} {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM merchants WHERE id = $1 AND user_id = $2`, m, userID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return ErrNotFound
			}
		}
		if id == into {
			return invalid("into", "invalid", "a merchant cannot be merged into itself")
		}
		for _, q := range []string{
			`UPDATE transactions SET merchant_id = $1 WHERE user_id = $2 AND merchant_id = $3`,
			`UPDATE series SET merchant_id = $1 WHERE user_id = $2 AND merchant_id = $3`,
			`UPDATE splits SET merchant_id = $1 WHERE user_id = $2 AND merchant_id = $3`,
		} {
			if _, err := tx.ExecContext(ctx, q, into, userID, id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM merchants WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
	if err != nil {
		return Merchant{}, err
	}
	return s.GetMerchant(ctx, userID, into)
}

// DeleteMerchant deletes a merchant. What used it stays without one; where
// there is no description the merchant's name takes its place, because it
// was all that told what the movement is (issue #275).
func (s *Store) DeleteMerchant(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM merchants WHERE id = $1 AND user_id = $2`, id, userID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		for _, table := range []string{"transactions", "series", "splits"} {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET merchant_id = NULL,
				description = CASE WHEN description = '' THEN $1 ELSE description END WHERE user_id = $2 AND merchant_id = $3`, name, userID, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM merchants WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

// resolveMerchant returns the id of the user's merchant with this name,
// creating it when missing.
func (s *Store) resolveMerchant(ctx context.Context, tx *sql.Tx, userID, name string) (string, error) {
	name = strings.TrimSpace(name)
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM merchants WHERE user_id = $1 AND name_key = $2`, userID, key(name)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err := belowLimit(ctx, tx, userID, "merchants", limits.Merchants); err != nil {
		return "", err
	}
	id = NewID()
	_, err = tx.ExecContext(ctx, `INSERT INTO merchants (id, user_id, name, name_key, created_at) VALUES ($1, $2, $3, $4, $5)`,
		id, userID, name, key(name), s.stamp())
	return id, err
}
