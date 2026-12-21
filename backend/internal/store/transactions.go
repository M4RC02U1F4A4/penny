package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/fold"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Transaction kinds, derived: a transfer leg, money in, money out.
const (
	KindExpense  = "expense"
	KindIncome   = "income"
	KindTransfer = "transfer"
)

// Transaction is one movement of money on one account.
type Transaction struct {
	ID string `json:"id"`
	// AccountID is null only on a draft not given an account yet.
	AccountID    *string    `json:"account_id"`
	Date         civil.Date `json:"date"`
	Amount       int64      `json:"amount"`
	Description  string     `json:"description"`
	CategoryID   *string    `json:"category_id"`
	MerchantID   *string    `json:"merchant_id"`
	MerchantName *string    `json:"merchant_name"`
	Note         string     `json:"note"`
	NeedsReview  bool       `json:"needs_review"`
	// Draft marks a transaction saved to be completed later (issue #166):
	// listed, but counted in no balance, report, budget or event.
	Draft      bool    `json:"draft"`
	ExternalID *string `json:"external_id"`
	// CapitalFlow marks money paid into (positive) or taken out of
	// (negative) an investment account from outside Penny: capital, like a
	// transfer leg, not gain; income or expense in its category.
	CapitalFlow bool `json:"capital_flow"`
	// FeeCostAccountID is the investment whose management cost this
	// transaction of a cash account is; its category is then always
	// Spese di gestione.
	FeeCostAccountID *string `json:"fee_cost_account_id"`
	// CashbackBP and CashbackAccountID are the cashback of an expense
	// (issue #110), CashbackTransactionID the transaction the server keeps
	// for it; CashbackOf, on that transaction, is its expense.
	CashbackBP        *int    `json:"cashback_bp"`
	CashbackAccountID *string `json:"cashback_account_id"`
	// CashbackDate is the day the cashback comes in when it is not the
	// expense's own (issue #186).
	CashbackDate          *civil.Date `json:"cashback_date"`
	CashbackTransactionID *string     `json:"cashback_transaction_id"`
	CashbackOf            *string     `json:"cashback_of"`
	// EventID is the event the transaction was put in (issue #136).
	EventID *string `json:"event_id"`
	// SplitID makes the transaction a part of a split (issue #140).
	SplitID    *string `json:"split_id"`
	TransferID *string `json:"transfer_id"`
	Leg        *string `json:"leg"`
	Kind       string  `json:"kind"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
	// Transfer is the whole transfer, on its legs and on the one item that
	// stands for it in a collapsed list.
	Transfer *Transfer `json:"transfer,omitempty"`
	// Split is the whole split, on its parts in a list.
	Split *Split `json:"split,omitempty"`
	// Owed is what others owe back of an expense (issue #200), open or
	// closed, in the order given; empty on anything else.
	Owed []OwedShare `json:"owed"`
}

// TransactionInput is a new transaction. MerchantName finds or creates a
// merchant; it is exclusive with MerchantID. AccountID is empty only on a
// draft.
type TransactionInput struct {
	AccountID    string
	Date         civil.Date
	Amount       int64
	Description  string
	CategoryID   *string
	MerchantID   *string
	MerchantName *string
	Note         string
	NeedsReview  *bool
	Draft        bool
	ExternalID   *string
	CapitalFlow  bool
	// FeeCostAccountID makes the transaction a management cost of that
	// investment (see Transaction).
	FeeCostAccountID *string
	// CashbackBP with CashbackAccountID gives the expense a cashback.
	CashbackBP        *int
	CashbackAccountID *string
	// CashbackDate is the day the cashback comes in; nil for the expense's.
	CashbackDate *civil.Date
	// EventID puts the transaction in an event.
	EventID *string
	// Owed are the shares others owe back of the expense.
	Owed []OwedInput
}

const transactionSelect = `SELECT t.id, t.account_id, t.date, t.amount, t.description, t.category_id, t.merchant_id, m.name,
	t.note, t.needs_review, t.external_id, t.capital_flow, t.fee_cost_account_id, t.cashback_bp, t.cashback_account_id, t.cashback_date,
	(SELECT cb.id FROM transactions cb WHERE cb.cashback_of = t.id), t.cashback_of, t.event_id, t.split_id, t.transfer_id, t.leg, t.created_at, t.updated_at, t.draft
	FROM transactions t LEFT JOIN merchants m ON m.id = t.merchant_id`

func scanTransaction(row interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	var acc, cat, mer, merName, ext, cost, cbAccount, cbDate, cbTx, cbOf, ev, sp, tr, leg sql.NullString
	var cbBP sql.NullInt64
	var review, capital, draft int
	err := row.Scan(&t.ID, &acc, &t.Date, &t.Amount, &t.Description, &cat, &mer, &merName,
		&t.Note, &review, &ext, &capital, &cost, &cbBP, &cbAccount, &cbDate, &cbTx, &cbOf, &ev, &sp, &tr, &leg, &t.CreatedAt, &t.UpdatedAt, &draft)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, err
	}
	t.AccountID, t.CategoryID, t.MerchantID, t.MerchantName = strPtr(acc), strPtr(cat), strPtr(mer), strPtr(merName)
	t.ExternalID, t.TransferID, t.Leg, t.FeeCostAccountID = strPtr(ext), strPtr(tr), strPtr(leg), strPtr(cost)
	t.NeedsReview, t.CapitalFlow, t.Draft = review == 1, capital == 1, draft == 1
	t.Owed = []OwedShare{}
	if cbBP.Valid {
		bp := int(cbBP.Int64)
		t.CashbackBP = &bp
	}
	t.CashbackAccountID, t.CashbackTransactionID, t.CashbackOf, t.EventID, t.SplitID = strPtr(cbAccount), strPtr(cbTx), strPtr(cbOf), strPtr(ev), strPtr(sp)
	if cbDate.Valid {
		d, err := civil.Parse(cbDate.String)
		if err != nil {
			return Transaction{}, err
		}
		t.CashbackDate = &d
	}
	switch {
	case t.TransferID != nil:
		t.Kind = KindTransfer
	case t.Amount < 0:
		t.Kind = KindExpense
	default:
		t.Kind = KindIncome
	}
	return t, nil
}

func getTransaction(ctx context.Context, q querier, userID, id string) (Transaction, error) {
	return scanTransaction(q.QueryRowContext(ctx, transactionSelect+` WHERE t.id = $1 AND t.user_id = $2`, id, userID))
}

// checkAssignable refuses a category the user cannot pick by hand.
func checkAssignable(ctx context.Context, q querier, userID, categoryID, fieldName string) error {
	c, err := getCategory(ctx, q, userID, categoryID)
	if err != nil {
		return err
	}
	if c.SystemKey != nil && !ledger.Assignable(*c.SystemKey) {
		return invalid(fieldName, "category_not_assignable", "this category is assigned by the server only")
	}
	return nil
}

// checkCapitalFlow refuses a capital flow on an account that is not an
// investment.
func checkCapitalFlow(ctx context.Context, q querier, userID, accountID string) error {
	a, err := getAccount(ctx, q, userID, accountID)
	if err != nil {
		return err
	}
	if a.Kind != ledger.Investment {
		return invalid("capital_flow", "capital_flow_on_cash_account", "only a movement of an investment account can be a capital flow")
	}
	return nil
}

// checkFeeCost checks that a transaction of accountID can be the
// management cost of the investment costID, and returns the category it
// then has (Spese di gestione).
func checkFeeCost(ctx context.Context, q querier, userID, accountID, costID string) (string, error) {
	a, err := getAccount(ctx, q, userID, accountID)
	if err != nil {
		return "", err
	}
	if a.Kind != ledger.Cash {
		return "", invalid("fee_cost_account_id", "fee_cost_on_investment_account", "the costs an investment account records itself are part of its return")
	}
	cost, err := getAccount(ctx, q, userID, costID)
	if err != nil {
		return "", err
	}
	if cost.Kind != ledger.Investment {
		return "", invalid("fee_cost_account_id", "fee_cost_not_investment", "a management cost is the cost of an investment account")
	}
	return categoryBySystemKey(ctx, q, userID, ledger.KeyInvestmentFees)
}

// errFeeCostCategory refuses a category other than Spese di gestione on a
// management cost.
func errFeeCostCategory() error {
	return invalid("category_id", "category_not_assignable", "the category of a management cost is always Spese di gestione")
}

func checkMerchant(ctx context.Context, q querier, userID, id string) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM merchants WHERE id = $1 AND user_id = $2`, id, userID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func duplicateExternal(err error, table string) error {
	if isUnique(err, table+".external_id") {
		return errDuplicateExternal()
	}
	return err
}

func errDuplicateExternal() error {
	return conflict("duplicate_external_id", "this external_id was already imported")
}

// externalOfSplit is the first part of the split that holds an external
// id, or "": a payment split after its import keeps the id on the split,
// and importing it again must still find it (issue #140).
func externalOfSplit(ctx context.Context, q querier, userID, externalID string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT t.id FROM splits s JOIN transactions t ON t.split_id = s.id
		WHERE s.user_id = $1 AND s.external_id = $2 ORDER BY t.split_position LIMIT 1`, userID, externalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// checkDraft checks the rules of an account that may be missing: only a
// draft can be without one, and what needs an account (a capital flow, a
// management cost, an event) needs it on a draft too. A draft is a plain
// income or expense: no cashback.
func checkDraft(draft bool, account *string, capitalFlow bool, feeCost *string, cashbackBP *int, eventID *string) error {
	if draft && cashbackBP != nil {
		return invalid("draft", "draft_not_allowed", "a draft cannot carry a cashback")
	}
	if account != nil {
		return nil
	}
	if !draft {
		return invalid("account_id", "account_required", "only a draft can be without an account")
	}
	if capitalFlow || feeCost != nil || eventID != nil {
		return invalid("account_id", "account_required", "a capital flow, a management cost or an event needs an account, also on a draft")
	}
	return nil
}

// insertTransaction checks the references of in against the user and
// inserts it.
func (s *Store) insertTransaction(ctx context.Context, tx *sql.Tx, userID string, in TransactionInput) (string, error) {
	var account *string
	if in.AccountID != "" {
		account = &in.AccountID
	}
	if err := checkDraft(in.Draft, account, in.CapitalFlow, in.FeeCostAccountID, in.CashbackBP, in.EventID); err != nil {
		return "", err
	}
	if account != nil {
		if _, err := getAccount(ctx, tx, userID, in.AccountID); err != nil {
			return "", err
		}
	}
	if in.CapitalFlow {
		if err := checkCapitalFlow(ctx, tx, userID, in.AccountID); err != nil {
			return "", err
		}
	}
	switch {
	case in.FeeCostAccountID != nil:
		cat, err := checkFeeCost(ctx, tx, userID, in.AccountID, *in.FeeCostAccountID)
		if err != nil {
			return "", err
		}
		if in.CategoryID != nil && *in.CategoryID != cat {
			return "", errFeeCostCategory()
		}
		in.CategoryID = &cat
	case in.CategoryID != nil:
		if err := checkAssignable(ctx, tx, userID, *in.CategoryID, "category_id"); err != nil {
			return "", err
		}
	}
	if in.CashbackBP != nil {
		if err := checkCashback(ctx, tx, userID, in.AccountID, in.Amount, in.CashbackAccountID); err != nil {
			return "", err
		}
		if err := checkCashbackDate(in.Date, in.CashbackDate); err != nil {
			return "", err
		}
	} else {
		in.CashbackAccountID, in.CashbackDate = nil, nil
	}
	if in.EventID != nil {
		if err := checkEvent(ctx, tx, userID, *in.EventID, in.AccountID, in.FeeCostAccountID, in.CategoryID); err != nil {
			return "", err
		}
	}
	if in.ExternalID != nil {
		if id, err := externalOfSplit(ctx, tx, userID, *in.ExternalID); err != nil {
			return "", err
		} else if id != "" {
			return "", errDuplicateExternal()
		}
	}
	merchant := in.MerchantID
	if merchant != nil {
		if err := checkMerchant(ctx, tx, userID, *merchant); err != nil {
			return "", err
		}
	} else if in.MerchantName != nil {
		id, err := s.resolveMerchant(ctx, tx, userID, *in.MerchantName)
		if err != nil {
			return "", err
		}
		merchant = &id
	}
	review := in.CategoryID == nil && !in.Draft
	if in.NeedsReview != nil {
		review = *in.NeedsReview
	}
	id := NewID()
	now := s.stamp()
	_, err := tx.ExecContext(ctx, `INSERT INTO transactions (id, user_id, account_id, date, amount, description, category_id, merchant_id,
		note, needs_review, external_id, capital_flow, fee_cost_account_id, cashback_bp, cashback_account_id, cashback_date, event_id, draft, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19)`,
		id, userID, account, in.Date, in.Amount, in.Description, in.CategoryID, merchant, in.Note, b2i(review), in.ExternalID,
		b2i(in.CapitalFlow), in.FeeCostAccountID, in.CashbackBP, in.CashbackAccountID, in.CashbackDate, in.EventID, b2i(in.Draft), now)
	if err != nil {
		return "", duplicateExternal(err, "transactions")
	}
	if len(in.Owed) > 0 {
		if err := s.writeOwed(ctx, tx, userID, id, in.Owed); err != nil {
			return "", err
		}
		t, err := getTransaction(ctx, tx, userID, id)
		if err != nil {
			return "", err
		}
		if err := checkOwed(ctx, tx, userID, t); err != nil {
			return "", err
		}
	}
	if in.CashbackBP == nil {
		return id, nil
	}
	return id, s.syncCashback(ctx, tx, userID, id)
}

// CreateTransaction adds a transaction.
func (s *Store) CreateTransaction(ctx context.Context, userID string, in TransactionInput) (Transaction, error) {
	var t Transaction
	err := s.write(ctx, func(tx *sql.Tx) error {
		id, err := s.insertTransaction(ctx, tx, userID, in)
		if err != nil {
			return err
		}
		t, err = withOwed(ctx, tx, userID, id)
		return err
	})
	return t, err
}

// withOwed reads the transaction id with its shares.
func withOwed(ctx context.Context, q querier, userID, id string) (Transaction, error) {
	t, err := getTransaction(ctx, q, userID, id)
	if err != nil {
		return t, err
	}
	ts := []Transaction{t}
	err = attachOwed(ctx, q, userID, ts)
	return ts[0], err
}

// BatchError is the failure of one line of a batch.
type BatchError struct {
	Line int
	Err  error
}

func (e *BatchError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }
func (e *BatchError) Unwrap() error { return e.Err }

// BatchResult is what happened to one line.
type BatchResult struct {
	Line   int    `json:"line"`
	Status string `json:"status"` // created or duplicate
	ID     string `json:"id"`
}

// CreateTransactions adds many transactions at once, all or nothing. A line
// whose external_id is already known (stored, or earlier in the batch) is
// reported as a duplicate and skipped, with the id it already has.
func (s *Store) CreateTransactions(ctx context.Context, userID string, in []TransactionInput) ([]BatchResult, error) {
	out := make([]BatchResult, 0, len(in))
	err := s.write(ctx, func(tx *sql.Tx) error {
		out = out[:0]
		for i, line := range in {
			if line.ExternalID != nil {
				var id string
				err := tx.QueryRowContext(ctx, `SELECT id FROM transactions WHERE user_id = $1 AND external_id = $2`, userID, *line.ExternalID).Scan(&id)
				if err == nil {
					out = append(out, BatchResult{Line: i, Status: "duplicate", ID: id})
					continue
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if id, err := externalOfSplit(ctx, tx, userID, *line.ExternalID); err != nil {
					return err
				} else if id != "" {
					out = append(out, BatchResult{Line: i, Status: "duplicate", ID: id})
					continue
				}
			}
			id, err := s.insertTransaction(ctx, tx, userID, line)
			if err != nil {
				return &BatchError{Line: i, Err: err}
			}
			out = append(out, BatchResult{Line: i, Status: "created", ID: id})
		}
		return nil
	})
	return out, err
}

// GetTransaction returns one transaction, with its transfer when it is a
// leg.
func (s *Store) GetTransaction(ctx context.Context, userID, id string) (Transaction, error) {
	var t Transaction
	err := s.read(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = getTransaction(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		ts := []Transaction{t}
		if err := attachTransfers(ctx, tx, userID, ts); err != nil {
			return err
		}
		if err := attachSplits(ctx, tx, userID, ts); err != nil {
			return err
		}
		if err := attachOwed(ctx, tx, userID, ts); err != nil {
			return err
		}
		t = ts[0]
		return nil
	})
	return t, err
}

// TransactionPatch changes some fields; a nil field is left alone, a Set
// optional id with a nil value clears it.
type TransactionPatch struct {
	// AccountSet with a nil AccountID takes the account off a draft.
	AccountSet   bool
	AccountID    *string
	Date         *civil.Date
	Amount       *int64
	Description  *string
	CategorySet  bool
	CategoryID   *string
	MerchantSet  bool
	MerchantID   *string
	MerchantName *string
	Note         *string
	NeedsReview  *bool
	Draft        *bool
	ExternalSet  bool
	ExternalID   *string
	CapitalFlow  *bool
	FeeCostSet   bool
	FeeCostID    *string
	// CashbackSet with a nil CashbackBP takes the cashback off.
	CashbackSet        bool
	CashbackBP         *int
	CashbackAccountSet bool
	CashbackAccountID  *string
	// CashbackDateSet with a nil CashbackDate gives the cashback the
	// expense's date again.
	CashbackDateSet bool
	CashbackDate    *civil.Date
	// EventSet with a nil EventID takes the transaction out of its event.
	EventSet bool
	EventID  *string
	// OwedSet replaces the open shares of the expense with Owed.
	OwedSet bool
	Owed    []OwedInput
}

func errLegReadOnly() error {
	return conflict("transfer_leg_read_only", "a transfer leg changes only through its transfer")
}

// readOnly refuses a transaction that changes only through what it belongs
// to: a transfer leg, a cashback, a part of a split.
func readOnly(t Transaction) error {
	switch {
	case t.TransferID != nil:
		return errLegReadOnly()
	case t.CashbackOf != nil:
		return errCashbackReadOnly()
	case t.SplitID != nil:
		return errSplitPartReadOnly()
	}
	return nil
}

// UpdateTransaction applies p. Transfer legs are refused.
func (s *Store) UpdateTransaction(ctx context.Context, userID, id string, p TransactionPatch) (Transaction, error) {
	var t Transaction
	err := s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getTransaction(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := readOnly(cur); err != nil {
			return err
		}
		if refund, err := isRefund(ctx, tx, userID, id); err != nil {
			return err
		} else if refund && ((p.Amount != nil && *p.Amount != cur.Amount) || (p.CategorySet && !sameID(p.CategoryID, cur.CategoryID)) ||
			(p.Draft != nil && *p.Draft) || (p.FeeCostSet && p.FeeCostID != nil) || (p.CapitalFlow != nil && *p.CapitalFlow)) {
			return errOwedRefundReadOnly()
		} else if refund && p.AccountSet && p.AccountID != nil {
			// A refund stays on a cash account, where it lowers its
			// expense's category.
			if a, err := getAccount(ctx, tx, userID, *p.AccountID); err != nil {
				return err
			} else if a.Kind != ledger.Cash {
				return errOwedRefundReadOnly()
			}
		}
		oldCategory, oldEvent := cur.CategoryID, cur.EventID
		if p.AccountSet {
			if p.AccountID != nil {
				if _, err := getAccount(ctx, tx, userID, *p.AccountID); err != nil {
					return err
				}
			}
			cur.AccountID = p.AccountID
		}
		wasDraft, hadFeeCost := cur.Draft, cur.FeeCostAccountID != nil
		if p.Draft != nil {
			cur.Draft = *p.Draft
		}
		if p.FeeCostSet {
			cur.FeeCostAccountID = p.FeeCostID
		}
		if p.CapitalFlow != nil {
			cur.CapitalFlow = *p.CapitalFlow
		}
		if p.CashbackSet {
			cur.CashbackBP = p.CashbackBP
		}
		if p.EventSet {
			cur.EventID = p.EventID
		}
		if err := checkDraft(cur.Draft, cur.AccountID, cur.CapitalFlow, cur.FeeCostAccountID, cur.CashbackBP, cur.EventID); err != nil {
			return err
		}
		if wasDraft && !cur.Draft && p.NeedsReview == nil && cur.CategoryID == nil && !p.CategorySet {
			// Completed without a category: like a new one, to review.
			cur.NeedsReview = true
		}
		if p.Date != nil {
			cur.Date = *p.Date
		}
		if p.Amount != nil {
			cur.Amount = *p.Amount
		}
		if p.Description != nil {
			cur.Description = *p.Description
		}
		switch {
		case cur.FeeCostAccountID != nil:
			cat, err := checkFeeCost(ctx, tx, userID, *cur.AccountID, *cur.FeeCostAccountID)
			if err != nil {
				return err
			}
			if p.CategorySet && (p.CategoryID == nil || *p.CategoryID != cat) {
				return errFeeCostCategory()
			}
			cur.CategoryID = &cat
		case p.CategorySet:
			if p.CategoryID != nil {
				if err := checkAssignable(ctx, tx, userID, *p.CategoryID, "category_id"); err != nil {
					return err
				}
			}
			cur.CategoryID = p.CategoryID
		case hadFeeCost:
			// No longer a management cost, and no new category: it takes
			// Spese di gestione off.
			cur.CategoryID = nil
		}
		if p.MerchantSet {
			cur.MerchantID = p.MerchantID
			if p.MerchantID != nil {
				if err := checkMerchant(ctx, tx, userID, *p.MerchantID); err != nil {
					return err
				}
			}
		}
		if p.MerchantName != nil {
			mid, err := s.resolveMerchant(ctx, tx, userID, *p.MerchantName)
			if err != nil {
				return err
			}
			cur.MerchantID = &mid
		}
		if p.Note != nil {
			cur.Note = *p.Note
		}
		if p.NeedsReview != nil {
			cur.NeedsReview = *p.NeedsReview
		}
		if p.ExternalSet {
			cur.ExternalID = p.ExternalID
			if cur.ExternalID != nil {
				if id, err := externalOfSplit(ctx, tx, userID, *cur.ExternalID); err != nil {
					return err
				} else if id != "" {
					return errDuplicateExternal()
				}
			}
		}
		if p.CashbackAccountSet {
			cur.CashbackAccountID = p.CashbackAccountID
		}
		if p.CashbackDateSet {
			cur.CashbackDate = p.CashbackDate
		}
		if cur.CashbackBP == nil {
			cur.CashbackAccountID, cur.CashbackDate = nil, nil
		} else if err := checkCashback(ctx, tx, userID, *cur.AccountID, cur.Amount, cur.CashbackAccountID); err != nil {
			return err
		} else if err := checkCashbackDate(cur.Date, cur.CashbackDate); err != nil {
			return err
		}
		if cur.CapitalFlow && (p.CapitalFlow != nil || p.AccountSet) {
			if err := checkCapitalFlow(ctx, tx, userID, *cur.AccountID); err != nil {
				return err
			}
		}
		if cur.EventID != nil {
			if err := checkEvent(ctx, tx, userID, *cur.EventID, *cur.AccountID, cur.FeeCostAccountID, cur.CategoryID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE transactions SET account_id = $1, date = $2, amount = $3, description = $4, category_id = $5,
			merchant_id = $6, note = $7, needs_review = $8, external_id = $9, capital_flow = $10, fee_cost_account_id = $11, cashback_bp = $12,
			cashback_account_id = $13, cashback_date = $14, event_id = $15, draft = $16, updated_at = $17 WHERE id = $18 AND user_id = $19`,
			cur.AccountID, cur.Date, cur.Amount, cur.Description, cur.CategoryID, cur.MerchantID, cur.Note, b2i(cur.NeedsReview),
			cur.ExternalID, b2i(cur.CapitalFlow), cur.FeeCostAccountID, cur.CashbackBP, cur.CashbackAccountID, cur.CashbackDate, cur.EventID, b2i(cur.Draft), s.stamp(), id, userID)
		if err != nil {
			return duplicateExternal(err, "transactions")
		}
		if err := s.syncCashback(ctx, tx, userID, id); err != nil {
			return err
		}
		if p.OwedSet {
			if err := s.writeOwed(ctx, tx, userID, id, p.Owed); err != nil {
				return err
			}
		}
		if err := checkOwed(ctx, tx, userID, cur); err != nil {
			return err
		}
		if !sameID(oldCategory, cur.CategoryID) {
			// The refunds of its shares follow the expense.
			if _, err := tx.ExecContext(ctx, `UPDATE transactions SET category_id = $1, needs_review = $2, updated_at = $3 WHERE user_id = $4
				AND id IN (SELECT refund_id FROM owed_shares WHERE user_id = $4 AND expense_id = $5 AND refund_id IS NOT NULL)`,
				cur.CategoryID, b2i(cur.CategoryID == nil), s.stamp(), userID, id); err != nil {
				return err
			}
		}
		if err := s.moveRefunds(ctx, tx, userID, id, oldEvent, cur.EventID); err != nil {
			return err
		}
		t, err = withOwed(ctx, tx, userID, id)
		return err
	})
	return t, err
}

