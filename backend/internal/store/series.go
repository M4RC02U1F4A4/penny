package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/schedule"
)

// Series kinds.
const (
	SeriesTransaction = schedule.SeriesTransaction
	SeriesTransfer    = schedule.SeriesTransfer
)

// Occurrence states. The first three are stored; upcoming and none are
// computed: a due date not reached yet, and a due date that passed without
// being stored (before the series existed, or beyond what a run catches
// up), which only a person can post.
const (
	OccurrencePending  = schedule.OccurrencePending
	OccurrencePosted   = schedule.OccurrencePosted
	OccurrenceSkipped  = schedule.OccurrenceSkipped
	OccurrenceUpcoming = "upcoming"
	OccurrenceNone     = "none"
)

// Weekend shifts of a series (issue #231).
const (
	ShiftNone           = schedule.ShiftNone
	ShiftPreviousFriday = schedule.ShiftPreviousFriday
	ShiftNextMonday     = schedule.ShiftNextMonday
)

// Series is a recurring transaction or transfer.
type Series struct {
	ID               string      `json:"id"`
	Kind             string      `json:"kind"`
	AccountID        string      `json:"account_id"`
	ToAccountID      *string     `json:"to_account_id"`
	Amount           int64       `json:"amount"`
	Fee              int64       `json:"fee"`
	FeeAccountID     *string     `json:"fee_account_id"`
	FeeCostAccountID *string     `json:"fee_cost_account_id"`
	Description      string      `json:"description"`
	CategoryID       *string     `json:"category_id"`
	MerchantID       *string     `json:"merchant_id"`
	Note             string      `json:"note"`
	EveryN           int         `json:"every_n"`
	Unit             string      `json:"unit"`
	AnchorDate       civil.Date  `json:"anchor_date"`
	StartDate        civil.Date  `json:"start_date"`
	EndDate          *civil.Date `json:"end_date"`
	// WeekendShift moves a due date off Saturday and Sunday (issue #231).
	WeekendShift string     `json:"weekend_shift"`
	Active       bool       `json:"active"`
	AutoPost     bool       `json:"auto_post"`
	CreatedOn    civil.Date `json:"created_on"`
	// PostsFrom is the day the series was last resumed or rescheduled:
	// due dates before it, like those before CreatedOn, are posted only by
	// hand (issue #22).
	PostsFrom  *civil.Date  `json:"posts_from"`
	CreatedAt  string       `json:"created_at"`
	UpdatedAt  string       `json:"updated_at"`
	NextDue    *civil.Date  `json:"next_due"`
	Pending    []Occurrence `json:"pending"`
	lastStored *civil.Date
	// onArchived: it touches an archived account (its own, a transfer's
	// destination or the fee's), so nothing comes due until that account is
	// opened again (issue #244).
	onArchived bool
}

// Running reports whether the series' due dates post as they come: it is
// active and touches no archived account.
func (s Series) Running() bool { return s.Active && !s.onArchived }

// Schedule returns the series' schedule.
func (s Series) Schedule() schedule.Schedule {
	return schedule.Schedule{EveryN: s.EveryN, Unit: s.Unit, Anchor: s.AnchorDate, Start: s.StartDate, End: s.EndDate, WeekendShift: s.WeekendShift}
}

// SeriesInput is a whole series. MerchantName finds or creates a merchant.
type SeriesInput struct {
	Kind             string
	AccountID        string
	ToAccountID      *string
	Amount           int64
	Fee              int64
	FeeAccountID     *string
	FeeCostAccountID *string
	Description      string
	CategoryID       *string
	MerchantID       *string
	MerchantName     *string
	Note             string
	EveryN           int
	Unit             string
	AnchorDate       civil.Date
	StartDate        civil.Date
	EndDate          *civil.Date
	WeekendShift     string
	Active           bool
	AutoPost         bool
}

