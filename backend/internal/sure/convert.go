// Package sure converts a Sure export (the ZIP of "Export data", or its
// all.ndjson) into a Penny export document, which POST /import loads into
// an empty user.
//
// The format was read from Sure's public source (Family::DataExporter,
// export version 2), never from anyone's file. What matters of it:
//
//   - every line is {"type": ..., "data": {...}};
//   - an entry amount is positive when money leaves the account (Penny is
//     the other way round), and amounts are decimals, often as strings;
//   - a Transfer pairs an outflow and an inflow transaction by id;
//   - a Valuation of kind opening_anchor is the account's opening balance,
//     the others (reconciliation, current_anchor) are values at a date;
//   - trades and holdings move value inside an investment account: Penny
//     keeps only its valuations.
package sure

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
)

// Report counts what the conversion did; it carries no names or amounts.
type Report struct {
	Accounts, Categories, Merchants, Transactions, Transfers, Valuations int
	// Skipped counts what Penny has no place for, by reason.
	Skipped map[string]int
}

func (r *Report) skip(reason string) { r.Skipped[reason]++ }

// Options are the choices the converter leaves to the person running it.
type Options struct {
	// SkipForeign drops rows in a currency other than the euro instead of
	// refusing the whole file.
	SkipForeign bool
	// Today stamps exported_at and created_on of nothing; it is only the
	// export's date.
	Today civil.Date
}

type line struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// amount reads a decimal that may arrive as a JSON string or number.
type amount string

func (a *amount) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" {
		s = ""
	}
	*a = amount(s)
	return nil
}

// cents turns a decimal like "12.3450" into cents, rounding half away
// from zero, without going through a float.
func (a amount) cents() (int64, error) {
	if a == "" {
		return 0, nil
	}
	r, ok := new(big.Rat).SetString(string(a))
	if !ok {
		return 0, fmt.Errorf("%q is not an amount", string(a))
	}
	r.Mul(r, big.NewRat(100, 1))
	n, d := r.Num(), r.Denom()
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2)).Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	if !q.IsInt64() || !ledger.ValidAmount(q.Int64()) {
		return 0, fmt.Errorf("%q is out of range", string(a))
	}
	return q.Int64(), nil
}

type account struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	AccountableType string `json:"accountable_type"`
	Currency        string `json:"currency"`
	Status          string `json:"status"`
	Accountable     struct {
		Subtype *string `json:"subtype"`
	} `json:"accountable"`
}

type category struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	ParentID   *string `json:"parent_id"`
	Color      string  `json:"color"`
	LucideIcon string  `json:"lucide_icon"`
}

type merchant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type txn struct {
	ID         string  `json:"id"`
	EntryID    string  `json:"entry_id"`
	AccountID  string  `json:"account_id"`
	Date       string  `json:"date"`
	Amount     amount  `json:"amount"`
	Currency   string  `json:"currency"`
	Name       string  `json:"name"`
	Notes      *string `json:"notes"`
	Excluded   bool    `json:"excluded"`
	CategoryID *string `json:"category_id"`
	MerchantID *string `json:"merchant_id"`
	SplitLines []txn   `json:"split_lines"`
}

type transfer struct {
	InflowID  string  `json:"inflow_transaction_id"`
	OutflowID string  `json:"outflow_transaction_id"`
	Notes     *string `json:"notes"`
}

type valuation struct {
	AccountID string `json:"account_id"`
	Date      string `json:"date"`
	Amount    amount `json:"amount"`
	Currency  string `json:"currency"`
	Kind      string `json:"kind"`
}

// kindOf maps Sure's account types to Penny's; ok false for the ones Penny
// has no place for (loans and other liabilities).
func kindOf(a account) (ledger.Kind, string, bool) {
	sub := ""
	if a.Accountable.Subtype != nil {
		sub = strings.ToLower(*a.Accountable.Subtype)
	}
	switch a.AccountableType {
	case "Depository":
		if sub == "savings" || sub == "hsa" || sub == "cd" || sub == "money_market" {
			return ledger.Cash, "savings", true
		}
		return ledger.Cash, "current", true
	case "CreditCard":
		return ledger.Cash, "credit_card", true
	case "Investment":
		if strings.Contains(sub, "pension") || strings.Contains(sub, "retirement") || strings.Contains(sub, "401") || strings.Contains(sub, "ira") {
			return ledger.Investment, "pension", true
		}
		return ledger.Investment, "brokerage", true
	case "Crypto", "Property", "Vehicle", "OtherAsset":
		return ledger.Investment, "other", true
	}
	return "", "", false
}

