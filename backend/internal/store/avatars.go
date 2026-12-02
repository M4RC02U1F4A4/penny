package store

import (
	"context"
	"database/sql"
	"errors"
)

// Avatar is a user's profile picture (issue #183).
type Avatar struct {
	ContentType string
	Data        []byte
	UpdatedAt   string
}

// SetAvatar stores or replaces a user's picture.
func (s *Store) SetAvatar(ctx context.Context, userID, contentType string, data []byte) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO avatars (user_id, content_type, data, updated_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id) DO UPDATE SET content_type = excluded.content_type, data = excluded.data, updated_at = excluded.updated_at`,
			userID, contentType, data, s.stamp())
		return err
	})
}

// UserAvatar returns a user's picture, ErrNotFound without one.
func (s *Store) UserAvatar(ctx context.Context, userID string) (Avatar, error) {
	var a Avatar
	err := s.db.QueryRowContext(ctx, `SELECT content_type, data, updated_at FROM avatars WHERE user_id = $1`, userID).
		Scan(&a.ContentType, &a.Data, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// DeleteAvatar removes a user's picture; none is not an error.
func (s *Store) DeleteAvatar(ctx context.Context, userID string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM avatars WHERE user_id = $1`, userID)
		return err
	})
}