// DeleteTransaction deletes a transaction that is not a transfer leg. An
// occurrence it was posted from stays posted, without the link.
func (s *Store) DeleteTransaction(ctx context.Context, userID, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		cur, err := getTransaction(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := readOnly(cur); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE occurrences SET transaction_id = NULL WHERE user_id = $1 AND transaction_id = $2`, userID, id); err != nil {
			return err
		}
		if err := reopenOwed(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM owed_shares WHERE user_id = $1 AND expense_id = $2`, userID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE user_id = $1 AND cashback_of = $2`, userID, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM transactions WHERE id = $1 AND user_id = $2`, id, userID)
		return err
	})
}

// TransactionFilter selects transactions. Zero values select everything.
type TransactionFilter struct {
	AccountID   string
	CategoryID  string // "none" selects the uncategorised
	MerchantID  string
	From, To    *civil.Date
	NeedsReview *bool
	// Draft selects the drafts (true) or the others.
	Draft *bool
	Kind  string
	Q     string
	// Cashback selects the expenses that carry a cashback (true) or not.
	Cashback *bool
	// EventID selects the transactions of an event.
	EventID string
	// AmountMin and AmountMax bound the amount without its sign (issue
	// #181), in cents.
	AmountMin, AmountMax *int64
	// Origin is "recurring" (posted by a series) or "manual".
	Origin string
	// Only is "cashback" (linked to an expense or in the Cashback system
	// category) or "refunds" (an income in a category that also has
	// expenses, not a cashback).
	Only string
}