// Occurrence is one due date of a series. DueDate is the nominal date,
// which identifies it; Date is the date of the movement it posted, or else
// the day it posts under the series' current weekend shift (issue #231).
type Occurrence struct {
	ID            *string    `json:"id"`
	SeriesID      string     `json:"series_id"`
	DueDate       civil.Date `json:"due_date"`
	Date          civil.Date `json:"date"`
	State         string     `json:"state"`
	TransactionID *string    `json:"transaction_id"`
	TransferID    *string    `json:"transfer_id"`
	// Amount is what a posted occurrence recorded: its movement's amount,
	// or its transfer's; nil when not posted, or its movement was deleted.
	Amount *int64 `json:"amount"`
	// postedOn is the date of the movement a posted occurrence created.
	postedOn *civil.Date
}

// occurrenceColumns are what scanOccurrence reads, the date and the amount
// of the posted movement last (the whole payment, for one split since).
const occurrenceColumns = `id, series_id, due_date, state, transaction_id, transfer_id,
	COALESCE((SELECT t.date FROM transactions t WHERE t.id = occurrences.transaction_id),
		(SELECT f.date FROM transfers f WHERE f.id = occurrences.transfer_id)),
	COALESCE((SELECT CASE WHEN t.split_id IS NULL THEN t.amount ELSE (SELECT SUM(p.amount) FROM transactions p WHERE p.split_id = t.split_id) END
			FROM transactions t WHERE t.id = occurrences.transaction_id),
		(SELECT f.amount FROM transfers f WHERE f.id = occurrences.transfer_id))`

// Override changes what a confirmed or hand-posted occurrence records.
type Override struct {
	Date   *civil.Date
	Amount *int64
	Fee    *int64
}

const seriesColumns = `id, kind, account_id, to_account_id, amount, fee, fee_account_id, fee_cost_account_id, description, category_id,
	merchant_id, note, every_n, unit, anchor_date, start_date, end_date, active, auto_post, created_on, created_at, updated_at,
	(SELECT MAX(due_date) FROM occurrences o WHERE o.series_id = series.id), posts_from, weekend_shift,
	EXISTS (SELECT 1 FROM accounts a WHERE a.user_id = series.user_id AND a.archived = 1
		AND a.id IN (series.account_id, series.to_account_id, series.fee_account_id, series.fee_cost_account_id))`

func scanSeries(row interface{ Scan(...any) error }) (Series, error) {
	var s Series
	var to, feeAcc, feeCost, cat, mer, end, last, postsFrom sql.NullString
	var active, auto int
	err := row.Scan(&s.ID, &s.Kind, &s.AccountID, &to, &s.Amount, &s.Fee, &feeAcc, &feeCost, &s.Description, &cat,
		&mer, &s.Note, &s.EveryN, &s.Unit, &s.AnchorDate, &s.StartDate, &end, &active, &auto, &s.CreatedOn, &s.CreatedAt, &s.UpdatedAt, &last, &postsFrom, &s.WeekendShift, &s.onArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return Series{}, ErrNotFound
	}
	if err != nil {
		return Series{}, err
	}
	date := func(n sql.NullString) (*civil.Date, error) {
		if !n.Valid {
			return nil, nil
		}
		d, err := civil.Parse(n.String)
		return &d, err
	}
	s.ToAccountID, s.FeeAccountID, s.FeeCostAccountID, s.CategoryID, s.MerchantID = strPtr(to), strPtr(feeAcc), strPtr(feeCost), strPtr(cat), strPtr(mer)
	if s.EndDate, err = date(end); err != nil {
		return Series{}, err
	}
	if s.lastStored, err = date(last); err != nil {
		return Series{}, err
	}
	if s.PostsFrom, err = date(postsFrom); err != nil {
		return Series{}, err
	}
	s.Active, s.AutoPost = active == 1, auto == 1
	s.Pending = []Occurrence{}
	return s, nil
}

func getSeries(ctx context.Context, q querier, userID, id string) (Series, error) {
	return scanSeries(q.QueryRowContext(ctx, `SELECT `+seriesColumns+` FROM series WHERE id = $1 AND user_id = $2`, id, userID))
}

// dated fills the day of an occurrence: the date of the movement it
// posted, otherwise the day it posts under the series' current rule.
func (s Series) dated(o Occurrence) Occurrence {
	if o.postedOn != nil {
		o.Date = *o.postedOn
	} else {
		o.Date = s.Schedule().Shifted(o.DueDate)
	}
	return o
}

