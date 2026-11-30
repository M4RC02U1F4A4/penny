package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Token scopes.
const (
	ScopeRead      = "read"
	ScopeReadWrite = "read-write"
)

// Token is an API token as lists show it: never the token itself.
type Token struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Scope      string  `json:"scope"`
	Hint       string  `json:"hint"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

// lastUsedResolution: last_used_at is written at most this often, so a
// script polling every few seconds does not turn reads into writes.
const lastUsedResolution = time.Minute

const tokenColumns = `id, name, scope, hint, created_at, last_used_at`

func scanToken(row interface{ Scan(...any) error }) (Token, error) {
	var t Token
	var last sql.NullString
	err := row.Scan(&t.ID, &t.Name, &t.Scope, &t.Hint, &t.CreatedAt, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, ErrNotFound
	}
	if last.Valid {
		t.LastUsedAt = &last.String
	}
	return t, err
}

// CreateToken stores a token by its hash.
func (s *Store) CreateToken(ctx context.Context, userID, name, scope, hash, hint string) (Token, error) {
	t := Token{ID: NewID(), Name: name, Scope: scope, Hint: hint, CreatedAt: s.stamp()}
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "api_tokens", limits.Tokens); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO api_tokens (id, user_id, name, scope, token_hash, hint, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, t.ID, userID, name, scope, hash, hint, t.CreatedAt)
		return err
	})
	return t, err
}

// ListTokens returns a user's tokens, newest first.
func (s *Store) ListTokens(ctx context.Context, userID string) ([]Token, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+tokenColumns+` FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteToken revokes a token of the user.
func (s *Store) DeleteToken(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = $1 AND user_id = $2`, id, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// TokenUser returns the active user owning a token and the token, and notes
// its use.
func (s *Store) TokenUser(ctx context.Context, hash string) (User, Token, error) {
	row := s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.display_name, u.email, u.role, u.disabled, u.created_at, u.last_login_at, u.password_hash,
			t.id, t.name, t.scope, t.hint, t.created_at, t.last_used_at
		FROM api_tokens t JOIN users u ON u.id = t.user_id WHERE t.token_hash = $1`, hash)
	var u User
	var t Token
	var disabled int
	var lastLogin, lastUsed sql.NullString
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Role, &disabled, &u.CreatedAt, &lastLogin, &u.PasswordHash,
		&t.ID, &t.Name, &t.Scope, &t.Hint, &t.CreatedAt, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && disabled == 1) {
		return User{}, Token{}, ErrNotFound
	}
	if err != nil {
		return User{}, Token{}, err
	}
	if lastLogin.Valid {
		u.LastLoginAt = &lastLogin.String
	}
	now := s.now().UTC()
	if lastUsed.Valid {
		if prev, perr := time.Parse(time.RFC3339, lastUsed.String); perr == nil && now.Sub(prev) < lastUsedResolution {
			t.LastUsedAt = &lastUsed.String
			return u, t, nil
		}
	}
	stamp := now.Format(time.RFC3339)
	t.LastUsedAt = &stamp
	err = s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = $1 WHERE id = $2`, stamp, t.ID)
		return err
	})
	return u, t, err
}
