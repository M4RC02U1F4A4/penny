package report

import (
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// MovementFilter narrows the movements report: Kind is "expenses" or
// "income"; Account, Category (with its subcategories, or "none" for the
// uncategorised, as in the list) and Merchant are ids, empty for all.
type MovementFilter struct {
	Kind                        string
	Account, Category, Merchant string
	// Event, the amount without sign and the origin ("recurring" or
	// "manual") narrow it like the list (issue #181); Merchant "none" is
	// the movements without one.
	Event                string
	AmountMin, AmountMax *int64
	Origin               string
}

func (f MovementFilter) keeps(tx Txn) bool {
	switch {
	case f.Account != "" && tx.AccountID != f.Account,
		f.Merchant == "none" && tx.MerchantID != nil,
		f.Merchant != "" && f.Merchant != "none" && (tx.MerchantID == nil || *tx.MerchantID != f.Merchant),
		f.Event != "" && (tx.EventID == nil || *tx.EventID != f.Event),
		f.AmountMin != nil && abs(tx.Amount) < *f.AmountMin,
		f.AmountMax != nil && abs(tx.Amount) > *f.AmountMax,
		f.Origin == "recurring" && !tx.Recurring,
		f.Origin == "manual" && tx.Recurring:
		return false
	}
	return true
}

// DayTotal is the total of one day.
type DayTotal struct {
	Date  civil.Date `json:"date"`
	Total int64      `json:"total"`
}

// MonthTotal is the total of one month, the first and last clipped to the
// period.
type MonthTotal struct {
	Start civil.Date `json:"start"`
	Total int64      `json:"total"`
}

// MerchantTotal is the total and the number of movements of one merchant;
// MerchantID nil gathers the movements without one.
type MerchantTotal struct {
	MerchantID *string `json:"merchant_id"`
	Total      int64   `json:"total"`
	Count      int     `json:"count"`
}

// CategoryTotal is the total of one top category; CategoryID nil is the
// uncategorised.
type CategoryTotal struct {
	CategoryID *string `json:"category_id"`
	Total      int64   `json:"total"`
}

// SizeBand counts the movements up to UpTo cents (over the band before);
// UpTo nil is the last band, over 300 €.
type SizeBand struct {
	UpTo  *int64 `json:"up_to"`
	Count int    `json:"count"`
}

// Largest is the largest single movement of the report.
type Largest struct {
	TransactionID string     `json:"transaction_id"`
	Date          civil.Date `json:"date"`
	Amount        int64      `json:"amount"`
	MerchantID    *string    `json:"merchant_id"`
	Description   string     `json:"description"`
}

// MovementReport is the analysis of a period's expenses or income (issue
// #180). Amounts are positive. The totals net refunds like every report,
// so a day, a merchant or a category may go below zero; Count, Largest,
// Median and Sizes look at single movements in the report's direction.
type MovementReport struct {
	Total      int64           `json:"total"`
	Count      int             `json:"count"`
	ActiveDays int             `json:"active_days"`
	Days       []DayTotal      `json:"days"`
	Months     []MonthTotal    `json:"months"`
	Weekdays   [7]int64        `json:"weekdays"`
	Merchants  []MerchantTotal `json:"merchants"`
	Categories []CategoryTotal `json:"categories"`
	Sizes      []SizeBand      `json:"sizes"`
	Largest    *Largest        `json:"largest"`
	Median     *int64          `json:"median"`
}

var sizeBands = []int64{500, 2000, 5000, 10000, 30000}

// Movements computes the movements report. The counted transactions of the
// period that pass the filter are netted by leaf, as in Summarise: a leaf
// with a negative net is an expense, a positive one income; only the leaves
// of the asked direction count.
func Movements(d Data, p Period, f MovementFilter) MovementReport {
	counts := d.counter()
	t := newTree(d.Categories)
	sign := int64(-1)
	if f.Kind == "income" {
		sign = 1
	}
	inCategory := func(c *string) bool {
		switch f.Category {
		case "":
			return true
		case "none":
			return c == nil
		}
		return c != nil && (*c == f.Category || t.parent[*c] == f.Category)
	}
	var txs []Txn
	nets := map[Leaf]int64{}
	for _, tx := range d.Transactions {
		if !p.has(tx.Date) || !counts(tx) || !f.keeps(tx) || !inCategory(tx.CategoryID) {
			continue
		}
		txs = append(txs, tx)
		nets[t.leafOf(tx.CategoryID)] += tx.Amount
	}

	r := MovementReport{Merchants: []MerchantTotal{}, Categories: []CategoryTotal{}}
	day := map[civil.Date]int64{}
	active := map[civil.Date]bool{}
	merchants := map[string]*MerchantTotal{}
	categories := map[string]*CategoryTotal{}
	var singles []Txn
	for _, tx := range txs {
		leaf := t.leafOf(tx.CategoryID)
		if nets[leaf]*sign <= 0 {
			continue
		}
		v := tx.Amount * sign
		r.Total += v
		day[tx.Date] += v
		r.Weekdays[(int(tx.Date.Weekday())+6)%7] += v

		mk := ""
		if tx.MerchantID != nil {
			mk = *tx.MerchantID
		}
		m := merchants[mk]
		if m == nil {
			m = &MerchantTotal{MerchantID: tx.MerchantID}
			merchants[mk] = m
		}
		m.Total += v

		c := categories[leaf.Parent]
		if c == nil {
			c = &CategoryTotal{}
			if leaf.Parent != "" {
				id := leaf.Parent
				c.CategoryID = &id
			}
			categories[leaf.Parent] = c
		}
		c.Total += v

		if v > 0 {
			m.Count++
			active[tx.Date] = true
			singles = append(singles, tx)
		}
	}

	for day0 := p.From; day0 <= p.To; day0 = day0.AddDays(1) {
		r.Days = append(r.Days, DayTotal{Date: day0, Total: day[day0]})
	}
	for m := civil.StartOfMonth(p.From); m <= p.To; m = m.AddMonths(1, 1) {
		var total int64
		for x := max(m, p.From); x <= min(civil.EndOfMonth(m), p.To); x = x.AddDays(1) {
			total += day[x]
		}
		r.Months = append(r.Months, MonthTotal{Start: m, Total: total})
	}
	r.ActiveDays = len(active)

	for _, m := range merchants {
		r.Merchants = append(r.Merchants, *m)
	}
	sort.SliceStable(r.Merchants, func(i, j int) bool {
		a, b := r.Merchants[i], r.Merchants[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return key(a.MerchantID) < key(b.MerchantID)
	})
	for _, c := range categories {
		r.Categories = append(r.Categories, *c)
	}
	sort.SliceStable(r.Categories, func(i, j int) bool {
		a, b := r.Categories[i], r.Categories[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return key(a.CategoryID) < key(b.CategoryID)
	})

	r.Sizes = make([]SizeBand, len(sizeBands)+1)
	for i := range sizeBands {
		r.Sizes[i].UpTo = &sizeBands[i]
	}
	amounts := make([]int64, 0, len(singles))
	for _, tx := range singles {
		v := tx.Amount * sign
		amounts = append(amounts, v)
		band := len(sizeBands)
		for i, up := range sizeBands {
			if v <= up {
				band = i
				break
			}
		}
		r.Sizes[band].Count++
		if r.Largest == nil || v > r.Largest.Amount || (v == r.Largest.Amount && tx.Date < r.Largest.Date) {
			r.Largest = &Largest{TransactionID: tx.ID, Date: tx.Date, Amount: v, MerchantID: tx.MerchantID, Description: tx.Description}
		}
	}
	r.Count = len(amounts)
	if len(amounts) > 0 {
		sort.Slice(amounts, func(i, j int) bool { return amounts[i] < amounts[j] })
		m := amounts[(len(amounts)-1)/2]
		r.Median = &m
	}
	return r
}

// key sorts nil after every id.
func key(id *string) string {
	if id == nil {
		return "\xff"
	}
	return *id
}
