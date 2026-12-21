package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// keyer hands out the keys of one section: "account-1", "account-2", …
type keyer struct {
	prefix string
	ids    map[string]string
}

func newKeyer(prefix string) *keyer { return &keyer{prefix: prefix, ids: map[string]string{}} }

func (k *keyer) add(id string) string {
	key := fmt.Sprintf("%s-%d", k.prefix, len(k.ids)+1)
	k.ids[id] = key
	return key
}

func (k *keyer) of(id *string) *string {
	if id == nil {
		return nil
	}
	key, ok := k.ids[*id]
	if !ok {
		return nil
	}
	return &key
}

func (k *keyer) must(id string) string { return *k.of(&id) }

// Export writes everything the user owns as an export document. today is
// the installation's day.
func (s *Store) Export(ctx context.Context, userID string, today civil.Date) (exportdoc.Document, error) {
	doc := exportdoc.Document{Format: exportdoc.Format, Version: exportdoc.Version, ExportedAt: s.stamp(),
		Accounts: []exportdoc.Account{}, Categories: []exportdoc.Category{}, Merchants: []exportdoc.Merchant{},
		Valuations: []exportdoc.Valuation{}, Transactions: []exportdoc.Transaction{}, Transfers: []exportdoc.Transfer{},
		Series: []exportdoc.Series{}, Occurrences: []exportdoc.Occurrence{}}
	accounts, categories, merchants := newKeyer("account"), newKeyer("category"), newKeyer("merchant")
	transactions, transfers, series := newKeyer("transaction"), newKeyer("transfer"), newKeyer("series")
	events := newKeyer("event")

	err := s.read(ctx, func(tx *sql.Tx) error {
		accs, err := queryAll(ctx, tx, scanAccount, `SELECT `+accountColumns+` FROM accounts WHERE user_id = $1 ORDER BY sort_order, name, id`, userID)
		if err != nil {
			return err
		}
		for _, a := range accs {
			doc.Accounts = append(doc.Accounts, exportdoc.Account{Key: accounts.add(a.ID), Name: a.Name, Kind: a.Kind, Subtype: a.Subtype,
				Color: a.Color, Icon: a.Icon, OpeningDate: a.OpeningDate, OpeningBalance: a.OpeningBalance, Archived: a.Archived, SortOrder: a.SortOrder})
		}

		cats, err := listCategories(ctx, tx, userID) // parents before their children
		if err != nil {
			return err
		}
		for _, c := range cats {
			doc.Categories = append(doc.Categories, exportdoc.Category{Key: categories.add(c.ID), Name: c.Name, Color: c.Color, Icon: c.Icon,
				ParentKey: categories.of(c.ParentID), SystemKey: c.SystemKey, SortOrder: c.SortOrder})
		}

		type merchant struct{ id, name string }
		mers, err := queryAll(ctx, tx, func(row scanner) (merchant, error) {
			var m merchant
			err := row.Scan(&m.id, &m.name)
			return m, err
		}, `SELECT id, name FROM merchants WHERE user_id = $1 ORDER BY name_key, id`, userID)
		if err != nil {
			return err
		}
		for _, m := range mers {
			doc.Merchants = append(doc.Merchants, exportdoc.Merchant{Key: merchants.add(m.id), Name: m.name})
		}

		doc.Valuations, err = queryAll(ctx, tx, func(row scanner) (exportdoc.Valuation, error) {
			var v exportdoc.Valuation
			var acc string
			if err := row.Scan(&acc, &v.Date, &v.Value); err != nil {
				return v, err
			}
			v.AccountKey = accounts.must(acc)
			return v, nil
		}, `SELECT account_id, date, value FROM valuations WHERE user_id = $1 ORDER BY date, id`, userID)
		if err != nil {
			return err
		}
		sort.SliceStable(doc.Valuations, func(i, j int) bool { return doc.Valuations[i].AccountKey < doc.Valuations[j].AccountKey })

		evs, err := listEvents(ctx, tx, userID, true, today)
		if err != nil {
			return err
		}
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].CreatedAt < evs[j].CreatedAt })
		for _, e := range evs {
			doc.Events = append(doc.Events, exportdoc.Event{Key: events.add(e.ID), Name: e.Name, Amount: e.Amount, Start: e.Start, End: e.End,
				Icon: e.Icon, Color: e.Color, ArchivedOn: e.ArchivedOn})
		}

		gs, err := listGoals(ctx, tx, userID)
		if err != nil {
			return err
		}
		for i, g := range gs {
			eg := exportdoc.Goal{Key: fmt.Sprintf("goal-%d", i+1), Name: g.Name, Target: g.Target, Due: g.Due, Icon: g.Icon, Color: g.Color,
				Kind: g.Kind, Since: g.Since, AccountKey: accounts.of(g.AccountID), ArchivedOn: g.ArchivedOn}
			for _, a := range g.AccountIDs {
				eg.AccountKeys = append(eg.AccountKeys, accounts.must(a))
			}
			moves, err := listGoalMoves(ctx, tx, userID, g.ID)
			if err != nil {
				return err
			}
			for j := len(moves) - 1; j >= 0; j-- { // oldest first
				eg.Moves = append(eg.Moves, exportdoc.GoalMove{Date: moves[j].Date, Amount: moves[j].Amount})
			}
			doc.Goals = append(doc.Goals, eg)
		}

		txs, err := queryAll(ctx, tx, scanTransaction, transactionSelect+` WHERE t.user_id = $1 AND t.transfer_id IS NULL AND t.cashback_of IS NULL AND t.split_id IS NULL ORDER BY t.date, t.id`, userID)
		if err != nil {
			return err
		}
		for _, t := range txs {
			doc.Transactions = append(doc.Transactions, exportdoc.Transaction{Key: transactions.add(t.ID), AccountKey: accounts.of(t.AccountID), Draft: t.Draft,
				Date: t.Date, Amount: t.Amount, Description: t.Description, CategoryKey: categories.of(t.CategoryID),
				MerchantKey: merchants.of(t.MerchantID), Note: t.Note, NeedsReview: t.NeedsReview, ExternalID: t.ExternalID,
				CapitalFlow: t.CapitalFlow, FeeCostAccountKey: accounts.of(t.FeeCostAccountID),
				CashbackBP: t.CashbackBP, CashbackAccountKey: accounts.of(t.CashbackAccountID), CashbackDate: t.CashbackDate, EventKey: events.of(t.EventID)})
		}

		owed, err := queryAll(ctx, tx, scanOwed, `SELECT `+owedColumns+` FROM owed_shares o JOIN transactions t ON t.id = o.expense_id
			WHERE o.user_id = $1 ORDER BY t.date, t.id, o.position`, userID)
		if err != nil {
			return err
		}
		for _, o := range owed {
			doc.Owed = append(doc.Owed, exportdoc.Owed{ExpenseKey: transactions.must(o.ExpenseID), Person: o.Person, Amount: o.Amount,
				RefundKey: transactions.of(o.RefundID), ForgivenOn: o.ForgivenOn})
		}

		trs, err := queryAll(ctx, tx, scanTransfer, `SELECT `+transferColumns+` FROM transfers WHERE user_id = $1 ORDER BY date, id`, userID)
		if err != nil {
			return err
		}
		for _, t := range trs {
			doc.Transfers = append(doc.Transfers, exportdoc.Transfer{Key: transfers.add(t.ID), FromAccountKey: accounts.must(t.FromAccountID),
				ToAccountKey: accounts.must(t.ToAccountID), Date: t.Date, Amount: t.Amount, Fee: t.Fee, FeeAccountKey: accounts.of(t.FeeAccountID),
				FeeCostAccountKey: accounts.of(t.FeeCostAccountID), FeeCategoryKey: categories.of(t.FeeCategoryID), Note: t.Note, ExternalID: t.ExternalID})
		}

		srs, err := queryAll(ctx, tx, scanSeries, `SELECT `+seriesColumns+` FROM series WHERE user_id = $1 ORDER BY created_at, id`, userID)
		if err != nil {
			return err
		}
		for _, sr := range srs {
			doc.Series = append(doc.Series, exportdoc.Series{Key: series.add(sr.ID), Kind: sr.Kind, AccountKey: accounts.must(sr.AccountID),
				ToAccountKey: accounts.of(sr.ToAccountID), Amount: sr.Amount, Fee: sr.Fee, FeeAccountKey: accounts.of(sr.FeeAccountID),
				FeeCostAccountKey: accounts.of(sr.FeeCostAccountID), Description: sr.Description, CategoryKey: categories.of(sr.CategoryID),
				MerchantKey: merchants.of(sr.MerchantID), Note: sr.Note, EveryN: sr.EveryN, Unit: sr.Unit, AnchorDate: sr.AnchorDate,
				StartDate: sr.StartDate, EndDate: sr.EndDate, WeekendShift: exportedShift(sr.WeekendShift), Active: sr.Active, AutoPost: sr.AutoPost,
				CreatedOn: sr.CreatedOn, PostsFrom: sr.PostsFrom})
		}

		sps, err := queryAll(ctx, tx, scanSplit, splitSelect+` WHERE s.user_id = $1 ORDER BY s.date, s.created_at, s.id`, userID)
		if err != nil {
			return err
		}
		if err := withParts(ctx, tx, userID, sps); err != nil {
			return err
		}
		splitOf := map[string]string{} // part → split
		for i, sp := range sps {
			k := fmt.Sprintf("split-%d", i+1)
			for _, part := range sp.PartIDs {
				splitOf[part] = k
			}
			parts := make([]exportdoc.SplitPart, 0, len(sp.Parts))
			for _, p := range sp.Parts {
				parts = append(parts, exportdoc.SplitPart{CategoryKey: categories.of(p.CategoryID), Amount: p.Amount})
			}
			doc.Splits = append(doc.Splits, exportdoc.Split{Key: k, AccountKey: accounts.must(sp.AccountID), Date: sp.Date, Description: sp.Description,
				MerchantKey: merchants.of(sp.MerchantID), Note: sp.Note, EventKey: events.of(sp.EventID), Parts: parts, ExternalID: sp.ExternalID})
		}

		occs, err := queryAll(ctx, tx, scanOccurrence, `SELECT `+occurrenceColumns+` FROM occurrences WHERE user_id = $1 ORDER BY due_date, id`, userID)
		if err != nil {
			return err
		}
		for _, o := range occs {
			eo := exportdoc.Occurrence{SeriesKey: series.must(o.SeriesID), DueDate: o.DueDate, State: o.State,
				TransactionKey: transactions.of(o.TransactionID), TransferKey: transfers.of(o.TransferID)}
			if o.TransactionID != nil {
				if k, ok := splitOf[*o.TransactionID]; ok {
					eo.SplitKey = &k
				}
			}
			doc.Occurrences = append(doc.Occurrences, eo)
		}

		bs, err := listBudgets(ctx, tx, userID, true)
		if err != nil {
			return err
		}
		for _, b := range bs {
			amounts := make([]exportdoc.BudgetAmount, 0, len(b.Amounts))
			for _, a := range b.Amounts {
				amounts = append(amounts, exportdoc.BudgetAmount{From: a.From, Amount: a.Amount, ResetCarry: a.ResetCarry})
			}
			doc.Budgets = append(doc.Budgets, exportdoc.Budget{CategoryKey: categories.must(b.CategoryID), Period: b.Period, Start: b.Start,
				End: b.End, Carry: b.Carry, Amounts: amounts, ArchivedOn: b.ArchivedOn})
		}
		return nil
	})
	sort.SliceStable(doc.Occurrences, func(i, j int) bool { return doc.Occurrences[i].SeriesKey < doc.Occurrences[j].SeriesKey })
	return doc, err
}

