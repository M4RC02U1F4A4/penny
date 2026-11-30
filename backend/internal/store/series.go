package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/schedule"
)

// Series kinds.
const (
	SeriesTransaction = "transaction"
	SeriesTransfer    = "transfer"
)

// Occurrence states. The first three are stored; upcoming and none are
// computed: a due date not reached yet, and a due date that passed without
// being stored (before the series existed, or beyond what a run catches
// up), which only a person can post.
const (
	OccurrencePending  = "pending"
	OccurrencePosted   = "posted"
	OccurrenceSkipped  = "skipped"
	OccurrenceUpcoming = "upcoming"
	OccurrenceNone     = "none"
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
	Active           bool        `json:"active"`
	AutoPost         bool        `json:"auto_post"`
	CreatedOn        civil.Date  `json:"created_on"`
	// PostsFrom is the day the series was last resumed or rescheduled:
	// due dates before it, like those before CreatedOn, are posted only by
	// hand (issue #22).
	PostsFrom  *civil.Date  `json:"posts_from"`
	CreatedAt  string       `json:"created_at"`
	UpdatedAt  string       `json:"updated_at"`
	NextDue    *civil.Date  `json:"next_due"`
	Pending    []Occurrence `json:"pending"`
	lastStored *civil.Date
}

// Schedule returns the series' schedule.
func (s Series) Schedule() schedule.Schedule {
	return schedule.Schedule{EveryN: s.EveryN, Unit: s.Unit, Anchor: s.AnchorDate, Start: s.StartDate, End: s.EndDate}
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
	Active           bool
	AutoPost         bool
}

// Occurrence is one due date of a series.
type Occurrence struct {
	ID            *string    `json:"id"`
	SeriesID      string     `json:"series_id"`
	DueDate       civil.Date `json:"due_date"`
	State         string     `json:"state"`
	TransactionID *string    `json:"transaction_id"`
	TransferID    *string    `json:"transfer_id"`
}

// Override changes what a confirmed or hand-posted occurrence records.
type Override struct {
	Date   *civil.Date
	Amount *int64
	Fee    *int64
}

const seriesColumns = `id, kind, account_id, to_account_id, amount, fee, fee_account_id, fee_cost_account_id, description, category_id,
	merchant_id, note, every_n, unit, anchor_date, start_date, end_date, active, auto_post, created_on, created_at, updated_at,
	(SELECT MAX(due_date) FROM occurrences o WHERE o.series_id = series.id), posts_from`