// handledUpTo is the nominal date up to which every due date counts as
// handled: the last stored one. Not when that one comes after the last
// resume or reschedule: it may have been posted early, before the series
// was rescheduled (issue #273), and new due dates may fall before it. From
// that day on only what is stored is handled.
func (s Series) handledUpTo() *civil.Date {
	if s.lastStored != nil && s.PostsFrom != nil && *s.lastStored > *s.PostsFrom {
		return nil
	}
	return s.lastStored
}

// nextDue is the first due date from today on not stored yet, nil when there
// is none or the series is stopped. A shifted date may come before the
// nominal date of the last stored one, so the walk starts two days earlier
// and skips what is handled.
func nextDue(ctx context.Context, q querier, userID string, s Series, today civil.Date) (*schedule.Due, error) {
	if !s.Running() {
		return nil, nil
	}
	after := today.AddDays(-1)
	upTo := s.handledUpTo()
	if upTo != nil {
		after = max(after, upTo.AddDays(-3))
	}
	dates, err := queryAll(ctx, q, func(row scanner) (civil.Date, error) {
		var d civil.Date
		err := row.Scan(&d)
		return d, err
	}, `SELECT due_date FROM occurrences WHERE user_id = $1 AND series_id = $2 AND due_date >= $3`, userID, s.ID, after.AddDays(-2))
	if err != nil {
		return nil, err
	}
	sch := s.Schedule()
	next := schedule.NextDue(sch, after)
	for next != nil && (upTo != nil && next.Nominal <= *upTo || slices.Contains(dates, next.Nominal)) {
		next = schedule.NextDue(sch, next.Date)
	}
	return next, nil
}

// decorate fills NextDue, the day the next due date posts on, and Pending.
func decorate(ctx context.Context, q querier, userID string, s *Series, today civil.Date) error {
	next, err := nextDue(ctx, q, userID, *s, today)
	if err != nil {
		return err
	}
	if next != nil {
		s.NextDue = &next.Date
	}
	rows, err := q.QueryContext(ctx, `SELECT `+occurrenceColumns+` FROM occurrences
		WHERE user_id = $1 AND series_id = $2 AND state = $3 ORDER BY due_date`, userID, s.ID, OccurrencePending)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		o, err := scanOccurrence(rows)
		if err != nil {
			return err
		}
		s.Pending = append(s.Pending, s.dated(o))
	}
	return rows.Err()
}

func scanOccurrence(row interface{ Scan(...any) error }) (Occurrence, error) {
	var o Occurrence
	var id string
	var tr, tf, postedOn sql.NullString
	err := row.Scan(&id, &o.SeriesID, &o.DueDate, &o.State, &tr, &tf, &postedOn, &o.Amount)
	if errors.Is(err, sql.ErrNoRows) {
		return Occurrence{}, ErrNotFound
	}
	if err != nil {
		return Occurrence{}, err
	}
	o.ID = &id
	o.TransactionID, o.TransferID = strPtr(tr), strPtr(tf)
	if postedOn.Valid {
		d, err := civil.Parse(postedOn.String)
		if err != nil {
			return Occurrence{}, err
		}
		o.postedOn = &d
	}
	return o, nil
}

// checkSeries validates the references of a series against the user and the
// fee rules, and resolves a merchant given by name.
func (s *Store) checkSeries(ctx context.Context, tx *sql.Tx, userID string, in *SeriesInput) error {
	from, err := getAccount(ctx, tx, userID, in.AccountID)
	if err != nil {
		return err
	}
	if in.CategoryID != nil {
		if err := checkAssignable(ctx, tx, userID, *in.CategoryID, "category_id"); err != nil {
			return err
		}
	}
	if in.MerchantID != nil {
		if err := checkMerchant(ctx, tx, userID, *in.MerchantID); err != nil {
			return err
		}
	} else if in.MerchantName != nil {
		id, err := s.resolveMerchant(ctx, tx, userID, *in.MerchantName)
		if err != nil {
			return err
		}
		in.MerchantID = &id
	}
	if in.Kind != SeriesTransfer {
		return nil
	}
	if in.ToAccountID == nil || *in.ToAccountID == in.AccountID {
		return invalid("to_account_id", "transfer_same_account", "a transfer needs two different accounts")
	}
	to, err := getAccount(ctx, tx, userID, *in.ToAccountID)
	if err != nil {
		return err
	}
	_, _, _, err = feeSides(ctx, tx, userID, from, to, in.Fee, in.FeeAccountID, in.FeeCostAccountID)
	return err
}

