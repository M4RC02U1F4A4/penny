package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Event states, from its dates and today.
const (
	EventUpcoming = "upcoming"
	EventOngoing  = "ongoing"
	EventEnded    = "ended"
)

// EventCategory is what an event spent in one top category (nil: no
// category), net of refunds.
type EventCategory struct {
	CategoryID *string `json:"category_id"`
	Spent      int64   `json:"spent"`
}

// Event is a budget for expenses of any category put in it by hand (issue
// #136). Its dates are a reminder: they never choose transactions. Spent,
// TransactionCount, State and Categories are computed.
type Event struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Amount           int64           `json:"amount"`
	Start            *civil.Date     `json:"start"`
	End              *civil.Date     `json:"end"`
	Icon             string          `json:"icon"`
	Color            string          `json:"color"`
	Archived         bool            `json:"archived"`
	ArchivedOn       *civil.Date     `json:"archived_on"`
	CreatedAt        string          `json:"created_at"`
	UpdatedAt        string          `json:"updated_at"`
	Spent            int64           `json:"spent"`
	TransactionCount int             `json:"transaction_count"`
	State            string          `json:"state"`
	Categories       []EventCategory `json:"categories"`
}

// EventInput is a whole event.
type EventInput struct {
	Name     string
	Amount   int64
	Start    *civil.Date
	End      *civil.Date
	Icon     string
	Color    string
	Archived bool
}

func eventState(start, end *civil.Date, today civil.Date) string {
	switch {
	case start != nil && *start > today:
		return EventUpcoming
	case end != nil && *end < today:
		return EventEnded
	default:
		return EventOngoing
	}
}

const eventColumns = `id, name, amount, start, end_date, icon, color, archived_on, created_at, updated_at`

func scanEvent(row interface{ Scan(...any) error }) (Event, error) {
	var e Event
	var start, end, archived sql.NullString
	err := row.Scan(&e.ID, &e.Name, &e.Amount, &start, &end, &e.Icon, &e.Color, &archived, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}
	if e.Start, err = datePtr(start); err != nil {
		return Event{}, err
	}
	if e.End, err = datePtr(end); err != nil {
		return Event{}, err
	}
	if e.ArchivedOn, err = datePtr(archived); err != nil {
		return Event{}, err
	}
	e.Archived = e.ArchivedOn != nil
	return e, nil
}

// withSpent fills the computed fields of the events.
func withSpent(ctx context.Context, q querier, userID string, es []Event, today civil.Date) error {
	type row struct {
		event    string
		category *string
		net      int64
		n        int
	}
	rows, err := queryAll(ctx, q, func(r scanner) (row, error) {
		var x row
		var cat sql.NullString
		err := r.Scan(&x.event, &cat, &x.net, &x.n)
		x.category = strPtr(cat)
		return x, err
	}, `SELECT t.event_id, COALESCE(c.parent_id, c.id), SUM(CASE WHEN t.draft = 0 THEN t.amount ELSE 0 END), COUNT(*)
		FROM transactions t LEFT JOIN categories c ON c.id = t.category_id
		WHERE t.user_id = $1 AND t.event_id IS NOT NULL GROUP BY t.event_id, COALESCE(c.parent_id, c.id)`, userID)
	if err != nil {
		return err
	}
	by := map[string][]row{}
	for _, x := range rows {
		by[x.event] = append(by[x.event], x)
	}
	for i := range es {
		e := &es[i]
		e.State = eventState(e.Start, e.End, today)
		e.Categories = []EventCategory{}
		for _, x := range by[e.ID] {
			e.Spent -= x.net
			e.TransactionCount += x.n
			if x.net != 0 {
				e.Categories = append(e.Categories, EventCategory{CategoryID: x.category, Spent: -x.net})
			}
		}
		sort.SliceStable(e.Categories, func(a, b int) bool { return e.Categories[a].Spent > e.Categories[b].Spent })
	}
	return nil
}

func listEvents(ctx context.Context, q querier, userID string, archived bool, today civil.Date) ([]Event, error) {
	query := `SELECT ` + eventColumns + ` FROM events WHERE user_id = $1`
	if !archived {
		query += ` AND archived_on IS NULL`
	}
	es, err := queryAll(ctx, q, scanEvent, query+` ORDER BY COALESCE(start, created_at) DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	return es, withSpent(ctx, q, userID, es, today)
}

// ListEvents returns the user's events, the archived ones too when asked,
// the latest first.
func (s *Store) ListEvents(ctx context.Context, userID string, archived bool, today civil.Date) ([]Event, error) {
	return listEvents(ctx, s.db, userID, archived, today)
}

func getEventRow(ctx context.Context, q querier, userID, id string) (Event, error) {
	return scanEvent(q.QueryRowContext(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 AND user_id = $2`, id, userID))
}

