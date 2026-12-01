package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// PushKey returns the server's VAPID private key, made with make the first
// time: browsers accept messages only from the key they subscribed with,
// so it never changes.
func (s *Store) PushKey(ctx context.Context, make func() (string, error)) (string, error) {
	var key string
	err := s.write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT private_key FROM push_keys WHERE id = 1`).Scan(&key)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if key, err = make(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO push_keys (id, private_key, created_at) VALUES (1, $1, $2)`, key, s.stamp())
		return err
	})
	return key, err
}

// PushSubscription is a device that receives a user's notifications.
type PushSubscription struct {
	ID        string  `json:"id"`
	Endpoint  string  `json:"endpoint"`
	Label     string  `json:"label"`
	Language  *string `json:"language"`
	CreatedAt string  `json:"created_at"`
	P256dh    string  `json:"-"`
	Auth      string  `json:"-"`
	Origin    string  `json:"-"`
}

// NewPushSubscription is what a browser sends when it subscribes.
type NewPushSubscription struct {
	Endpoint string
	P256dh   string
	Auth     string
	Label    string
	Language *string
	Origin   string
}

const pushColumns = `id, endpoint, label, language, created_at, p256dh, auth, origin`

func scanPush(row interface{ Scan(...any) error }) (PushSubscription, error) {
	var p PushSubscription
	var lang sql.NullString
	err := row.Scan(&p.ID, &p.Endpoint, &p.Label, &lang, &p.CreatedAt, &p.P256dh, &p.Auth, &p.Origin)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.Language = strPtr(lang)
	return p, err
}

// AddPushSubscription stores a device. An endpoint is one browser profile:
// subscribing it again replaces the old one, whoever it belonged to.
func (s *Store) AddPushSubscription(ctx context.Context, userID string, in NewPushSubscription) (PushSubscription, error) {
	var out PushSubscription
	err := s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, in.Endpoint); err != nil {
			return err
		}
		if err := belowLimit(ctx, tx, userID, "push_subscriptions", limits.PushSubscriptions); err != nil {
			return err
		}
		id := NewID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, label, language, origin, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, userID, in.Endpoint, in.P256dh, in.Auth, in.Label, in.Language, in.Origin, s.stamp()); err != nil {
			return err
		}
		var err error
		out, err = scanPush(tx.QueryRowContext(ctx, `SELECT `+pushColumns+` FROM push_subscriptions WHERE id = $1`, id))
		return err
	})
	return out, err
}

// ListPushSubscriptions returns a user's devices, oldest first.
func (s *Store) ListPushSubscriptions(ctx context.Context, userID string) ([]PushSubscription, error) {
	return queryAll(ctx, s.db, scanPush, `SELECT `+pushColumns+` FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at, id`, userID)
}

// DeletePushSubscription forgets one of a user's devices.
func (s *Store) DeletePushSubscription(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND id = $2`, userID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ForgetPushEndpoint forgets a device its push service says is gone.
func (s *Store) ForgetPushEndpoint(ctx context.Context, endpoint string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
		return err
	})
}

// PushUser is a user with devices to notify, and what they want to hear.
type PushUser struct {
	UserID        string
	Language      *string
	Notifications Notifications
	Devices       []PushSubscription
}

// PushUsers returns the users that have at least one device.
func (s *Store) PushUsers(ctx context.Context) ([]PushUser, error) {
	type row struct {
		user PushUser
		dev  PushSubscription
	}
	rows, err := queryAll(ctx, s.db, func(r interface{ Scan(...any) error }) (row, error) {
		var x row
		var lang, plang sql.NullString
		var due, over, pace int
		err := r.Scan(&x.user.UserID, &lang, &due, &over, &pace, &x.dev.ID, &x.dev.Endpoint, &x.dev.Label, &plang, &x.dev.CreatedAt, &x.dev.P256dh, &x.dev.Auth, &x.dev.Origin)
		x.user.Language, x.dev.Language = strPtr(lang), strPtr(plang)
		x.user.Notifications = Notifications{Due: due == 1, Over: over == 1, Pace: pace == 1}
		return x, err
	}, `SELECT u.id, u.language, u.notify_due, u.notify_over, u.notify_pace,
		p.id, p.endpoint, p.label, p.language, p.created_at, p.p256dh, p.auth, p.origin
		FROM push_subscriptions p JOIN users u ON u.id = p.user_id WHERE u.disabled = 0 ORDER BY u.id, p.created_at, p.id`)
	if err != nil {
		return nil, err
	}
	var out []PushUser
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].UserID != r.user.UserID {
			out = append(out, r.user)
		}
		last := &out[len(out)-1]
		last.Devices = append(last.Devices, r.dev)
	}
	return out, nil
}

// PushSent says whether a notification of a kind and ref already went out
// to the user.
func (s *Store) PushSent(ctx context.Context, userID, kind, ref string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_sent WHERE user_id = $1 AND kind = $2 AND ref = $3`, userID, kind, ref).Scan(&n)
	return n > 0, err
}

// MarkPushSent records a notification and says whether it is new: false
// when one with the same kind and ref already went out.
func (s *Store) MarkPushSent(ctx context.Context, userID, kind, ref string, on civil.Date) (bool, error) {
	var fresh bool
	err := s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO push_sent (user_id, kind, ref, sent_on) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, userID, kind, ref, on)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		fresh = n == 1
		return err
	})
	return fresh, err
}

// ForgetPushSentBefore drops the record of what went out before a day: a
// due date or a budget period that old does not come back.
func (s *Store) ForgetPushSentBefore(ctx context.Context, day civil.Date) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM push_sent WHERE sent_on < $1`, day)
		return err
	})
}
