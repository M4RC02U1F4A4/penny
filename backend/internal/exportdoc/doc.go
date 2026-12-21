// Package exportdoc is the export document of Penny: everything one user
// owns, in one JSON document, with references by key instead of internal
// ids. GET /export writes it, POST /import reads it into an empty user.
package exportdoc

import (
	"fmt"
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/limits"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
	"github.com/M4RC02U1F4A4/penny/backend/internal/schedule"
)

// LegacyKeyFees is the system key of "Commissioni", a system category
// until issue #15: a document that has it is still accepted, and the
// category comes in as an ordinary one.
const LegacyKeyFees = "fees"

// Format and Version identify the document.
const (
	Format  = "penny"
	Version = 1
)

// Document is version 1 of the export.
type Document struct {
	Format       string        `json:"format"`
	Version      int           `json:"version"`
	ExportedAt   string        `json:"exported_at"`
	Accounts     []Account     `json:"accounts"`
	Categories   []Category    `json:"categories"`
	Merchants    []Merchant    `json:"merchants"`
	Valuations   []Valuation   `json:"valuations"`
	Transactions []Transaction `json:"transactions"`
	Transfers    []Transfer    `json:"transfers"`
	Series       []Series      `json:"series"`
	Occurrences  []Occurrence  `json:"occurrences"`
	// Budgets is left out when empty, so a document without budgets reads
	// as one written before they existed (issue #135).
	Budgets []Budget `json:"budgets,omitempty"`
	// Events, like Budgets, are left out when empty (issue #136).
	Events []Event `json:"events,omitempty"`
	// Splits carry their parts; the parts are not in Transactions. Left
	// out when empty (issue #140).
	Splits []Split `json:"splits,omitempty"`
	// Owed are the shares others owe back of expenses, open or closed, in
	// their order; left out when empty (issue #200).
	Owed []Owed `json:"owed,omitempty"`
	// Goals carry their accounts and, for a pot, its moves; left out when
	// empty (issue #237).
	Goals []Goal `json:"goals,omitempty"`
}

// Goal is a savings goal: kind accounts with AccountKeys (and Since), or
// kind pot with AccountKey and Moves.
type Goal struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Target      int64       `json:"target"`
	Due         *civil.Date `json:"due"`
	Icon        string      `json:"icon"`
	Color       string      `json:"color"`
	Kind        string      `json:"kind"`
	AccountKeys []string    `json:"account_keys,omitempty"`
	Since       *civil.Date `json:"since,omitempty"`
	AccountKey  *string     `json:"account_key,omitempty"`
	Moves       []GoalMove  `json:"moves,omitempty"`
	ArchivedOn  *civil.Date `json:"archived_on"`
}

// GoalMove is money put in (positive) or taken out of a pot.
type GoalMove struct {
	Date   civil.Date `json:"date"`
	Amount int64      `json:"amount"`
}

// Owed is what one person owes back of an expense of Transactions: open,
// paid back by the income RefundKey, or let go on ForgivenOn.
type Owed struct {
	ExpenseKey string      `json:"expense_key"`
	Person     string      `json:"person"`
	Amount     int64       `json:"amount"`
	RefundKey  *string     `json:"refund_key,omitempty"`
	ForgivenOn *civil.Date `json:"forgiven_on,omitempty"`
}

type Account struct {
	Key            string      `json:"key"`
	Name           string      `json:"name"`
	Kind           ledger.Kind `json:"kind"`
	Subtype        string      `json:"subtype"`
	Color          string      `json:"color"`
	Icon           string      `json:"icon"`
	OpeningDate    civil.Date  `json:"opening_date"`
	OpeningBalance int64       `json:"opening_balance"`
	Archived       bool        `json:"archived"`
	SortOrder      int         `json:"sort_order"`
}

