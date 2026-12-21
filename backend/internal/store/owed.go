package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
)

// Money others owe back for an expense (issue #200). The expense counts in
// full; each share is a person and an amount. A share is received as a
// refund, an income in the expense's category that brings the expense
// down; or let go, and it stays at the user's charge. A share received in
// part splits in what came back and what is still owed. Deleting a refund
// opens its share again. The amount and category of a refund follow its
// share and expense.

// The status of a share.
const (
	OwedOpen     = "open"
	OwedReceived = "received"
	OwedForgiven = "forgiven"
)

// OwedShare is what one person owes back of one expense, in positive cents.
type OwedShare struct {
	ID         string      `json:"id"`
	ExpenseID  string      `json:"expense_id"`
	Person     string      `json:"person"`
	Amount     int64       `json:"amount"`
	Status     string      `json:"status"`
	RefundID   *string     `json:"refund_id"`
	ForgivenOn *civil.Date `json:"forgiven_on"`
	position   int
}

// OwedInput is an open share given with its expense.
type OwedInput struct {
	Person string `json:"person"`
	Amount int64  `json:"amount"`
}

// OwedExpense is what the list of open shares shows of their expense.
type OwedExpense struct {
	ID           string     `json:"id"`
	AccountID    *string    `json:"account_id"`
	Date         civil.Date `json:"date"`
	Amount       int64      `json:"amount"`
	Description  string     `json:"description"`
	MerchantName *string    `json:"merchant_name"`
	CategoryID   *string    `json:"category_id"`
}

// OwedItem is an open share with its expense.
type OwedItem struct {
	OwedShare
	Expense OwedExpense `json:"expense"`
}

// OwedList is every open share, oldest expense first, and the names the
// user has given people, most recent first, to pick from.
type OwedList struct {
	Items  []OwedItem `json:"items"`
	People []string   `json:"people"`
}

const owedColumns = `o.id, o.expense_id, o.person, o.amount, o.position, o.refund_id, o.forgiven_on`

func scanOwed(row scanner) (OwedShare, error) {
	var sh OwedShare
	var refund, forgiven sql.NullString
	err := row.Scan(&sh.ID, &sh.ExpenseID, &sh.Person, &sh.Amount, &sh.position, &refund, &forgiven)
	if errors.Is(err, sql.ErrNoRows) {
		return OwedShare{}, ErrNotFound
	}
	if err != nil {
		return OwedShare{}, err
	}
	sh.RefundID = strPtr(refund)
	sh.Status = OwedOpen
	switch {
	case sh.RefundID != nil:
		sh.Status = OwedReceived
	case forgiven.Valid:
		d, err := civil.Parse(forgiven.String)
		if err != nil {
			return OwedShare{}, err
		}
		sh.ForgivenOn, sh.Status = &d, OwedForgiven
	}
	return sh, nil
}

func getOwed(ctx context.Context, q querier, userID, id string) (OwedShare, error) {
	return scanOwed(q.QueryRowContext(ctx, `SELECT `+owedColumns+` FROM owed_shares o WHERE o.id = $1 AND o.user_id = $2`, id, userID))
}

func errOwedClosed() error {
	return conflict("owed_closed", "this share was already received or let go")
}

func errOwedRefundReadOnly() error {
	return conflict("owed_refund_read_only", "the amount and category of a refund follow the share it pays back")
}

// attachOwed fills the shares of the transactions, in their order.
func attachOwed(ctx context.Context, q querier, userID string, items []Transaction) error {
	if len(items) == 0 {
		return nil
	}
	var ids []string
	at := map[string][]int{}
	for i := range items {
		items[i].Owed = []OwedShare{}
		if items[i].Amount >= 0 {
			continue
		}
		if _, ok := at[items[i].ID]; !ok {
			ids = append(ids, items[i].ID)
		}
		at[items[i].ID] = append(at[items[i].ID], i)
	}
	if len(ids) == 0 {
		return nil
	}
	args, ph := inList([]any{userID}, ids)
	list, err := queryAll(ctx, q, scanOwed, `SELECT `+owedColumns+` FROM owed_shares o WHERE o.user_id = $1 AND o.expense_id IN (`+
		ph+`) ORDER BY o.expense_id, o.position, o.id`, args...)
	if err != nil {
		return err
	}
	for _, sh := range list {
		for _, i := range at[sh.ExpenseID] {
			items[i].Owed = append(items[i].Owed, sh)
		}
	}
	return nil
}