var look = map[string][2]string{
	"current": {"#1570ef", "landmark"}, "savings": {"#0d9488", "piggy-bank"}, "credit_card": {"#7839ee", "credit-card"},
	"brokerage": {"#d97706", "trending-up"}, "pension": {"#0d9488", "trending-up"}, "other": {"#64748b", "coins"},
}

var (
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	iconName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

// readLines opens a ZIP (taking its all.ndjson) or reads NDJSON as is.
func readLines(data []byte) ([]line, error) {
	if bytes.HasPrefix(data, []byte("PK")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("not a readable ZIP: %w", err)
		}
		var found *zip.File
		for _, f := range zr.File {
			if f.Name == "all.ndjson" {
				found = f
			}
		}
		if found == nil {
			return nil, errors.New("the ZIP has no all.ndjson: is it a Sure export?")
		}
		rc, err := found.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		if data, err = io.ReadAll(io.LimitReader(rc, 1<<30)); err != nil {
			return nil, err
		}
	}
	var out []line
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for n := 1; sc.Scan(); n++ {
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var l line
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("line %d is not JSON", n)
		}
		out = append(out, l)
	}
	return out, sc.Err()
}

// Convert turns a Sure export into a Penny export document.
func Convert(data []byte, opt Options) (exportdoc.Document, Report, error) {
	rep := Report{Skipped: map[string]int{}}
	doc := exportdoc.Document{Format: exportdoc.Format, Version: exportdoc.Version, ExportedAt: opt.Today.String() + "T00:00:00Z",
		Accounts: []exportdoc.Account{}, Categories: []exportdoc.Category{}, Merchants: []exportdoc.Merchant{},
		Valuations: []exportdoc.Valuation{}, Transactions: []exportdoc.Transaction{}, Transfers: []exportdoc.Transfer{},
		Series: []exportdoc.Series{}, Occurrences: []exportdoc.Occurrence{}}

	lines, err := readLines(data)
	if err != nil {
		return doc, rep, err
	}
	var accounts []account
	var categories []category
	var merchants []merchant
	var txns []txn
	var transfers []transfer
	var valuations []valuation
	decode := func(l line, v any) error {
		if err := json.Unmarshal(l.Data, v); err != nil {
			return fmt.Errorf("a %s line does not have the expected shape", l.Type)
		}
		return nil
	}
	for _, l := range lines {
		var err error
		switch l.Type {
		case "Account":
			var a account
			err = decode(l, &a)
			accounts = append(accounts, a)
		case "Category":
			var c category
			err = decode(l, &c)
			categories = append(categories, c)
		case "Merchant", "ProviderMerchant":
			var m merchant
			err = decode(l, &m)
			merchants = append(merchants, m)
		case "Transaction":
			var t txn
			err = decode(l, &t)
			txns = append(txns, t)
		case "Transfer":
			var t transfer
			err = decode(l, &t)
			transfers = append(transfers, t)
		case "Valuation":
			var v valuation
			err = decode(l, &v)
			valuations = append(valuations, v)
		case "RecurringTransaction":
			rep.skip("recurring transactions (Sure predicts them; Penny series are created by hand)")
		case "Trade", "Holding":
			rep.skip("trades and holdings (an investment account keeps its valuations)")
		case "Tag":
			rep.skip("tags")
		case "Budget", "BudgetCategory", "Rule":
			rep.skip("budgets and rules")
		}
		if err != nil {
			return doc, rep, err
		}
	}

	foreign := func(currency string) (bool, error) {
		if currency == "" || strings.EqualFold(currency, "EUR") {
			return false, nil
		}
		if opt.SkipForeign {
			rep.skip("rows in another currency")
			return true, nil
		}
		return true, errors.New("the export has amounts in a currency other than the euro: Penny keeps euro only (run with -skip-foreign to leave them out)")
	}

	// Accounts.
	accKey := map[string]string{}
	accKind := map[string]ledger.Kind{}
	usedNames := map[string]bool{}
	for i, a := range accounts {
		kind, sub, ok := kindOf(a)
		if !ok {
			rep.skip("loan and liability accounts")
			continue
		}
		if skip, err := foreign(a.Currency); err != nil {
			return doc, rep, err
		} else if skip {
			continue
		}
		key := fmt.Sprintf("account-%d", i+1)
		accKey[a.ID], accKind[a.ID] = key, kind
		name := uniqueName(strings.TrimSpace(a.Name), usedNames)
		lk := look[sub]
		doc.Accounts = append(doc.Accounts, exportdoc.Account{Key: key, Name: name, Kind: kind, Subtype: sub, Color: lk[0], Icon: lk[1],
			Archived: a.Status == "disabled", SortOrder: i})
	}

	// Categories: parents first.
	catKey := map[string]string{}
	sort.SliceStable(categories, func(i, j int) bool { return categories[i].ParentID == nil && categories[j].ParentID != nil })
	usedCats := map[string]bool{"commissioni": true, "spese di gestione": true}
	for i, c := range categories {
		key := fmt.Sprintf("category-%d", i+1)
		var parent *string
		if c.ParentID != nil {
			p, ok := catKey[*c.ParentID]
			if !ok {
				rep.skip("subcategories of subcategories (moved to the top)")
			} else {
				parent = &p
			}
		}
		color, icon := c.Color, c.LucideIcon
		if !hexColor.MatchString(color) {
			color = "#64748b"
		}
		if !iconName.MatchString(icon) {
			icon = "tag"
		}
		catKey[c.ID] = key
		doc.Categories = append(doc.Categories, exportdoc.Category{Key: key, Name: uniqueName(strings.TrimSpace(c.Name), usedCats),
			Color: color, Icon: icon, ParentKey: parent, SortOrder: i})
	}
	// A parent whose own parent was missing becomes a top category above;
	// a child whose parent is itself a child would break two levels.
	depth := map[string]*string{}
	for _, c := range doc.Categories {
		depth[c.Key] = c.ParentKey
	}
	for i, c := range doc.Categories {
		if c.ParentKey != nil && depth[*c.ParentKey] != nil {
			doc.Categories[i].ParentKey = depth[*c.ParentKey]
			rep.skip("subcategories of subcategories (moved under the top one)")
		}
	}

	// Merchants, by name.
	merKey := map[string]string{}
	byName := map[string]string{}
	for _, m := range merchants {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			continue
		}
		k := strings.ToLower(name)
		if existing, ok := byName[k]; ok {
			merKey[m.ID] = existing
			continue
		}
		key := fmt.Sprintf("merchant-%d", len(byName)+1)
		byName[k], merKey[m.ID] = key, key
		doc.Merchants = append(doc.Merchants, exportdoc.Merchant{Key: key, Name: truncate(name, 60)})
	}

	// Valuations: the opening anchor opens the account; the others are
	// values of investment accounts.
	opened := map[string]bool{}
	firstDate := map[string]civil.Date{}
	note := func(account string, d civil.Date) {
		if cur, ok := firstDate[account]; !ok || d < cur {
			firstDate[account] = d
		}
	}
	type dated struct {
		key  string
		date civil.Date
	}
	seenVal := map[dated]bool{}
	for _, v := range valuations {
		key, ok := accKey[v.AccountID]
		if !ok {
			continue
		}
		if skip, err := foreign(v.Currency); err != nil {
			return doc, rep, err
		} else if skip {
			continue
		}
		d, err := civil.Parse(v.Date)
		if err != nil {
			return doc, rep, fmt.Errorf("a valuation has a bad date")
		}
		value, err := v.Amount.cents()
		if err != nil {
			return doc, rep, err
		}
		if v.Kind == "opening_anchor" {
			for i := range doc.Accounts {
				if doc.Accounts[i].Key == key {
					doc.Accounts[i].OpeningDate, doc.Accounts[i].OpeningBalance = d, value
				}
			}
			opened[key] = true
			continue
		}
		if accKind[v.AccountID] != ledger.Investment {
			rep.skip("reconciliations of cash accounts (Penny computes their balance)")
			continue
		}
		if seenVal[dated{key, d}] {
			continue
		}
		seenVal[dated{key, d}] = true
		note(key, d)
		doc.Valuations = append(doc.Valuations, exportdoc.Valuation{AccountKey: key, Date: d, Value: value})
		rep.Valuations++
	}

	// Transactions: transfer legs become transfers; split lines become
	// transactions of their own.
	byID := map[string]txn{}
	for _, t := range txns {
		byID[t.ID] = t
	}
	legs := map[string]bool{}
	for i, tr := range transfers {
		out, okOut := byID[tr.OutflowID]
		in, okIn := byID[tr.InflowID]
		if !okOut || !okIn || accKey[out.AccountID] == "" || accKey[in.AccountID] == "" || out.AccountID == in.AccountID {
			continue
		}
		outC, err1 := out.Amount.cents()
		inC, err2 := in.Amount.cents()
		if err1 != nil || err2 != nil || outC != -inC || outC <= 0 {
			rep.skip("transfers whose two sides differ (kept as two transactions to review)")
			continue
		}
		d, err := civil.Parse(out.Date)
		if err != nil {
			return doc, rep, errors.New("a transfer has a bad date")
		}
		legs[out.ID], legs[in.ID] = true, true
		key := fmt.Sprintf("transfer-%d", i+1)
		ext := "sure:" + out.EntryID
		doc.Transfers = append(doc.Transfers, exportdoc.Transfer{Key: key, FromAccountKey: accKey[out.AccountID], ToAccountKey: accKey[in.AccountID],
			Date: d, Amount: outC, Note: truncate(deref(tr.Notes), 2000), ExternalID: &ext})
		note(accKey[out.AccountID], d)
		note(accKey[in.AccountID], d)
		rep.Transfers++
	}
	for _, t := range txns {
		if legs[t.ID] {
			continue
		}
		key, ok := accKey[t.AccountID]
		if !ok {
			rep.skip("transactions of accounts left out")
			continue
		}
		if t.Excluded {
			rep.skip("transactions excluded in Sure")
			continue
		}
		if skip, err := foreign(t.Currency); err != nil {
			return doc, rep, err
		} else if skip {
			continue
		}
		parts := []txn{t}
		if len(t.SplitLines) > 0 {
			parts = t.SplitLines
		}
		d, err := civil.Parse(t.Date)
		if err != nil {
			return doc, rep, errors.New("a transaction has a bad date")
		}
		for _, p := range parts {
			c, err := p.Amount.cents()
			if err != nil {
				return doc, rep, err
			}
			if c == 0 {
				rep.skip("transactions of zero")
				continue
			}
			var cat, mer *string
			if p.CategoryID != nil {
				if k, ok := catKey[*p.CategoryID]; ok {
					cat = &k
				}
			}
			if p.MerchantID != nil {
				if k, ok := merKey[*p.MerchantID]; ok {
					mer = &k
				}
			}
			ext := "sure:" + p.EntryID
			doc.Transactions = append(doc.Transactions, exportdoc.Transaction{
				Key: fmt.Sprintf("transaction-%d", len(doc.Transactions)+1), AccountKey: key, Date: d,
				Amount: -c, Description: truncate(strings.TrimSpace(p.Name), 200), CategoryKey: cat, MerchantKey: mer,
				Note: truncate(deref(p.Notes), 2000), NeedsReview: cat == nil, ExternalID: &ext,
			})
			note(key, d)
		}
	}

	// An account with no opening anchor opens on its first movement, at 0.
	for i := range doc.Accounts {
		a := &doc.Accounts[i]
		if opened[a.Key] {
			continue
		}
		if d, ok := firstDate[a.Key]; ok {
			a.OpeningDate = d
		} else {
			a.OpeningDate = opt.Today
		}
	}

	rep.Accounts, rep.Categories, rep.Merchants, rep.Transactions = len(doc.Accounts), len(doc.Categories), len(doc.Merchants), len(doc.Transactions)
	if ps := exportdoc.Validate(doc); len(ps) > 0 {
		return doc, rep, fmt.Errorf("the converted document does not validate: %s %s", ps[0].Path, ps[0].Code)
	}
	return doc, rep, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// uniqueName keeps names unique, case-insensitively, as Penny wants them.
func uniqueName(name string, used map[string]bool) string {
	if name == "" {
		name = "Senza nome"
	}
	name = truncate(name, 56)
	out := name
	for i := 2; used[strings.ToLower(out)]; i++ {
		out = fmt.Sprintf("%s (%d)", name, i)
	}
	used[strings.ToLower(out)] = true
	return out
}