// Filter values of Origin and Only.
const (
	OriginRecurring = "recurring"
	OriginManual    = "manual"
	OnlyCashback    = "cashback"
	OnlyRefunds     = "refunds"
)

// fromSeries is true for a transaction posted by an occurrence, or a leg
// of a transfer posted by one. The list's origin filter and the reports'
// Txn.Recurring both use it (issue #224). Two lookups, one per index of
// occurrences, so that it costs little on every row of a report.
const fromSeries = `(EXISTS (SELECT 1 FROM occurrences o WHERE o.transaction_id = t.id AND o.user_id = t.user_id)
	OR (t.transfer_id IS NOT NULL AND EXISTS (SELECT 1 FROM occurrences o WHERE o.transfer_id = t.transfer_id AND o.user_id = t.user_id)))`

// seriesOf is the series a transaction or a leg of a transfer was posted
// by, NULL for one entered by hand: the same two lookups as fromSeries.
const seriesOf = `COALESCE((SELECT o.series_id FROM occurrences o WHERE o.transaction_id = t.id AND o.user_id = t.user_id LIMIT 1),
	(SELECT o.series_id FROM occurrences o WHERE t.transfer_id IS NOT NULL AND o.transfer_id = t.transfer_id AND o.user_id = t.user_id LIMIT 1))`

