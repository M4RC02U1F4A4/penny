package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Roles.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User is an account holder of the installation. The password hash never
// leaves the store's callers through JSON.
type User struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	Email       string  `json:"email"`
	Role        string  `json:"role"`
	Disabled    bool    `json:"disabled"`
	CreatedAt   string  `json:"created_at"`
	LastLoginAt *string `json:"last_login_at"`
	// Language is the interface language the user chose, or null for the
	// browser's (issue #154).
	Language *string `json:"language"`
	// Notifications is what the user wants to be told (issue #156).
	Notifications Notifications `json:"notifications"`
	// AvatarAt is when the profile picture last changed, absent without
	// one (issue #183): GET /me/avatar?v= with it refreshes a cached copy.
	// Only /me carries it: the administrator's list leaves it out.
	AvatarAt     *string `json:"avatar_at,omitempty"`
	PasswordHash string  `json:"-"`
}

// Notifications are the kinds of push notification a user receives: a
// payment to confirm, a budget over its amount, a budget above its pace.
type Notifications struct {
	Due  bool `json:"due"`
	Over bool `json:"over"`
	Pace bool `json:"pace"`
}

// NewUser is what creating a user takes.
type NewUser struct {
	Username     string
	DisplayName  string
	Email        string
	PasswordHash string
	Role         string
}

// userColumns are read from the users table under the alias u.
const userColumns = `u.id, u.username, u.display_name, u.email, u.role, u.disabled, u.created_at, u.last_login_at, u.password_hash, u.language, u.notify_due, u.notify_over, u.notify_pace,
	(SELECT av.updated_at FROM avatars av WHERE av.user_id = u.id)`

// scanUser reads userColumns, then into more the columns that follow them
// in a join.
func scanUser(row scanner, more ...any) (User, error) {
	var u User
	var disabled int
	var last, lang, avatar sql.NullString
	var due, over, pace int
	err := row.Scan(append([]any{&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Role, &disabled, &u.CreatedAt, &last, &u.PasswordHash, &lang, &due, &over, &pace, &avatar}, more...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.Disabled = disabled == 1
	u.LastLoginAt = strPtr(last)
	u.Language = strPtr(lang)
	u.AvatarAt = strPtr(avatar)
	u.Notifications = Notifications{Due: due == 1, Over: over == 1, Pace: pace == 1}
	return u, nil
}

// Registration tells who may create an account without an administrator.
type Registration string

const (
	RegistrationFirstUser Registration = "first_user"
	RegistrationOpen      Registration = "open"
	RegistrationClosed    Registration = "closed"
)

// CodeRegistrationClosed is the code of the answer to a registration
// while it is closed.
const CodeRegistrationClosed = "registration_closed"

const settingRegistration = "registration_open"

// Registration returns the state of self-registration.
func (s *Store) Registration(ctx context.Context) (Registration, error) {
	var r Registration
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		r, err = registration(ctx, tx)
		return err
	})
	return r, err
}

func registration(ctx context.Context, q querier) (Registration, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return RegistrationFirstUser, nil
	}
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = $1`, settingRegistration).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if v != "true" {
		return RegistrationClosed, nil
	}
	return RegistrationOpen, nil
}

// SetRegistrationOpen opens or closes self-registration.
func (s *Store) SetRegistrationOpen(ctx context.Context, open bool) error {
	v := "false"
	if open {
		v = "true"
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, settingRegistration, v)
		return err
	})
}

// Register creates a user on their own: the first one becomes the
// administrator, the others need registration to be open.
func (s *Store) Register(ctx context.Context, in NewUser) (User, error) {
	var u User
	err := s.write(ctx, func(tx *sql.Tx) error {
		r, err := registration(ctx, tx)
		if err != nil {
			return err
		}
		switch r {
		case RegistrationFirstUser:
			in.Role = RoleAdmin
		case RegistrationOpen:
			in.Role = RoleUser
		default:
			return conflict(CodeRegistrationClosed, "registration is closed")
		}
		u, err = s.createUser(ctx, tx, in)
		return err
	})
	return u, err
}

// CreateUser creates a user (the administrator's way).
func (s *Store) CreateUser(ctx context.Context, in NewUser) (User, error) {
	var u User
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		u, err = s.createUser(ctx, tx, in)
		return err
	})
	return u, err
}

func (s *Store) createUser(ctx context.Context, tx *sql.Tx, in NewUser) (User, error) {
	id := NewID()
	_, err := tx.ExecContext(ctx, `INSERT INTO users (id, username, username_key, display_name, email, password_hash, role, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, in.Username, key(in.Username), in.DisplayName, in.Email, in.PasswordHash, in.Role, s.stamp())
	if isUnique(err, "username_key") {
		return User{}, conflict("username_taken", "this username is taken")
	}
	if err != nil {
		return User{}, err
	}
	if err := ensureSystemCategories(ctx, tx, id); err != nil {
		return User{}, err
	}
	return scanUser(tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE id = $1`, id))
}

// UserByID returns a user.
func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE id = $1`, id))
}