// userIsEmpty reports whether the user owns nothing but the system
// categories.
func userIsEmpty(ctx context.Context, q querier, userID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM accounts WHERE user_id = $1) +
		(SELECT COUNT(*) FROM merchants WHERE user_id = $1) +
		(SELECT COUNT(*) FROM series WHERE user_id = $1) +
		(SELECT COUNT(*) FROM events WHERE user_id = $1) +
		(SELECT COUNT(*) FROM goals WHERE user_id = $1) +
		(SELECT COUNT(*) FROM categories WHERE user_id = $1 AND system_key IS NULL)`, userID).Scan(&n)
	return n == 0, err
}

// ImportError is a document the import refused, at a path of it.
type ImportError struct {
	Path string
	Err  error
}

func (e *ImportError) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *ImportError) Unwrap() error { return e.Err }

// importedSuffix follows the name of an imported ordinary category that has
// the name of a system category.
const importedSuffix = " (importata)"

// Import loads a validated document into an empty user, all or nothing.
// today, the installation's day, tells which budgets are still live.
func (s *Store) Import(ctx context.Context, userID string, doc exportdoc.Document, today civil.Date) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		empty, err := userIsEmpty(ctx, tx, userID)
		if err != nil {
			return err
		}
		if !empty {
			return conflict("user_not_empty", "import only into a user with no data")
		}
		now := s.stamp()
		// key → new id, per section: a document may use the same key in two
		// sections.
		ids := map[string]string{}
		set := func(section, key, newID string) { ids[section+"\x00"+key] = newID }
		get := func(section, key string) string { return ids[section+"\x00"+key] }
		opt := func(section string, key *string) *string {
			if key == nil {
				return nil
			}
			v := get(section, *key)
			return &v
		}
		wrap := func(path string, i int, err error) error {
			if err == nil {
				return nil
			}
			return &ImportError{Path: fmt.Sprintf("%s[%d]", path, i), Err: err}
		}

		for i, a := range doc.Accounts {
			if err := wrap("accounts", i, accountNameTaken(ctx, tx, userID, a.Name, "")); err != nil {
				return err
			}
			set("a", a.Key, NewID())
			_, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, user_id, name, kind, subtype, color, icon, opening_date, opening_balance, archived, sort_order, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`, get("a", a.Key), userID, a.Name, a.Kind, a.Subtype, a.Color, a.Icon,
				a.OpeningDate, a.OpeningBalance, b2i(a.Archived), a.SortOrder, now)
			if isUnique(err, "accounts.name") {
				err = conflict("name_taken", "two accounts with the same name")
			}
			if err := wrap("accounts", i, err); err != nil {
				return err
			}
		}
		// An ordinary category named like a system one (a document from before
		// it was a system category) comes in as "<name> (importata)".
		systemNames := map[string]bool{}
		rows, err := tx.QueryContext(ctx, `SELECT name_key FROM categories WHERE user_id = $1 AND system_key IS NOT NULL`, userID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return err
			}
			systemNames[k] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// Parents first: a child may come before its parent in the list.
		// Errors name the category's index in the document, not in this
		// order.
		order := make([]int, len(doc.Categories))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool {
			return doc.Categories[order[a]].ParentKey == nil && doc.Categories[order[b]].ParentKey != nil
		})
		for _, i := range order {
			c := doc.Categories[i]
			if c.SystemKey != nil && *c.SystemKey == exportdoc.LegacyKeyFees {
				c.SystemKey = nil
			}
			if c.SystemKey != nil {
				sysID, err := categoryBySystemKey(ctx, tx, userID, *c.SystemKey)
				if err != nil {
					return wrap("categories", i, err)
				}
				set("c", c.Key, sysID)
				_, err = tx.ExecContext(ctx, `UPDATE categories SET color = $1, icon = $2, sort_order = $3 WHERE id = $4`, c.Color, c.Icon, c.SortOrder, sysID)
				if err != nil {
					return err
				}
				continue
			}
			// A top-level category named like a system category that adopts
			// one (Cashback, in a document from before it was a system
			// category) is that system category, as on upgrade.
			if adopted := adoptedBy(c.Name); adopted != "" && c.ParentKey == nil {
				sysID, err := categoryBySystemKey(ctx, tx, userID, adopted)
				if err != nil {
					return wrap("categories", i, err)
				}
				set("c", c.Key, sysID)
				if _, err := tx.ExecContext(ctx, `UPDATE categories SET color = $1, icon = $2, sort_order = $3 WHERE id = $4`,
					c.Color, c.Icon, c.SortOrder, sysID); err != nil {
					return err
				}
				continue
			}
			set("c", c.Key, NewID())
			name := c.Name
			if systemNames[key(name)] {
				name += importedSuffix
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO categories (id, user_id, name, name_key, color, icon, parent_id, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, get("c", c.Key), userID, name, key(name), c.Color, c.Icon, opt("c", c.ParentKey), c.SortOrder)
			if err := wrap("categories", i, categoryNameConflict(err)); err != nil {
				return err
			}
		}
		for i, m := range doc.Merchants {
			set("m", m.Key, NewID())
			_, err := tx.ExecContext(ctx, `INSERT INTO merchants (id, user_id, name, name_key, created_at) VALUES ($1, $2, $3, $4, $5)`,
				get("m", m.Key), userID, m.Name, key(m.Name), now)
			if err := wrap("merchants", i, merchantNameConflict(err)); err != nil {
				return err
			}
		}
		for i, v := range doc.Valuations {
			_, err := tx.ExecContext(ctx, `INSERT INTO valuations (id, user_id, account_id, date, value) VALUES ($1, $2, $3, $4, $5)`,
				NewID(), userID, get("a", v.AccountKey), v.Date, v.Value)
			if err := wrap("valuations", i, valuationConflict(err)); err != nil {
				return err
			}
		}
		for i, e := range doc.Events {
			set("e", e.Key, NewID())
			if _, err := tx.ExecContext(ctx, `INSERT INTO events (id, user_id, name, amount, start, end_date, icon, color, archived_on, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`, get("e", e.Key), userID, e.Name, e.Amount, e.Start, e.End, e.Icon, e.Color, e.ArchivedOn, now); err != nil {
				return wrap("events", i, err)
			}
		}
		for i, t := range doc.Transactions {
			review := t.NeedsReview
			var account string
			if t.AccountKey != nil {
				account = get("a", *t.AccountKey)
			}
			newID, err := s.insertTransaction(ctx, tx, userID, TransactionInput{AccountID: account, Draft: t.Draft, Date: t.Date, Amount: t.Amount,
				Description: t.Description, CategoryID: opt("c", t.CategoryKey), MerchantID: opt("m", t.MerchantKey), Note: t.Note,
				NeedsReview: &review, ExternalID: t.ExternalID, CapitalFlow: t.CapitalFlow, FeeCostAccountID: opt("a", t.FeeCostAccountKey),
				CashbackBP: t.CashbackBP, CashbackAccountID: opt("a", t.CashbackAccountKey), CashbackDate: t.CashbackDate, EventID: opt("e", t.EventKey)})
			if err := wrap("transactions", i, err); err != nil {
				return err
			}
			set("t", t.Key, newID)
		}
		for i, o := range doc.Owed {
			// The checks of POST /transactions on the whole expense, after
			// its last share.
			expense := get("t", o.ExpenseKey)
			_, err := tx.ExecContext(ctx, `INSERT INTO owed_shares (id, user_id, expense_id, person, amount, position, refund_id, forgiven_on, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, NewID(), userID, expense, o.Person, o.Amount, i, opt("t", o.RefundKey), o.ForgivenOn, now)
			if err := wrap("owed", i, err); err != nil {
				return err
			}
			if i+1 == len(doc.Owed) || doc.Owed[i+1].ExpenseKey != o.ExpenseKey {
				t, err := getTransaction(ctx, tx, userID, expense)
				if err == nil {
					err = checkOwed(ctx, tx, userID, t)
				}
				if err := wrap("owed", i, err); err != nil {
					return err
				}
			}
		}
		for i, t := range doc.Transfers {
			set("x", t.Key, NewID())
			err := s.writeTransfer(ctx, tx, userID, get("x", t.Key), TransferInput{FromAccountID: get("a", t.FromAccountKey), ToAccountID: get("a", t.ToAccountKey),
				Date: t.Date, Amount: t.Amount, Fee: t.Fee, FeeAccountID: opt("a", t.FeeAccountKey), FeeCostAccountID: opt("a", t.FeeCostAccountKey),
				FeeCategoryID: opt("c", t.FeeCategoryKey), FeeCategoryCarried: true, Note: t.Note, ExternalID: t.ExternalID}, true)
			if err := wrap("transfers", i, err); err != nil {
				return err
			}
		}
		for i, sr := range doc.Series {
			// The checks of POST /recurring: a series they refuse would fail
			// every run.
			in := SeriesInput{Kind: sr.Kind, AccountID: get("a", sr.AccountKey), ToAccountID: opt("a", sr.ToAccountKey), Fee: sr.Fee,
				FeeAccountID: opt("a", sr.FeeAccountKey), FeeCostAccountID: opt("a", sr.FeeCostAccountKey),
				CategoryID: opt("c", sr.CategoryKey), MerchantID: opt("m", sr.MerchantKey)}
			if err := s.checkSeries(ctx, tx, userID, &in); err != nil {
				return wrap("series", i, err)
			}
			set("s", sr.Key, NewID())
			_, err := tx.ExecContext(ctx, `INSERT INTO series (id, user_id, kind, account_id, to_account_id, amount, fee, fee_account_id, fee_cost_account_id,
				description, category_id, merchant_id, note, every_n, unit, anchor_date, start_date, end_date, active, auto_post, created_on, created_at, updated_at, posts_from, weekend_shift)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $22, $23, $24)`,
				get("s", sr.Key), userID, sr.Kind, get("a", sr.AccountKey), opt("a", sr.ToAccountKey), sr.Amount, sr.Fee, opt("a", sr.FeeAccountKey), opt("a", sr.FeeCostAccountKey),
				sr.Description, opt("c", sr.CategoryKey), opt("m", sr.MerchantKey), sr.Note, sr.EveryN, sr.Unit, sr.AnchorDate, sr.StartDate, sr.EndDate,
				b2i(sr.Active), b2i(sr.AutoPost), sr.CreatedOn, now, sr.PostsFrom, shiftOrNone(sr.WeekendShift))
			if err := wrap("series", i, err); err != nil {
				return err
			}
		}
		// The document's sections are within the limits (Validate); the
		// user's system categories come on top of its own.
		for _, l := range []struct {
			table string
			max   int
		}{{"accounts", limits.Accounts}, {"categories", limits.Categories}, {"merchants", limits.Merchants}, {"series", limits.Series}} {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+l.table+` WHERE user_id = $1`, userID).Scan(&n); err != nil {
				return err
			}
			if n > l.max {
				return &ImportError{Path: l.table, Err: conflict("limit_reached", fmt.Sprintf("a user has at most %d rows of %s", l.max, l.table))}
			}
		}
		for i, sp := range doc.Splits {
			// The checks of POST /splits.
			in := SplitInput{AccountID: get("a", sp.AccountKey), Date: sp.Date, Description: sp.Description, MerchantID: opt("m", sp.MerchantKey),
				Note: sp.Note, EventID: opt("e", sp.EventKey), ExternalID: sp.ExternalID}
			for _, p := range sp.Parts {
				in.Parts = append(in.Parts, SplitPart{CategoryID: opt("c", p.CategoryKey), Amount: p.Amount})
			}
			id := NewID()
			if err := s.writeSplit(ctx, tx, userID, id, in, true); err != nil {
				return wrap("splits", i, err)
			}
			if sp.Key != "" {
				set("sp", sp.Key, id)
			}
		}
		for i, o := range doc.Occurrences {
			posted := opt("t", o.TransactionKey)
			if o.SplitKey != nil {
				// As when the payment was split: its first part.
				var part string
				if err := tx.QueryRowContext(ctx, `SELECT id FROM transactions WHERE user_id = $1 AND split_id = $2 ORDER BY split_position LIMIT 1`,
					userID, get("sp", *o.SplitKey)).Scan(&part); err != nil {
					return wrap("occurrences", i, err)
				}
				posted = &part
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO occurrences (id, user_id, series_id, due_date, state, transaction_id, transfer_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`, NewID(), userID, get("s", o.SeriesKey), o.DueDate, o.State, posted, opt("x", o.TransferKey))
			if err := wrap("occurrences", i, err); err != nil {
				return err
			}
		}
		for i, b := range doc.Budgets {
			// The checks of POST /budgets, with the archived ones archived
			// on their own date.
			in := BudgetInput{CategoryID: get("c", b.CategoryKey), Period: b.Period, Start: b.Start, End: b.End, Carry: b.Carry, Archived: b.ArchivedOn != nil}
			for _, a := range b.Amounts {
				in.Amounts = append(in.Amounts, report.BudgetAmount{From: a.From, Amount: a.Amount, ResetCarry: a.ResetCarry})
			}
			if err := checkBudget(ctx, tx, userID, "", in, today); err != nil {
				return wrap("budgets", i, err)
			}
			id := NewID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO budgets (id, user_id, category_id, period, start, end_date, carry, archived_on, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`, id, userID, in.CategoryID, in.Period, in.Start, in.End, b2i(in.Carry), b.ArchivedOn, now); err != nil {
				return wrap("budgets", i, err)
			}
			if err := writeAmounts(ctx, tx, id, in.Amounts); err != nil {
				return wrap("budgets", i, err)
			}
		}
		// Goals, with their archived date, accounts and moves as they were;
		// Validate already checked them as POST /goals would.
		for i, g := range doc.Goals {
			id := NewID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO goals (id, user_id, name, target, due, icon, color, kind, account_id, since, archived_on, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)`,
				id, userID, g.Name, g.Target, g.Due, g.Icon, g.Color, g.Kind, opt("a", g.AccountKey), g.Since, g.ArchivedOn, now); err != nil {
				return wrap("goals", i, err)
			}
			var accs []string
			for _, k := range g.AccountKeys {
				if !slices.Contains(accs, get("a", k)) {
					accs = append(accs, get("a", k))
				}
			}
			if err := setGoalAccounts(ctx, tx, userID, id, accs); err != nil {
				return wrap("goals", i, err)
			}
			for _, m := range g.Moves {
				if _, err := tx.ExecContext(ctx, `INSERT INTO goal_moves (id, user_id, goal_id, date, amount, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
					NewID(), userID, id, m.Date, m.Amount, now); err != nil {
					return wrap("goals", i, err)
				}
			}
		}
		return nil
	})
}

// exportedShift leaves a weekend shift of none out of the document.
func exportedShift(v string) string {
	if v == ShiftNone {
		return ""
	}
	return v
}