// isCashback is true for a cashback: linked to its expense, or typed by
// hand in the Cashback system category.
const isCashback = `(t.cashback_of IS NOT NULL OR t.category_id IN
	(SELECT id FROM categories WHERE user_id = t.user_id AND system_key = 'cashback'))`

// Totals sums a whole filter, not one page. Income and expenses are what
// the reports count (see counted), drafts left out; Count has them.
type Totals struct {
	Count    int   `json:"count"`
	Income   int64 `json:"income"`
	Expenses int64 `json:"expenses"`
}

// TransactionPage is one page of a list.
type TransactionPage struct {
	Items      []Transaction `json:"items"`
	NextCursor *string       `json:"next_cursor"`
	Totals     Totals        `json:"totals"`
}

// counted is the condition of a transaction the reports count as income or
// expense: one that is not a transfer leg nor a management cost, on a cash
// account or a capital flow (or a draft with no account yet, which is an
// income or an expense too, and which sums leave out on their own), or the fee leg of a transfer whose fee is
// nobody's management cost (between two cash accounts). Other transactions
// on investment accounts are part of their return, and the other legs move
// money between the user's own accounts.
const counted = `((t.transfer_id IS NULL AND t.fee_cost_account_id IS NULL
		AND (t.capital_flow = 1 OR t.account_id IS NULL OR EXISTS (SELECT 1 FROM accounts ca WHERE ca.id = t.account_id AND ca.kind = 'cash')))
	OR (t.leg = 'fee' AND EXISTS (SELECT 1 FROM transfers ct WHERE ct.id = t.transfer_id AND ct.fee_cost_account_id IS NULL)))`