type Category struct {
	Key       string  `json:"key"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	Icon      string  `json:"icon"`
	ParentKey *string `json:"parent_key"`
	SystemKey *string `json:"system_key"`
	SortOrder int     `json:"sort_order"`
}

type Merchant struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Valuation struct {
	AccountKey string     `json:"account_key"`
	Date       civil.Date `json:"date"`
	Value      int64      `json:"value"`
}

// Transaction is a transaction that is not a transfer leg: legs travel as
// their transfer.
type Transaction struct {
	Key string `json:"key"`
	// AccountKey is null only on a draft (issue #166).
	AccountKey  *string    `json:"account_key"`
	Date        civil.Date `json:"date"`
	Amount      int64      `json:"amount"`
	Description string     `json:"description"`
	CategoryKey *string    `json:"category_key"`
	MerchantKey *string    `json:"merchant_key"`
	Note        string     `json:"note"`
	NeedsReview bool       `json:"needs_review"`
	ExternalID  *string    `json:"external_id"`
	// CapitalFlow is left out when false, so a document without capital
	// flows reads as one written before they existed.
	CapitalFlow bool `json:"capital_flow,omitempty"`
	// FeeCostAccountKey makes the transaction the management cost of that
	// investment; left out when null, like CapitalFlow.
	FeeCostAccountKey *string `json:"fee_cost_account_key,omitempty"`
	// CashbackBP and CashbackAccountKey give the expense a cashback; the
	// transaction kept for it is not in the document, import makes it.
	// Left out when null.
	CashbackBP         *int    `json:"cashback_bp,omitempty"`
	CashbackAccountKey *string `json:"cashback_account_key,omitempty"`
	// CashbackDate is the day the cashback comes in, when not the
	// expense's (issue #186); left out when null.
	CashbackDate *civil.Date `json:"cashback_date,omitempty"`
	// EventKey puts the transaction in an event; left out when null.
	EventKey *string `json:"event_key,omitempty"`
	// Draft is left out when false, like CapitalFlow.
	Draft bool `json:"draft,omitempty"`
}

// Split is a payment split into several expenses, with its parts.
type Split struct {
	// Key is what an occurrence points at with split_key; left out in a
	// document written before it did (issue #260).
	Key         string      `json:"key,omitempty"`
	AccountKey  string      `json:"account_key"`
	Date        civil.Date  `json:"date"`
	Description string      `json:"description"`
	MerchantKey *string     `json:"merchant_key"`
	Note        string      `json:"note"`
	EventKey    *string     `json:"event_key"`
	Parts       []SplitPart `json:"parts"`
	ExternalID  *string     `json:"external_id,omitempty"`
}

type SplitPart struct {
	CategoryKey *string `json:"category_key"`
	Amount      int64   `json:"amount"`
}

// Event is an event budget; its transactions point to it with event_key.
type Event struct {
	Key        string      `json:"key"`
	Name       string      `json:"name"`
	Amount     int64       `json:"amount"`
	Start      *civil.Date `json:"start"`
	End        *civil.Date `json:"end"`
	Icon       string      `json:"icon"`
	Color      string      `json:"color"`
	ArchivedOn *civil.Date `json:"archived_on"`
}

type Transfer struct {
	Key               string     `json:"key"`
	FromAccountKey    string     `json:"from_account_key"`
	ToAccountKey      string     `json:"to_account_key"`
	Date              civil.Date `json:"date"`
	Amount            int64      `json:"amount"`
	Fee               int64      `json:"fee"`
	FeeAccountKey     *string    `json:"fee_account_key"`
	FeeCostAccountKey *string    `json:"fee_cost_account_key"`
	FeeCategoryKey    *string    `json:"fee_category_key"`
	Note              string     `json:"note"`
	ExternalID        *string    `json:"external_id"`
}

type Series struct {
	Key               string      `json:"key"`
	Kind              string      `json:"kind"`
	AccountKey        string      `json:"account_key"`
	ToAccountKey      *string     `json:"to_account_key"`
	Amount            int64       `json:"amount"`
	Fee               int64       `json:"fee"`
	FeeAccountKey     *string     `json:"fee_account_key"`
	FeeCostAccountKey *string     `json:"fee_cost_account_key"`
	Description       string      `json:"description"`
	CategoryKey       *string     `json:"category_key"`
	MerchantKey       *string     `json:"merchant_key"`
	Note              string      `json:"note"`
	EveryN            int         `json:"every_n"`
	Unit              string      `json:"unit"`
	AnchorDate        civil.Date  `json:"anchor_date"`
	StartDate         civil.Date  `json:"start_date"`
	EndDate           *civil.Date `json:"end_date"`
	// WeekendShift is left out for none: a document from before it existed
	// imports as it was (issue #231).
	WeekendShift string      `json:"weekend_shift,omitempty"`
	Active       bool        `json:"active"`
	AutoPost     bool        `json:"auto_post"`
	CreatedOn    civil.Date  `json:"created_on"`
	PostsFrom    *civil.Date `json:"posts_from,omitempty"`
}

type Occurrence struct {
	SeriesKey      string     `json:"series_key"`
	DueDate        civil.Date `json:"due_date"`
	State          string     `json:"state"`
	TransactionKey *string    `json:"transaction_key"`
	TransferKey    *string    `json:"transfer_key"`
	// SplitKey, instead of TransactionKey, is the split the posted
	// transaction became; left out when null.
	SplitKey *string `json:"split_key,omitempty"`
}

// Budget is a category budget and the history of its amount.
type Budget struct {
	CategoryKey string         `json:"category_key"`
	Period      string         `json:"period"`
	Start       civil.Date     `json:"start"`
	End         *civil.Date    `json:"end"`
	Carry       bool           `json:"carry"`
	Amounts     []BudgetAmount `json:"amounts"`
	ArchivedOn  *civil.Date    `json:"archived_on"`
}

type BudgetAmount struct {
	From       civil.Date `json:"from"`
	Amount     int64      `json:"amount"`
	ResetCarry bool       `json:"reset_carry"`
}

// Problem is one thing wrong with a document, at a path like
// "transactions[3].account_key".
type Problem struct {
	Path string `json:"field"`
	Code string `json:"code"`
}

// Validate checks a document's internal consistency: the size of each
// section, unique keys and external ids, references that exist, kinds,
// depth of categories, amounts, and the API's rules on names, colours,
// icons and the length of texts. It does not check names against a user:
// the import does.
func Validate(d Document) []Problem {
	var ps []Problem
	bad := func(path, code string, args ...any) { ps = append(ps, Problem{fmt.Sprintf(path, args...), code}) }

	if d.Format != Format {
		bad("format", "invalid")
	}
	if d.Version != Version {
		bad("version", "export_version_unsupported")
	}
	tooMany := false
	for _, s := range []struct {
		name   string
		n, max int
	}{
		{"accounts", len(d.Accounts), limits.Accounts},
		{"categories", len(d.Categories), limits.Categories},
		{"merchants", len(d.Merchants), limits.Merchants},
		{"valuations", len(d.Valuations), limits.Valuations},
		{"transactions", len(d.Transactions), limits.Transactions},
		{"transfers", len(d.Transfers), limits.Transfers},
		{"series", len(d.Series), limits.Series},
		{"occurrences", len(d.Occurrences), limits.Occurrences},
		{"budgets", len(d.Budgets), limits.Budgets},
		{"events", len(d.Events), limits.Events},
		{"splits", len(d.Splits), limits.Transactions},
		{"owed", len(d.Owed), limits.Transactions},
		{"goals", len(d.Goals), limits.Goals},
	} {
		if s.n > s.max {
			bad(s.name, "too_many")
			tooMany = true
		}
	}
	if tooMany {
		return ps // the rest is not worth the work
	}
	// External ids are unique within transactions and within transfers, as
	// in the database: a duplicate would fail the import only at its end.
	externals := func(section string, n int, id func(int) *string) {
		seen := map[string]bool{}
		for i := range n {
			if e := id(i); e != nil {
				if seen[*e] {
					bad("%s[%d].external_id", "duplicate_external_id", section, i)
				}
				seen[*e] = true
			}
		}
	}
	externals("transactions", len(d.Transactions), func(i int) *string { return d.Transactions[i].ExternalID })
	externals("transfers", len(d.Transfers), func(i int) *string { return d.Transfers[i].ExternalID })

	keys := func(section string, n int, key func(int) string) map[string]bool {
		seen := map[string]bool{}
		for i := range n {
			k := key(i)
			if k == "" || seen[k] {
				bad("%s[%d].key", "invalid", section, i)
			}
			seen[k] = true
		}
		return seen
	}
	accounts := keys("accounts", len(d.Accounts), func(i int) string { return d.Accounts[i].Key })
	categories := keys("categories", len(d.Categories), func(i int) string { return d.Categories[i].Key })
	merchants := keys("merchants", len(d.Merchants), func(i int) string { return d.Merchants[i].Key })
	transactions := keys("transactions", len(d.Transactions), func(i int) string { return d.Transactions[i].Key })
	transfers := keys("transfers", len(d.Transfers), func(i int) string { return d.Transfers[i].Key })
	series := keys("series", len(d.Series), func(i int) string { return d.Series[i].Key })
	// A split's key is newer than splits: one without it is fine, but
	// nothing can point at it (issue #260).
	splits := map[string]bool{}
	for i, sp := range d.Splits {
		if splits[sp.Key] {
			bad("splits[%d].key", "invalid", i)
		}
		if sp.Key != "" {
			splits[sp.Key] = true
		}
	}
	events := keys("events", len(d.Events), func(i int) string { return d.Events[i].Key })

	ref := func(set map[string]bool, k *string, path string, args ...any) {
		if k != nil && !set[*k] {
			bad(path, "unknown_key", args...)
		}
	}
	// The checks of the API on what a person types: a document must not
	// bring in what the API would refuse.
	look := func(section string, i int, color, icon string) {
		if !limits.ValidColor(color) {
			bad("%s[%d].color", "invalid", section, i)
		}
		if !limits.ValidIcon(icon) {
			bad("%s[%d].icon", "invalid", section, i)
		}
	}
	text := func(section string, i int, field, v string, max int) {
		if limits.TooLong(v, max) {
			bad("%s[%d].%s", "too_long", section, i, field)
		}
	}
	external := func(section string, i int, id *string) {
		if id != nil && !limits.ValidExternalID(*id) {
			bad("%s[%d].external_id", "invalid", section, i)
		}
	}
	kind := map[string]ledger.Kind{}
	for i, a := range d.Accounts {
		kind[a.Key] = a.Kind
		switch {
		case a.Kind != ledger.Cash && a.Kind != ledger.Investment:
			bad("accounts[%d].kind", "invalid", i)
		case !ledger.ValidSubtype(a.Kind, a.Subtype):
			bad("accounts[%d].subtype", "invalid", i)
		}
		if !limits.ValidName(a.Name) {
			bad("accounts[%d].name", "invalid", i)
		}
		look("accounts", i, a.Color, a.Icon)
		if !ledger.ValidAmount(a.OpeningBalance) {
			bad("accounts[%d].opening_balance", "out_of_range", i)
		}
	}
	parent := map[string]*string{}
	system := map[string]string{}
	for _, c := range d.Categories {
		parent[c.Key] = c.ParentKey
		if c.SystemKey != nil {
			system[c.Key] = *c.SystemKey
		}
	}
	for i, c := range d.Categories {
		ref(categories, c.ParentKey, "categories[%d].parent_key", i)
		if c.ParentKey != nil && parent[*c.ParentKey] != nil {
			bad("categories[%d].parent_key", "category_depth_exceeded", i)
		}
		parentSystem := ""
		if c.ParentKey != nil {
			parentSystem = system[*c.ParentKey]
		}
		// Investimenti is top level, Spese di gestione under it (or at the
		// top in a document older than Investimenti); fees is the system
		// key Commissioni had, imported as an ordinary category. Nothing
		// else goes under a system category.
		ok := true
		switch key := system[c.Key]; key {
		case "":
			ok = parentSystem == ""
		case ledger.KeyInvestments, ledger.KeyCashback, LegacyKeyFees:
			ok = c.ParentKey == nil
		case ledger.KeyInvestmentFees:
			ok = c.ParentKey == nil || parentSystem == ledger.KeyInvestments
		default:
			ok = false
		}
		if !ok {
			bad("categories[%d].system_key", "invalid", i)
		}
		if !limits.ValidName(c.Name) {
			bad("categories[%d].name", "invalid", i)
		}
		look("categories", i, c.Color, c.Icon)
	}
	for i, m := range d.Merchants {
		if !limits.ValidName(m.Name) {
			bad("merchants[%d].name", "invalid", i)
		}
	}
	for i, v := range d.Valuations {
		k := v.AccountKey
		ref(accounts, &k, "valuations[%d].account_key", i)
		if kind[k] == ledger.Cash {
			bad("valuations[%d].account_key", "valuation_on_cash_account", i)
		}
		if !ledger.ValidAmount(v.Value) {
			bad("valuations[%d].value", "out_of_range", i)
		}
	}
	for i, e := range d.Events {
		if !limits.ValidName(e.Name) {
			bad("events[%d].name", "invalid", i)
		}
		look("events", i, e.Color, e.Icon)
		if e.Amount < 0 || !ledger.ValidAmount(e.Amount) {
			bad("events[%d].amount", "out_of_range", i)
		}
		if e.Start != nil && e.End != nil && *e.End < *e.Start {
			bad("events[%d].end", "before_start", i)
		}
	}
	// Goals: the checks of POST /goals and of the moves of a pot.
	followed := map[string]bool{}
	moves := 0
	for i, g := range d.Goals {
		if len(g.AccountKeys) > limits.Accounts {
			bad("goals[%d].account_keys", "too_many", i)
			continue
		}
		if len(g.Moves) > limits.GoalMoves {
			bad("goals[%d].moves", "too_many", i)
			continue
		}
		if g.Key == "" {
			bad("goals[%d].key", "invalid", i)
		}
		if !limits.ValidName(g.Name) {
			bad("goals[%d].name", "invalid", i)
		}
		look("goals", i, g.Color, g.Icon)
		if g.Target <= 0 || !ledger.ValidAmount(g.Target) {
			bad("goals[%d].target", "out_of_range", i)
		}
		switch g.Kind {
		case report.GoalAccounts:
			if len(g.AccountKeys) == 0 || g.AccountKey != nil || len(g.Moves) > 0 {
				bad("goals[%d].account_keys", "invalid", i)
			}
			for j := range g.AccountKeys {
				k := g.AccountKeys[j]
				ref(accounts, &k, "goals[%d].account_keys[%d]", i, j)
				if g.ArchivedOn == nil {
					if followed[k] {
						bad("goals[%d].account_keys[%d]", "account_taken", i, j)
					}
					followed[k] = true
				}
			}
		case report.GoalPot:
			if g.AccountKey == nil || len(g.AccountKeys) > 0 || g.Since != nil {
				bad("goals[%d].account_key", "invalid", i)
				break
			}
			ref(accounts, g.AccountKey, "goals[%d].account_key", i)
			if kind[*g.AccountKey] == ledger.Investment {
				bad("goals[%d].account_key", "pot_not_cash", i)
			}
			var sum int64
			ms := append([]GoalMove(nil), g.Moves...)
			sortMoves(ms)
			for j, m := range ms {
				if m.Amount == 0 || !ledger.ValidAmount(m.Amount) {
					bad("goals[%d].moves", "out_of_range", i)
				}
				sum += m.Amount
				if (j == len(ms)-1 || ms[j+1].Date != m.Date) && sum < 0 {
					bad("goals[%d].moves", "more_than_saved", i)
					break
				}
			}
		default:
			bad("goals[%d].kind", "invalid", i)
		}
		moves += len(g.Moves)
	}
	if moves > limits.GoalMoves {
		bad("goals", "too_many")
	}
	for i, sp := range d.Splits {
		k := sp.AccountKey
		ref(accounts, &k, "splits[%d].account_key", i)
		ref(merchants, sp.MerchantKey, "splits[%d].merchant_key", i)
		ref(events, sp.EventKey, "splits[%d].event_key", i)
		if len(sp.Parts) < 2 || len(sp.Parts) > limits.SplitParts {
			bad("splits[%d].parts", "invalid", i)
		}
		for _, p := range sp.Parts {
			ref(categories, p.CategoryKey, "splits[%d].parts", i)
			if p.Amount >= 0 || !ledger.ValidAmount(p.Amount) {
				bad("splits[%d].parts", "out_of_range", i)
			}
		}
		text("splits", i, "description", sp.Description, limits.DescriptionLength)
		text("splits", i, "note", sp.Note, limits.NoteLength)
		external("splits", i, sp.ExternalID)
	}
	for i, t := range d.Transactions {
		if t.AccountKey == nil && !t.Draft {
			bad("transactions[%d].account_key", "required", i)
		}
		ref(accounts, t.AccountKey, "transactions[%d].account_key", i)
		ref(events, t.EventKey, "transactions[%d].event_key", i)
		ref(categories, t.CategoryKey, "transactions[%d].category_key", i)
		ref(merchants, t.MerchantKey, "transactions[%d].merchant_key", i)
		ref(accounts, t.FeeCostAccountKey, "transactions[%d].fee_cost_account_key", i)
		ref(accounts, t.CashbackAccountKey, "transactions[%d].cashback_account_key", i)
		if t.CashbackBP != nil && (*t.CashbackBP < 1 || *t.CashbackBP > ledger.MaxCashbackBP) {
			bad("transactions[%d].cashback_bp", "invalid", i)
		}
		if t.Amount == 0 || !ledger.ValidAmount(t.Amount) {
			bad("transactions[%d].amount", "invalid", i)
		}
		text("transactions", i, "description", t.Description, limits.DescriptionLength)
		text("transactions", i, "note", t.Note, limits.NoteLength)
		external("transactions", i, t.ExternalID)
	}
	amountOf := map[string]int64{}
	for _, t := range d.Transactions {
		amountOf[t.Key] = t.Amount
	}
	refunds := map[string]bool{}
	for i, o := range d.Owed {
		e := o.ExpenseKey
		ref(transactions, &e, "owed[%d].expense_key", i)
		ref(transactions, o.RefundKey, "owed[%d].refund_key", i)
		if transactions[e] && amountOf[e] >= 0 {
			bad("owed[%d].expense_key", "invalid", i)
		}
		if o.RefundKey != nil {
			if (transactions[*o.RefundKey] && amountOf[*o.RefundKey] <= 0) || refunds[*o.RefundKey] || o.ForgivenOn != nil {
				bad("owed[%d].refund_key", "invalid", i)
			}
			refunds[*o.RefundKey] = true
		}
		if !limits.ValidName(o.Person) {
			bad("owed[%d].person", "invalid", i)
		}
		if o.Amount <= 0 || !ledger.ValidAmount(o.Amount) {
			bad("owed[%d].amount", "invalid", i)
		}
	}
	for i, t := range d.Transfers {
		from, to := t.FromAccountKey, t.ToAccountKey
		ref(accounts, &from, "transfers[%d].from_account_key", i)
		ref(accounts, &to, "transfers[%d].to_account_key", i)
		ref(accounts, t.FeeAccountKey, "transfers[%d].fee_account_key", i)
		ref(accounts, t.FeeCostAccountKey, "transfers[%d].fee_cost_account_key", i)
		ref(categories, t.FeeCategoryKey, "transfers[%d].fee_category_key", i)
		if from == to {
			bad("transfers[%d].to_account_key", "transfer_same_account", i)
		}
		if t.Amount <= 0 || t.Fee < 0 || !ledger.ValidAmount(t.Amount) || !ledger.ValidAmount(t.Fee) {
			bad("transfers[%d].amount", "invalid", i)
		}
		text("transfers", i, "note", t.Note, limits.NoteLength)
		external("transfers", i, t.ExternalID)
	}
	for i, s := range d.Series {
		k := s.AccountKey
		ref(accounts, &k, "series[%d].account_key", i)
		ref(accounts, s.ToAccountKey, "series[%d].to_account_key", i)
		ref(accounts, s.FeeAccountKey, "series[%d].fee_account_key", i)
		ref(accounts, s.FeeCostAccountKey, "series[%d].fee_cost_account_key", i)
		ref(categories, s.CategoryKey, "series[%d].category_key", i)
		ref(merchants, s.MerchantKey, "series[%d].merchant_key", i)
		if s.Kind != schedule.SeriesTransaction && s.Kind != schedule.SeriesTransfer {
			bad("series[%d].kind", "invalid", i)
		}
		if s.Kind == schedule.SeriesTransfer && s.ToAccountKey == nil {
			bad("series[%d].to_account_key", "required", i)
		}
		if s.EveryN < 1 || s.EveryN > limits.MaxEveryN {
			bad("series[%d].every_n", "invalid", i)
		}
		if !schedule.ValidUnit(s.Unit) {
			bad("series[%d].unit", "invalid", i)
		}
		if s.WeekendShift != "" && !schedule.ValidWeekendShift(s.WeekendShift) {
			bad("series[%d].weekend_shift", "invalid", i)
		} else if s.Unit == schedule.Day && s.WeekendShift != "" && s.WeekendShift != schedule.ShiftNone {
			bad("series[%d].weekend_shift", "not_with_day_unit", i)
		}
		if (s.Kind == schedule.SeriesTransfer && s.Amount <= 0) || s.Amount == 0 || s.Fee < 0 || !ledger.ValidAmount(s.Amount) || !ledger.ValidAmount(s.Fee) {
			bad("series[%d].amount", "invalid", i)
		}
		if s.EndDate != nil && *s.EndDate < s.StartDate {
			bad("series[%d].end_date", "before_start", i)
		}
		text("series", i, "description", s.Description, limits.DescriptionLength)
		text("series", i, "note", s.Note, limits.NoteLength)
	}
	seenDue := map[string]bool{}
	for i, o := range d.Occurrences {
		k := o.SeriesKey
		ref(series, &k, "occurrences[%d].series_key", i)
		ref(transactions, o.TransactionKey, "occurrences[%d].transaction_key", i)
		ref(transfers, o.TransferKey, "occurrences[%d].transfer_key", i)
		ref(splits, o.SplitKey, "occurrences[%d].split_key", i)
		if o.SplitKey != nil && (o.TransactionKey != nil || o.TransferKey != nil) {
			bad("occurrences[%d].split_key", "invalid", i)
		}
		if o.State != schedule.OccurrencePending && o.State != schedule.OccurrencePosted && o.State != schedule.OccurrenceSkipped {
			bad("occurrences[%d].state", "invalid", i)
		}
		due := k + "|" + o.DueDate.String()
		if seenDue[due] {
			bad("occurrences[%d].due_date", "duplicate", i)
		}
		seenDue[due] = true
	}
	for i, b := range d.Budgets {
		k := b.CategoryKey
		ref(categories, &k, "budgets[%d].category_key", i)
		switch b.Period {
		case report.BudgetMonth, report.BudgetQuarter, report.BudgetYear:
			// A repeating budget has no end (issue #151).
			if b.End != nil {
				bad("budgets[%d].end", "invalid", i)
			}
		case report.BudgetCustom:
			if b.End == nil || *b.End < b.Start || civil.DaysBetween(b.Start, *b.End) >= limits.BudgetCustomDays {
				bad("budgets[%d].end", "invalid", i)
			}
		default:
			bad("budgets[%d].period", "invalid", i)
		}
		if y := b.Start.Year(); y < limits.BudgetFirstYear || y > limits.BudgetLastYear {
			bad("budgets[%d].start", "out_of_range", i)
		}
		if len(b.Amounts) == 0 || len(b.Amounts) > limits.BudgetAmounts {
			bad("budgets[%d].amounts", "invalid", i)
		}
		for _, a := range b.Amounts {
			if a.Amount < 0 || !ledger.ValidAmount(a.Amount) {
				bad("budgets[%d].amounts", "out_of_range", i)
				break
			}
		}
	}
	return ps
}

// sortMoves orders moves by date, keeping the order within a day.
func sortMoves(ms []GoalMove) {
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].Date < ms[j].Date })
}
