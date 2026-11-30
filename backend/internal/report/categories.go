package report

import (
	"sort"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
)

// Leaf kinds. A leaf is the smallest group a report nets: a category without
// children, a parent's own transactions outside its subcategories, or the
// uncategorised.
const (
	LeafCategory      = "category"
	LeafOtherOfParent = "other_of_parent"
	LeafUncategorised = "uncategorised"
)

// Leaf is one netted group.
type Leaf struct {
	Kind string
	// CategoryID is the category (LeafCategory) or the parent
	// (LeafOtherOfParent); empty for the uncategorised.
	CategoryID string
	// Parent is the top category the leaf belongs to (itself for a top
	// category without children); empty for the uncategorised.
	Parent string
}

type tree struct {
	parent      map[string]string // child → parent
	hasChildren map[string]bool
}

func newTree(cs []Category) tree {
	t := tree{parent: map[string]string{}, hasChildren: map[string]bool{}}
	for _, c := range cs {
		if c.ParentID != nil {
			t.parent[c.ID] = *c.ParentID
			t.hasChildren[*c.ParentID] = true
		}
	}
	return t
}

func (t tree) leafOf(categoryID *string) Leaf {
	if categoryID == nil {
		return Leaf{Kind: LeafUncategorised}
	}
	c := *categoryID
	if t.hasChildren[c] {
		return Leaf{Kind: LeafOtherOfParent, CategoryID: c, Parent: c}
	}
	if p, ok := t.parent[c]; ok {
		return Leaf{Kind: LeafCategory, CategoryID: c, Parent: p}
	}
	return Leaf{Kind: LeafCategory, CategoryID: c, Parent: c}
}

// Leaves nets every leaf over the period.
func Leaves(d Data, p Period) map[Leaf]int64 {
	counts := d.counter()
	t := newTree(d.Categories)
	out := map[Leaf]int64{}
	for _, tx := range d.Transactions {
		if p.has(tx.Date) && counts(tx) {
			out[t.leafOf(tx.CategoryID)] += tx.Amount
		}
	}
	return out
}

// Summary is the money of a period. A leaf with a positive net is income,
// one with a negative net is an expense of that size: refunds lower their
// expense instead of showing as income. Management costs are not expenses:
// with the money invested they are what went into investments, so left over
// is put aside − invested − investment fees.
type Summary struct {
	Income         int64 `json:"income"`
	Expenses       int64 `json:"expenses"`
	Invested       int64 `json:"invested"`
	InvestmentFees int64 `json:"investment_fees"`
	PutAside       int64 `json:"put_aside"`
	LeftOver       int64 `json:"left_over"`
	PutAsideBP     *int  `json:"put_aside_bp"`
	LeftOverBP     *int  `json:"left_over_bp"`
}

// Summarise computes the summary of a period.
func Summarise(d Data, p Period) Summary {
	var s Summary
	for _, net := range Leaves(d, p) {
		if net > 0 {
			s.Income += net
		} else {
			s.Expenses -= net
		}
	}
	s.Invested = invested(d, p, d.kinds())
	s.InvestmentFees = investmentFees(d, p)
	s.PutAside = s.Income - s.Expenses
	s.LeftOver = s.PutAside - s.Invested - s.InvestmentFees
	s.PutAsideBP = ratioBP(s.PutAside, s.Income)
	s.LeftOverBP = ratioBP(s.LeftOver, s.Income)
	return s
}

// Bucket is the net of one month or year.
type Bucket struct {
	Start civil.Date `json:"start"`
	Net   int64      `json:"net"`
}

// CategoryRow is the net of a category over the period, its subcategories
// included for a parent; Own is without them. CategoryID nil is the
// uncategorised.
type CategoryRow struct {
	CategoryID *string `json:"category_id"`
	ParentID   *string `json:"parent_id"`
	Net        int64   `json:"net"`
	Own        int64   `json:"own"`
	// Out and In split Net: what left (negative) and what came back.
	Out     int64    `json:"out"`
	In      int64    `json:"in"`
	Buckets []Bucket `json:"buckets"`
}

func bucketStart(d civil.Date, by string) civil.Date {
	if by == "year" {
		return civil.StartOfYear(d)
	}
	return civil.StartOfMonth(d)
}

func bucketStarts(p Period, by string) []civil.Date {
	if by != "month" && by != "year" {
		return nil
	}
	var out []civil.Date
	for d := bucketStart(p.From, by); d <= p.To; {
		out = append(out, d)
		if by == "year" {
			d = d.AddMonths(12, 1)
		} else {
			d = d.AddMonths(1, 1)
		}
	}
	return out
}

// Categories nets every category with activity in the period, by month or
// year when by says so. Rows: parents before their children, then the
// uncategorised.
func Categories(d Data, p Period, by string) []CategoryRow {
	counts := d.counter()
	t := newTree(d.Categories)
	starts := bucketStarts(p, by)
	index := map[civil.Date]int{}
	for i, s := range starts {
		index[s] = i
	}
	rows := map[string]*CategoryRow{}
	row := func(id string) *CategoryRow {
		r := rows[id]
		if r == nil {
			r = &CategoryRow{Buckets: make([]Bucket, len(starts))}
			for i, s := range starts {
				r.Buckets[i].Start = s
			}
			if id != "" {
				cid := id
				r.CategoryID = &cid
				if p, ok := t.parent[id]; ok {
					r.ParentID = &p
				}
			}
			rows[id] = r
		}
		return r
	}
	add := func(r *CategoryRow, d civil.Date, amount int64) {
		r.Net += amount
		if amount < 0 {
			r.Out += amount
		} else {
			r.In += amount
		}
		if i, ok := index[bucketStart(d, by)]; ok {
			r.Buckets[i].Net += amount
		}
	}
	for _, tx := range d.Transactions {
		if !p.has(tx.Date) || !counts(tx) {
			continue
		}
		id := ""
		if tx.CategoryID != nil {
			id = *tx.CategoryID
		}
		r := row(id)
		r.Own += tx.Amount
		add(r, tx.Date, tx.Amount)
		if parent, ok := t.parent[id]; ok {
			add(row(parent), tx.Date, tx.Amount)
		}
	}
	out := make([]CategoryRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	key := func(r CategoryRow) string {
		switch {
		case r.CategoryID == nil:
			return "\xff"
		case r.ParentID != nil:
			return *r.ParentID + "/" + *r.CategoryID
		default:
			return *r.CategoryID
		}
	}
	sort.Slice(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

// MonthSummary is the summary of one month of a period.
type MonthSummary struct {
	Start   civil.Date `json:"start"`
	Summary Summary    `json:"summary"`
}

// SummariseMonths splits a period into its months (the first and last ones
// clipped to the period) and summarises each.
func SummariseMonths(d Data, p Period) []MonthSummary {
	var out []MonthSummary
	for m := civil.StartOfMonth(p.From); m <= p.To; m = m.AddMonths(1, 1) {
		part := Period{From: max(m, p.From), To: min(civil.EndOfMonth(m), p.To)}
		out = append(out, MonthSummary{Start: m, Summary: Summarise(d, part)})
	}
	return out
}