// likeEscape is the LIKE pattern of a search for s anywhere in a text
// folded with penny_fold: s is folded the same way (issue #230), and its
// %, _ and \ match themselves.
func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(fold.String(s)) + "%"
}

// where builds the conditions of a filter. Without an account filter a
// transfer stands as its outgoing leg, plus its fee leg when it has a fee,
// both with the transfer attached: the fee has its own category and payer.
func (f TransactionFilter) where(userID string) (string, []any) {
	conds := []string{"t.user_id = $1"}
	args := []any{userID}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.AccountID != "" {
		conds = append(conds, "t.account_id = "+arg(f.AccountID))
	} else {
		conds = append(conds, "(t.transfer_id IS NULL OR t.leg IN ('out', 'fee'))")
	}
	switch f.CategoryID {
	case "":
	case "none":
		conds = append(conds, "t.category_id IS NULL AND (t.transfer_id IS NULL OR "+counted+")")
	default:
		p := arg(f.CategoryID)
		conds = append(conds, "(t.category_id = "+p+" OR t.category_id IN (SELECT id FROM categories WHERE user_id = $1 AND parent_id = "+p+"))")
	}
	switch f.MerchantID {
	case "":
	case "none":
		conds = append(conds, "t.merchant_id IS NULL")
	default:
		conds = append(conds, "t.merchant_id = "+arg(f.MerchantID))
	}
	if f.AmountMin != nil {
		conds = append(conds, "ABS(t.amount) >= "+arg(*f.AmountMin))
	}
	if f.AmountMax != nil {
		conds = append(conds, "ABS(t.amount) <= "+arg(*f.AmountMax))
	}
	switch f.Origin {
	case OriginRecurring:
		conds = append(conds, fromSeries)
	case OriginManual:
		conds = append(conds, "NOT "+fromSeries)
	}
	switch f.Only {
	case OnlyCashback:
		conds = append(conds, isCashback)
	case OnlyRefunds:
		conds = append(conds, counted+` AND t.amount > 0 AND NOT `+isCashback+` AND EXISTS (SELECT 1 FROM transactions r
			WHERE r.user_id = t.user_id AND r.category_id = t.category_id AND r.amount < 0 AND r.draft = 0)`)
	}
	if f.EventID != "" {
		conds = append(conds, "t.event_id = "+arg(f.EventID))
	}
	if f.From != nil {
		conds = append(conds, "t.date >= "+arg(*f.From))
	}
	if f.To != nil {
		conds = append(conds, "t.date <= "+arg(*f.To))
	}
	if f.NeedsReview != nil {
		conds = append(conds, "t.needs_review = "+arg(b2i(*f.NeedsReview)))
	}
	if f.Draft != nil {
		conds = append(conds, "t.draft = "+arg(b2i(*f.Draft)))
	}
	switch {
	case f.Cashback == nil:
	case *f.Cashback:
		conds = append(conds, "t.cashback_bp IS NOT NULL")
	default:
		conds = append(conds, "t.cashback_bp IS NULL")
	}
	switch f.Kind {
	case KindExpense:
		conds = append(conds, counted+" AND t.amount < 0")
	case KindIncome:
		conds = append(conds, counted+" AND t.amount > 0")
	case KindTransfer:
		conds = append(conds, "t.transfer_id IS NOT NULL")
	}
	if f.Q != "" {
		p := arg(likeEscape(f.Q))
		conds = append(conds, "(penny_fold(t.description) LIKE "+p+" ESCAPE '\\' OR penny_fold(t.note) LIKE "+p+" ESCAPE '\\' OR penny_fold(m.name) LIKE "+p+" ESCAPE '\\')")
	}
	return strings.Join(conds, " AND "), args
}

