package report

import (
	"fmt"
	"testing"
)

// shop adds a transaction with a merchant and a description.
func (b *book) shop(account, date string, amount int64, category, merchant, description string) {
	b.n++
	t := Txn{ID: fmt.Sprint("t", b.n), AccountID: account, Date: d(date), Amount: amount, Description: description}
	if category != "" {
		t.CategoryID = s(category)
	}
	if merchant != "" {
		t.MerchantID = s(merchant)
	}
	b.Transactions = append(b.Transactions, t)
}

// shoppingMonth is an invented November: shopping, a refund, a salary, a transfer.
func shoppingMonth() *book {
	b := newBook()
	b.shop("corrente", "2026-11-04", -6258, "spesa", "supermercato", "Spesa settimanale") // a Wednesday
	b.shop("carta", "2026-11-04", -3500, "ristoranti", "pizzeria", "Cena")
	b.shop("carta", "2026-11-17", -36900, "abbonamenti", "elettronica", "Accessori") // a Tuesday
	b.shop("corrente", "2026-11-18", 1000, "spesa", "supermercato", "Reso")
	b.shop("corrente", "2026-11-20", -1240, "", "", "Edicola")
	b.shop("corrente", "2026-11-27", 286000, "stipendio", "", "Stipendio")
	b.transfer("corrente", "titoli", "2026-11-27", 40000, 0, "", "", "")
	b.shop("corrente", "2026-10-31", -9900, "spesa", "supermercato", "before the month")
	return b
}

var nov26 = Period{From: d("2026-11-01"), To: d("2026-11-30")}

func TestMovementsMatchSummary(t *testing.T) {
	b := shoppingMonth()
	sum := Summarise(b.Data, nov26)
	if got := Movements(b.Data, nov26, MovementFilter{Kind: "expenses"}).Total; got != sum.Expenses {
		t.Fatalf("expenses %d, summary %d", got, sum.Expenses)
	}
	if got := Movements(b.Data, nov26, MovementFilter{Kind: "income"}).Total; got != sum.Income {
		t.Fatalf("income %d, summary %d", got, sum.Income)
	}
}

func TestMovementsBreakdowns(t *testing.T) {
	r := Movements(shoppingMonth().Data, nov26, MovementFilter{Kind: "expenses"})
	// 62,58 + 35,00 + 369,00 + 12,40 − 10,00 refunded.
	if r.Total != 6258+3500+36900+1240-1000 || r.Count != 4 || r.ActiveDays != 3 {
		t.Fatalf("total %d count %d days %d", r.Total, r.Count, r.ActiveDays)
	}
	if len(r.Days) != 30 || r.Days[3].Date != d("2026-11-04") || r.Days[3].Total != 9758 || r.Days[17].Total != -1000 {
		t.Fatalf("days %+v", r.Days[:20])
	}
	if len(r.Months) != 1 || r.Months[0].Start != d("2026-11-01") || r.Months[0].Total != r.Total {
		t.Fatalf("months %+v", r.Months)
	}
	// Monday first: the 4th is a Wednesday, the 17th a Tuesday, the 18th a
	// Wednesday (the refund), the 20th a Friday.
	if r.Weekdays != [7]int64{0, 36900, 9758 - 1000, 0, 1240, 0, 0} {
		t.Fatalf("weekdays %v", r.Weekdays)
	}
	if len(r.Merchants) != 4 || *r.Merchants[0].MerchantID != "elettronica" || r.Merchants[0].Total != 36900 ||
		*r.Merchants[1].MerchantID != "supermercato" || r.Merchants[1].Total != 5258 || r.Merchants[1].Count != 1 ||
		r.Merchants[3].MerchantID != nil || r.Merchants[3].Total != 1240 {
		t.Fatalf("merchants %+v", r.Merchants)
	}
	cats := map[string]int64{}
	for _, c := range r.Categories {
		k := ""
		if c.CategoryID != nil {
			k = *c.CategoryID
		}
		cats[k] = c.Total
	}
	if len(cats) != 3 || cats["cibo"] != 6258+3500-1000 || cats["abbonamenti"] != 36900 || cats[""] != 1240 {
		t.Fatalf("categories %+v", r.Categories)
	}
	want := []int{0, 1, 1, 1, 0, 1} // up to 5 €, 20, 50, 100, 300, over
	for i, w := range want {
		if r.Sizes[i].Count != w {
			t.Fatalf("sizes %+v", r.Sizes)
		}
	}
	if r.Sizes[0].UpTo == nil || *r.Sizes[0].UpTo != 500 || r.Sizes[5].UpTo != nil {
		t.Fatalf("size bands %+v", r.Sizes)
	}
	if r.Largest == nil || r.Largest.Amount != 36900 || r.Largest.Date != d("2026-11-17") || *r.Largest.MerchantID != "elettronica" || r.Largest.Description != "Accessori" || r.Largest.TransactionID == "" {
		t.Fatalf("largest %+v", r.Largest)
	}
	// 12,40 35,00 62,58 369,00: the lower middle.
	if r.Median == nil || *r.Median != 3500 {
		t.Fatalf("median %v", r.Median)
	}
}