// GetEvent returns one event with its figures.
func (s *Store) GetEvent(ctx context.Context, userID, id string, today civil.Date) (Event, error) {
	e, err := getEventRow(ctx, s.db, userID, id)
	if err != nil {
		return Event{}, err
	}
	es := []Event{e}
	if err := withSpent(ctx, s.db, userID, es, today); err != nil {
		return Event{}, err
	}
	return es[0], nil
}

// CreateEvent adds an event.
func (s *Store) CreateEvent(ctx context.Context, userID string, in EventInput, today civil.Date) (Event, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "events", limits.Events); err != nil {
			return err
		}
		var archived *civil.Date
		if in.Archived {
			archived = &today
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO events (id, user_id, name, amount, start, end_date, icon, color, archived_on, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`, id, userID, in.Name, in.Amount, in.Start, in.End, in.Icon, in.Color, archived, s.stamp())
		return err
	})
	if err != nil {
		return Event{}, err
	}
	return s.GetEvent(ctx, userID, id, today)
}

// UpdateEvent replaces an event with what merge makes of it.
func (s *Store) UpdateEvent(ctx context.Context, userID, id string, merge func(cur Event) (EventInput, error), today civil.Date) (Event, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getEventRow(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		archived := archivedOn(cur.ArchivedOn, in.Archived, today)
		_, err = tx.ExecContext(ctx, `UPDATE events SET name = $1, amount = $2, start = $3, end_date = $4, icon = $5, color = $6, archived_on = $7,
			updated_at = $8 WHERE id = $9 AND user_id = $10`, in.Name, in.Amount, in.Start, in.End, in.Icon, in.Color, archived, s.stamp(), id, userID)
		return err
	})
	if err != nil {
		return Event{}, err
	}
	return s.GetEvent(ctx, userID, id, today)
}

// DeleteEvent deletes an event; its transactions stay, out of it.
func (s *Store) DeleteEvent(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getEventRow(ctx, tx, userID, id); err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE transactions SET event_id = NULL WHERE user_id = $1 AND event_id = $2`,
			`UPDATE splits SET event_id = NULL WHERE user_id = $1 AND event_id = $2`,
		} {
			if _, err := tx.ExecContext(ctx, q, userID, id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

func errEventNotAllowed() error {
	return invalid("event_id", "event_not_allowed", "only an income or expense of a cash account, not a management cost, can be in an event")
}

// checkEvent: the event is the user's, and the transaction counts as
// income or expense (a cash account, not a management cost) and is not a
// cashback, linked or typed by hand in the Cashback category: an extra,
// not a refund. Transfer legs and linked cashbacks never reach here: they
// are read-only on their own.
func checkEvent(ctx context.Context, q querier, userID, eventID, accountID string, feeCost, categoryID *string) error {
	if _, err := getEventRow(ctx, q, userID, eventID); err != nil {
		return err
	}
	a, err := getAccount(ctx, q, userID, accountID)
	if err != nil {
		return err
	}
	if a.Kind != ledger.Cash || feeCost != nil {
		return errEventNotAllowed()
	}
	if categoryID != nil {
		c, err := getCategory(ctx, q, userID, *categoryID)
		if err != nil {
			return err
		}
		if c.SystemKey != nil && *c.SystemKey == ledger.KeyCashback {
			return errEventNotAllowed()
		}
	}
	return nil
}

// AddToEvent puts transactions in an event, all or none; one already in
// another event moves.
func (s *Store) AddToEvent(ctx context.Context, userID, eventID string, ids []string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getEventRow(ctx, tx, userID, eventID); err != nil {
			return err
		}
		for _, id := range ids {
			t, err := getTransaction(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			if t.SplitID != nil {
				return errSplitPartReadOnly()
			}
			if t.TransferID != nil || t.CashbackOf != nil {
				return errEventNotAllowed()
			}
			if t.AccountID == nil {
				return invalid("account_id", "account_required", "a draft needs an account to go in an event")
			}
			if err := checkEvent(ctx, tx, userID, eventID, *t.AccountID, t.FeeCostAccountID, t.CategoryID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE transactions SET event_id = $1, updated_at = $2 WHERE id = $3 AND user_id = $4`,
				eventID, s.stamp(), id, userID); err != nil {
				return err
			}
			if err := s.moveRefunds(ctx, tx, userID, id, t.EventID, &eventID); err != nil {
				return err
			}
		}
		return nil
	})
}

// moveRefunds takes the refunds of an expense's shares along when it goes
// from one event (or none) to another; one that was elsewhere stays there
// (issue #250).
func (s *Store) moveRefunds(ctx context.Context, tx *sql.Tx, userID, expenseID string, from, to *string) error {
	if sameID(from, to) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE transactions SET event_id = $1, updated_at = $2 WHERE user_id = $3 AND COALESCE(event_id, '') = COALESCE($4, '')
		AND id IN (SELECT refund_id FROM owed_shares WHERE user_id = $3 AND expense_id = $5 AND refund_id IS NOT NULL)`,
		to, s.stamp(), userID, from, expenseID)
	return err
}
