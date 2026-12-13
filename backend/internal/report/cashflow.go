package report

import "sort"

// Node kinds of the cash flow diagram. The frontend names them; the API
// carries no interface text.
const (
	NodeIncomeLeaf      = "income_leaf"
	NodeFromSavings     = "from_savings"
	NodeFromInvestments = "from_investments"
	NodeIncomeTotal     = "income_total"
	NodeExpenseGroup    = "expense_group"
	NodeInvestments     = "investments"
	NodeInvested        = "invested"
	NodeInvestmentFees  = "investment_fees"
	NodeLeftOver        = "left_over"
	NodeExpenseLeaf     = "expense_leaf"
)

// Node of the Sankey diagram. Leaf says which leaf a leaf node is
// (category, other_of_parent, uncategorised); CategoryID is the category,
// the parent for other_of_parent and for groups; ParentID is the group a
// leaf belongs to.
type Node struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Leaf       string  `json:"leaf,omitempty"`
	CategoryID *string `json:"category_id"`
	ParentID   *string `json:"parent_id"`
	Column     int     `json:"column"`
	Value      int64   `json:"value"`
}

// Link carries money from one node to the next, in cents (always > 0).
type Link struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Value  int64  `json:"value"`
}

// Sankey is the cash flow of a period.
type Sankey struct {
	Nodes []Node `json:"nodes"`
	Links []Link `json:"links"`
}

func leafID(l Leaf) string {
	switch l.Kind {
	case LeafUncategorised:
		return "none"
	case LeafOtherOfParent:
		return "other:" + l.CategoryID
	default:
		return l.CategoryID
	}
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Cashflow builds the four columns of the design: income leaves (and the
// money taken from savings or from investments when the period needs it),
// the income total, expense groups with Investimenti and left over, and the
// expense leaves of groups that have more than one (for Investimenti: the
// money invested and the management costs). Every leaf is netted
// first, so every node balances.
func Cashflow(d Data, p Period) Sankey {
	leaves := Leaves(d, p)
	sum := Summarise(d, p)
	s := Sankey{Nodes: []Node{}, Links: []Link{}}

	type leafNet struct {
		leaf Leaf
		net  int64
	}
	var incomes, expenses []leafNet
	for l, net := range leaves {
		switch {
		case net > 0:
			incomes = append(incomes, leafNet{l, net})
		case net < 0:
			expenses = append(expenses, leafNet{l, -net})
		}
	}
	byValue := func(xs []leafNet) {
		sort.Slice(xs, func(i, j int) bool {
			if xs[i].net != xs[j].net {
				return xs[i].net > xs[j].net
			}
			return leafID(xs[i].leaf) < leafID(xs[j].leaf)
		})
	}
	byValue(incomes)
	byValue(expenses)

	total := Node{ID: "total", Kind: NodeIncomeTotal, Column: 2}
	for _, in := range incomes {
		id := "in:" + leafID(in.leaf)
		s.Nodes = append(s.Nodes, Node{ID: id, Kind: NodeIncomeLeaf, Leaf: in.leaf.Kind, CategoryID: ptr(in.leaf.CategoryID),
			ParentID: ptr(in.leaf.Parent), Column: 1, Value: in.net})
		s.Links = append(s.Links, Link{id, total.ID, in.net})
		total.Value += in.net
	}
	if sum.LeftOver < 0 {
		s.Nodes = append(s.Nodes, Node{ID: "from_savings", Kind: NodeFromSavings, Column: 1, Value: -sum.LeftOver})
		s.Links = append(s.Links, Link{"from_savings", total.ID, -sum.LeftOver})
		total.Value += -sum.LeftOver
	}
	// Investimenti in column 3: the money invested and the management
	// costs. When refunds of management costs make it negative (issue
	// #214), what came back flows in from the investments, like a net
	// withdrawal, so the total still balances.
	inv := max(sum.Invested, 0) + sum.InvestmentFees
	if back := max(-sum.Invested, 0) + max(-inv, 0); back > 0 {
		s.Nodes = append(s.Nodes, Node{ID: "from_investments", Kind: NodeFromInvestments, Column: 1, Value: back})
		s.Links = append(s.Links, Link{"from_investments", total.ID, back})
		total.Value += back
	}
	if total.Value == 0 {
		return s
	}
	s.Nodes = append(s.Nodes, total)

	// Expense groups: a parent (or a top category, or the uncategorised)
	// with the sum of its expense leaves.
	type group struct {
		key    string
		value  int64
		leaves []leafNet
	}
	groups := map[string]*group{}
	var order []string
	for _, e := range expenses {
		key := e.leaf.Parent
		if e.leaf.Kind == LeafUncategorised {
			key = "none"
		}
		g := groups[key]
		if g == nil {
			g = &group{key: key}
			groups[key] = g
			order = append(order, key)
		}
		g.value += e.net
		g.leaves = append(g.leaves, e)
	}
	sort.SliceStable(order, func(i, j int) bool { return groups[order[i]].value > groups[order[j]].value })
	for _, key := range order {
		g := groups[key]
		id := "group:" + key
		cat := key
		leafKind := ""
		if key == "none" {
			cat, leafKind = "", LeafUncategorised
		}
		s.Nodes = append(s.Nodes, Node{ID: id, Kind: NodeExpenseGroup, Leaf: leafKind, CategoryID: ptr(cat), Column: 3, Value: g.value})
		s.Links = append(s.Links, Link{total.ID, id, g.value})
		if len(g.leaves) < 2 {
			continue
		}
		for _, l := range g.leaves {
			lid := "out:" + leafID(l.leaf)
			s.Nodes = append(s.Nodes, Node{ID: lid, Kind: NodeExpenseLeaf, Leaf: l.leaf.Kind, CategoryID: ptr(l.leaf.CategoryID),
				ParentID: ptr(cat), Column: 4, Value: l.net})
			s.Links = append(s.Links, Link{id, lid, l.net})
		}
	}
	// Investimenti: the money invested and the management costs, split in
	// column 4 when there are both, like an expense group with two leaves.
	if inv > 0 {
		s.Nodes = append(s.Nodes, Node{ID: "investments", Kind: NodeInvestments, Column: 3, Value: inv})
		s.Links = append(s.Links, Link{total.ID, "investments", inv})
		if sum.Invested > 0 && sum.InvestmentFees > 0 {
			s.Nodes = append(s.Nodes,
				Node{ID: "invested", Kind: NodeInvested, Column: 4, Value: sum.Invested},
				Node{ID: "investment_fees", Kind: NodeInvestmentFees, Column: 4, Value: sum.InvestmentFees})
			s.Links = append(s.Links,
				Link{"investments", "invested", sum.Invested},
				Link{"investments", "investment_fees", sum.InvestmentFees})
		}
	}
	if sum.LeftOver > 0 {
		s.Nodes = append(s.Nodes, Node{ID: "left_over", Kind: NodeLeftOver, Column: 3, Value: sum.LeftOver})
		s.Links = append(s.Links, Link{total.ID, "left_over", sum.LeftOver})
	}
	return s
}