func TestMovementsFilters(t *testing.T) {
	b := shoppingMonth()
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Account: "carta"}); r.Total != 3500+36900 || r.Count != 2 {
		t.Fatalf("account %+v", r)
	}
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Category: "cibo"}); r.Total != 6258+3500-1000 {
		t.Fatalf("parent category %d", r.Total)
	}
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Category: "spesa"}); r.Total != 6258-1000 {
		t.Fatalf("subcategory %d", r.Total)
	}
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Category: "none"}); r.Total != 1240 {
		t.Fatalf("uncategorised %d", r.Total)
	}
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Merchant: "supermercato"}); r.Total != 5258 || r.Count != 1 {
		t.Fatalf("merchant %+v", r)
	}
	if r := Movements(b.Data, nov26, MovementFilter{Kind: "expenses", Account: "someone-else"}); r.Total != 0 || r.Largest != nil {
		t.Fatalf("unknown %+v", r)
	}
}

func TestMovementsEmpty(t *testing.T) {
	r := Movements(newBook().Data, nov26, MovementFilter{Kind: "expenses"})
	if r.Total != 0 || r.Count != 0 || len(r.Days) != 30 || r.Largest != nil || r.Median != nil || len(r.Sizes) != 6 || r.Merchants == nil || r.Categories == nil {
		t.Fatalf("%+v", r)
	}
}

func TestMovementsYear(t *testing.T) {
	b := shoppingMonth()
	y := Period{From: d("2026-01-01"), To: d("2026-12-31")}
	r := Movements(b.Data, y, MovementFilter{Kind: "expenses"})
	if len(r.Days) != 365 || len(r.Months) != 12 || r.Months[9].Total != 9900 || r.Months[10].Total != 6258+3500+36900+1240-1000 {
		t.Fatalf("days %d months %+v", len(r.Days), r.Months)
	}
}

// Issue #181: the analysis follows no merchant, event, amount and origin.
func TestMovementsMoreFilters(t *testing.T) {
	b := shoppingMonth()
	b.Transactions[1].EventID = s("cena") // Pizzeria, 35,00
	b.Transactions[2].Recurring = true    // Accessori, 369,00
	min, max := int64(3000), int64(7000)
	cases := []struct {
		f    MovementFilter
		want int64
	}{
		{MovementFilter{Merchant: "none"}, 1240},
		{MovementFilter{Event: "cena"}, 3500},
		{MovementFilter{AmountMin: &min, AmountMax: &max}, 6258 + 3500},
		{MovementFilter{AmountMin: &min}, 6258 + 3500 + 36900},
		{MovementFilter{Origin: "recurring"}, 36900},
		{MovementFilter{Origin: "manual"}, 6258 + 3500 + 1240 - 1000},
	}
	for _, c := range cases {
		c.f.Kind = "expenses"
		if r := Movements(b.Data, nov26, c.f); r.Total != c.want {
			t.Errorf("%+v: %d, want %d", c.f, r.Total, c.want)
		}
	}
}