func scanSeries(row interface{ Scan(...any) error }) (Series, error) {
	var s Series
	var to, feeAcc, feeCost, cat, mer, end, last, postsFrom sql.NullString
	var active, auto int
	err := row.Scan(&s.ID, &s.Kind, &s.AccountID, &to, &s.Amount, &s.Fee, &feeAcc, &feeCost, &s.Description, &cat,
		&mer, &s.Note, &s.EveryN, &s.Unit, &s.AnchorDate, &s.StartDate, &end, &active, &auto, &s.CreatedOn, &s.CreatedAt, &s.UpdatedAt, &last, &postsFrom)
	if errors.Is(err, sql.ErrNoRows) {
		return Series{}, ErrNotFound
	}
	if err != nil {
		return Series{}, err
	}
	ptr := func(n sql.NullString) *string {
		if !n.Valid {
			return nil
		}
		v := n.String
		return &v
	}
	date := func(n sql.NullString) (*civil.Date, error) {
		if !n.Valid {
			return nil, nil
		}
		d, err := civil.Parse(n.String)
		return &d, err
	}
	s.ToAccountID, s.FeeAccountID, s.FeeCostAccountID, s.CategoryID, s.MerchantID = ptr(to), ptr(feeAcc), ptr(feeCost), ptr(cat), ptr(mer)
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

// decorate fills NextDue and Pending.
func decorate(ctx context.Context, q querier, userID string, s *Series, today civil.Date) error {
	if s.Active {
		after := today.AddDays(-1)
		if s.lastStored != nil && *s.lastStored > after {
			after = *s.lastStored
		}
		s.NextDue = schedule.Next(s.Schedule(), after)
	}
	rows, err := q.QueryContext(ctx, `SELECT id, series_id, due_date, state, transaction_id, transfer_id FROM occurrences
		WHERE user_id = $1 AND series_id = $2 AND state = 'pending' ORDER BY due_date`, userID, s.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		o, err := scanOccurrence(rows)
		if err != nil {
			return err
		}
		s.Pending = append(s.Pending, o)
	}
	return rows.Err()
}

func scanOccurrence(row interface{ Scan(...any) error }) (Occurrence, error) {
	var o Occurrence
	var id string
	var tr, tf sql.NullString
	err := row.Scan(&id, &o.SeriesID, &o.DueDate, &o.State, &tr, &tf)
	if errors.Is(err, sql.ErrNoRows) {
		return Occurrence{}, ErrNotFound
	}
	if err != nil {
		return Occurrence{}, err
	}
	o.ID = &id
	if tr.Valid {
		o.TransactionID = &tr.String
	}
	if tf.Valid {
		o.TransferID = &tf.String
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
	side := func(id string, fieldName, code string) (ledger.Side, error) {
		switch id {
		case from.ID:
			return ledger.From, nil
		case to.ID:
			return ledger.To, nil
		}
		if _, err := getAccount(ctx, tx, userID, id); err != nil {
			return 0, err
		}
		return 0, invalid(fieldName, code, "the account must be one of the two of the transfer")
	}
	if in.FeeAccountID != nil {
		if _, err := side(*in.FeeAccountID, "fee_account_id", "fee_payer_invalid"); err != nil {
			return err
		}
	}
	var override *ledger.Side
	if in.FeeCostAccountID != nil {
		sd, err := side(*in.FeeCostAccountID, "fee_cost_account_id", "fee_cost_not_changeable")
		if err != nil {
			return err
		}
		override = &sd
	}
	if _, _, err := ledger.FeeCost(from.Kind, to.Kind, override); err != nil {
		return invalid("fee_cost_account_id", "fee_cost_not_changeable", "whose cost the fee is follows from the accounts, except between two investments")
	}
	return nil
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
			description, category_id, merchant_id, note, every_n, unit, anchor_date, start_date, end_date, active, auto_post, created_on, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $22)`,
			id, userID, in.Kind, in.AccountID, in.ToAccountID, in.Amount, in.Fee, in.FeeAccountID, in.FeeCostAccountID,
			in.Description, in.CategoryID, in.MerchantID, in.Note, in.EveryN, in.Unit, in.AnchorDate, in.StartDate, in.EndDate,
			b2i(in.Active), b2i(in.AutoPost), today, now)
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

// ListSeries returns the user's series, by next due date.
func (s *Store) ListSeries(ctx context.Context, userID string, today civil.Date) ([]Series, error) {
	out := []Series{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+seriesColumns+` FROM series WHERE user_id = $1 ORDER BY created_at, id`, userID)
		if err != nil {
			return err
		}
		for rows.Next() {
			sr, err := scanSeries(rows)
			if err != nil {
				rows.Close()
				return err
			}
			out = append(out, sr)
		}
		rows.Close()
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
		// (design, "Recurring series").
		postsFrom := cur.PostsFrom
		if (!cur.Active && in.Active) || in.EveryN != cur.EveryN || in.Unit != cur.Unit || in.AnchorDate != cur.AnchorDate || in.StartDate != cur.StartDate {
			postsFrom = &today
		}
		_, err = tx.ExecContext(ctx, `UPDATE series SET kind = $1, account_id = $2, to_account_id = $3, amount = $4, fee = $5, fee_account_id = $6,
			fee_cost_account_id = $7, description = $8, category_id = $9, merchant_id = $10, note = $11, every_n = $12, unit = $13,
			anchor_date = $14, start_date = $15, end_date = $16, active = $17, auto_post = $18, updated_at = $19, posts_from = $20 WHERE id = $21 AND user_id = $22`,
			in.Kind, in.AccountID, in.ToAccountID, in.Amount, in.Fee, in.FeeAccountID, in.FeeCostAccountID, in.Description, in.CategoryID,
			in.MerchantID, in.Note, in.EveryN, in.Unit, in.AnchorDate, in.StartDate, in.EndDate, b2i(in.Active), b2i(in.AutoPost), s.stamp(), postsFrom, id, userID)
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

// occur stores the occurrence of a due date: posted with its transaction or
// transfer, or pending. The unique (series, due date) decides who stores it:
// a date already there is left alone and reported as not stored.
func (s *Store) occur(ctx context.Context, tx *sql.Tx, userID string, sr Series, due civil.Date, postIt bool, o Override) (bool, error) {
	id := NewID()
	res, err := tx.ExecContext(ctx, `INSERT INTO occurrences (id, user_id, series_id, due_date, state) VALUES ($1, $2, $3, $4, 'pending')
		ON CONFLICT (series_id, due_date) DO NOTHING`, id, userID, sr.ID, due)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if !postIt {
		return true, nil
	}
	txID, trID, err := s.post(ctx, tx, userID, sr, o, due)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE occurrences SET state = 'posted', transaction_id = $1, transfer_id = $2 WHERE id = $3`, txID, trID, id)
	return true, err
}

// maxCatchUpDays bounds how far back a run walks: after a longer downtime,
// or for an imported series, older due dates are left to be posted by hand.
// It also bounds the work of one run whatever a series says.
const maxCatchUpDays = 400