// EncodeCursor and DecodeCursor make the opaque cursor of a list.
func EncodeCursor(d civil.Date, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(d.String() + "|" + id))
}

func DecodeCursor(c string) (civil.Date, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0, "", errors.New("bad cursor")
	}
	ds, id, ok := strings.Cut(string(b), "|")
	if !ok || id == "" {
		return 0, "", errors.New("bad cursor")
	}
	d, err := civil.Parse(ds)
	return d, id, err
}

// afterCursor is the condition of the rows after cursor in a list ordered
// by date and id, newest first. prefix qualifies the two columns ("t." or
// ""); arg adds an argument to the query and returns its placeholder.
func afterCursor(cursor, prefix string, arg func(any) string) (string, error) {
	d, id, err := DecodeCursor(cursor)
	if err != nil {
		return "", invalid("cursor", "invalid", "the cursor is not one this API gave")
	}
	pd := arg(d)
	return "(" + prefix + "date < " + pd + " OR (" + prefix + "date = " + pd + " AND " + prefix + "id < " + arg(id) + "))", nil
}

// cutPage trims rows read with a LIMIT of limit+1 to one page, and returns
// the cursor of the next page when there is one.
func cutPage[T any](items []T, limit int, key func(T) (civil.Date, string)) ([]T, *string) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	c := EncodeCursor(key(items[limit-1]))
	return items, &c
}

