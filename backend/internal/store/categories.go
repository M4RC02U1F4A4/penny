package store

import (
	"context"
	"database/sql"
)

// System category keys: the server finds these categories by key, never by
// name.
const (
	SystemInvestmentFees = "investment_fees"
	SystemFees           = "fees"
)

// systemCategories are created with every user. Their names are fixed data
// of the product (the design names them), not interface text: they travel
// in exports like any category name.
var systemCategories = []struct{ key, name, color, icon string }{
	{SystemFees, "Commissioni", "#c026d3", "receipt"},
	{SystemInvestmentFees, "Spese di gestione", "#b45309", "settings"},
}

func insertSystemCategories(ctx context.Context, tx *sql.Tx, userID string) error {
	for i, c := range systemCategories {
		if _, err := tx.ExecContext(ctx, `INSERT INTO categories (id, user_id, name, name_key, color, icon, system_key, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			NewID(), userID, c.name, key(c.name), c.color, c.icon, c.key, 1000+i); err != nil {
			return err
		}
	}
	return nil
}