// runSeries stores the due dates of one series from the later of its start,
// its creation, its last resume or reschedule and the day after its last
// stored date, up to today.
func (s *Store) runSeries(ctx context.Context, tx *sql.Tx, userID, id string, today civil.Date) (posted, pending int, err error) {
	sr, err := getSeries(ctx, tx, userID, id)
	if err != nil || !sr.Active {
		return 0, 0, err
	}
	from := max(sr.StartDate, sr.CreatedOn, today.AddDays(-maxCatchUpDays))
	if sr.PostsFrom != nil {
		from = max(from, *sr.PostsFrom)
	}
	if sr.lastStored != nil {
		from = max(from, sr.lastStored.AddDays(1))
	}
	for _, due := range schedule.DueDates(sr.Schedule(), from, today) {
		stored, err := s.occur(ctx, tx, userID, sr, due, sr.AutoPost, Override{})
		if err != nil {
			return posted, pending, fmt.Errorf("series %s on %s: %w", sr.ID, due, err)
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
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, id FROM series WHERE active = 1 ORDER BY user_id, id`)
	if err != nil {
		return 0, 0, []error{err}
	}
	type ref struct{ user, id string }
	var refs []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.user, &r.id); err != nil {
			rows.Close()
			return 0, 0, []error{err}
		}
		refs = append(refs, r)
	}
	rows.Close()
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

// ListOccurrences returns the due dates of a series within [from, to]: the
// stored ones as they are, the others computed (upcoming from today on,
// none before today or before the series existed).
func (s *Store) ListOccurrences(ctx context.Context, userID, seriesID string, from, to, today civil.Date) ([]Occurrence, error) {
	out := []Occurrence{}
	err := s.read(ctx, func(tx *sql.Tx) error {
		sr, err := getSeries(ctx, tx, userID, seriesID)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, series_id, due_date, state, transaction_id, transfer_id FROM occurrences
			WHERE user_id = $1 AND series_id = $2 AND due_date >= $3 AND due_date <= $4`, userID, seriesID, from, to)
		if err != nil {
			return err
		}
		stored := map[civil.Date]Occurrence{}
		for rows.Next() {
			o, err := scanOccurrence(rows)
			if err != nil {
				rows.Close()
				return err
			}
			stored[o.DueDate] = o
		}
		rows.Close()
		for _, due := range schedule.DueDates(sr.Schedule(), from, to) {
			if o, ok := stored[due]; ok {
				out = append(out, o)
				delete(stored, due)
				continue
			}
			state := OccurrenceUpcoming
			// Before creation, before the last resume or reschedule (issue #22)
			// or simply past without being stored: never posted by itself.
			if due < sr.CreatedOn || due < today {
				state = OccurrenceNone
			}
			out = append(out, Occurrence{SeriesID: seriesID, DueDate: due, State: state})
		}
		// Stored dates the schedule no longer has (it was edited) stay listed.
		for _, o := range stored {
			out = append(out, o)
		}
		sortOccurrences(out)
		return nil
	})
	return out, err
}

func sortOccurrences(os []Occurrence) {
	for i := 1; i < len(os); i++ {
		for j := i; j > 0 && os[j].DueDate < os[j-1].DueDate; j-- {
			os[j], os[j-1] = os[j-1], os[j]
		}
	}
}

func errHandled() error {
	return conflict("occurrence_already_handled", "this due date was already posted or skipped")
}

// PostByHand posts a due date of the series that was never stored (one
// from before the series existed, or a missed one). A date after today is
// refused: the run starts after the last stored date, so a future one would
// make it skip the dates before it.
func (s *Store) PostByHand(ctx context.Context, userID, seriesID string, due civil.Date, o Override, today civil.Date) (Occurrence, error) {
	var out Occurrence
	err := s.write(ctx, func(tx *sql.Tx) error {
		sr, err := getSeries(ctx, tx, userID, seriesID)
		if err != nil {
			return err
		}
		if !schedule.IsDue(sr.Schedule(), due) {
			return invalid("due_date", "not_a_due_date", "the series is not due on this date")
		}
		if due > today {
			return invalid("due_date", "due_date_in_future", "a due date after today is posted by the server when it comes")
		}
		stored, err := s.occur(ctx, tx, userID, sr, due, true, o)
		if err != nil {
			return err
		}
		if !stored {
			return errHandled()
		}
		out, err = scanOccurrence(tx.QueryRowContext(ctx, `SELECT id, series_id, due_date, state, transaction_id, transfer_id FROM occurrences
			WHERE user_id = $1 AND series_id = $2 AND due_date = $3`, userID, seriesID, due))
		return err
	})
	return out, err
}

func getOccurrence(ctx context.Context, q querier, userID, id string) (Occurrence, error) {
	return scanOccurrence(q.QueryRowContext(ctx, `SELECT id, series_id, due_date, state, transaction_id, transfer_id FROM occurrences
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
		txID, trID, err := s.post(ctx, tx, userID, sr, o, cur.DueDate)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE occurrences SET state = 'posted', transaction_id = $1, transfer_id = $2 WHERE id = $3`, txID, trID, id); err != nil {
			return err
		}
		out, err = getOccurrence(ctx, tx, userID, id)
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
		if _, err := tx.ExecContext(ctx, `UPDATE occurrences SET state = 'skipped' WHERE id = $1`, id); err != nil {
			return err
		}
		out, err = getOccurrence(ctx, tx, userID, id)
		return err
	})
	return out, err
}