// hasOwed is true when the expense id has shares.
func hasOwed(ctx context.Context, q querier, userID, id string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM owed_shares WHERE user_id = $1 AND expense_id = $2`, userID, id).Scan(&n)
	return n > 0, err
}

// isRefund is true when the transaction id pays back a share.
func isRefund(ctx context.Context, q querier, userID, id string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM owed_shares WHERE user_id = $1 AND refund_id = $2`, userID, id).Scan(&n)
	return n > 0, err
}

// owedExpense is true for a transaction that can carry shares: a plain
// expense that counts, on a cash account (kind is its account's), not a
// draft, a transfer leg, a part of a split, a capital flow or a management
// cost.
func owedExpense(t Transaction, kind ledger.Kind) bool {
	return kind == ledger.Cash && t.Amount < 0 && !t.Draft && t.TransferID == nil && t.SplitID == nil && t.CashbackOf == nil && !t.CapitalFlow && t.FeeCostAccountID == nil
}

// writeOwed replaces the open shares of the expense id with in, after the
// closed ones; checkOwed checks the result.
func (s *Store) writeOwed(ctx context.Context, tx *sql.Tx, userID, id string, in []OwedInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM owed_shares WHERE user_id = $1 AND expense_id = $2 AND refund_id IS NULL AND forgiven_on IS NULL`,
		userID, id); err != nil {
		return err
	}
	var next int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM owed_shares WHERE user_id = $1 AND expense_id = $2`,
		userID, id).Scan(&next); err != nil {
		return err
	}
	now := s.stamp()
	for i, sh := range in {
		if _, err := tx.ExecContext(ctx, `INSERT INTO owed_shares (id, user_id, expense_id, person, amount, position, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, NewID(), userID, id, sh.Person, sh.Amount, next+i, now); err != nil {
			return err
		}
	}
	return nil
}

// checkOwed checks the shares of the expense t: on an expense that can
// carry them, together no more than it, at most limits.OwedShares.
func checkOwed(ctx context.Context, q querier, userID string, t Transaction) error {
	var n int
	var sum int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(amount), 0) FROM owed_shares WHERE user_id = $1 AND expense_id = $2`,
		userID, t.ID).Scan(&n, &sum); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	var kind ledger.Kind
	if t.AccountID != nil {
		a, err := getAccount(ctx, q, userID, *t.AccountID)
		if err != nil {
			return err
		}
		kind = a.Kind
	}
	switch {
	case !owedExpense(t, kind):
		return invalid("owed", "owed_not_expense", "only a plain expense can have shares others owe back")
	case sum > -t.Amount:
		return invalid("owed", "owed_over_amount", "the shares others owe back are more than the expense")
	case n > limits.OwedShares:
		return invalid("owed", "too_many", fmt.Sprintf("an expense has at most %d shares", limits.OwedShares))
	}
	return nil
}

