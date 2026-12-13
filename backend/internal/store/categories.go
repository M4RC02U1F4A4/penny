package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// systemCategories are created with every user: Investimenti, Spese di
// gestione under it, and Cashback, found by their system key (package
// ledger), never by name. Their names are fixed data of the product (the
// design names them), not interface text: they travel in exports like any
// category name. Investimenti and Spese di gestione are assigned by the
// server only; Cashback can be picked by hand too (ledger.Assignable).
// adopt: an installation older than the system category may have an
// ordinary top-level category with its name, which becomes the system one,
// movements and all.
var systemCategories = []struct {
	key, name, color, icon, parent string
	adopt                          bool
}{
	{ledger.KeyInvestments, "Investimenti", "#0d9488", "trending-up", "", false},
	{ledger.KeyInvestmentFees, "Spese di gestione", "#b45309", "settings", ledger.KeyInvestments, false},
	{ledger.KeyCashback, "Cashback", "#10a861", "percent", "", true},
}

// adoptedBy is the key of the system category that adopts an ordinary
// category with this name, or "".
func adoptedBy(name string) string {
	for _, c := range systemCategories {
		if c.adopt && key(c.name) == key(name) {
			return c.key
		}
	}
	return ""
}

// adoptable finds the ordinary top-level category named like the system
// category c, when c adopts one.
func adoptable(ctx context.Context, q querier, userID, name string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM categories WHERE user_id = $1 AND name_key = $2 AND system_key IS NULL AND parent_id IS NULL`,
		userID, key(name)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// ensureSystemCategories gives a user the system categories they miss and
// puts each under its parent. It runs at sign-up and, for every user, when
// the store opens, so an installation older than a system category gets it.
// A missing one whose name the user already took gets the name followed by
// " (automatica)".
func ensureSystemCategories(ctx context.Context, tx *sql.Tx, userID string) error {
	ids := map[string]string{}
	for i, c := range systemCategories {
		id, err := categoryBySystemKey(ctx, tx, userID, c.key)
		if errors.Is(err, ErrNotFound) && c.adopt {
			if id, err = adoptable(ctx, tx, userID, c.name); err == nil {
				_, err = tx.ExecContext(ctx, `UPDATE categories SET system_key = $1 WHERE id = $2 AND user_id = $3`, c.key, id, userID)
			}
		}
		if errors.Is(err, ErrNotFound) {
			name := c.name
			var taken int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE user_id = $1 AND name_key = $2`, userID, key(name)).Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				name += " (automatica)"
			}
			id = NewID()
			_, err = tx.ExecContext(ctx, `INSERT INTO categories (id, user_id, name, name_key, color, icon, system_key, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, userID, name, key(name), c.color, c.icon, c.key, 1000+i)
		}
		if err != nil {
			return err
		}
		ids[c.key] = id
		var parent *string
		if c.parent != "" {
			p := ids[c.parent]
			parent = &p
		}
		if _, err := tx.ExecContext(ctx, `UPDATE categories SET parent_id = $1 WHERE id = $2 AND user_id = $3`, parent, id, userID); err != nil {
			return err
		}
	}
	return nil
}

// ensureAllSystemCategories runs ensureSystemCategories for every user.
func ensureAllSystemCategories(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM users`)
	if err != nil {
		return err
	}
	var users []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		users = append(users, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range users {
		if err := ensureSystemCategories(ctx, tx, u); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Category is a category with its use.
type Category struct {
	ID               string      `json:"id"`
	Name             string      `json:"name"`
	Color            string      `json:"color"`
	Icon             string      `json:"icon"`
	ParentID         *string     `json:"parent_id"`
	SystemKey        *string     `json:"system_key"`
	SortOrder        int         `json:"sort_order"`
	TransactionCount int         `json:"transaction_count"`
	LastUsed         *civil.Date `json:"last_used"`
}

// CategoryInput is a new category, or the whole of an edited one.
type CategoryInput struct {
	Name      string
	Color     string
	Icon      string
	ParentID  *string
	SortOrder int
}

const categoryColumns = `c.id, c.name, c.color, c.icon, c.parent_id, c.system_key, c.sort_order`

// categorySelect is the categories with their use, counted over the user's
// transactions: for what the API returns.
const categorySelect = `SELECT ` + categoryColumns + `, COALESCE(u.n, 0), u.last
	FROM categories c
	LEFT JOIN (SELECT category_id, COUNT(*) AS n, MAX(date) AS last FROM transactions WHERE user_id = $1 GROUP BY category_id) u
		ON u.category_id = c.id
	WHERE c.user_id = $1`

func scanCategory(row interface{ Scan(...any) error }) (Category, error) {
	var c Category
	var parent, system sql.NullString
	var last sql.NullString
	err := row.Scan(&c.ID, &c.Name, &c.Color, &c.Icon, &parent, &system, &c.SortOrder, &c.TransactionCount, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		return Category{}, err
	}
	c.ParentID, c.SystemKey = strPtr(parent), strPtr(system)
	if last.Valid {
		d, err := civil.Parse(last.String)
		if err != nil {
			return Category{}, err
		}
		c.LastUsed = &d
	}
	return c, nil
}

// ListCategories returns the user's categories: parents in their order, each
// followed by its children in theirs.
func (s *Store) ListCategories(ctx context.Context, userID string) ([]Category, error) {
	return listCategories(ctx, s.db, userID)
}

func listCategories(ctx context.Context, q querier, userID string) ([]Category, error) {
	all, err := queryAll(ctx, q, scanCategory, categorySelect+` ORDER BY c.sort_order, c.name, c.id`, userID)
	if err != nil {
		return nil, err
	}
	children := map[string][]Category{}
	for _, c := range all {
		if c.ParentID != nil {
			children[*c.ParentID] = append(children[*c.ParentID], c)
		}
	}
	out := make([]Category, 0, len(all))
	for _, p := range all {
		if p.ParentID == nil {
			out = append(out, p)
			out = append(out, children[p.ID]...)
		}
	}
	return out, nil
}

// categoryByID is the query of getCategory: one category without its use
// (TransactionCount 0, LastUsed nil), so the checks that look a category up
// for every row of a batch do not read the user's transactions (issue
// #213).
const categoryByID = `SELECT ` + categoryColumns + `, 0, NULL FROM categories c WHERE c.user_id = $1 AND c.id = $2`

func getCategory(ctx context.Context, q querier, userID, id string) (Category, error) {
	return scanCategory(q.QueryRowContext(ctx, categoryByID, userID, id))
}

// GetCategory returns one category with its use.
func (s *Store) GetCategory(ctx context.Context, userID, id string) (Category, error) {
	return scanCategory(s.db.QueryRowContext(ctx, categorySelect+` AND c.id = $2`, userID, id))
}

// categoryBySystemKey returns the id of the user's system category with
// that key.
func categoryBySystemKey(ctx context.Context, q querier, userID, key string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM categories WHERE user_id = $1 AND system_key = $2`, userID, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func errSystemLocked() error {
	return conflict("system_category_locked", "the name and place of a system category are fixed")
}

func errDepth() error {
	return invalid("parent_id", "category_depth_exceeded", "categories have at most two levels")
}

// checkParent enforces two levels: the parent is a top category, not a
// system one, and not the category itself; a category with children cannot
// get a parent.
func checkParent(ctx context.Context, q querier, userID, id string, parentID *string) error {
	if parentID == nil {
		return nil
	}
	if *parentID == id {
		return errDepth()
	}
	p, err := getCategory(ctx, q, userID, *parentID)
	if err != nil {
		return err
	}
	if p.SystemKey != nil {
		return errSystemLocked()
	}
	if p.ParentID != nil {
		return errDepth()
	}
	if id != "" {
		var n int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE user_id = $1 AND parent_id = $2`, userID, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errDepth()
		}
	}
	return nil
}