// CreateSeries adds a series created on the given day, and posts what is
// already due on or after that day.
func (s *Store) CreateSeries(ctx context.Context, userID string, in SeriesInput, today civil.Date) (Series, error) {
	id := NewID()
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := belowLimit(ctx, tx, userID, "series", limits.Series); err != nil {
			return err
		}
		if err := s.checkSeries(ctx, tx, userID, &in); err != nil {
			return err
		}
		now := s.stamp()
		_, err := tx.ExecContext(ctx, `INSERT INTO series (id, user_id, kind, account_id, to_account_id, amount, fee, fee_account_id, fee_cost_account_id,
			description, category_id, merchant_id, note, every_n, unit, anchor_date, start_date, end_date, active, auto_post, created_on, created_at, updated_at, weekend_shift)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $22, $23)`,
			id, userID, in.Kind, in.AccountID, in.ToAccountID, in.Amount, in.Fee, in.FeeAccountID, in.FeeCostAccountID,
			in.Description, in.CategoryID, in.MerchantID, in.Note, in.EveryN, in.Unit, in.AnchorDate, in.StartDate, in.EndDate,
			b2i(in.Active), b2i(in.AutoPost), today, now, shiftOrNone(in.WeekendShift))
		if err != nil {
			return err
		}
		_, _, err = s.runSeries(ctx, tx, userID, id, today)
		return err
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, userID, id, today)
}

// GetSeries returns one series.
func (s *Store) GetSeries(ctx context.Context, userID, id string, today civil.Date) (Series, error) {
	var out Series
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = getSeries(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		return decorate(ctx, tx, userID, &out, today)
	})
	return out, err
}

// ListSeries returns the user's series, oldest first (by creation).
func (s *Store) ListSeries(ctx context.Context, userID string, today civil.Date) ([]Series, error) {
	out := []Series{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = queryAll(ctx, tx, scanSeries, `SELECT `+seriesColumns+` FROM series WHERE user_id = $1 ORDER BY created_at, id`, userID)
		if err != nil {
			return err
		}
		for i := range out {
			if err := decorate(ctx, tx, userID, &out[i], today); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// UpdateSeries replaces a series with what merge makes of the current one,
// read in the same write transaction. What it already posted stays;
// pending occurrences keep waiting and post with the new template when
// confirmed.
func (s *Store) UpdateSeries(ctx context.Context, userID, id string, merge func(cur Series) (SeriesInput, error), today civil.Date) (Series, error) {
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getSeries(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := merge(cur)
		if err != nil {
			return err
		}
		if err := s.checkSeries(ctx, tx, userID, &in); err != nil {
			return err
		}
		// Resuming or rescheduling changes only what comes next: the due
		// dates between the last one handled and today are not posted
		// (design, "Recurring series"). A new weekend shift is neither:
		// occurrences are identified by their nominal date, so one already
		// handled stays handled, and one not handled yet posts on its new
		// day (issue #231).
		// A series whose end had passed was over: a later end resumes it
		// (issue #243), and so does moving one off an archived account
		// (issue #244).
		over := cur.EndDate != nil && *cur.EndDate < today && (in.EndDate == nil || *in.EndDate > *cur.EndDate)
		postsFrom := cur.PostsFrom
		if over || cur.onArchived || (!cur.Active && in.Active) || in.EveryN != cur.EveryN || in.Unit != cur.Unit || in.AnchorDate != cur.AnchorDate || in.StartDate != cur.StartDate {
			postsFrom = &today
		}
		_, err = tx.ExecContext(ctx, `UPDATE series SET kind = $1, account_id = $2, to_account_id = $3, amount = $4, fee = $5, fee_account_id = $6,
			fee_cost_account_id = $7, description = $8, category_id = $9, merchant_id = $10, note = $11, every_n = $12, unit = $13,
			anchor_date = $14, start_date = $15, end_date = $16, active = $17, auto_post = $18, updated_at = $19, posts_from = $20,
			weekend_shift = $23 WHERE id = $21 AND user_id = $22`,
			in.Kind, in.AccountID, in.ToAccountID, in.Amount, in.Fee, in.FeeAccountID, in.FeeCostAccountID, in.Description, in.CategoryID,
			in.MerchantID, in.Note, in.EveryN, in.Unit, in.AnchorDate, in.StartDate, in.EndDate, b2i(in.Active), b2i(in.AutoPost), s.stamp(), postsFrom, id, userID,
			shiftOrNone(in.WeekendShift))
		if err != nil {
			return err
		}
		_, _, err = s.runSeries(ctx, tx, userID, id, today)
		return err
	})
	if err != nil {
		return Series{}, err
	}
	return s.GetSeries(ctx, userID, id, today)
}

// DeleteSeries deletes a series and its occurrences; what it posted stays.
func (s *Store) DeleteSeries(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := getSeries(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM occurrences WHERE user_id = $1 AND series_id = $2`, userID, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM series WHERE user_id = $1 AND id = $2`, userID, id)
		return err
	})
}

