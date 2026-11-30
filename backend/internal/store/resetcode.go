package store

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"time"
)

// ErrResetCodeInvalid is a reset code that does not match, has expired or
// belongs to a disabled user. It says nothing about which.
var ErrResetCodeInvalid = errors.New("reset code invalid")

// SetResetCode stores the hash of a new one-time code for a user, valid
// until expires; it replaces any previous code (issue #101).
func (s *Store) SetResetCode(ctx context.Context, userID, codeHash string, expires time.Time) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET reset_code_hash = $1, reset_code_expires = $2 WHERE id = $3`,
			codeHash, expires.UTC().Format(time.RFC3339), userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// UseResetCode sets a new password for the user named username when
// codeHash matches their unexpired code. The code is spent, every session
// ends and every API token is revoked: whoever held them may be the reason
// for the reset.
func (s *Store) UseResetCode(ctx context.Context, username, codeHash, passwordHash string) (User, error) {
	var u User
	err := s.write(ctx, func(tx *sql.Tx) error {
		var stored, expires sql.NullString
		var err error
		u, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE username_key = $1`, key(username)))
		if errors.Is(err, ErrNotFound) {
			return ErrResetCodeInvalid
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT reset_code_hash, reset_code_expires FROM users WHERE id = $1`, u.ID).Scan(&stored, &expires); err != nil {
			return err
		}
		if !stored.Valid || !expires.Valid || u.Disabled ||
			subtle.ConstantTimeCompare([]byte(stored.String), []byte(codeHash)) != 1 {
			return ErrResetCodeInvalid
		}
		until, err := time.Parse(time.RFC3339, expires.String)
		if err != nil || !s.now().Before(until) {
			return ErrResetCodeInvalid
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = $1, reset_code_hash = NULL, reset_code_expires = NULL WHERE id = $2`,
			passwordHash, u.ID); err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM sessions WHERE user_id = $1`, `DELETE FROM api_tokens WHERE user_id = $1`} {
			if _, err := tx.ExecContext(ctx, q, u.ID); err != nil {
				return err
			}
		}
		u.PasswordHash = passwordHash
		return nil
	})
	return u, err
}

// RevokeTokens deletes every API token of a user.
func (s *Store) RevokeTokens(ctx context.Context, userID string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM api_tokens WHERE user_id = $1`, userID)
		return err
	})
}