func categoryNameConflict(err error) error {
	if isUnique(err, "categories.name_key") {
		return conflict("name_taken", "a category with this name exists")
	}
	return err
}

// CreateCategory adds a category.
func (s *Store) CreateCategory(ctx context.Context, userID string, in CategoryInput) (Category, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "categories", limits.Categories); err != nil {
			return err
		}
		if err := checkParent(ctx, tx, userID, "", in.ParentID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO categories (id, user_id, name, name_key, color, icon, parent_id, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, userID, in.Name, key(in.Name), in.Color, in.Icon, in.ParentID, in.SortOrder)
		return categoryNameConflict(err)
	})
	if err != nil {
		return Category{}, err
	}
	return s.GetCategory(ctx, userID, id)
}

// UpdateCategory replaces the editable fields of a category with what merge
// makes of the current ones, read in the same write transaction. A system
// category keeps its name and its place.
func (s *Store) UpdateCategory(ctx context.Context, userID, id string, merge func(cur Category) (CategoryInput, error)) (Category, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getCategory(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if cur.SystemKey != nil {
			if in.Name != cur.Name || !sameID(in.ParentID, cur.ParentID) {
				return errSystemLocked()
			}
		} else if err := checkParent(ctx, tx, userID, id, in.ParentID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE categories SET name = $1, name_key = $2, color = $3, icon = $4, parent_id = $5, sort_order = $6
			WHERE id = $7 AND user_id = $8`, in.Name, key(in.Name), in.Color, in.Icon, in.ParentID, in.SortOrder, id, userID)
		return categoryNameConflict(err)
	})
	if err != nil {
		return Category{}, err
	}
	return s.GetCategory(ctx, userID, id)
}

// DeleteCategory deletes a category and its subcategories, moving what used
// them (transactions, transfer fees, recurring series) to moveTo, or to no
// category when moveTo is nil.
func (s *Store) DeleteCategory(ctx context.Context, userID, id string, moveTo *string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getCategory(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if cur.SystemKey != nil {
			return errSystemLocked()
		}
		if moveTo != nil {
			target, err := getCategory(ctx, tx, userID, *moveTo)
			if err != nil {
				return err
			}
			if target.ID == id || (target.ParentID != nil && *target.ParentID == id) {
				return invalid("move_to", "invalid", "the target is deleted with the category")
			}
			if target.SystemKey != nil {
				return invalid("move_to", "category_not_assignable", "this category is assigned by the server only")
			}
		}
		ids := []any{userID, id}
		children, err := queryAll(ctx, tx, scanString, `SELECT id FROM categories WHERE user_id = $1 AND parent_id = $2`, userID, id)
		if err != nil {
			return err
		}
		for _, c := range append(children, id) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM budgets WHERE user_id = $1 AND category_id = $2`, userID, c); err != nil {
				return err
			}
			for _, q := range []string{
				`UPDATE transactions SET category_id = $1 WHERE user_id = $2 AND category_id = $3`,
				`UPDATE transfers SET fee_category_id = $1 WHERE user_id = $2 AND fee_category_id = $3`,
				`UPDATE series SET category_id = $1 WHERE user_id = $2 AND category_id = $3`,
			} {
				if _, err := tx.ExecContext(ctx, q, moveTo, userID, c); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE user_id = $1 AND parent_id = $2`, ids...); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM categories WHERE user_id = $1 AND id = $2`, ids...)
		return err
	})
}

func sameID(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