// reopenOwed opens again the shares the transaction id paid back, before
// it goes: each is put together with what the same person still owes of
// the same expense, if anything.
func reopenOwed(ctx context.Context, tx *sql.Tx, userID, id string) error {
	list, err := queryAll(ctx, tx, scanOwed, `SELECT `+owedColumns+` FROM owed_shares o WHERE o.user_id = $1 AND o.refund_id = $2`, userID, id)
	if err != nil {
		return err
	}
	for _, sh := range list {
		var sib string
		var amount int64
		err := tx.QueryRowContext(ctx, `SELECT id, amount FROM owed_shares WHERE user_id = $1 AND expense_id = $2 AND person = $3
			AND refund_id IS NULL AND forgiven_on IS NULL ORDER BY position LIMIT 1`, userID, sh.ExpenseID, sh.Person).Scan(&sib, &amount)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			amount = 0
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx, `DELETE FROM owed_shares WHERE id = $1 AND user_id = $2`, sib, userID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owed_shares SET refund_id = NULL, amount = amount + $1 WHERE id = $2 AND user_id = $3`,
			amount, sh.ID, userID); err != nil {
			return err
		}
	}
	return nil
}

// closeOwed links the open share sh to the refund id for amount, splitting
// off what is still owed when amount is less than the share.
func (s *Store) closeOwed(ctx context.Context, tx *sql.Tx, userID string, sh OwedShare, refund string, amount int64) error {
	if amount < sh.Amount {
		if _, err := tx.ExecContext(ctx, `UPDATE owed_shares SET position = position + 1 WHERE user_id = $1 AND expense_id = $2 AND position > $3`,
			userID, sh.ExpenseID, sh.position); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO owed_shares (id, user_id, expense_id, person, amount, position, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, NewID(), userID, sh.ExpenseID, sh.Person, sh.Amount-amount, sh.position+1, s.stamp()); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE owed_shares SET amount = $1, refund_id = $2 WHERE id = $3 AND user_id = $4`, amount, refund, sh.ID, userID)
	return err
}

// openOwed returns the share id, refusing one that is not open.
func openOwed(ctx context.Context, q querier, userID, id string) (OwedShare, error) {
	sh, err := getOwed(ctx, q, userID, id)
	if err != nil {
		return OwedShare{}, err
	}
	if sh.Status != OwedOpen {
		return OwedShare{}, errOwedClosed()
	}
	return sh, nil
}