// post records what a series template says for one date, and returns the
// transaction or transfer id.
func (s *Store) post(ctx context.Context, tx *sql.Tx, userID string, sr Series, o Override, date civil.Date) (txID, trID *string, err error) {
	amount := sr.Amount
	if o.Amount != nil {
		amount = *o.Amount
	}
	if o.Date != nil {
		date = *o.Date
	}
	if sr.Kind == SeriesTransfer {
		fee := sr.Fee
		if o.Fee != nil {
			fee = *o.Fee
		}
		id := NewID()
		err := s.writeTransfer(ctx, tx, userID, id, TransferInput{
			FromAccountID: sr.AccountID, ToAccountID: *sr.ToAccountID, Date: date, Amount: amount, Fee: fee,
			FeeAccountID: sr.FeeAccountID, FeeCostAccountID: sr.FeeCostAccountID, Note: sr.Note,
		}, true)
		return nil, &id, err
	}
	id, err := s.insertTransaction(ctx, tx, userID, TransactionInput{
		AccountID: sr.AccountID, Date: date, Amount: amount, Description: sr.Description,
		CategoryID: sr.CategoryID, MerchantID: sr.MerchantID, Note: sr.Note,
	})
	return &id, nil, err
}

// occur stores the occurrence of a due date: posted on its shifted date with
// its transaction or transfer, or pending. The unique (series, nominal due
// date) decides who stores it: a date already there, whatever day it was
// posted on, is left alone and reported as not stored.
func (s *Store) occur(ctx context.Context, tx *sql.Tx, userID string, sr Series, due schedule.Due, postIt bool, o Override) (bool, error) {
	id := NewID()
	res, err := tx.ExecContext(ctx, `INSERT INTO occurrences (id, user_id, series_id, due_date, state) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (series_id, due_date) DO NOTHING`, id, userID, sr.ID, due.Nominal, OccurrencePending)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if !postIt {
		return true, nil
	}
	txID, trID, err := s.post(ctx, tx, userID, sr, o, due.Date)
	if err != nil {
		return false, err
	}
	return true, markPosted(ctx, tx, id, txID, trID)
}

// markPosted records that an occurrence was posted as a transaction or a
// transfer.
func markPosted(ctx context.Context, tx *sql.Tx, id string, txID, trID *string) error {
	_, err := tx.ExecContext(ctx, `UPDATE occurrences SET state = $1, transaction_id = $2, transfer_id = $3 WHERE id = $4`, OccurrencePosted, txID, trID, id)
	return err
}

// maxCatchUpDays bounds how far back a run walks: after a longer downtime,
// or for an imported series, older due dates are left to be posted by hand.
// It also bounds the work of one run whatever a series says.
const maxCatchUpDays = 400