// ListTransactions returns a page of the filter, newest first.
func (s *Store) ListTransactions(ctx context.Context, userID string, f TransactionFilter, limit int, cursor string) (TransactionPage, error) {
	page := TransactionPage{Items: []Transaction{}}
	err := s.read(ctx, func(tx *sql.Tx) error {
		where, args := f.where(userID)
		err := tx.QueryRowContext(ctx, `SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN t.amount > 0 AND t.draft = 0 AND `+counted+` THEN t.amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.amount < 0 AND t.draft = 0 AND `+counted+` THEN -t.amount ELSE 0 END), 0)
			FROM transactions t LEFT JOIN merchants m ON m.id = t.merchant_id WHERE `+where, args...).
			Scan(&page.Totals.Count, &page.Totals.Income, &page.Totals.Expenses)
		if err != nil {
			return err
		}
		arg := func(v any) string {
			args = append(args, v)
			return fmt.Sprintf("$%d", len(args))
		}
		if cursor != "" {
			cond, err := afterCursor(cursor, "t.", arg)
			if err != nil {
				return err
			}
			where += " AND " + cond
		}
		items, err := queryAll(ctx, tx, scanTransaction, transactionSelect+` WHERE `+where+` ORDER BY t.date DESC, t.id DESC LIMIT `+arg(limit+1), args...)
		if err != nil {
			return err
		}
		page.Items, page.NextCursor = cutPage(items, limit, func(t Transaction) (civil.Date, string) { return t.Date, t.ID })
		if err := attachTransfers(ctx, tx, userID, page.Items); err != nil {
			return err
		}
		if err := attachSplits(ctx, tx, userID, page.Items); err != nil {
			return err
		}
		return attachOwed(ctx, tx, userID, page.Items)
	})
	return page, err
}