// ReceiveOwed records that the shares ids came back on the cash account
// accountID on date: one refund each, in its expense's category and
// event, named after the person. amount, with a single share, is what came back of it.
func (s *Store) ReceiveOwed(ctx context.Context, userID string, ids []string, accountID string, date civil.Date, amount *int64) ([]Transaction, error) {
	var out []Transaction
	err := s.write(ctx, func(tx *sql.Tx) error {
		out = out[:0]
		a, err := getAccount(ctx, tx, userID, accountID)
		if err != nil {
			return err
		}
		if a.Kind != ledger.Cash {
			return invalid("account_id", "owed_account_not_cash", "money paid back comes into a cash account")
		}
		for _, id := range ids {
			sh, err := openOwed(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			got := sh.Amount
			if amount != nil {
				if *amount > sh.Amount {
					return invalid("amount", "owed_amount_too_large", "more than the share came back")
				}
				got = *amount
			}
			exp, err := getTransaction(ctx, tx, userID, sh.ExpenseID)
			if err != nil {
				return err
			}
			review := exp.CategoryID == nil
			rid, err := s.insertTransaction(ctx, tx, userID, TransactionInput{AccountID: a.ID, Date: date, Amount: got, Description: sh.Person,
				CategoryID: exp.CategoryID, NeedsReview: &review, EventID: exp.EventID})
			if err != nil {
				return err
			}
			if err := s.closeOwed(ctx, tx, userID, sh, rid, got); err != nil {
				return err
			}
			r, err := getTransaction(ctx, tx, userID, rid)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return attachOwed(ctx, tx, userID, out)
	})
	return out, err
}

// LinkOwed makes the income txID, typed by hand, the refund of the share
// id: it moves into the expense's category, and into its event unless it
// already is in one (issue #250).
func (s *Store) LinkOwed(ctx context.Context, userID, id, txID string) (Transaction, error) {
	var t Transaction
	err := s.write(ctx, func(tx *sql.Tx) error {
		sh, err := openOwed(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		in, err := getTransaction(ctx, tx, userID, txID)
		if err != nil {
			return err
		}
		if in.Amount <= 0 || in.Draft || in.TransferID != nil || in.SplitID != nil || in.CashbackOf != nil || in.CapitalFlow || in.FeeCostAccountID != nil {
			return invalid("transaction_id", "owed_not_income", "a share is paid back by a plain income")
		}
		if a, err := getAccount(ctx, tx, userID, *in.AccountID); err != nil {
			return err
		} else if a.Kind != ledger.Cash {
			return invalid("transaction_id", "owed_not_income", "money paid back comes into a cash account")
		}
		if linked, err := isRefund(ctx, tx, userID, in.ID); err != nil {
			return err
		} else if linked {
			return conflict("owed_already_linked", "this income already pays back a share")
		}
		if in.Amount > sh.Amount {
			return invalid("transaction_id", "owed_amount_too_large", "the income is more than the share")
		}
		exp, err := getTransaction(ctx, tx, userID, sh.ExpenseID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE transactions SET category_id = $1, needs_review = $2, event_id = COALESCE(event_id, $3), updated_at = $4
			WHERE id = $5 AND user_id = $6`, exp.CategoryID, b2i(exp.CategoryID == nil), exp.EventID, s.stamp(), in.ID, userID); err != nil {
			return err
		}
		if err := s.closeOwed(ctx, tx, userID, sh, in.ID, in.Amount); err != nil {
			return err
		}
		if t, err = getTransaction(ctx, tx, userID, in.ID); err != nil {
			return err
		}
		ts := []Transaction{t}
		err = attachOwed(ctx, tx, userID, ts)
		t = ts[0]
		return err
	})
	return t, err
}

// ForgiveOwed lets the share id go on today, the installation's date: it
// stays at the user's charge.
func (s *Store) ForgiveOwed(ctx context.Context, userID, id string, today civil.Date) (OwedShare, error) {
	var sh OwedShare
	err := s.write(ctx, func(tx *sql.Tx) error {
		if _, err := openOwed(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owed_shares SET forgiven_on = $1 WHERE id = $2 AND user_id = $3`, today, id, userID); err != nil {
			return err
		}
		var err error
		sh, err = getOwed(ctx, tx, userID, id)
		return err
	})
	return sh, err
}

// ListOwed returns the open shares and the names to pick from.
func (s *Store) ListOwed(ctx context.Context, userID string) (OwedList, error) {
	l := OwedList{Items: []OwedItem{}, People: []string{}}
	err := s.read(ctx, func(tx *sql.Tx) error {
		items, err := queryAll(ctx, tx, func(row scanner) (OwedItem, error) {
			var it OwedItem
			var refund, forgiven, acc, mer, cat sql.NullString
			err := row.Scan(&it.ID, &it.ExpenseID, &it.Person, &it.Amount, &it.position, &refund, &forgiven,
				&acc, &it.Expense.Date, &it.Expense.Amount, &it.Expense.Description, &mer, &cat)
			it.Status, it.Expense.ID = OwedOpen, it.ExpenseID
			it.Expense.AccountID, it.Expense.MerchantName, it.Expense.CategoryID = strPtr(acc), strPtr(mer), strPtr(cat)
			return it, err
		}, `SELECT `+owedColumns+`, t.account_id, t.date, t.amount, t.description, m.name, t.category_id
			FROM owed_shares o JOIN transactions t ON t.id = o.expense_id LEFT JOIN merchants m ON m.id = t.merchant_id
			WHERE o.user_id = $1 AND o.refund_id IS NULL AND o.forgiven_on IS NULL ORDER BY t.date, t.id, o.position`, userID)
		if err != nil {
			return err
		}
		l.Items = append(l.Items, items...)
		people, err := queryAll(ctx, tx, func(row scanner) (string, error) {
			var p string
			return p, row.Scan(&p)
		}, `SELECT person FROM owed_shares WHERE user_id = $1 GROUP BY person ORDER BY MAX(created_at) DESC, person LIMIT 100`, userID)
		l.People = append(l.People, people...)
		return err
	})
	return l, err
}