// runSeries stores the due dates of one series that post from the later of
// its creation and its last resume or reschedule up to today, and that are
// not handled yet (the schedule bounds nominal dates by start and end
// itself). A series that is paused or touches an archived account stores
// nothing.
func (s *Store) runSeries(ctx context.Context, tx *sql.Tx, userID, id string, today civil.Date) (posted, pending int, err error) {
	sr, err := getSeries(ctx, tx, userID, id)
	if err != nil || !sr.Running() {
		return 0, 0, err
	}
	from := max(sr.CreatedOn, today.AddDays(-maxCatchUpDays))
	if sr.PostsFrom != nil {
		from = max(from, *sr.PostsFrom)
	}
	upTo := sr.handledUpTo()
	for _, due := range schedule.Dues(sr.Schedule(), from, today) {
		if upTo != nil && due.Nominal <= *upTo {
			continue
		}
		stored, err := s.occur(ctx, tx, userID, sr, due, sr.AutoPost, Override{})
		if err != nil {
			return posted, pending, fmt.Errorf("series %s on %s: %w", sr.ID, due.Nominal, err)
		}
		switch {
		case stored && sr.AutoPost:
			posted++
		case stored:
			pending++
		}
	}
	return posted, pending, nil
}

// RunDue walks every active series of every user up to today. Each series
// runs in its own transaction, so a broken one does not hold the others.
func (s *Store) RunDue(ctx context.Context, today civil.Date) (posted, pending int, errs []error) {
	type ref struct{ user, id string }
	refs, err := queryAll(ctx, s.db, func(row scanner) (ref, error) {
		var r ref
		err := row.Scan(&r.user, &r.id)
		return r, err
	}, `SELECT user_id, id FROM series WHERE active = 1 ORDER BY user_id, id`)
	if err != nil {
		return 0, 0, []error{err}
	}
	for _, r := range refs {
		err := s.write(ctx, func(tx *sql.Tx) error {
			p, q, err := s.runSeries(ctx, tx, r.user, r.id, today)
			posted += p
			pending += q
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return posted, pending, errs
}

// ListOccurrences returns the due dates of a series that post within
// [from, to]: the stored ones as they are, the others computed (upcoming
// from today on, none before today or before the series existed). A stored
// date is found by its nominal date, which may lie up to two days outside
// the range.
func (s *Store) ListOccurrences(ctx context.Context, userID, seriesID string, from, to, today civil.Date) ([]Occurrence, error) {
	out := []Occurrence{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		sr, err := getSeries(ctx, tx, userID, seriesID)
		if err != nil {
			return err
		}
		sch := sr.Schedule()
		list, err := queryAll(ctx, tx, scanOccurrence, `SELECT `+occurrenceColumns+` FROM occurrences
			WHERE user_id = $1 AND series_id = $2 AND due_date >= $3 AND due_date <= $4`, userID, seriesID, from.AddDays(-2), to.AddDays(2))
		if err != nil {
			return err
		}
		stored := map[civil.Date]Occurrence{}
		for _, o := range list {
			stored[o.DueDate] = sr.dated(o)
		}
		for _, due := range schedule.Dues(sch, from, to) {
			if o, ok := stored[due.Nominal]; ok {
				out = append(out, o)
				delete(stored, due.Nominal)
				continue
			}
			state := OccurrenceUpcoming
			// Before creation, before the last resume or reschedule (issue #22)
			// or simply past without being stored: never posted by itself.
			if due.Date < sr.CreatedOn || due.Date < today {
				state = OccurrenceNone
			}
			out = append(out, Occurrence{SeriesID: seriesID, DueDate: due.Nominal, Date: due.Date, State: state})
		}
		// Stored dates the schedule no longer has (it was edited) stay
		// listed; the ones it has were listed above if they post in range.
		for _, o := range stored {
			if !schedule.IsDue(sch, o.DueDate) && o.Date >= from && o.Date <= to {
				out = append(out, o)
			}
		}
		sortOccurrences(out)
		return nil
	})
	return out, err
}

func sortOccurrences(os []Occurrence) {
	for i := 1; i < len(os); i++ {
		for j := i; j > 0 && os[j].Date < os[j-1].Date; j-- {
			os[j], os[j-1] = os[j-1], os[j]
		}
	}
}

func errHandled() error {
	return conflict("occurrence_already_handled", "this due date was already posted or skipped")
}

// PostByHand posts a due date of the series that was never stored (one
// from before the series existed, or a missed one), given by its nominal
// date, on the day it shifts to. Of those that post after today only the
// next one is accepted, when the payment arrived early (issue #273): the
// override says on which day, not after today. One further on would make the
// run skip the dates before it.
func (s *Store) PostByHand(ctx context.Context, userID, seriesID string, due civil.Date, o Override, today civil.Date) (Occurrence, error) {
	var out Occurrence
	err := s.write(ctx, func(tx *sql.Tx) error {
		sr, err := getSeries(ctx, tx, userID, seriesID)
		if err != nil {
			return err
		}
		sch := sr.Schedule()
		if !schedule.IsDue(sch, due) {
			return invalid("due_date", "not_a_due_date", "the series is not due on this date")
		}
		d := schedule.Due{Nominal: due, Date: sch.Shifted(due)}
		if d.Date > today {
			if err := s.checkEarly(ctx, tx, userID, sr, d, o, today); err != nil {
				return err
			}
		}
		stored, err := s.occur(ctx, tx, userID, sr, d, true, o)
		if err != nil {
			return err
		}
		if !stored {
			return errHandled()
		}
		out, err = scanOccurrence(tx.QueryRowContext(ctx, `SELECT `+occurrenceColumns+` FROM occurrences
			WHERE user_id = $1 AND series_id = $2 AND due_date = $3`, userID, seriesID, due))
		out = sr.dated(out)
		return err
	})
	return out, err
}

// checkEarly allows a due date after today to be posted now: not stored yet,
// the next one of a running series, with the day it arrived on. What is due
// up to today is stored first, or it would be lost behind it.
func (s *Store) checkEarly(ctx context.Context, tx *sql.Tx, userID string, sr Series, d schedule.Due, o Override, today civil.Date) error {
	refused := invalid("due_date", "due_date_in_future", "a due date after today is posted by the server when it comes; only the next one can be posted before, with the date it arrived on")
	if o.Date == nil || *o.Date > today {
		return refused
	}
	var stored bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM occurrences WHERE user_id = $1 AND series_id = $2 AND due_date = $3)`,
		userID, sr.ID, d.Nominal).Scan(&stored); err != nil {
		return err
	}
	if stored {
		return errHandled()
	}
	if _, _, err := s.runSeries(ctx, tx, userID, sr.ID, today); err != nil {
		return err
	}
	sr, err := getSeries(ctx, tx, userID, sr.ID)
	if err != nil {
		return err
	}
	next, err := nextDue(ctx, tx, userID, sr, today)
	if err != nil {
		return err
	}
	if next == nil || next.Nominal != d.Nominal {
		return refused
	}
	return nil
}

func getOccurrence(ctx context.Context, q querier, userID, id string) (Occurrence, error) {
	return scanOccurrence(q.QueryRowContext(ctx, `SELECT `+occurrenceColumns+` FROM occurrences
		WHERE id = $1 AND user_id = $2`, id, userID))
}

// ConfirmOccurrence posts a pending occurrence with the template, changed by
// o.
func (s *Store) ConfirmOccurrence(ctx context.Context, userID, id string, o Override) (Occurrence, error) {
	var out Occurrence
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getOccurrence(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if cur.State != OccurrencePending {
			return errHandled()
		}
		sr, err := getSeries(ctx, tx, userID, cur.SeriesID)
		if err != nil {
			return err
		}
		txID, trID, err := s.post(ctx, tx, userID, sr, o, sr.Schedule().Shifted(cur.DueDate))
		if err != nil {
			return err
		}
		if err := markPosted(ctx, tx, id, txID, trID); err != nil {
			return err
		}
		out, err = getOccurrence(ctx, tx, userID, id)
		out = sr.dated(out)
		return err
	})
	return out, err
}

// SkipOccurrence marks a pending occurrence as skipped.
func (s *Store) SkipOccurrence(ctx context.Context, userID, id string) (Occurrence, error) {
	var out Occurrence
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getOccurrence(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if cur.State != OccurrencePending {
			return errHandled()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE occurrences SET state = $1 WHERE id = $2`, OccurrenceSkipped, id); err != nil {
			return err
		}
		sr, err := getSeries(ctx, tx, userID, cur.SeriesID)
		if err != nil {
			return err
		}
		out, err = getOccurrence(ctx, tx, userID, id)
		out = sr.dated(out)
		return err
	})
	return out, err
}

// shiftOrNone stores an unset weekend shift as none.
func shiftOrNone(v string) string {
	if v == "" {
		return ShiftNone
	}
	return v
}