// UserByUsername returns a user by username, case-insensitively.
func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE username_key = $1`, key(username)))
}

// ListUsers returns every user, oldest first. It carries no data of theirs.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users u ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UserPatch changes some fields of a user; nil leaves a field alone.
type UserPatch struct {
	DisplayName  *string
	Email        *string
	Role         *string
	Disabled     *bool
	PasswordHash *string
	// SetLanguage applies Language, which may be nil.
	SetLanguage bool
	Language    *string
	// Due, Over and Pace change one kind of notification each.
	Due, Over, Pace *bool
}

// UpdateUser applies p. Leaving the installation without an active
// administrator is refused with last_admin. Disabling a user or changing
// their password ends their sessions.
func (s *Store) UpdateUser(ctx context.Context, id string, p UserPatch) (User, error) {
	var u User
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE id = $1`, id))
		if err != nil {
			return err
		}
		losesAdmin := cur.Role == RoleAdmin && !cur.Disabled &&
			((p.Role != nil && *p.Role != RoleAdmin) || (p.Disabled != nil && *p.Disabled))
		if losesAdmin {
			if err := ensureAnotherAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		if p.DisplayName != nil {
			cur.DisplayName = *p.DisplayName
		}
		if p.Email != nil {
			cur.Email = *p.Email
		}
		if p.Role != nil {
			cur.Role = *p.Role
		}
		if p.Disabled != nil {
			cur.Disabled = *p.Disabled
		}
		if p.PasswordHash != nil {
			cur.PasswordHash = *p.PasswordHash
		}
		if p.SetLanguage {
			cur.Language = p.Language
		}
		for _, f := range []struct {
			to  *bool
			dst *bool
		}{{p.Due, &cur.Notifications.Due}, {p.Over, &cur.Notifications.Over}, {p.Pace, &cur.Notifications.Pace}} {
			if f.to != nil {
				*f.dst = *f.to
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET display_name = $1, email = $2, role = $3, disabled = $4, password_hash = $5, language = $6,
			notify_due = $7, notify_over = $8, notify_pace = $9 WHERE id = $10`,
			cur.DisplayName, cur.Email, cur.Role, b2i(cur.Disabled), cur.PasswordHash, cur.Language,
			b2i(cur.Notifications.Due), b2i(cur.Notifications.Over), b2i(cur.Notifications.Pace), id); err != nil {
			return err
		}
		if (p.Disabled != nil && *p.Disabled) || p.PasswordHash != nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
				return err
			}
		}
		// A disabled user's browsers stop receiving notifications too
		// (issue #210).
		if p.Disabled != nil && *p.Disabled {
			if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1`, id); err != nil {
				return err
			}
		}
		u = cur
		return nil
	})
	return u, err
}

func ensureAnotherAdmin(ctx context.Context, q querier, id string) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0 AND id <> $1`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return conflict("last_admin", "the installation needs an active administrator")
	}
	return nil
}

// DeleteUser deletes a user and everything they own.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		cur, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE id = $1`, id))
		if err != nil {
			return err
		}
		if cur.Role == RoleAdmin && !cur.Disabled {
			if err := ensureAnotherAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id)
		return err
	})
}

// TouchLogin records a successful login.
func (s *Store) TouchLogin(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE users SET last_login_at = $1 WHERE id = $2`, s.stamp(), id)
		return err
	})
}

// CreateSession stores a session by the hash of its token.
func (s *Store) CreateSession(ctx context.Context, userID, hash string, ttl time.Duration) error {
	now := s.now().UTC()
	return s.write(ctx, func(tx *sql.Tx) error {
		// Expired sessions go when a new one is made: no separate job.
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < $1`, now.Format(time.RFC3339)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES ($1, $2, $3, $4)`,
			hash, userID, now.Format(time.RFC3339), now.Add(ttl).Format(time.RFC3339))
		return err
	})
}

// SessionUser returns the active user of a live session.
func (s *Store) SessionUser(ctx context.Context, hash string) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+`
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`, hash, s.stamp()))
	if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, ErrNotFound
	}
	return u, nil
}

// DeleteSession ends one session.
func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash)
		return err
	})
}
